// Fixed first-party release destination; no arbitrary links supplied by configuration.
const base='https://github.com/nea214880-design/blackcodex-dialog/releases/download/';
export type WindowsDownloads={tag:string;portable:string;setup:string};
export function windowsDownloads(value:unknown):WindowsDownloads|null{
 if(typeof value!=='object'||value===null||Array.isArray(value))return null;
 const x=value as Record<string,unknown>;
 if(x.enabled!==true||typeof x.tag!=='string'||!/^v0\.8\.0-beta\.[1-9][0-9]{0,2}$/.test(x.tag))return null;
 const version=x.tag.slice(1);
 const portable='DIALOG-'+version+'-Windows-x64-Portable-UNSIGNED.zip';
 const setup='DIALOG-'+version+'-Windows-x64-Setup-UNSIGNED.exe';
 if(x.portable!==portable||x.setup!==setup||
    typeof x.portableSha256!=='string'||!/[a-f0-9]{64}/.test(x.portableSha256)||x.portableSha256.length!==64||
    typeof x.setupSha256!=='string'||!/[a-f0-9]{64}/.test(x.setupSha256)||x.setupSha256.length!==64)return null;
 return {tag:x.tag,portable:base+x.tag+'/'+portable,setup:base+x.tag+'/'+setup};
}
