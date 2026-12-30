#!/usr/bin/env python3
"""One local owner-run smoke after starting a new AUTH slot. No real mail or external contact."""
import argparse, json, os, secrets, subprocess, sys, tempfile
from pathlib import Path
from urllib.parse import urlsplit
sys.path.insert(0,str(Path(__file__).resolve().parents[1]/'deploy'))
import dialogctl as op

def main():
 p=argparse.ArgumentParser(description=__doc__);p.add_argument('--base',required=True);a=p.parse_args();os.umask(0o077)
 base=op.canonical(a.base);s,m=op.load(str(base/'slot'));assert m['release']==op.RELEASE and m['email_mode']=='disabled','mock/no-mail slot only'
 assert (s/'policy/registration').read_bytes()==b'closed\n' and op.db_schema(s,m)==8 and not (s/'restored.json').exists(),'fresh registration/schema boundary'
 count=op.compose(s,m,'exec','-T','db','psql','-XAt','--set=ON_ERROR_STOP=1','--username=postgres','--dbname=dialog','--command=SELECT count(*) FROM users;',stdout=subprocess.PIPE).stdout.strip()
 assert count==b'0','test refuses nonempty user database (do not repeat over a previous copy)'
 assert not any(line.startswith('DIALOG_AUTH_SMTP_') for line in (s/'cfg/app.env').read_text().splitlines()) and (s/'cfg/smtp-password').stat().st_size==0,'SMTP not disabled'
 user='qa_auth_'+secrets.token_hex(4);email=user+'@example.invalid';pw=secrets.token_urlsafe(24)
 op.compose(s,m,'exec','-T','app','/runtime/dialog-alpha','provision-account',input=json.dumps(dict(email=email,username=user,name='Local AUTH QA',password=pw)).encode(),stdout=subprocess.DEVNULL)
 origin=m['origin'];u=urlsplit(origin);ca=base/'tls/ca.pem';assert op.regular(ca)
 with tempfile.TemporaryDirectory(prefix='dialog-auth-http-',dir=base) as tmp:
  d=Path(tmp);jar=d/'cookies';headers=d/'headers';body=d/'body'
  def req(path,want,data=None,origin_override=None,with_cookie=False):
   args=['curl','-sS','--noproxy','*','--cacert',str(ca),'--resolve',f'{u.hostname}:{u.port}:127.0.0.1','--max-time','10','-D',str(headers),'-o',str(body),'-w','%{http_code}','-H','Origin: '+(origin if origin_override is None else origin_override)]
   if with_cookie:args+=['-b',str(jar)]
   args+=['-c',str(jar)]
   if data is not None:args+=['-H','Content-Type: application/json','--data-binary','@-']
   v=subprocess.run(args+[origin+path],input=None if data is None else json.dumps(data).encode(),capture_output=True,check=True)
   assert v.stdout.decode()==str(want),f'{path}: wrong HTTP status {v.stdout.decode()}'
   result=body.read_bytes();assert pw.encode() not in result,'password returned'
   print(path,want)
   return result,headers.read_text()
  req('/api/health',200)
  req('/api/me',401)
  req('/api/register',403,dict(email='closed@example.invalid',name='Closed',username='closedqa',password=secrets.token_urlsafe(24)))
  req('/api/auth/forgot',403,dict(email=email),origin_override='https://different.example.invalid')
  known,_=req('/api/auth/forgot',202,dict(email=email));unknown,_=req('/api/auth/forgot',202,dict(email='unknown_'+secrets.token_hex(4)+'@example.invalid'));assert known==unknown,'enumeration by response'
  _,h=req('/api/login',200,dict(email=email,password=pw));assert all(x in h for x in ('Secure','HttpOnly','SameSite=Strict'))
  data,_=req('/api/me',200,with_cookie=True);assert json.loads(data)['email']==email
  req('/api/logout',200,{},with_cookie=True);req('/api/me',401,with_cookie=True)
  token_count=op.compose(s,m,'exec','-T','db','psql','-XAt','--set=ON_ERROR_STOP=1','--username=postgres','--dbname=dialog','--command=SELECT (SELECT count(*) FROM pending_registrations),(SELECT count(*) FROM password_reset_tokens);',stdout=subprocess.PIPE).stdout.strip()
  assert token_count==b'0|0','mail disabled but token state present'
 print('AUTH_LOCAL_DOCKER_NO_MAIL_PASS (schema8, closed registration, origin, generic recovery acknowledgement, legacy/operator login, cookie/logout; fake/no SMTP)')
if __name__=='__main__':main()
