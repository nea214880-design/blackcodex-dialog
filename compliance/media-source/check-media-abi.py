#!/usr/bin/env python3
"""Read-only static check of named PE x64 delay imports versus a replacement DLL; no code loaded."""
import argparse,struct,json,hashlib
from pathlib import Path
p=argparse.ArgumentParser();p.add_argument('exe',type=Path);p.add_argument('dll',type=Path);a=p.parse_args()
class PE:
 def __init__(self,f):
  self.data=d=f.read_bytes();assert d[:2]==b'MZ';o=self.u32(0x3c);assert d[o:o+4]==b'PE\x00\x00';assert self.u16(o+4)==0x8664;self.n=self.u16(o+6);self.opt=o+24;assert self.u16(self.opt)==0x20b;sec=self.opt+self.u16(o+20);self.sections=[]; self.base=struct.unpack_from('<Q',d,self.opt+24)[0]
  for i in range(self.n):
   s=sec+40*i;size,rva,rs,rp=struct.unpack_from('<IIII',d,s+8);self.sections.append((rva,rs,rp))
 def u16(self,o):return struct.unpack_from('<H',self.data,o)[0]
 def u32(self,o):return struct.unpack_from('<I',self.data,o)[0]
 def off(self,r):
  for va,rs,raw in self.sections:
   if va<=r<va+rs:return raw+r-va
  raise ValueError(f'not a file RVA: {r:x}')
 def cstr(self,r):
  o=self.off(r); return self.data[o:self.data.index(b'\x00',o,o+1024)].decode('ascii','strict')
 def directory(self,i):return struct.unpack_from('<II',self.data,self.opt+112+8*i)
 def ffdelay(self):
  r,size=self.directory(13); start=self.off(r); found=[]
  for off in range(start,start+size,32):
   flags,name,_,_,names,*_=struct.unpack_from('<8I',self.data,off)
   if not flags and not name:break
   assert flags==1
   if self.cstr(name).lower()!='ffmpeg.dll':continue
   n=self.off(names); required=[]
   while True:
    v=struct.unpack_from('<Q',self.data,n)[0]; n+=8
    if not v:break
    required.append('#'+str(v&65535) if v>>63 else self.cstr(v+2))
   found+=required
  return sorted(set(found))
 def exports(self):
  r,size=self.directory(0); o=self.off(r); base,nf,nn,ft,nt,ot=struct.unpack_from('<IIIIII',self.data,o+16); names=[self.cstr(self.u32(self.off(nt)+4*i)) for i in range(nn)]
  return set(names)|{'#'+str(base+i) for i in range(nf) if self.u32(self.off(ft)+i*4)}
required=PE(a.exe).ffdelay(); exp=PE(a.dll).exports()
assert required, 'no ffmpeg.dll imports found'
missing=sorted(set(required)-exp)
print(json.dumps({'exe_sha256':hashlib.file_digest(a.exe.open('rb'),'sha256').hexdigest(),'dll_sha256':hashlib.file_digest(a.dll.open('rb'),'sha256').hexdigest(),'arch':'x86_64','required_delay_imports':required,'missing':missing,'supplied_exports_by_name':len([x for x in exp if x[0]!='#']),'result':'FAIL' if missing else 'PE_STATIC_INTERFACE_PASS','not_proven':'export signatures, structures and runtime behavior; native decode required'},indent=2));raise SystemExit(bool(missing))
