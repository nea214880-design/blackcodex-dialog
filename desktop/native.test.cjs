'use strict';
const test=require('node:test');
const assert=require('node:assert/strict');
const {EventEmitter}=require('node:events');
const {createNative,normalized}=require('./native.cjs');
const URL='dialog-native://panel/index.html';
function fixture(){
 const instances=[],actions=[],ipcMain=new EventEmitter(),screen=new EventEmitter();
 const display={workArea:{x:0,y:0,width:1920,height:1040}};
 screen.getPrimaryDisplay=screen.getDisplayMatching=()=>display;
 const protocol={handle(s,f){this.handler=f;assert.equal(s,'dialog-native')},unhandle(){this.handler=null}};
 const local={protocol,setPermissionCheckHandler(f){assert.equal(f(),false)},setPermissionRequestHandler(){}};
 class BrowserWindow extends EventEmitter{
  constructor(options){super();this.options=options;this.visible=false;this.dead=false;instances.push(this);
   this.webContents=new EventEmitter();Object.assign(this.webContents,{mainFrame:{url:URL},
    getURL:()=>URL,isLoadingMainFrame:()=>false,send:(_channel,value)=>{this.state=value},setWindowOpenHandler(f){assert.equal(f().action,'deny')}})}
  isDestroyed(){return this.dead} isVisible(){return this.visible} setBounds(rect){this.bounds=rect}
  showInactive(){this.visible=true} hide(){this.visible=false} destroy(){this.dead=true;this.emit('closed')}
  setIgnoreMouseEvents(value){this.passThrough=value} setOpacity(opacity){this.opacity=opacity}
  async loadURL(url){assert.equal(url,URL)}
 }
 const main={visible:false,isDestroyed:()=>false,isVisible(){return this.visible},isMinimized:()=>false,getBounds:()=>display.workArea};
 const prefs={notifications:true,sound:true,overlay:false,overlayPosition:'top-left',overlaySize:'medium',overlayOpacity:82};
 const api=createNative({BrowserWindow,ipcMain,app:{},screen,session:{fromPartition:()=>local}},{getMainWindow:()=>main,getPrefs:()=>prefs,onAction:entry=>actions.push(entry)});
 const action=(win,entry,frame=win.webContents.mainFrame)=>ipcMain.emit('dialog-native:gesture',{sender:win.webContents,senderFrame:frame},entry);
 return {api,instances,actions,main,prefs,action,protocol};
}
const incoming={id:5,name:'Алина',mode:'video'};
test('Normalizes a bounded renderer snapshot without URLs or tokens',()=>{
 const snapshot=normalized({incoming:{...incoming,avatar:'https://example.test/a.png',token:'not part of the schema'},
  speakers:[{id:7,name:'Кен'},{id:7,name:'Кен'},null],unread:50000});
 assert.deepEqual(snapshot,{incoming:{id:'5',name:'Алина',mode:'video',avatar:null,group:false,inviteOnly:false},speakers:[{id:'7',name:'Кен',avatar:null}],unread:999});
});
test('One hidden-main incoming window and at most one action for exact local main frame and current id',()=>{
 const {api,instances,actions,main,action}=fixture();
 try{
  api.update({incoming});api.update({incoming});assert.equal(instances.length,1);
  const win=instances[0];assert.equal(win.visible,true);assert.equal(win.state.entry.mode,'video');
  assert.equal(win.options.webPreferences.sandbox,true);assert.equal(win.options.webPreferences.nodeIntegration,false);
  action(win,{id:'5',action:'accept'},{url:URL});assert.equal(actions.length,0);
  action(win,{id:'4',action:'accept'});assert.equal(actions.length,0);
  action(win,{id:'5',action:'accept'});action(win,{id:'5',action:'decline'});assert.equal(actions.length,1);
  main.visible=true;api.refresh();assert.equal(win.visible,false);
  api.clear();assert.equal(win.dead,true);action(win,{id:'5',action:'accept'});assert.equal(actions.length,1);
 }finally{api.close()}
});
test('Overlay is nonfocusable, click-through and displays multiple speakers without a media connection',()=>{
 const {api,instances,prefs}=fixture();
 try{
  const speakers=[{id:1,name:'Алина'},{id:2,name:'Кен'}];
  api.update({speakers});assert.equal(instances.length,0);
  prefs.overlay=true;api.update({speakers});
  const w=instances[0];assert.equal(w.passThrough,true);assert.equal(w.options.focusable,false);assert.equal(w.bounds.x,18);
  assert.equal(w.state.entries.length,2);assert.equal(w.opacity,.82);
  api.update({speakers:[]});assert.equal(w.visible,false);
  prefs.overlay=false;api.refresh();assert.equal(w.dead,true);
 }finally{api.close()}
});
test('Trusted local resources are allowlisted and pages use a no-network CSP',async()=>{
 const {api,protocol}=fixture();
 try{
  let r=await protocol.handler(new Request(URL));assert.equal(r.status,200);
  assert.match(r.headers.get('Content-Security-Policy'),/default-src 'none'/);
  r=await protocol.handler(new Request('dialog-native://panel/other.html'));assert.equal(r.status,404);
 }finally{api.close()}
});
test('R3 measured envelope: independent levels, attack/release, no decoration on silence',()=>{
 const W=require('./native/wave.js'),quiet=W.build(),loud=W.build();
 assert.equal(W.step(quiet,0),false);
 for(let t=50;t<=400;t+=50){
  if(t===50||t===200||t===350){W.push(quiet,.015,t);W.push(loud,.5,t)}
  W.step(quiet,t);W.step(loud,t);
 }
 assert(loud.values.at(-1)>3*quiet.values.at(-1));assert(quiet.alpha>.9);
 W.push(loud,.1,550);W.step(quiet,550);W.step(loud,550);assert.equal(quiet.alpha,1);
 W.step(quiet,650);W.step(loud,650);assert(quiet.alpha<1&&quiet.alpha>0);assert.equal(loud.alpha,1);
 assert.equal(W.step(quiet,800),false);assert.equal(quiet.alpha,0);assert(quiet.values.every(v=>v===0));
 const old=loud.values.slice();W.step(loud,651);assert.deepEqual(old,loud.values);assert(W.STEP>=1000/30);
});
test('R3 placement and authorized numeric IPC only; turning off destroys immediately',()=>{
 const {api,instances,prefs}=fixture();try{
  prefs.overlay=true;prefs.overlayPosition='center-left';
  api.update({inCall:true,speakers:[{id:1,name:'Алина'},{id:2,name:'Щ'.repeat(64)}]});
  const w=instances[0],p=w.bounds;assert(Math.abs(p.y+p.height/2-520)<=1);assert(p.width>400);assert(p.x===18);
  let forwarded=[];w.webContents.send=(channel,value)=>{forwarded.push({channel,value})};
  api.levels([{id:1,level:2,secret:'never'},{id:1,level:0.1},{id:3,level:.4},{id:2,level:NaN}]);
  assert.deepEqual(forwarded,[{channel:'dialog-native:levels',value:[{id:'1',level:1}]}]);assert.deepEqual(w.bounds,p);
  api.levels([{id:1,level:.2}]);assert.equal(forwarded.length,1);
  api.update({inCall:true,speakers:[{id:2,name:'Щ'.repeat(64)}]});assert(w.isVisible());
  prefs.overlay=false;api.refresh();assert(w.isDestroyed());api.levels([{id:2,level:.2}]);
  assert(!forwarded.some(v=>v.channel==='dialog-native:levels'&&v.value[0].id==='2'));
 }finally{api.close()}
});
test('Onest is a local allowlisted resource with exact bytes; external and unknown fonts denied',async()=>{
 const {api,protocol}=fixture();
 try{
  const crypto=require('node:crypto'),fs=require('node:fs'),path=require('node:path');
  const r=await protocol.handler(new Request('dialog-native://panel/Onest-Variable.ttf'));
  assert.equal(r.status,200);assert.equal(r.headers.get('Content-Type'),'font/ttf');
  assert.match(r.headers.get('Content-Security-Policy'),/font-src dialog-native:\/\/panel;/);
  assert.match(r.headers.get('Content-Security-Policy'),/default-src 'none'/);
  const bytes=Buffer.from(await r.arrayBuffer());
  assert.equal(crypto.createHash('sha256').update(bytes).digest('hex'),'966c5c29b4755da84b6854d5c21dd4eaa2420225d0e9874de602de176d4a9f31');
  assert.deepEqual(bytes,fs.readFileSync(path.join(__dirname,'../frontend/public/fonts/Onest-Variable.ttf')));
  for(const url of ['dialog-native://panel/unknown.ttf','dialog-native://panel/Onest-Variable.ttf?x=1','dialog-native://other/Onest-Variable.ttf','https://example.invalid/Onest-Variable.ttf']){
    // HTTPS request cannot reach the scheme handler in Electron; if handed over, host check rejects it.
    assert.equal((await protocol.handler(new Request(url))).status,404);
  }
  for(const f of ['settings.html','offline.html','picker.html']){
    const h=fs.readFileSync(path.join(__dirname,f),'utf8');assert.match(h,/font-src 'self'/);
  }
 }finally{api.close()}
});
