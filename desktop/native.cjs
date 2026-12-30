'use strict';
// Local Electron surfaces. No SFU connection, media capture, process access,
// additional audio tracks, global keyboard hooks or remote content.
const path=require('node:path');
const fs=require('node:fs/promises');
const ROOT=path.join(__dirname,'native');
const PANEL='dialog-native://panel/index.html';
const TYPES={
 '/index.html':'text/html; charset=utf-8','/panel.js':'text/javascript; charset=utf-8',
 '/panel.css':'text/css; charset=utf-8','/wave.js':'text/javascript; charset=utf-8','/ring.wav':'audio/wav','/Onest-Variable.ttf':'font/ttf'
};
const gestureChannel='dialog-native:gesture';
const clamp=(x,min,max,fallback)=>typeof x==='number'&&Number.isFinite(x)?Math.max(min,Math.min(max,x)):fallback;
const id=x=>typeof x==='number'||typeof x==='string'?(/^[1-9][0-9]{0,15}$/.test(String(x))?String(x):null):null;
const colorModes=new Set(['system','light','dark']);
function person(x){
 if(!x||typeof x!=='object')return null;
 const n=id(x.id);
 if(!n||typeof x.name!=='string')return null;
 const name=x.name.replace(/[\u0000-\u001f\u007f\u202a-\u202e\u2066-\u2069]/g,'').trim().slice(0,80);
 if(!name)return null;
 const avatar=typeof x.avatar==='string'&&x.avatar.length<=32768&&/^data:image\/png;base64,[a-z0-9+/=]+$/i.test(x.avatar)?x.avatar:null;
 return {id:n,name,avatar};
}
function normalized(snapshot){
 const p=person(snapshot?.incoming);
 const incoming=p?{...p,mode:snapshot.incoming.mode==='video'?'video':'voice',group:snapshot.incoming.group===true,inviteOnly:snapshot.incoming.inviteOnly===true}:null;
 const speakers=[];
 if(Array.isArray(snapshot?.speakers)){
  for(const entry of snapshot.speakers.slice(0,6)){
   const speaker=person(entry);
   if(speaker&&!speakers.some(x=>x.id===speaker.id))speakers.push(speaker);
  }
 }
 return {...(snapshot?.inCall===true?{inCall:true}:{}),incoming,speakers,unread:clamp(snapshot?.unread,0,999,0)};
}
function createNative({BrowserWindow,ipcMain,app,nativeImage,screen,session},opts){
 const local=session.fromPartition('dialog-native-views-v1');
 local.setPermissionCheckHandler(()=>false);
 local.setPermissionRequestHandler((_contents,_permission,callback)=>callback(false));
 local.protocol.handle('dialog-native',async request=>{
  let url;
  try {url=new URL(request.url)}catch{return new Response(null,{status:404})}
  if(request.method!=='GET'||url.host!=='panel'||url.username||url.password||url.search||url.hash||!Object.hasOwn(TYPES,url.pathname))
   return new Response(null,{status:404});
  const body=await fs.readFile(path.join(ROOT,url.pathname.slice(1)));
  const csp="default-src 'none'; script-src dialog-native://panel; style-src dialog-native://panel; font-src dialog-native://panel; img-src data:; media-src dialog-native://panel; base-uri 'none'; form-action 'none'; frame-ancestors 'none'";
  return new Response(body,{headers:{'Content-Type':TYPES[url.pathname],'Content-Security-Policy':csp,'X-Content-Type-Options':'nosniff','Cache-Control':'no-store'}});
 });
 let views={incoming:null,overlay:null},current=normalized(null),idle=null,acted=null,answerTimer=null,closed=false;
 const held=new Map();let releaseTimer=null,releaseAt=0,lastLevel=-Infinity;
 function clearHold(){if(releaseTimer)clearTimeout(releaseTimer);releaseTimer=null;releaseAt=0;held.clear();lastLevel=-Infinity}
 let lastSent={incoming:'',overlay:''};
 function notifyThroughWindow(entry){
  if(!entry||!current.incoming||entry.id!==current.incoming.id||acted===entry.id)return;
  acted=entry.id; render();
  if(answerTimer)clearTimeout(answerTimer);
  answerTimer=setTimeout(()=>{answerTimer=null;if(current.incoming?.id===entry.id){acted=null;render()}},6000);
  try{opts.onAction?.(entry)}catch{acted=null;render()}
 }
 function gesture(event,payload){
  const w=views.incoming;
  if(closed||!w||w.isDestroyed()||event.sender!==w.webContents||event.senderFrame!==w.webContents.mainFrame||event.senderFrame?.url!==PANEL)return;
  if(!payload||!['accept','decline'].includes(payload.action)||!id(payload.id))return;
  notifyThroughWindow({id:id(payload.id),action:payload.action});
 }
 ipcMain.on(gestureChannel,gesture);
 function kill(kind){
  const win=views[kind];views[kind]=null;lastSent[kind]='';
  if(win&&!win.isDestroyed())win.destroy();
 }
 function get(kind){
  if(views[kind]&&!views[kind].isDestroyed())return views[kind];
  const overlay=kind==='overlay';
  const w=new BrowserWindow({
   width:overlay?208:320,height:overlay?72:236,show:false,frame:false,resizable:false,movable:false,
   skipTaskbar:true,focusable:!overlay,alwaysOnTop:true,transparent:overlay,hasShadow:!overlay,
   fullscreenable:false,minimizable:false,maximizable:false,closable:false,
   backgroundColor:overlay?'#00000000':'#14213b',
   ...(opts.iconPath?{icon:opts.iconPath}:{}),
   webPreferences:{session:local,sandbox:true,contextIsolation:true,nodeIntegration:false,webSecurity:true,
    webviewTag:false,preload:path.join(ROOT,'preload.cjs'),backgroundThrottling:overlay,
    // Only this trusted, local view can play the packaged ringtone.
    autoplayPolicy:'no-user-gesture-required'}
  });
  w.webContents.setWindowOpenHandler(()=>({action:'deny'}));
  for(const ev of ['will-navigate','will-frame-navigate','will-redirect'])w.webContents.on(ev,e=>e.preventDefault());
  w.webContents.on('will-attach-webview',e=>e.preventDefault());
  w.webContents.on('did-stop-loading',()=>{lastSent[kind]='';if(views[kind]===w)render()});
  w.on('closed',()=>{if(views[kind]===w){views[kind]=null;lastSent[kind]=''}});
  if(overlay)w.setIgnoreMouseEvents(true);
  views[kind]=w;
  void w.loadURL(PANEL).catch(()=>{if(views[kind]===w)kill(kind)});
  return w;
 }
 function state(w,kind,payload){
  if(w.webContents.getURL()!==PANEL||w.webContents.isLoadingMainFrame())return false;
  const encoded=JSON.stringify(payload);
  if(lastSent[kind]!==encoded){lastSent[kind]=encoded;w.webContents.send('dialog-native:state',payload)}
  return true;
 }
 function area(){const m=opts.getMainWindow?.();return (m&&!m.isDestroyed()?screen.getDisplayMatching(m.getBounds()):screen.getPrimaryDisplay()).workArea}
 function place(w,p,width,height,kind){
  const main=opts.getMainWindow?.();
  const d=main&&!main.isDestroyed()?screen.getDisplayMatching(main.getBounds()):screen.getPrimaryDisplay();
  const a=d.workArea,gap=18;
  const right=kind==='incoming'||/right$/.test(p.overlayPosition||'');
  const bottom=kind==='incoming'||/^bottom-/.test(p.overlayPosition||'');
  w.setBounds({x:Math.round(right?a.x+Math.max(0,a.width-width-gap):a.x+gap),
   y:Math.round(kind==='overlay'&&(!p.overlayPosition||p.overlayPosition==='center-left')?a.y+Math.max(0,(a.height-height)/2):bottom?a.y+Math.max(0,a.height-height-gap):a.y+gap),width,height});
 }
 function render(){
  if(closed)return;
  const p=opts.getPrefs?.()||{},theme=colorModes.has(p.theme)?p.theme:'system';
  const main=opts.getMainWindow?.(),hasMain=main&&!main.isDestroyed();
  const minimized=!hasMain||!main.isVisible()||main.isMinimized()||(typeof main.isFocused==='function'&&!main.isFocused());
  // Only one auto popup. When the main window is visible its in-page ring remains usable.
  if(current.incoming&&(p.notifications!==false||p.sound!==false)){
   const w=get('incoming');
   const ringing=p.sound!==false;
   if(state(w,'incoming',{kind:'incoming',entry:current.incoming,theme,ringing,volume:clamp(p.volume,0,100,65),pending:acted===current.incoming.id})){
    if(minimized&&p.notifications!==false){
     if(!w.isVisible()){place(w,p,320,236,'incoming');w.showInactive()}
    } else if(w.isVisible())w.hide();
   }
  } else kill('incoming');
  // Keep each row independently for the short release; another speaker never resets its clock.
  const now=performance.now(),active=new Set(current.speakers.map(s=>s.id));
  if(!p.overlay||!current.inCall&&!active.size)clearHold();
  else{
   for(const s of current.speakers)held.set(s.id,{person:s,until:Infinity});
   let soon=Infinity;
   for(const [id,h] of held){
    if(!active.has(id)&&h.until===Infinity)h.until=now+470;
    if(h.until<=now){held.delete(id);continue}
    soon=Math.min(soon,h.until);
   }
   if((soon===Infinity?0:soon)!==releaseAt){
    if(releaseTimer)clearTimeout(releaseTimer);releaseTimer=null;releaseAt=0;
    if(soon!==Infinity){releaseAt=soon;releaseTimer=setTimeout(()=>{releaseTimer=null;releaseAt=0;render()},Math.ceil(soon-now))}
   }
  }
  if(held.size&&p.overlay===true){
   if(idle){clearTimeout(idle);idle=null}
   const size=p.overlaySize||'medium',entries=Array.from(held.values(),v=>v.person).slice(0,12);
   const layout=waveBounds(size,entries,area()),w=get('overlay');
   if(state(w,'overlay',{kind:'overlay',entries,active:[...active],theme,size})){
    w.setOpacity(clamp(p.overlayOpacity,20,100,82)/100);
    place(w,p,layout.width,layout.height,'overlay');
    if(!w.isVisible())w.showInactive();
   }
  } else if(views.overlay){
   views.overlay.hide();state(views.overlay,'overlay',{kind:'overlay',entries:[],active:[],theme});
   if(p.overlay!==true||!current.inCall){if(idle)clearTimeout(idle);idle=null;kill('overlay')}
   else if(!idle)idle=setTimeout(()=>{idle=null;kill('overlay')},12000);
  }
 }
 function update(value){
  if(closed)return;
  const next=normalized(value);
  if(next.incoming?.id!==current.incoming?.id){acted=null;if(answerTimer)clearTimeout(answerTimer);answerTimer=null}
  current=next;render();
 }
 function levels(value){
  const w=views.overlay,now=performance.now();
  if(closed||!current.inCall||opts.getPrefs?.().overlay!==true||!w||w.isDestroyed()||!w.isVisible()||!Array.isArray(value)||now-lastLevel<40)return;
  if(w.webContents.getURL()!==PANEL||w.webContents.isLoadingMainFrame())return;
  const active=new Set(current.speakers.map(s=>s.id)),seen=new Set(),rows=[];
  for(const s of value.slice(0,6)){const i=id(s?.id),v=s?.level;
   if(!i||seen.has(i)||!active.has(i)||typeof v!=='number'||!Number.isFinite(v))continue;
   seen.add(i);rows.push({id:i,level:Math.max(0,Math.min(1,v))});
  }
  if(rows.length){lastLevel=now;w.webContents.send('dialog-native:levels',rows)}
 }
 function clear(){update(null)}
 function retryPending(idValue){if(current.incoming?.id===id(idValue)){acted=null;render()}}
 function close(){
  if(closed)return;
  closed=true;current=normalized(null);clearHold();if(idle)clearTimeout(idle);if(answerTimer)clearTimeout(answerTimer);
  ipcMain.removeListener(gestureChannel,gesture);
  for(const event of ['display-added','display-removed','display-metrics-changed'])screen.removeListener(event,render);
  kill('incoming');kill('overlay');local.protocol.unhandle('dialog-native');
 }
 for(const event of ['display-added','display-removed','display-metrics-changed'])screen.on(event,render);
 return {update,levels,clear,close,refresh:render,retryPending};
}
// Desktop-independent pixels. Reserve up to the actual legal name length, wrap only at the available edge.
function waveBounds(size,entries,area){
 const [font,avatar,wave]=({small:[12,24,64],medium:[14,30,80],large:[16,36,96]})[size]||[14,30,80];
 const overhead=avatar+wave+32,work=Math.max(1,Math.floor(area.width)-36),cap=Math.max(1,Math.min(600,work-overhead));
 const names=entries.map(e=>Math.max(36,Array.from(e.name).length*font*1.12));
 const nameW=Math.min(cap,Math.max(36,...names)),width=Math.min(work,Math.ceil(overhead+nameW));
 // Word wrapping may leave partial lines. Reserve another line for multiword names only if wrapping is necessary.
 const height=8+names.reduce((n,w,i)=>n+Math.max(avatar,Math.ceil((Math.ceil(w/nameW)+(w>nameW&&/\s/.test(entries[i].name)?1:0))*font*1.3))+6,0);
 return {width,height:Math.min(Math.max(1,area.height),height)};
}
module.exports={createNative,normalized,waveBounds};
