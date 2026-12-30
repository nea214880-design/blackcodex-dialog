#!/usr/bin/env python3
"""Build a separate unsigned DIALOG 0.8 Windows RC. Do not execute/install/sign/publish."""
from pathlib import Path
import argparse,subprocess
root=Path(__file__).resolve().parents[1]
p=argparse.ArgumentParser()
for k in ('runtime','stage','out','makensis'): p.add_argument('--'+k,required=True,type=Path)
p.add_argument('--media-source',type=Path,default=root/'compliance/media-source')
args=p.parse_args()
for v in [args.stage,args.out]:
 if v.exists():p.error('Refusing to overwrite: '+str(v))
subprocess.run(['python3',str(root/'scripts/locked-npm-ci.py')],cwd=root/'desktop/packaging',check=True)
subprocess.run(['node','--test',*sorted(x.name for x in (root/'desktop').glob('*.test.cjs'))],cwd=root/'desktop',check=True)
subprocess.run(['python3',str(root/'desktop/packaging/build.py'),*sum((['--'+k.replace('_','-'),str(v.resolve())] for k,v in vars(args).items()),[])],check=True)
