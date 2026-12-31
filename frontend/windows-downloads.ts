// Only exact first-party release filenames are eligible; never trust a URL in configuration.
const base='https://github.com/nea214880-design/blackcodex-dialog/releases/download/';
export type WindowsDownloads={tag:string;portable:string;portableSha256:string;setup?:string;setupSha256?:string};
function sha256(v:unknown):v is string{return typeof v==='string'&&v.length===64&&/^[a-f0-9]{64}$/.test(v);}
export function windowsDownloads(value:unknown):WindowsDownloads|null{
 if(typeof value!=='object'||value===null||Array.isArray(value))return null;
 const x=value as Record<string,unknown>;
 if(x.enabled!==true||typeof x.tag!=='string'||x.tag.trim()!==x.tag||!/^v0\.8\.0-beta\.[1-9][0-9]{0,2}$/.test(x.tag))return null;
 const version=x.tag.slice(1);
 const portable='DIALOG-'+version+'-Windows-x64-Portable-UNSIGNED.zip';
 if(x.portable!==portable||!sha256(x.portableSha256))return null;
 const result:WindowsDownloads={tag:x.tag,portable:base+x.tag+'/'+portable,portableSha256:x.portableSha256};
 // Both Setup fields must be absent for Portable-only. Incomplete/invalid pairs fail closed.
 if(!('setup' in x)&&!('setupSha256' in x))return result;
 const setup='DIALOG-'+version+'-Windows-x64-Setup-UNSIGNED.exe';
 if(x.setup!==setup||!sha256(x.setupSha256))return null;
 return {...result,setup:base+x.tag+'/'+setup,setupSha256:x.setupSha256};
}
