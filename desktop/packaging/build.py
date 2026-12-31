"""Offline x64 packaging; verified Electron cache + Node >=22, pinned npm ci --ignore-scripts, Debian NSIS 3.13-1.
Run with fresh staging/empty output directories only. No signing, installer execution, or publishing."""
from pathlib import Path
import argparse,hashlib,zipfile,subprocess,shutil,json,sys,stat,os
ver='45.8.3'; sha='ecd177071a451c969516cc945187ea1c9dcd5c95804c852081e8d36a994c7600'
p=argparse.ArgumentParser();p.add_argument('--runtime',type=Path,required=True);p.add_argument('--out',type=Path,required=True);p.add_argument('--stage',type=Path,required=True);p.add_argument('--makensis',required=True);p.add_argument('--media-source',type=Path,required=True);args=p.parse_args()
def digest(path):
 h=hashlib.sha256()
 with path.open('rb') as f:
  for b in iter(lambda:f.read(1<<20),b''):h.update(b)
 return h.hexdigest()
# CVE-2026-42171 lives in the generated installer, not in DIALOG's server.
# Verify the compiler AND matching stub from the hash-pinned pair of Debian packages.
nsisdir=os.environ.get('NSISDIR')
if not nsisdir or not Path(nsisdir).is_absolute():sys.exit('Set NSISDIR to the verified NSIS 3.13-1 library directory')
for tool,expected_hash in [
 (Path(args.makensis),'44f04f4049dc8ef479ed4da1479f14214998e0883c8e54e56eedaeec8a1ab732'),
 (Path(nsisdir)/'Stubs/zlib-amd64-unicode','891286af58113034843c86aeb82ac59742cf16219b4d0edc674b5c90e503985f'),
 (Path(nsisdir)/'Stubs/uninst','ba82bb5d90262417a18cec6631bbd8b880020eb159b45f264a9145196dfb8f3a')]:
 if not tool.is_file() or digest(tool)!=expected_hash:sys.exit('Wrong pinned NSIS compiler/stub (expected Debian 3.13-1)')
if digest(args.runtime)!=sha:sys.exit('Wrong upstream SHA-256; stopped')
root=Path(__file__).resolve().parents[1];stage=args.stage.resolve();out=args.out.resolve()
for x in [stage,out]:
 if x.exists() and any(x.iterdir()):sys.exit('Refusing to overwrite nonempty '+str(x))
 x.mkdir(parents=True,exist_ok=True)
payload=stage/'payload';payload.mkdir()
# Windows 10/11 x64 supplies its own D3D compiler. Never redistribute the SDK
# DLL from the Electron cache, modify system files, or download a fallback.
# Changing the exact upstream archive or missing/duplicate vendor DLL is fail-closed.
system_d3d_omitted=0
with zipfile.ZipFile(args.runtime) as z:
 for i in z.infolist():
  f=Path(i.filename)
  if f.is_absolute() or '..' in f.parts or stat.S_ISLNK(i.external_attr>>16):sys.exit('Unsafe ZIP entry')
  if i.is_dir():continue
  if i.filename=='resources/default_app.asar':continue
  if f.name.lower()=='d3dcompiler_47.dll':
   if f.as_posix()!='d3dcompiler_47.dll' or system_d3d_omitted:
    sys.exit('Unexpected D3D compiler ZIP path or duplicate')
   if hashlib.sha256(z.read(i)).hexdigest()!='f5c95e919b4ffa1ac71049cd45b9f986d2965e6888395ca2806337985334fa56':
    sys.exit('Unknown upstream Microsoft DLL')
   system_d3d_omitted+=1
   continue
  dest=payload/f;dest.parent.mkdir(parents=True,exist_ok=True)
  with z.open(i) as a,dest.open('wb') as b:shutil.copyfileobj(a,b)
if system_d3d_omitted!=1 or any(x.name.lower()=='d3dcompiler_47.dll' for x in payload.rglob('*')):
 sys.exit('System D3D packaging expectation not met')
print('SYSTEM_D3D: proprietary SDK DLL not included in payload; native supported Windows system required')
subprocess.run(['node',str(root/'packaging/brand.mjs'),str(payload/'electron.exe'),str(payload/'BlackCodexDialog.exe'),str(root/'assets/dialog.ico')],check=True)
(payload/'electron.exe').unlink()
app=payload/'resources/app';app.mkdir(parents=True,exist_ok=True)
files=['channel.cjs','package.json','main.cjs','activation.cjs','native.cjs','windows-notices.cjs','policy.cjs','preload.cjs','settings-preload.cjs','settings.css','settings.html','settings.js','offline.html','offline.js','picker-preload.cjs','picker.html','picker.js']
for extra in ['wave.cjs','wave-policy.cjs','voice-wave.cjs']:
 if (root/extra).is_file():files.append(extra)
for f in files:shutil.copy2(root/f,app/f)
for d in ['native','assets']:shutil.copytree(root/d,app/d)
project=root.parent
assert json.loads((app/'package.json').read_text())['dialogDistribution']=='installed'
if digest(payload/'ffmpeg.dll')!='e305ae79ab1936069235a0d7488a3f496e865a4e179d802593257064c4a7dfbc':sys.exit('Wrong FFmpeg binary')
kit=args.media_source.resolve(); expected={
 'sources/DIALOG-0.8-FFMPEG-ELECTRON-45.8.3-SOURCE.zip':'d14e6a6a04f3e954a789fef16c0e93f440c4a011621bdb3e50d24f1af13e26bd',
 'sources/DIALOG-0.8-OPUS-CHROMIUM-156.0.8078.159-SOURCE.zip':'7adc7b0d90b10e7f365e0dcc2a9145cf478637b9ae57a6777f2b9b6a84c15953'}
for f,h in expected.items():
 if digest(kit/f)!=h:sys.exit('Wrong or missing corresponding source: '+f)
permitted=set(expected)|{'COPYING.LGPLv2.1','FFMPEG-CREDITS.chromium','FFMPEG-LICENSE.md','OPUS-COPYING.txt','README-MEDIA-RU-EN.md','SOURCE-PROVENANCE.md','check-media-abi.py'}
if any(x.is_symlink() for x in kit.rglob('*')) or {x.relative_to(kit).as_posix() for x in kit.rglob('*') if x.is_file()}!=permitted|{'SHA256SUMS'}:sys.exit('Unexpected media kit contents')
seen=set()
for line in (kit/'SHA256SUMS').read_text().splitlines():
 h,f=line.split('  ',1); f=Path(f)
 if f.as_posix() not in permitted or f in seen or digest(kit/f)!=h:sys.exit('Bad media kit')
 seen.add(f)
if {f.as_posix() for f in seen}!=permitted:sys.exit('Incomplete media manifest')
shutil.copytree(kit,payload/'media-source')
shutil.copytree(root/'LEGAL',payload/'licenses'/'build-tools')
shutil.copy2(project/'LICENSE',payload/'LICENSE-DIALOG.txt')
shutil.copy2(project/'COPYRIGHT.md',payload/'licenses/COPYRIGHT-DIALOG.md')
shutil.copy2(root/'DESKTOP-RU.md',payload/'README-RU.md')
notice=payload/'THIRD-PARTY-NOTICES.txt';notice.write_text('DIALOG 0.8.0-beta.3: project-owned code AGPL-3.0-only (LICENSE-DIALOG.txt); exact app source resources/app. Electron '+ver+' (MIT), Chromium and bundled libraries: LICENSE and LICENSES.chromium.html. Electron upstream source https://github.com/electron/electron/tree/v45.8.3. Onest Variable (OFL-1.1): resources/app/native/Onest-OFL.txt. FFmpeg LGPL-2.1-or-later / Opus BSD license & patent terms: media-source/. Both corresponding source archives, attribution and replacement instructions are inside that directory. You may replace ffmpeg.dll with an ABI-compatible modified build, and reverse engineer for debugging such modifications under the LGPL. Build-time resedit / pe-library (MIT) and NSIS credits: licenses/build-tools. See packaging-source/ for project packaging scripts. Unsigned; no updater or plugin download. The proprietary Microsoft SDK D3DCompiler_47.dll is intentionally omitted. Requires supported Windows x64 system-provided D3D compiler, with no system DLL changes or fallback download.\n',encoding='utf-8')
# Editable application JS/HTML/CSS/assets are present unminified in resources/app.
# Ship DIALOG-specific packager sources and companion instructions as well.
ps=payload/'packaging-source';(ps/'desktop'/'packaging').mkdir(parents=True)
for f in root.glob('*.test.cjs'):shutil.copy2(f,ps/'desktop'/f.name)
for f in (root/'packaging').iterdir():
 if f.is_file():shutil.copy2(f,ps/'desktop'/'packaging'/f.name)
(ps/'scripts').mkdir()
for n in ('build-windows.py','fetch-nsis-debian.sh','locked-npm-ci.py'):shutil.copy2(project/'scripts'/n,ps/'scripts'/n)
(ps/'README.md').write_text('Complete DIALOG desktop JavaScript source is in resources/app, not an ASAR. For a full rebuild use the release source tree at the same version; its desktop/packaging and scripts/ are also preserved here. Rebuild under Linux with the exact official Electron 45.8.3 Windows archive and NSIS 3.13-1. See desktop/packaging/REBUILD-FROM-PAYLOAD.md here for reconstructing the Windows-only build tree, or desktop/DESKTOP-RU.md and scripts/BUILD-RU.md in the full source kit. No remote activation, binary self-hash enforcement or signing is required.\n',encoding='utf8')
def manifest(d):
 mf=d/'PAYLOAD-SHA256.txt';mf.write_text(''.join(digest(x)+'  '+x.relative_to(d).as_posix()+'\n' for x in sorted(d.rglob('*')) if x.is_file() and x!=mf),'utf8')
manifest(payload)
un=stage/'unfiles.nsh';undirs=stage/'undirs.nsh'
func=lambda path:'$INSTDIR\\'+str(path.relative_to(payload)).replace('/','\\')
dirs=sorted([x for x in payload.rglob('*') if x.is_dir()],key=lambda x:len(x.parts))
undirs.write_text('\n'.join('!insertmacro NoJunction "'+func(x)+'" nochange' for x in dirs)+'\n','utf8')
un.write_text('\n'.join('Delete "'+func(x)+'"' for x in sorted(payload.rglob('*')) if x.is_file())+'\n'+'\n'.join('RMDir "'+func(x)+'"' for x in reversed(dirs))+'\n','utf8')
installer=out/'DIALOG-0.8.0-beta.3-Windows-x64-Setup-UNSIGNED.exe'
subprocess.run([args.makensis,'-V2','-DOUTPUT='+str(installer),'-DICON_FILE='+str(root/'assets/dialog.ico'),'-DPAYLOAD='+str(payload),'-DUNFILES='+str(un),'-DUNDIRS='+str(undirs),str(root/'packaging/installer.nsi')],check=True)
# Keep installed payload untouched. Create a separate portable package, differing
# only by its trusted, packaged channel metadata (not command-line flags).
portable_pkg=json.loads((app/'package.json').read_text());portable_pkg['dialogDistribution']='portable'
package_bytes=(json.dumps(portable_pkg,ensure_ascii=False,indent=2)+'\n').encode()
files=[x for x in sorted(payload.rglob('*')) if x.is_file() and x.name!='PAYLOAD-SHA256.txt']
portable=out/'DIALOG-0.8.0-beta.3-Windows-x64-Portable-UNSIGNED.zip'
with zipfile.ZipFile(portable,'w',zipfile.ZIP_DEFLATED,compresslevel=5) as z:
 hashes=[]
 for x in files:
  n=x.relative_to(payload).as_posix()
  if n=='resources/app/package.json':z.writestr(n,package_bytes);h=hashlib.sha256(package_bytes).hexdigest()
  else:z.write(x,n);h=digest(x)
  hashes.append(h+'  '+n+'\n')
 z.writestr('PAYLOAD-SHA256.txt',''.join(hashes))
(out/'SHA256SUMS.txt').write_text(''.join(digest(x)+'  '+x.name+'\n' for x in [portable,installer]),'utf8')
print((out/'SHA256SUMS.txt').read_text())
