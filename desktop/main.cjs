'use strict';
const {app,BrowserWindow,Notification,Tray,Menu,dialog,ipcMain,session,protocol,screen,nativeImage,nativeTheme,desktopCapturer,shell}=require('electron');
const fs=require('node:fs'),path=require('node:path'),{pathToFileURL}=require('node:url'),{createHash}=require('node:crypto'),P=require('./policy.cjs');
const Notices=require('./windows-notices.cjs');
const invocation=require('./activation.cjs').fromArgs(process.argv);
const {createNative}=require('./native.cjs');
const {portable,profile:sharedState,name:productName}=require('./channel.cjs').layout(process.execPath,app.getPath('appData'),require('./package.json').dialogDistribution);
app.setName(productName);for(const d of [sharedState,path.join(sharedState,'logs'),path.join(sharedState,'Crashpad')])fs.mkdirSync(d,{recursive:true});app.setPath('userData',sharedState);app.setPath('sessionData',sharedState);app.setAppLogsPath(path.join(sharedState,'logs'));app.setPath('crashDumps',path.join(sharedState,'Crashpad'));app.enableSandbox();
protocol.registerSchemesAsPrivileged([{scheme:'dialog-native',privileges:{standard:true,secure:true,stream:true}}]);
const files={settings:pathToFileURL(path.join(__dirname,'settings.html')).href,offline:pathToFileURL(path.join(__dirname,'offline.html')).href,picker:pathToFileURL(path.join(__dirname,'picker.html')).href};
const webPrefs={nodeIntegration:false,nodeIntegrationInSubFrames:false,nodeIntegrationInWorker:false,contextIsolation:true,sandbox:true,webSecurity:true,webviewTag:false,allowRunningInsecureContent:false,devTools:false};
const iconPath=path.join(__dirname,'assets','dialog.png');
let win=null,settings=null,picker=null,tray=null,native=null,quitting=false,loadingEpoch=0,configFile='',p={...P.defaults},bounds,snap=P.snapshot({}),settingsBusy=false;
let centre=null,registration={id:'',ok:false},ringGeneration=0,ringCall='',ringPermission='unknown',lastRingPolicy='untested',ordinaryRing=null;
const activeWindow=()=>!!win&&!win.isDestroyed()&&win.isVisible()&&!win.isMinimized()&&win.isFocused();
function notifyRendererVisibility(w=win){if(w&&!w.isDestroyed()&&P.origin(w.webContents.getURL(),p.server))w.webContents.send('dialog:visible',activeWindow())}
function sendChat(chat){if(!Notices.chat(chat)||!win||win.isDestroyed()||!P.origin(win.webContents.getURL(),p.server))return;restore();win.webContents.send('dialog:chat',chat)}
function finishRing(){ringGeneration++;ringCall='';ringPermission='unknown';if(ordinaryRing){try{ordinaryRing.close()}catch{}ordinaryRing=null}}
function nativeSnapshot(){return {...snap,incoming:ringPermission==='allow'?snap.incoming:null}}
function syncRing(){const id=snap?.incoming?.id||'';
 if(!id||!p.notifications&&!p.sound){finishRing();native?.update(nativeSnapshot());return}
 if(id===ringCall){native?.update(nativeSnapshot());return}
 finishRing();ringCall=id;const gen=ringGeneration;
 // Remove any preceding caller immediately, before the asynchronous OS query.
 native?.update(nativeSnapshot());
 void Notices.callPolicy(registration.id).then(result=>{
  if(gen!==ringGeneration||ringCall!==id||snap.incoming?.id!==id)return;
  ringPermission=result;lastRingPolicy=result;native?.update(nativeSnapshot());
  // If DND is on/unknown, let Windows arbitrate the ordinary (non-priority)
  // toast and sound. No custom popup, ring, or fallback that bypasses it.
  if(result!=='allow'&&p.notifications&&registration.ok&&!activeWindow()&&Notification.isSupported()){
    try{const t=new Notification({title:p.preview==='hidden'?'BLACK CODEX DIALOG':snap.incoming.name,body:'Входящий звонок',silent:!p.sound||p.volume===0,icon:iconPath});
    ordinaryRing=t;t.on('click',()=>{if(gen===ringGeneration&&ringCall===id)restore()});t.on('failed',()=>{});t.show()}catch{}
  }
 })
}
const pub=()=>({overlay:p.overlay,notifications:p.notifications,sound:p.sound,volume:p.volume,theme:p.theme});
function save(){try{const tmp=configFile+'.new';fs.writeFileSync(tmp,JSON.stringify({settings:p,bounds}),{encoding:'utf8',mode:0o600});fs.renameSync(tmp,configFile);return true}catch{return false}}
function guard(e,w,f){try{return !!w&&!w.isDestroyed()&&e.sender===w.webContents&&e.senderFrame===w.webContents.mainFrame&&f(e.senderFrame.url)}catch{return false}}
const mainSafe=e=>guard(e,win,url=>P.origin(url,p.server)), local=(e,w,url)=>guard(e,w,s=>s===url);
function update(s){snap=s;syncRing();if(!tray)return;tray.setToolTip('BLACK CODEX DIALOG'+(s.unread?' · Непрочитанные: '+s.unread:''));const image=path.join(__dirname,'assets',s.unread?'dialog-unread.png':'dialog.png');if(trayBadge!==!!s.unread){tray.setImage(image);trayBadge=!!s.unread}}
function clearState(){snap=P.snapshot({});finishRing();centre?.reset();native?.clear();update(snap)}
function restore(){if(!win)return;if(win.isMinimized())win.restore();win.show();win.focus()}
function forbidAux(w){w.webContents.setWindowOpenHandler(()=>({action:'deny'}));w.webContents.on('will-navigate',e=>e.preventDefault());w.webContents.on('will-redirect',e=>e.preventDefault());w.webContents.on('will-attach-webview',e=>e.preventDefault())}
function localWindow(file,title,preload,opts={}){const w=new BrowserWindow({width:490,height:680,minWidth:380,minHeight:380,show:false,autoHideMenuBar:true,icon:iconPath,title,...opts,webPreferences:{...webPrefs,partition:'dialog-local-ui',preload:path.join(__dirname,preload)}});w.removeMenu();forbidAux(w);w.once('ready-to-show',()=>w.show());w.loadFile(path.join(__dirname,file)).catch(()=>w.close());return w}
function openSettings(){if(settings&&!settings.isDestroyed()){settings.show();settings.focus();return}settings=localWindow('settings.html','Настройки DIALOG','settings-preload.cjs');settings.once('closed',()=>{settings=null})}
function askExternal(url){let u;try{u=new URL(url);if(u.protocol!=='https:'||u.username||u.password||url.length>2048)return}catch{return}if(!win||!win.isFocused()||externalPrompt)return;externalPrompt=true;dialog.showMessageBox(win,{type:'question',message:'Открыть ссылку во внешнем браузере?',detail:u.hostname,buttons:['Отмена','Открыть'],cancelId:0,defaultId:0}).then(({response})=>{if(response===1)shell.openExternal(u.href).catch(()=>{})}).finally(()=>{externalPrompt=false})}
let trayBadge=false,exitPending=false;let externalPrompt=false,sourceRequest=null,permissionPending=false;
function settlePicker(choice){const req=sourceRequest;if(!req)return;sourceRequest=null;const w=picker;picker=null;try{if(w&&!w.isDestroyed())w.destroy()}catch{};if(!choice||req.epoch!==loadingEpoch||!win||!P.origin(win.webContents.getURL(),p.server))return req.finish(null);const s=req.sources.find(s=>s.id===choice.id);if(!s)return req.finish(null);req.finish({video:s,...(process.platform==='win32'&&req.audio&&choice.audio===true?{audio:'loopback'}:{})})}
function permissions(ses,owner){
 const current=(wc)=>!!win&&wc===win.webContents&&owner===p.server&&P.origin(wc.getURL(),owner);
 const grants=new Set();ses.setPermissionCheckHandler((wc,perm,origin,detail)=>current(wc)&&P.origin(origin,owner)&&detail?.isMainFrame!==false&&((perm==='media'&&(['audio','video'].includes(detail?.mediaType)?grants.has(detail.mediaType):false))||perm==='display-capture')&&(!detail?.embeddingOrigin||P.origin(detail.embeddingOrigin,owner)));
 ses.setPermissionRequestHandler(async(wc,perm,cb,d)=>{if(!current(wc)||!['media','display-capture'].includes(perm)||d?.isMainFrame===false||!P.origin(d?.requestingUrl||wc.getURL(),owner)){cb(false);return}if(perm==='display-capture'){cb(true);return}const kinds=(Array.isArray(d?.mediaTypes)?d.mediaTypes:[]).filter(x=>['audio','video'].includes(x));if(!kinds.length){cb(false);return}if(kinds.every(k=>grants.has(k))){cb(true);return}if(permissionPending||!win.isVisible()){cb(false);return}const e=loadingEpoch;permissionPending=true;try{const q=await dialog.showMessageBox(win,{type:'question',message:'Разрешить доступ к устройствам?',detail:owner+' · '+kinds.map(k=>k==='audio'?'микрофон':'камера').join(', '),buttons:['Нет','Разрешить'],defaultId:0,cancelId:0});const yes=q.response===1&&current(wc)&&loadingEpoch===e;if(yes)kinds.forEach(k=>grants.add(k));cb(yes)}catch{cb(false)}finally{permissionPending=false}});
 ses.setDisplayMediaRequestHandler(async(r,cb)=>{const e=loadingEpoch;if(!win||owner!==p.server||r.frame!==win.webContents.mainFrame||!r.userGesture||!r.videoRequested||!P.origin(r.securityOrigin,owner)||!win.isVisible()||sourceRequest)return cb(null);let req={finish:cb,epoch:e,audio:r.audioRequested,sources:[]};sourceRequest=req;try{const sources=await desktopCapturer.getSources({types:['window','screen'],thumbnailSize:{width:0,height:0},fetchWindowIcons:false});if(sourceRequest!==req)return;if(e!==loadingEpoch||!sources.length)return settlePicker();req.sources=sources.slice(0,200);picker=localWindow('picker.html','Что показать?','picker-preload.cjs',{parent:win,modal:true,width:485,height:415});picker.once('closed',()=>{if(sourceRequest===req)settlePicker()})}catch{if(sourceRequest===req)settlePicker()}});
 ses.on('will-download',(e,item,wc)=>{if(!current(wc)||!win.isFocused())return e.preventDefault();const url=item.getURL();if(!P.origin(url,owner)&&!(url.startsWith('blob:')&&P.origin(url.slice(5),owner)))return e.preventDefault();item.setSaveDialogOptions({title:'Сохранить вложение',nameFieldLabel:'Имя файла'})});
}
const configuredSessions=new Set();
function newMain(hidden=false){const owner=p.server;const partition='persist:dialog06-'+createHash('sha256').update(owner).digest('hex').slice(0,24),ses=session.fromPartition(partition);if(!configuredSessions.has(partition)){configuredSessions.add(partition);permissions(ses,owner)}
 const w=new BrowserWindow({...P.geometry(bounds,screen.getAllDisplays()),minWidth:760,minHeight:520,show:false,autoHideMenuBar:true,icon:iconPath,title:'BLACK CODEX DIALOG 0.8',backgroundColor:'#18263d',webPreferences:{...webPrefs,session:ses,backgroundThrottling:false,preload:path.join(__dirname,'preload.cjs')}});win=w;w.removeMenu();w.on('page-title-updated',e=>e.preventDefault());w.once('ready-to-show',()=>{if(!hidden&&!w.isDestroyed())w.show()});
 for(const ev of ['show','hide','focus','blur','minimize','restore'])w.on(ev,()=>{native?.refresh?.();notifyRendererVisibility(w)});w.on('close',e=>{if(quitting)return;e.preventDefault();w.hide()});w.on('resized',()=>{if(!w.isMaximized()&&!w.isMinimized()){bounds=w.getBounds();save()}});w.on('moved',()=>{if(!w.isMaximized()&&!w.isMinimized()){bounds=w.getBounds();save()}});
 w.webContents.setWindowOpenHandler(({url})=>{askExternal(url);return {action:'deny'}});w.webContents.on('will-navigate',(e,url)=>{const u=e.url||url;if(!P.origin(u,owner)){e.preventDefault();askExternal(u)}});w.webContents.on('will-redirect',(e,url)=>{if(!P.origin(e.url||url,owner))e.preventDefault()});w.webContents.on('will-frame-navigate',e=>{if(e.isMainFrame===false)e.preventDefault()});w.webContents.on('will-attach-webview',e=>e.preventDefault());
 w.webContents.on('did-start-navigation',(ev,_url,inPlace,main)=>{if((ev.isMainFrame??main)&&!(ev.isSameDocument??inPlace)&&win===w){loadingEpoch++;settlePicker();clearState()}});w.webContents.on('render-process-gone',()=>{if(win===w){loadingEpoch++;settlePicker();clearState()}});w.webContents.on('did-fail-load',(_e,code,_desc,url,main)=>{if(win===w&&main&&code!==-3&&P.origin(url,owner))w.loadURL(files.offline).catch(()=>{})});w.loadURL(owner).catch(()=>{});return w}
function quit(){if(exitPending||quitting)return;if(!win||win.isDestroyed()||!P.origin(win.webContents.getURL(),p.server))return finishQuit();exitPending=true;win.webContents.send('dialog:prepare-quit');setTimeout(finishQuit,650).unref()}
function finishQuit(){if(quitting)return;quitting=true;settlePicker();clearState();native?.close();if(win&&!win.isDestroyed()){bounds=win.getNormalBounds();save();win.destroy()}app.quit()}
function menu(){tray.setContextMenu(Menu.buildFromTemplate([{label:'Открыть DIALOG',click:restore},{label:'Настройки приложения…',click:openSettings},{type:'separator'},{label:'Выйти из DIALOG',click:quit}]))}
if(invocation==='reject'){app.exit(2)}else if(!app.requestSingleInstanceLock({intent:invocation})){app.quit()}else{
// Primary-instance locking is bound to the selected 0.8 profile; do not adopt any older session.
app.on('second-instance',(_event,_argv,_cwd,data)=>{if(data?.intent==='open'||data?.intent==='normal')restore()});app.on('before-quit',()=>{quitting=true;settlePicker();native?.close()});app.on('window-all-closed',()=>{if(quitting)app.quit()});
app.whenReady().then(()=>{registration=Notices.register({app,shell},process.execPath,portable);centre=Notices.messageCentre({Notification,iconPath,prefs:()=>({...p,toastReady:registration.ok}),focused:activeWindow,openChat:sendChat});configFile=path.join(app.getPath('userData'),'desktop-v1.json');try{const raw=JSON.parse(fs.readFileSync(configFile,'utf8'));p=P.prefs(raw.settings);bounds=raw.bounds}catch{}nativeTheme.themeSource=p.theme;Menu.setApplicationMenu(null);const loc=session.fromPartition('dialog-local-ui');loc.setPermissionCheckHandler(()=>false);loc.setPermissionRequestHandler((_w,_p,c)=>c(false));loc.setDisplayMediaRequestHandler((_r,c)=>c(null));
 native=createNative({app,BrowserWindow,ipcMain,screen,nativeImage,session,protocol},{getPrefs:()=>({...p}),getMainWindow:()=>win,iconPath,allowedOrigin:()=>p.server,onAction:ev=>{if(!ev||!win||!snap.incoming||String(ev.id)!==snap.incoming.id||!['accept','decline'].includes(ev.action)||!P.origin(win.webContents.getURL(),p.server))return;if(ev.action==='accept')restore();win.webContents.send('dialog:native-action',{id:snap.incoming.id,action:ev.action})}});
 tray=new Tray(iconPath);menu();tray.setToolTip('BLACK CODEX DIALOG');tray.on('double-click',restore);newMain(process.platform==='win32'&&p.startup&&process.argv.includes('--in-tray'));
 ipcMain.on('dialog:quit-ready',e=>{if(exitPending&&mainSafe(e))finishQuit()});
 ipcMain.on('dialog:overlay-levels',(e,v)=>{if(p.overlay&&mainSafe(e))native?.levels(v)});
 ipcMain.on('dialog:native-state',(e,v)=>{if(mainSafe(e)){const s=P.snapshot(v);if(s)update(s)}});
 ipcMain.on('dialog:message',(e,v)=>{if(mainSafe(e))centre?.present(v)});
 ipcMain.on('dialog:chat-state',(e,v)=>{if(mainSafe(e))centre?.state(v)});
 ipcMain.handle('dialog:visibility',e=>mainSafe(e)&&activeWindow());
 ipcMain.handle('dialog:open-settings',e=>{if(mainSafe(e)&&activeWindow()){openSettings();return true}return false});
 ipcMain.handle('dialog:theme', (e,next)=>{if(!mainSafe(e)||!['system','light','dark'].includes(next))return false;
  const prev=p.theme;p={...p,theme:next};if(!save()){p={...p,theme:prev};return false}
  nativeTheme.themeSource=next;win.webContents.send('dialog:public-prefs-changed',pub());return true});
 ipcMain.handle('dialog:public-prefs',e=>mainSafe(e)?pub():null);
 ipcMain.handle('dialog:settings-get',e=>local(e,settings,files.settings)?{...p,toastReady:registration.ok,ringPolicy:lastRingPolicy}:null);
 ipcMain.handle('dialog:settings-save',async(e,v)=>{if(!local(e,settings,files.settings)||settingsBusy)return {ok:false,error:'Недоступно'};settingsBusy=true;try{const next=P.prefs(v);const changed=next.server!==p.server;if(changed){const choice=await dialog.showMessageBox(settings,{type:'question',message:'Переключить сервер DIALOG?',detail:next.server+' · Текущий звонок прервётся. Данные разных серверов изолированы.',buttons:['Отмена','Переключить'],defaultId:0,cancelId:0});if(choice.response!==1)return {ok:false,error:'Адрес не изменён.'}}
 const prev=p;p=next;if(!save()){p=prev;return {ok:false,error:'Не удалось записать настройки.'}}if(process.platform==='win32'&&next.startup!==prev.startup)app.setLoginItemSettings({openAtLogin:next.startup,name:Notices.identity(process.execPath,portable).id,path:process.execPath,args:['--in-tray']});nativeTheme.themeSource=p.theme;if(changed){loadingEpoch++;settlePicker();clearState();if(win){const old=win;win=null;old.destroy()}newMain()}else{if(!p.notifications||prev.preview!==p.preview)centre?.dismiss();if(p.notifications!==prev.notifications||p.sound!==prev.sound)finishRing();syncRing();if(win&&!win.isDestroyed()&&P.origin(win.webContents.getURL(),p.server))win.webContents.send('dialog:public-prefs-changed',pub())}return {ok:true}}catch(err){return {ok:false,error:err?.message?.startsWith('Разрешён')?err.message:'Проверьте адрес и параметры.'}}finally{settingsBusy=false}});
 ipcMain.handle('dialog:offline', (e,op)=>{if(!local(e,win,files.offline))return;if(op==='settings')openSettings();else if(op==='retry')win.loadURL(p.server).catch(()=>{})});
 ipcMain.handle('dialog:picker-list',e=>local(e,picker,files.picker)&&sourceRequest?{sources:sourceRequest.sources.map(s=>({id:s.id,name:s.name.slice(0,160)})),audio:sourceRequest.audio&&process.platform==='win32'}:null);
 ipcMain.on('dialog:picker-select',(e,v)=>{if(local(e,picker,files.picker))settlePicker(v)});
}).catch(()=>{quitting=true;app.quit()})}
