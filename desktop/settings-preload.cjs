'use strict';
const {contextBridge,ipcRenderer}=require('electron');
if(process.isMainFrame)contextBridge.exposeInMainWorld('localSettings',Object.freeze({get:()=>ipcRenderer.invoke('dialog:settings-get'),save:p=>ipcRenderer.invoke('dialog:settings-save',p)}));
