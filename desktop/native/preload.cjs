'use strict';
const {contextBridge,ipcRenderer}=require('electron');
contextBridge.exposeInMainWorld('dialogNative',{
 onLevels(fn){
  if(typeof fn!=='function')return;
  const listener=(_event,rows)=>fn(rows);ipcRenderer.on('dialog-native:levels',listener);
  return ()=>ipcRenderer.removeListener('dialog-native:levels',listener);
 },
 onState(fn){
  if(typeof fn!=='function')return;
  const listener=(_event,data)=>fn(data);
  ipcRenderer.on('dialog-native:state',listener);
  return ()=>ipcRenderer.removeListener('dialog-native:state',listener);
 },
 action(id,action){
  if(typeof id==='string'&&/^[1-9][0-9]{0,15}$/.test(id)&&['accept','decline'].includes(action))
   ipcRenderer.send('dialog-native:gesture',{id,action});
 }
});
