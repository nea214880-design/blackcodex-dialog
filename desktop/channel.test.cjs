'use strict';
const {test}=require('node:test'),a=require('node:assert/strict'),w=require('node:path').win32,{layout}=require('./channel.cjs'),{identity}=require('./windows-notices.cjs');
const exe='C:\\Portable\\DIALOG08\\BlackCodexDialog.exe',roam='C:\\Users\\qa\\AppData\\Roaming';
test('installed edition never reads or shares legacy R2/portable profile',()=>{
 let v=layout(exe,roam,'installed',w); a.equal(v.profile,w.join(roam,'BLACK CODEX DIALOG 0.8'));a.equal(v.portable,false);
 a.notEqual(v.profile,w.join(roam,'BLACK CODEX DIALOG Alpha II R2'));
});
test('portable profile follows its executable; no shared AppData fallback',()=>{
 let v=layout(exe,roam,'portable',w);a.equal(v.profile,'C:\\Portable\\DIALOG08\\Dialog08-Data');a.equal(v.portable,true);
 a.notEqual(v.profile,layout('D:\\DIALOG08\\BlackCodexDialog.exe',roam,'portable',w).profile);
 a.throws(()=>layout(exe,roam,'unknown',w));
});
test('new Windows notification and startup identity is isolated',()=>{
 let i=identity(exe,false),p=identity(exe,true);a.equal(i.id,'BLACKCODEX.DIALOG.Beta08');a.notEqual(i.id,p.id);a.notEqual(i.link,p.link);
 a.notEqual(i.guid.toUpperCase(),'{E07042E2-E025-4025-8C0C-8E3213D97402}');
});
