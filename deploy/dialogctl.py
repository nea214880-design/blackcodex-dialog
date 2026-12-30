#!/usr/bin/env python3
"""DIALOG 0.8: local Linux/amd64, Docker Compose. No external publication."""
import argparse, contextlib, fcntl, getpass, hashlib, json, os, re, secrets, shutil, stat, subprocess as sp, sys, tarfile, tempfile, time
from pathlib import Path
from urllib.parse import urlsplit
HERE=Path(__file__).resolve().parent
LK='5d8ed93ce31a93b8bb27c9f84a299844c59f85ec47bed3b685332943c6b6eed9'
OLD={'4c878dabf693d9310f7e21205b8f7c21d62a80712f53694cd1b7810c6b47e2e1','61688a6213301d590cb60b82d624915fef814443b68a4b63b0f5858c8ff35e2f'}
RELEASE='0.8-first50'
SCHEMA=9
BEARER_TABLES=('sessions','pending_registrations','password_reset_tokens')
DOCKER=['docker','--host','unix:///var/run/docker.sock']
from localplan import parse_pair
DB='postgres@sha256:a21b89cba8b1d2fde2c32d6bf5b50d540ab370ac05e93dfc63ad36a8893341ae'
EDGE='caddy@sha256:fc9cbc100585871d18d4e451cca7021785c90a7006087427ae5ceb3e4efe6424'
NODE='node@sha256:3f85f6ebae3420802287ac84c5d8f12390b5b594d1348c23940151ea59a2e3e6'
H=re.compile('[0-9a-f]{64}')
def ck(b,msg):
 if not b: raise ValueError(msg)
def sha(f):
 with Path(f).open('rb') as s: return hashlib.file_digest(s,'sha256').hexdigest()
def write(f,s):
 with Path(f).open('x') as out: out.write(s)
def asjson(s): return json.dumps(s,sort_keys=True,ensure_ascii=True,indent=2)+'\n'
def regular(f): return f.is_file() and not f.is_symlink()
def canonical(s):
 p=Path(s).expanduser().absolute(); ck(p.resolve()==p and '\n' not in str(p) and ':' not in str(p),'unsafe path');return p
def run(args,**kw): return sp.run(args,check=True,**kw)
def verify_runtime(root):
 m=json.loads((root/'payload.json').read_text()); fs={p.relative_to(root).as_posix():p for p in root.rglob('*') if p.is_file() and p!=root/'payload.json'}
 ck(not any(p.is_symlink() for p in root.rglob('*')) and set(m)==set(fs) and {'dialog-alpha','lk-bridge.cjs','web/index.html'}<=m.keys(),'runtime layout mismatch')
 ck(all(isinstance(h,str) and H.fullmatch(h) and sha(fs[n])==h for n,h in m.items()),'runtime file checksum mismatch')
 ck(m['dialog-alpha'] not in OLD and not any(name.startswith('web/downloads/') for name in m),'wrong engine or unapproved public Windows payload')
 return sha(root/'payload.json')
def pack(args):
 src=canonical(args.source);dst=canonical(args.dest); dst.mkdir(mode=0o700)
 for n in ('dialog-alpha','lk-bridge.cjs'): shutil.copyfile(src/'bin'/n,dst/n)
 (dst/'dialog-alpha').chmod(0o555)
 for f in (src/'web').rglob('*'):
  rel=f.relative_to(src/'web')
  ck(not f.is_symlink(),'symlink in web'); 
  if f.is_dir(): continue
  ck(regular(f) and not rel.parts[0]=='downloads' and f.suffix not in ('.map','.ts','.tsx'),'unapproved public path')
  t=dst/'web'/rel; t.parent.mkdir(parents=True,exist_ok=True);shutil.copyfile(f,t)
 write(dst/'payload.json',asjson({f.relative_to(dst).as_posix():sha(f) for f in dst.rglob('*') if f.is_file()}))
 print('RUNTIME',verify_runtime(dst))
def cert(cert,key,hostname):
 for f in (cert,key): ck(regular(f),'expected certificate and key files')
 ck(not (key.stat().st_mode & 0o077),'TLS private key permissions must be 0600/0400')
 # Check exact DNS SAN + dates; trust chain is an operator/client acceptance gate.
 run(['openssl','x509','-in',cert,'-checkend','0','-noout'],stdout=sp.DEVNULL)
 out=run(['openssl','x509','-in',cert,'-noout','-ext','subjectAltName'],stdout=sp.PIPE).stdout.decode()
 ck(('DNS:'+hostname) in re.split(r'[,\s]+',out),'exact TLS DNS SAN required')
 pub=lambda cmd: run(cmd,stdout=sp.PIPE,stdin=sp.DEVNULL,stderr=sp.DEVNULL).stdout
 ck(pub(['openssl','x509','-in',cert,'-pubkey','-noout'])==pub(['openssl','pkey','-in',key,'-passin','pass:','-pubout']),'TLS key mismatch')
def check_origin(v):
 u=urlsplit(v);host=u.hostname or '';pattern=r'(?=.{1,253}$)(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z](?:[a-z0-9-]{0,61}[a-z0-9])?'
 ck(u.port!=443 and re.fullmatch(pattern,host) and v=='https://'+host+((':'+str(u.port)) if u.port is not None else ''),'canonical HTTPS DNS origin required')
 return u
def caddy(origin):
 u=check_origin(origin)
 return '''{
    admin off
    auto_https off
    persist_config off
    log default {
        exclude http.log.access http.log.error
    }
    servers {
        protocols h1 h2
    }
}
https://'''+u.hostname+''':8443 {
    tls /run/tls/cert.pem /run/tls/key.pem
    reverse_proxy 127.0.0.1:18787 {
        header_up Host '''+u.netloc+'''
        header_up X-Real-IP {remote_host}
        header_up X-Forwarded-Proto https
        header_up -Forwarded
        header_up X-Forwarded-For {remote_host}
    }
}
'''
def protected_input(path,max_bytes):
 f=canonical(path); ck(not f.is_relative_to(HERE.parent),'SMTP input must be outside source checkout')
 with open(f,'rb',opener=lambda path,flags: os.open(path,flags|os.O_NOFOLLOW)) as src:
  st=os.fstat(src.fileno());ck(stat.S_ISREG(st.st_mode) and st.st_uid==os.getuid() and st.st_mode&0o077==0 and 0<st.st_size<=max_bytes,'SMTP inputs must be small, private, owner-owned regular files')
  b=src.read(max_bytes+1);ck(0<len(b)<=max_bytes,'SMTP input size invalid');return b
def mail_config(config,password):
 if not config:
  ck(not password,'password file requires explicit SMTP config');return {},b''
 try: v=json.loads(protected_input(config,8192))
 except (ValueError,TypeError): raise ValueError('invalid private SMTP configuration') from None
 ck(isinstance(v,dict) and {'mode','host','from'}<=v.keys() and set(v)<={'mode','host','from','port','username'},'invalid SMTP configuration keys')
 mode,host,sender=v.get('mode'),v.get('host'),v.get('from')
 ck(mode in ('implicit-tls','starttls'),'SMTP must use implicit-tls or starttls')
 port=465 if mode=='implicit-tls' else 587
 ck(v.get('port',port)==port,'SMTP port must match required TLS mode')
 label=r'[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?'
 ck(isinstance(host,str) and len(host)<=253 and re.fullmatch(label+r'(?:\.'+label+r')+',host) and re.search('[a-z]',host.rsplit('.',1)[1]),'invalid SMTP DNS host')
 # Restrict env-file input to characters that cannot inject a new value or
 # trigger Compose interpolation. Password never enters env or CLI args.
 ck(isinstance(sender,str) and len(sender)<=254 and re.fullmatch(r'[A-Za-z0-9][A-Za-z0-9._+%-]*@'+label+r'(?:\.'+label+r')+',sender),'invalid SMTP from address')
 user=v.get('username',''); ck(isinstance(user,str) and (not user or re.fullmatch(r'[A-Za-z0-9._@+-]{1,254}',user)) and bool(user)==bool(password),'SMTP auth requires both username and private password file')
 pw=protected_input(password,4096) if user else b''
 if user:
  import unicodedata
  try: candidate=(pw[:-2] if pw.endswith(b'\r\n') else pw[:-1] if pw.endswith(b'\n') else pw).decode('utf-8')
  except UnicodeDecodeError: raise ValueError('invalid SMTP password file') from None
  ck(bool(candidate) and not any(unicodedata.category(c)=='Cc' for c in candidate),'invalid SMTP password file')
 env={'DIALOG_AUTH_SMTP_MODE':mode,'DIALOG_AUTH_SMTP_HOST':host,'DIALOG_AUTH_SMTP_PORT':str(port),'DIALOG_AUTH_SMTP_FROM':sender}
 if user:env.update(DIALOG_AUTH_SMTP_USERNAME=user,DIALOG_AUTH_SMTP_PASSWORD_FILE='/run/dialog-email/password')
 return env,pw
def init(args):
 slot=canonical(args.slot); rt=canonical(args.runtime); lk=canonical(args.livekit); certf=canonical(args.cert); key=canonical(args.key)
 u=check_origin(args.origin); media=args.media_udp
 ck(u.hostname.endswith('.localhost') and u.port is not None and 1024<=u.port<=65535,'Local 0.8 requires a .localhost HTTPS origin with an explicit unprivileged TCP port')
 ck(media==0 or 1024<=media<=65535 and media not in (18787,19091,19092,7880,8443,u.port),'choose a dedicated unprivileged UDP port or 0')
 ck(0<os.getuid()<2**31,'run as dedicated non-root Linux user');ck(sha(lk)==LK,'unrecognized LiveKit 1.14.0 ELF')
 ck(verify_runtime(rt)==args.runtime_sha,'runtime does not match expected manifest SHA-256');cert(certf,key,u.hostname)
 for v in [str(x) for x in (slot,rt,lk)]: ck('$' not in v and '\r' not in v,'unsupported path')
 front,private=parse_pair(args.front_subnet,args.private_subnet)
 mail,pw=mail_config(args.smtp_config,args.smtp_password_file)
 ck(1<=args.account_cap<=100000 and 1<=args.mail_daily_cap<=1000,'invalid account or mail daily cap')
 reserve=min(20,args.mail_31day_cap) if args.mail_reset_reserve is None else args.mail_reset_reserve
 ck(0<=args.mail_31day_cap<=100000 and 0<=reserve<=args.mail_31day_cap and (args.mail_31day_cap==0 or reserve>=1),'invalid rolling mail cap or reset reserve')
 slot.mkdir(mode=0o700); (slot/'blobs').mkdir(mode=0o700); (slot/'cfg').mkdir(mode=0o700); (slot/'policy').mkdir(mode=0o700)
 write(slot/'policy'/'registration','closed\n')
 p=slot/'cfg'; token=secrets.token_hex(32);lkid=secrets.token_hex(10);lksecret=secrets.token_hex(32); admin=secrets.token_hex(32)
 meta={'format':1,'release':RELEASE,'media_udp':media,'runtime':args.runtime_sha,'origin':args.origin,'project':'bc08'+secrets.token_hex(8),'uid':os.getuid(),'gid':os.getgid(),'runtime_dir':str(rt),'livekit':str(lk),'email_mode':mail.get('DIALOG_AUTH_SMTP_MODE','disabled'),'account_cap':args.account_cap,'mail_daily_cap':args.mail_daily_cap,'mail_31day_cap':args.mail_31day_cap,'mail_reset_reserve':reserve}
 write(slot/'slot.json',asjson(meta));write(p/'Caddyfile',caddy(args.origin));shutil.copyfile(certf,p/'cert.pem');shutil.copyfile(key,p/'key.pem')
 write(p/'db.env','POSTGRES_PASSWORD='+admin+'\nDIALOG_DB_PW='+token+'\n')
 write(p/'app.env','DATABASE_URL=postgres://dialog:'+token+'@db:5432/dialog?sslmode=disable\nDIALOG_LK_KEY='+lkid+'\nDIALOG_LK_SECRET='+lksecret+'\nDIALOG_AUTH_ACCOUNT_CAP='+str(args.account_cap)+'\nDIALOG_AUTH_MAIL_DAILY_CAP='+str(args.mail_daily_cap)+'\nDIALOG_AUTH_MAIL_31DAY_CAP='+str(args.mail_31day_cap)+'\nDIALOG_AUTH_MAIL_RESET_RESERVE='+str(reserve)+'\n'+''.join(k+'='+v+'\n' for k,v in sorted(mail.items())))
 with (p/'smtp-password').open('xb') as f:f.write(pw)
 (p/'smtp-password').chmod(0o600)
 # No operator input is interpolated into SQL; psql provides variable quoting.
 write(p/'10-app.sh',"""#!/bin/sh
set -eu
psql -v ON_ERROR_STOP=1 --username postgres --dbname postgres <<'SQL'
\\getenv apppw DIALOG_DB_PW
CREATE ROLE dialog LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE PASSWORD :'apppw';
CREATE DATABASE dialog OWNER dialog;
SQL
""");(p/'10-app.sh').chmod(0o555)
 # Docker Desktop DNAT lands on a bridge interface, not container loopback.
 # Publish one UDP port to Windows 127.0.0.1 only; advertise that same address and port.
 addr_filter='''  enable_loopback_candidate: false
  advertise_internal_ip: false
  interfaces: {excludes: ["lo"]}
  ips: {includes: ["0.0.0.0/0"], excludes: ["127.0.0.0/8", "169.254.0.0/16"]}
''' if media else '''  enable_loopback_candidate: true
  interfaces: {includes: ["lo"]}
'''
 write(p/'livekit.yaml','''port: 7880
bind_addresses: ["127.0.0.1"]
prometheus: {port: 19092}
rtc:
  node_ip: "127.0.0.1"
  use_external_ip: false
'''+addr_filter+'''  udp_port: '''+str(media or 7882)+'''
  port_range_start: 0
  port_range_end: 0
  tcp_port: 0
  stun_servers: ["127.0.0.1:'''+str(media or 7882)+'''"]
room: {auto_create: false, empty_timeout: 20, departure_timeout: 10}
token_revocation: {enabled: true, ttl: 15m}
turn: {enabled: false}
logging: {level: warn}
keys:
  "'''+lkid+'": "'+lksecret+'"\n')
 # Compose supports JSON (a subset of YAML); keep interpolation out of paths.
 bind=lambda a,b,ro=True:{'type':'bind','source':str(a),'target':b,'read_only':ro,'bind':{'create_host_path':False}}
 safe={'platform':'linux/amd64','read_only':True,'user':f'{os.getuid()}:{os.getgid()}','security_opt':['no-new-privileges:true'],'cap_drop':['ALL'],'tmpfs':['/tmp:rw,noexec,nosuid,nodev,size=16m'],'pids_limit':192,'logging':{'driver':'json-file','options':{'max-size':'5m','max-file':'2'}}}
 sv={'edge':dict(safe,image=EDGE,networks=['front','private'],ports=[f'127.0.0.1:{u.port}:8443/tcp']+([f'127.0.0.1:{media}:{media}/udp'] if media else []),entrypoint=['/usr/bin/caddy'],command=['run','--config','/etc/caddy/Caddyfile','--adapter','caddyfile'],environment={'XDG_CONFIG_HOME':'/tmp/config','XDG_DATA_HOME':'/tmp/data'},volumes=[bind(p/'Caddyfile','/etc/caddy/Caddyfile'),bind(p/'cert.pem','/run/tls/cert.pem'),bind(p/'key.pem','/run/tls/key.pem')]),
 'db':{'image':DB,'platform':'linux/amd64','networks':['private'],'env_file':[str(p/'db.env')],'security_opt':['no-new-privileges:true'],'volumes':['pg:/var/lib/postgresql/data',bind(p/'10-app.sh','/docker-entrypoint-initdb.d/10-app.sh')],'healthcheck':{'test':['CMD','pg_isready','-h','127.0.0.1','-U','dialog','-d','dialog'],'interval':'3s','timeout':'3s','retries':30},'logging':safe['logging']},
 'sfu':dict(safe,image=NODE,network_mode='service:edge',entrypoint=['/runtime/livekit-server'],command=['--config','/run/sfu.yaml'],volumes=[bind(lk,'/runtime/livekit-server'),bind(p/'livekit.yaml','/run/sfu.yaml')]),
 'app':dict(safe,image=NODE,network_mode='service:edge',entrypoint=['/runtime/dialog-alpha'],command=[],env_file=[str(p/'app.env')],environment={'STATIC_DIR':'/runtime/web','LISTEN_ADDR':'127.0.0.1:18787','DIALOG_PRIVATE_METRICS':'1','DIALOG_REGISTRATION_POLICY_FILE':'/run/dialog-policy/registration','DIALOG_PROFILE':'public-https','DIALOG_PUBLIC_ORIGIN':args.origin,'DIALOG_LK_URL':'ws://127.0.0.1:7880','DIALOG_LK_NODE':'/usr/local/bin/node','DIALOG_LK_BRIDGE':'/runtime/lk-bridge.cjs','DIALOG_STORAGE_DIR':'/data/blobs'},depends_on={'edge':{'condition':'service_started'},'sfu':{'condition':'service_started'},'db':{'condition':'service_healthy'}},volumes=[bind(rt,'/runtime'),bind(slot/'blobs','/data/blobs',False),bind(slot/'policy','/run/dialog-policy')]+([bind(p/'smtp-password','/run/dialog-email/password')] if 'DIALOG_AUTH_SMTP_PASSWORD_FILE' in mail else []))}
 write(slot/'compose.yaml',asjson({'name':meta['project'],'services':sv,'networks':{'front':{'driver':'bridge','ipam':{'config':[{'subnet':str(front)}]}},'private':{'driver':'bridge','internal':True,'ipam':{'config':[{'subnet':str(private)}]}}},'volumes':{'pg':{}}}))
 write(slot/'CONFIG-SHA256.json',asjson({k:sha(slot/k) for k in SEALED}))
 print('INITIALIZED',meta['project'],'loopback TLS; loopback UDP '+str(media) if media else 'loopback TLS only', 'registration closed, email '+meta['email_mode']+'. No process started.')
SEALED=('slot.json','compose.yaml','cfg/Caddyfile','cfg/cert.pem','cfg/key.pem','cfg/app.env','cfg/db.env','cfg/10-app.sh','cfg/livekit.yaml','cfg/smtp-password')
def check_seal(slot):
 seal=slot/'CONFIG-SHA256.json'; ck(regular(seal) and all(regular(slot/n) and (slot/n).resolve()==(slot/n) for n in SEALED),'config missing, symlink or unreadable')
 ck(json.loads(seal.read_text())=={n:sha(slot/n) for n in SEALED},'slot configuration changed; do not start; create and verify a fresh slot')
def load(s):
 slot=canonical(s);ck(slot.is_dir() and slot.stat().st_uid==os.getuid() and slot.stat().st_mode&0o077==0,'private operator-owned slot required')
 check_seal(slot)
 m=json.loads((slot/'slot.json').read_text());ck(m.get('format')==1 and m.get('release')==RELEASE and re.fullmatch('bc08[0-9a-f]{16}',m.get('project','')) and m.get('uid')==os.getuid(),'foreign/invalid slot')
 ck(verify_runtime(canonical(m['runtime_dir']))==m['runtime'] and sha(canonical(m['livekit']))==LK,'runtime changed; abort')
 ck(regular(slot/'compose.yaml'),'cannot read slot Compose')
 return slot,m
def compose(slot,m,*cmd,**kw):
 # No default context/remote daemon. Only the local Unix socket is supported.
 env={k:os.environ[k] for k in ('PATH','HOME','LANG','XDG_RUNTIME_DIR') if k in os.environ}
 return run([*DOCKER,'compose','--project-name',m['project'],'--project-directory',str(slot),'--env-file','/dev/null','-f',str(slot/'compose.yaml'),*cmd],env=env,**kw)
def file_manifest(d): return {f.relative_to(d).as_posix():sha(f) for f in d.rglob('*') if f.is_file() and f.name!='manifest.json'}
def box(work,slot,meta,dump):
 files=work/'data';files.mkdir();shutil.copyfile(dump,files/'database.dump')
 info={'format':1,'release':meta['release'],'source_runtime':meta['runtime'],'origin':meta['origin'],'created_utc':int(time.time()),'postgres_major':16,'media_engine':'1.14.0','active_sessions':'excluded','pending_auth_and_reset_tokens':'excluded','secrets':'regenerate; TLS cert/key supplied by operator'}
 if 'db_schema' in meta:info['db_schema']=meta['db_schema']
 write(files/'backup.json',asjson(info));blobs=files/'blobs';blobs.mkdir()
 for b in sorted((slot/'blobs').iterdir()):
  ck(regular(b) and H.fullmatch(b.name),'unexpected storage entry; owner review required')
  shutil.copyfile(b,blobs/b.name)
 write(files/'manifest.json',asjson(file_manifest(files)))
 archive=work/'recovery.tar'
 with tarfile.open(archive,'x:') as t:
  for f in sorted(files.rglob('*')):
   if f.is_file(): t.add(f,arcname=f.relative_to(files),recursive=False)
 return archive
def unbox(archive,dest):
 dest.mkdir(mode=0o700); seen=set();total=0
 allowed={'database.dump','backup.json','manifest.json'}
 with tarfile.open(archive,'r:') as t:
  for x in t:
   n=x.name
   ck(x.isreg() and not x.sparse and n not in seen and (n in allowed or re.fullmatch('blobs/[0-9a-f]{64}',n)),'invalid snapshot members')
   total+=x.size;ck(total<32*1024**3 and len(seen)<150000 and x.size>=0,'snapshot exceeds supported envelope')
   if n in ('backup.json','manifest.json'): ck(x.size<=32*1024**2,'oversized metadata')
   seen.add(n);f=dest/n;f.parent.mkdir(exist_ok=True)
   with t.extractfile(x) as i,f.open('xb') as o: shutil.copyfileobj(i,o)
 ck(allowed<=seen,'incomplete backup');m=json.loads((dest/'manifest.json').read_text())
 ck(isinstance(m,dict) and m==file_manifest(dest),'snapshot integrity mismatch')
 info=json.loads((dest/'backup.json').read_text())
 ck(info.get('format')==1 and info.get('postgres_major')==16 and H.fullmatch(info.get('source_runtime','')) and ('db_schema' not in info or info['db_schema'] in (7,8,SCHEMA)),'unsupported snapshot')
 with (dest/'database.dump').open('rb') as f: ck(f.read(5)==b'PGDMP','not a PostgreSQL custom dump')
 return info
def exclusive_output(dest,writer):
 ck(not dest.exists() and not dest.is_symlink(),'output exists; no overwrite')
 with tempfile.NamedTemporaryFile(dir=dest.parent,prefix='.dialog-archive-',delete=False) as t: tmp=Path(t.name)
 try:
  writer(tmp);os.link(tmp,dest)
 finally: tmp.unlink(missing_ok=True)
def encrypt_tar(tar,out,fingerprint):
 def encrypt(dest):
  with tar.open('rb') as source,dest.open('wb') as target:
   run(['gpg','--batch','--trust-model','always','--encrypt','--recipient',fingerprint],stdin=source,stdout=target)
 exclusive_output(out,encrypt)
def decrypt_tar(src,tar):
 with src.open('rb') as inp,tar.open('xb') as out: run(['gpg','--decrypt'],stdin=inp,stdout=out)
def db_schema(s,m):
 out=compose(s,m,'exec','-T','db','psql','-XAt','--set=ON_ERROR_STOP=1','--username=postgres','--dbname=dialog','--command=SELECT COALESCE(max(version),0) FROM public.dialog_migrations;',stdout=sp.PIPE,stderr=sp.DEVNULL).stdout.strip()
 ck(re.fullmatch(rb'[0-9]+',out),'cannot determine database schema');return int(out)
# Old snapshots may lack new tables; revoke every bearer at restoration.
CLEAR_BEARERS_SQL="DO $$ BEGIN DELETE FROM public.sessions; IF to_regclass('public.pending_registrations') IS NOT NULL THEN EXECUTE 'DELETE FROM public.pending_registrations'; END IF; IF to_regclass('public.password_reset_tokens') IS NOT NULL THEN EXECUTE 'DELETE FROM public.password_reset_tokens'; END IF; END $$;"
def clear_bearers(s,m):
 compose(s,m,'exec','-T','db','psql','-X','--set=ON_ERROR_STOP=1','--username=postgres','--dbname=dialog','--command='+CLEAR_BEARERS_SQL,stdout=sp.DEVNULL)
def backup(a,s,m):
 out=canonical(a.output);ck(not out.is_relative_to(s),'backup outside slot required')
 ck(bool(re.fullmatch(r'(?:[A-Fa-f0-9]{40}|[A-Fa-f0-9]{64})',a.recipient)),'full trusted GPG recipient fingerprint required')
 run(['gpg','--batch','--list-keys',a.recipient],stdout=sp.DEVNULL)
 ck(not out.exists(),'output exists');ck((s/'operated').is_file(),'slot has never started')
 ck(regular(s/'policy/registration') and (s/'policy/registration').read_bytes()==b'closed\n','close registration before backup')
 compose(s,m,'stop','app','sfu','edge')
 # Never resume writers automatically, including on failure. Confirm real PG is running.
 with tempfile.TemporaryDirectory(dir=s,prefix='backup-') as tmp:
  d=Path(tmp);dump=d/'dump'
  schema=db_schema(s,m);ck(schema==SCHEMA,'unexpected schema; use the matching old-slot operator tool')
  with dump.open('xb') as o: compose(s,m,'exec','-T','db','pg_dump','--username=postgres','--dbname=dialog','--format=custom','--no-acl','--no-owner',*('--exclude-table-data=public.'+table for table in BEARER_TABLES),stdout=o)
  with dump.open('rb') as i: compose(s,m,'exec','-T','db','pg_restore','--list',stdin=i,stdout=sp.DEVNULL)
  tar=box(d,s,dict(m,db_schema=schema),dump)
  encrypt_tar(tar,out,a.recipient)
 print('BACKUP',sha(out),'App remains stopped. Keep checksum through a trusted, separate channel; keep old slot.')
def restore(a,s,m):
 src=canonical(a.backup); ck(regular(src) and H.fullmatch(a.sha256) and sha(src)==a.sha256,'unexpected backup SHA-256')
 ck(H.fullmatch(a.source_runtime),'exact snapshot source manifest SHA required')
 ck(not (s/'operated').exists() and not (s/'restore.pending').exists() and not list((s/'blobs').iterdir()),'destination is not new; no overwrite')
 with tempfile.TemporaryDirectory(dir=s,prefix='restore-') as t:
  d=Path(t);tar=d/'recovery.tar'
  decrypt_tar(src,tar)
  data=d/'plain';info=unbox(tar,data);ck(info['source_runtime']==a.source_runtime,'unexpected backup release; abort')
  ck(not compose(s,m,'ps','--all','--quiet',stdout=sp.PIPE).stdout.strip(),'containers already exist for target')
  # Require explicit new slot: do not restore into retained named volumes, even if containers are absent.
  name=m['project']+'_pg'
  listed=run([*DOCKER,'volume','ls','--format','{{.Name}}'],stdout=sp.PIPE,text=True).stdout.splitlines()
  ck(name not in listed,'target PostgreSQL volume already exists')
  write(s/'restore.pending',a.sha256+'\n')
  compose(s,m,'up','-d','--wait','db')
  with (data/'database.dump').open('rb') as i: compose(s,m,'exec','-T','db','pg_restore','--single-transaction','--exit-on-error','--no-owner','--no-acl','--username=postgres','--role=dialog','--dbname=dialog',stdin=i)
  # Never revive bearer sessions or tokens, including older snapshots.
  schema=db_schema(s,m);ck(schema in (7,8,SCHEMA) and ('db_schema' not in info or info['db_schema']==schema),'unsupported restored database schema')
  clear_bearers(s,m)
  if (data/'blobs').is_dir():
   for f in (data/'blobs').iterdir(): shutil.copyfile(f,s/'blobs'/f.name); ck(sha(s/'blobs'/f.name)==sha(f),'restore storage checksum failure')
  write(s/'restored.json',asjson({'encrypted_backup_sha256':a.sha256,'source_runtime':a.source_runtime,'target_runtime':m['runtime'],'blob_count':len(list((s/'blobs').iterdir())),'source_schema':schema,'target_schema':SCHEMA,'bearer_state':'revoked'}))
  (s/'restore.pending').unlink()
 print('RESTORED (app offline); credentials rotated; verify accounts, current rights and revocations before start.')
def beta_query(s,m,sql):
 ck(not (s/'restore.pending').exists() and (s/'operated').is_file(), 'first initialize this slot closed')
 return compose(s,m,'exec','-T','db','psql','-XAt','--set=ON_ERROR_STOP=1','--username=postgres','--dbname=dialog','--command='+sql,stdout=sp.PIPE,text=True).stdout.strip()
def beta_limit(s,m,limit=None):
 if limit is None:
  print('BETA_SEATS limit|admitted|exhausted:',beta_query(s,m,'SELECT seat_limit,admitted,exhausted FROM public.public_beta_seats WHERE singleton;'));return
 ck(type(limit) is int and 0<=limit<=100000,'limit must be an integer in 0..100000')
 row=beta_query(s,m,'UPDATE public.public_beta_seats SET seat_limit='+str(limit)+',exhausted=exhausted OR admitted>='+str(limit)+' WHERE singleton RETURNING seat_limit,admitted,exhausted;')
 ck(bool(row) and 'UPDATE 1' in row,'quota row missing')
 print('BETA_LIMIT_UPDATED (registration not opened)')
def policy(s,m,mode=None):
 d=s/'policy'; f=d/'registration'
 ck(d.is_dir() and d.resolve()==d and d.stat().st_uid==os.getuid() and not d.stat().st_mode&0o077,'unsafe policy directory')
 if mode is None:
  print('REGISTRATION_POLICY', 'open' if regular(f) and not f.stat().st_mode&0o022 and f.stat().st_size==5 and f.read_bytes()==b'open\n' else 'closed');return
 if mode=='open':
  ck(m.get('email_mode') in ('implicit-tls','starttls'),'registration requires explicitly configured TLS SMTP; keep closed')
  ck(not (s/'restore.pending').exists() and (s/'operated').is_file(),'first start the isolated slot with registration closed')
  ck(regular(f) and not f.stat().st_mode&0o022 and f.stat().st_size==7 and f.read_bytes()==b'closed\n', 'close the manual file gate first, then explicitly open; no implicit rearm')
  ck('UPDATE 1' in beta_query(s,m,'UPDATE public.public_beta_seats SET exhausted=false WHERE singleton AND admitted<seat_limit RETURNING 1;'),'no beta seats available; registration stays closed')

 t=None
 try:
  with tempfile.NamedTemporaryFile(dir=d,prefix='.pending-',delete=False) as out:
   t=Path(out.name);out.write((mode+'\n').encode());out.flush();os.fsync(out.fileno())
  os.replace(t,f)
 finally:
  if t is not None:t.unlink(missing_ok=True)
 print('REGISTRATION', mode, '(local slot only; verify effect via synthetic requests)')
def engine_gate():
 raw=run([*DOCKER,'info','--format','{{.ServerVersion}}|{{.OSType}}'],stdout=sp.PIPE,text=True).stdout.strip()
 m=re.fullmatch(r'([0-9]+)\.[0-9]+\.[0-9]+(?:[+a-zA-Z0-9_.-]+)?\|linux',raw)
 ck(m and int(m[1])>=28,'Linux Docker Engine 28+ required for localhost publishing; stop without weakening firewall')
def udp_probe(s,m):
 port=m['media_udp']
 ck(port and not (s/'operated').exists() and not (s/'restore.pending').exists() and not (s/'restored.json').exists(),'UDP probe is allowed only on a fresh 0.8 media slot')
 engine_gate()
 ck(not compose(s,m,'ps','--all','--quiet',stdout=sp.PIPE).stdout.strip(),'slot already owns containers; probe only before first start')
 # Short-lived, one-response synthetic responder; no application database or media process.
 js="""const s=require('node:dgram').createSocket('udp4');
 const p=+process.argv[1]; const deadline=setTimeout(()=>s.close(()=>process.exit(3)),40000);
 s.once('error',()=>process.exit(2)); s.on('message',(b,r)=>{
 if(b.length!==47||!/^DIALOG07-PROBE-[a-f0-9]{32}$/.test(b.toString('ascii'))) return;
 clearTimeout(deadline); s.removeAllListeners('message'); s.send(b,r.port,r.address,err=>{
 s.close(()=>process.exit(err?2:0)); }); });
 s.bind(p,'0.0.0.0',()=>console.log('PROBE_READY '+p));"""
 compose(s,m,'up','-d','edge')
 try: compose(s,m,'run','--rm','--no-deps','-T','--entrypoint','/usr/local/bin/node','sfu','--eval',js,str(port))
 finally: compose(s,m,'stop','edge')
 print('UDP_PROBE_REPLIED (transport only; not ICE, PCM, or media acceptance)')
def action(a):
 s,m=load(a.slot)
 with (s/'lock').open('a') as lock:
  fcntl.flock(lock,fcntl.LOCK_EX|fcntl.LOCK_NB)
  if a.cmd=='beta-limit':return beta_limit(s,m,a.limit)
  if a.cmd=='registration': return policy(s,m,a.mode)
  if a.cmd=='probe-udp': return udp_probe(s,m)
  if a.cmd=='backup': return backup(a,s,m)
  if a.cmd=='restore': return restore(a,s,m)
  if a.cmd=='config': return compose(s,m,'config','--quiet') # do not print resolved secrets
  if a.cmd=='stop': return compose(s,m,'stop')
  if a.cmd=='account':
   pw=getpass.getpass('Password: '); ck(pw==getpass.getpass('Confirm: '),'password mismatch')
   raw=json.dumps(dict(email=a.email,name=a.name,username=a.username,password=pw)).encode()
   return compose(s,m,'exec','-T','app','/runtime/dialog-alpha','provision-account',input=raw)
  if a.cmd=='up':
   ck(not (s/'restore.pending').exists(),'interrupted restore: never start this slot; restore to another fresh slot')
   cert(s/'cfg/cert.pem',s/'cfg/key.pem',urlsplit(m['origin']).hostname)
   engine_gate()
   compose(s,m,'config','--quiet')
   if not (s/'operated').exists(): write(s/'operated','started (or attempted)\n')
   try: compose(s,m,'up','--no-build','-d','--wait','--wait-timeout','120')
   except sp.SubprocessError:
    try:compose(s,m,'stop')
    except sp.SubprocessError:pass
    raise
   ready=False
   for _ in range(30):
    try: ready=db_schema(s,m)==SCHEMA
    except (ValueError,sp.SubprocessError): ready=False
    if ready:break
    time.sleep(1)
   if not ready:
    compose(s,m,'stop');raise ValueError('expected schema 9 not reached; this slot stopped, keep old slot untouched')
   print('SCHEMA_9_READY')
   print('CONTAINERS STARTED; operator must verify HTTPS/health, trust chain, provisioning and client auth. Not external media evidence.')
def fetch(a):
 # Only a public pinned GitHub asset. No service starts; local input works offline.
 import urllib.request
 final=canonical(a.output)
 def extract(p):
  with tempfile.TemporaryDirectory(dir=final.parent) as tmp:
   if a.archive: arc=canonical(a.archive)
   else:
    arc=Path(tmp)/'livekit.tar.gz'
    with urllib.request.urlopen('https://github.com/livekit/livekit/releases/download/v1.14.0/livekit_1.14.0_linux_amd64.tar.gz',timeout=40) as r,arc.open('xb') as o:
     ck(r.geturl().startswith('https://'),'HTTPS required'); sent=0
     for block in iter(lambda:r.read(1024**2),b''):
      sent+=len(block);ck(sent<=40*1024**2,'unexpected archive size');o.write(block)
   ck(regular(arc) and sha(arc)=='9e1e8fccab70d0b5c0c9a507e94d0935fa8aead7aeef9bb4140a1127a1af793b','wrong LiveKit release archive')
   with tarfile.open(arc,'r:gz') as t:
    members=[m for m in t if m.name=='livekit-server'];ck(len(members)==1 and members[0].isreg() and 0<members[0].size<150*1024**2,'unexpected LiveKit archive')
    with t.extractfile(members[0]) as i,p.open('wb') as o: shutil.copyfileobj(i,o)
   ck(sha(p)==LK,'unrecognized media binary');p.chmod(0o555)
 exclusive_output(final,extract);print('LIVEKIT',LK)
def main():
 os.umask(0o077)
 p=argparse.ArgumentParser(description=__doc__);subs=p.add_subparsers(dest='cmd',required=True)
 q=subs.add_parser('pack-runtime');q.add_argument('--source',required=True);q.add_argument('--dest',required=True)
 q=subs.add_parser('fetch-livekit');q.add_argument('--output',required=True);q.add_argument('--archive')
 for n in ('init','config','up','stop','backup','restore','account','registration','beta-limit','probe-udp'):
  q=subs.add_parser(n);q.add_argument('--slot',required=True)
  if n=='beta-limit': q.add_argument('--limit',type=int)
  req={'init':['runtime','runtime-sha','livekit','cert','key','origin','front-subnet','private-subnet'],'backup':['output','recipient'],'restore':['backup','sha256','source-runtime'],'account':['email','username','name']}.get(n,[])
  for k in req:q.add_argument('--'+k,required=True)
  if n=='init':
   q.add_argument('--media-udp',type=int,default=0,help='one explicit Windows loopback UDP mux; default off on host')
   q.add_argument('--account-cap',type=int,default=1000,help='absolute safety ceiling for all accounts; distinct from the 50 new public seats')
   q.add_argument('--mail-daily-cap',type=int,default=50,help='durable maximum mail admissions per 24 elapsed hours')
   q.add_argument('--mail-31day-cap',type=int,default=100,help='maximum mail admissions per rolling 744 hours; 0 stops all mail')
   q.add_argument('--mail-reset-reserve',type=int,help='rolling protected pool for resets (default min(20, mail-31day-cap))')
   q.add_argument('--smtp-config',help='optional private JSON; activates configured mail when app runs; default off')
   q.add_argument('--smtp-password-file',help='optional owner-only password file required if SMTP username is configured')
  if n=='registration':q.add_argument('--mode',choices=('open','closed'))
 a=p.parse_args()
 if a.cmd=='pack-runtime':return pack(a)
 if a.cmd=='fetch-livekit':return fetch(a)
 if a.cmd=='init':return init(a)
 return action(a)
if __name__=='__main__':
 try: main()
 except (OSError,ValueError,KeyError,sp.SubprocessError,tarfile.TarError) as e:
  if isinstance(e,sp.CalledProcessError): print('FAILED: subprocess exit',e.returncode,'('+Path(e.cmd[0]).name+')',file=sys.stderr)
  else: print('FAILED:',e,file=sys.stderr)
  sys.exit(1)
