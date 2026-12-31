import fs from 'node:fs'; import * as PE from 'pe-library'; import {Resource,Data} from 'resedit';
const [src,dest,icon]=process.argv.slice(2);
const exe=PE.NtExecutable.from(fs.readFileSync(src),{ignoreCert:true}),r=PE.NtExecutableResource.from(exe);
const icons=Data.IconFile.from(fs.readFileSync(icon)).icons.map(e=>e.data);
for(const g of Resource.IconGroupEntry.fromEntries(r.entries))Resource.IconGroupEntry.replaceIconsForResource(r.entries,g.id,g.lang,icons);
for(const v of Resource.VersionInfo.fromEntries(r.entries)){
 for(const l of v.getAllLanguagesForStringValues()){v.setFileVersion(0,8,0,3,l.lang);v.setProductVersion(0,8,0,3,l.lang);v.setStringValues(l,{FileDescription:'BLACK CODEX DIALOG 0.8 Open Source Beta',InternalName:'BlackCodexDialog',ProductName:'BLACK CODEX DIALOG 0.8',CompanyName:'BLACK CODEX',OriginalFilename:'BlackCodexDialog.exe',LegalCopyright:'BLACK CODEX. Electron and Chromium notices bundled.'})}
 v.outputToResourceEntries(r.entries);
}r.outputResource(exe);fs.writeFileSync(dest,new Uint8Array(exe.generate()));
// Verify final PE and embedded resources. Do not copy the upstream certificate onto a changed binary.
const check=PE.NtExecutable.from(fs.readFileSync(dest));const res=PE.NtExecutableResource.from(check);const checkName=Resource.VersionInfo.fromEntries(res.entries).some(v=>v.getAllLanguagesForStringValues().some(l=>v.getStringValues(l).ProductName==='BLACK CODEX DIALOG 0.8'));if(check.is32bit()||!checkName||!Resource.IconGroupEntry.fromEntries(res.entries).length)throw Error('Windows resource verification failed');
