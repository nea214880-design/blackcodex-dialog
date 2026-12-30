'use strict';
const {EventEmitter}=require('node:events'),test=require('node:test'),assert=require('node:assert/strict');
const W=require('./windows-notices.cjs');
function fixture(){
 const toasts=[],opened=[],p={notifications:true,toastReady:true,sound:true,volume:65,preview:'sender'};let viewing=false;
 class N extends EventEmitter{static isSupported(){return true}constructor(props){super();this.props=props;toasts.push(this)}show(){this.sent=true}close(){this.closed=true}}
 const centre=W.messageCentre({Notification:N,prefs:()=>p,focused:()=>viewing,openChat:key=>opened.push(key)});
 const event={account:1,id:1,from:2,chat:'dm:2',sender:'Анна',text:'Отчёт получен'};
 centre.state({account:1,active:'dm:2'});
 return {centre,toasts,opened,p,event,focus(v){viewing=v}};
}
test('first tray delivery does not require prior unread; dedup and unambiguous chat action',()=>{
 const f=fixture();assert(f.centre.present(f.event));assert(!f.centre.present(f.event));const t=f.toasts[0];assert(t.sent);assert.equal(t.props.silent,false);assert.equal(t.props.title,'Анна');assert.equal(t.props.body,'Новое сообщение');t.emit('click');assert.deepEqual(f.opened,['dm:2']);
});
test('foreground selected chat suppressed, another chat still eligible, hidden selected chat eligible',()=>{
 const f=fixture();f.focus(true);assert(!f.centre.present(f.event));assert(f.centre.present({...f.event,chat:'group:7'}));f.focus(false);assert(f.centre.present({...f.event,id:2}));
});
test('honors app controls and OS delegation without custom sound; privacy and cleanup',()=>{
 const f=fixture();f.p.preview='hidden';f.p.sound=false;assert(f.centre.present(f.event));assert.equal(f.toasts[0].props.title,'BLACK CODEX DIALOG');assert.equal(f.toasts[0].props.silent,true);f.p.preview='full';f.p.sound=true;f.p.volume=0;
 assert(f.centre.present({...f.event,id:2,text:'x\nі\u202ey'}));assert.equal(f.toasts[1].props.body,'x і y');assert.equal(f.toasts[1].props.silent,true);f.p.notifications=false;assert(!f.centre.present({...f.event,id:3}));f.p.notifications=true;f.p.toastReady=false;assert(!f.centre.present({...f.event,id:4}));f.centre.reset();assert(f.toasts.every(t=>t.closed));f.toasts[1].emit('click');assert.deepEqual(f.opened,[]);
});
test('validates account, destination, id, excludes own messages, strips fields and bidi/newlines, binds per account',()=>{
 const f=fixture();for(const extra of [{account:2},{from:1},{id:'3'},{id:0},{chat:'https://outside.test'},{chat:'dm:-2'},{chat:'group:0'}])assert(!f.centre.present({...f.event,...extra}));
 assert.deepEqual(Object.keys(W.notice({...f.event,url:'https://outside.test',extra:'x'})),['account','id','from','chat','sender','text']);
});
test('separate stable portable identities and installed identity; neither overwrites R1 identity',()=>{
 const a=W.identity('C:\\one\\BlackCodexDialog.exe',true),b=W.identity('C:\\two\\BlackCodexDialog.exe',true),c=W.identity('C:\\one\\BlackCodexDialog.exe',false);assert.notEqual(a.id,b.id);assert.notEqual(a.guid,b.guid);assert.notEqual(a.id,c.id);assert.equal(c.link,'BLACK CODEX DIALOG 0.8.lnk');assert.match(a.guid,/^\{[a-f0-9]{8}(?:-[a-f0-9]{4}){3}-[a-f0-9]{12}\}$/i);
});
