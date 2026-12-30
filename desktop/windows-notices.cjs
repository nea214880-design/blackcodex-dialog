'use strict';
// All notification decisions are made in the main process. A toast is never
// replaced by a custom message balloon or sound when Windows declines it.
const path=require('node:path'),fs=require('node:fs'),crypto=require('node:crypto'),{execFile}=require('node:child_process');
const installed='BLACKCODEX.DIALOG.Beta08';
function identity(exe,portable) {
 const h=crypto.createHash('sha256').update(installed+'|'+exe.toLowerCase()).digest('hex');
 const id=portable?installed+'.Portable.'+h.slice(0,12):installed;
 const guid=portable?'{'+h.slice(0,8)+'-'+h.slice(8,12)+'-4'+h.slice(13,16)+'-8'+h.slice(17,20)+'-'+h.slice(20,32)+'}':'{2AA80242-2BE6-4D65-B450-68E4D64081C3}';
 return {id,guid,link:portable?'BLACK CODEX DIALOG 0.8 Portable '+h.slice(0,12)+'.lnk':'BLACK CODEX DIALOG 0.8.lnk'};
}
function register({app,shell},exe,portable){
 if(process.platform!=='win32')return {id:installed,ok:true};
 const meta=identity(exe,portable);let ok=false;
 try{
  app.setAppUserModelId(meta.id);app.setToastActivatorCLSID(meta.guid);
  const root=path.join(app.getPath('appData'),'Microsoft','Windows','Start Menu','Programs');
  const link=path.join(root,meta.link);const has=fs.existsSync(link);
  if(has){
   const old=shell.readShortcutLink(link);
   // Never replace an unrelated user-created shortcut.
   if(path.resolve(old.target).toLowerCase()!==path.resolve(exe).toLowerCase())return {...meta,ok:false};
   if(old.appUserModelId===meta.id&&old.toastActivatorClsid?.toUpperCase()===meta.guid.toUpperCase())return {...meta,ok:true};
  }
  ok=shell.writeShortcutLink(link,has?'update':'create',{target:exe,cwd:path.dirname(exe),icon:exe,iconIndex:0,description:'BLACK CODEX DIALOG',appUserModelId:meta.id,toastActivatorClsid:meta.guid});
 }catch{/* App stays usable if the Start menu or notification APIs are unavailable. */}
 return {...meta,ok};
}
const str=(v,n)=>typeof v==='string'?v.replace(/[\x00-\x1f\x7f-\x9f\u202a-\u202e\u2066-\u2069]/g,' ').trim().slice(0,n):'';
const number=v=>Number.isSafeInteger(v)&&v>0;
const chat=v=>typeof v==='string'&&/^(dm|group):[1-9][0-9]{0,14}$/.test(v);
function notice(v){if(!v||!number(v.account)||!number(v.id)||!number(v.from)||v.from===v.account||!chat(v.chat))return null;
 return {account:v.account,id:v.id,from:v.from,chat:v.chat,sender:str(v.sender,80)||'Участник',text:str(v.text,120)};
}
function messageCentre({Notification,iconPath,prefs,focused,openChat}){
 let account=0,active='',epoch=0,seen=new Set(),shown=new Set();
 const dismiss=()=>{for(const t of shown){try{t.close()}catch{}}shown.clear()};
 function reset(){epoch++;account=0;active='';seen.clear();dismiss()}
 function state(v){if(!v||!number(v.account)){reset();return}if(v.account!==account){reset();account=v.account}active=chat(v.active)?v.active:''}
 function present(raw){const n=notice(raw);if(!n||n.account!==account)return false;
  const key=n.chat+'/'+n.id;if(seen.has(key))return false;
  seen.add(key);if(seen.size>1024)seen.delete(seen.values().next().value);
  const p=prefs();if(!p.notifications||(!p.toastReady)||focused()&&n.chat===active||!Notification.isSupported())return false;
  const saved=epoch;let t;
  try{t=new Notification({title:p.preview==='hidden'?'BLACK CODEX DIALOG':n.sender,body:p.preview==='full'?(n.text||'Вложение или сообщение'):'Новое сообщение',silent:!p.sound||p.volume===0,icon:iconPath});
   if(shown.size>=32){const old=shown.values().next().value;shown.delete(old);old.close()}
   shown.add(t);const forget=()=>shown.delete(t);
   t.on('click',()=>{forget();if(saved===epoch&&n.account===account)openChat(n.chat)});
   t.on('close',forget);t.on('failed',forget);t.show();return true;
  }catch{if(t)shown.delete(t);return false}
 }
 return {state,reset,present,dismiss};
}
// Read Windows' own per-app notification permission and effective (per-user)
// DND mode. Called at most once per incoming call, no resident PowerShell,
// no profile/registry writes, network, code generation or policy overrides.
function callPolicy(id){
 if(process.platform!=='win32')return Promise.resolve('allow');
 if(!/^BLACKCODEX\.DIALOG\.Beta08(?:\.Portable\.[a-f0-9]{12})?$/.test(id))return Promise.resolve('unknown');
 const exe=path.join(process.env.SystemRoot||'C:\\Windows','System32','WindowsPowerShell','v1.0','powershell.exe');
 const command="$ErrorActionPreference='Stop';try{$t=[Windows.UI.Notifications.ToastNotificationManager,Windows.UI.Notifications,ContentType=WindowsRuntime];$s=$t::CreateToastNotifier('"+id+"').Setting;$m=$t::GetDefault().NotificationMode;if($null -eq $m -or $null -eq $s){'unknown'}elseif([int]$s -eq 0 -and [int]$m -eq 0){'allow'}else{'quiet'}}catch{'unknown'}";
 return new Promise(resolve=>execFile(exe,['-NoLogo','-NoProfile','-NonInteractive','-Command',command],{windowsHide:true,timeout:3500,maxBuffer:8192},(err,out)=>{const s=String(out).trim();resolve(!err&&['allow','quiet'].includes(s)?s:'unknown')}));
}
module.exports={identity,register,notice,chat,messageCentre,callPolicy};
