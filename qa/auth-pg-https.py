#!/usr/bin/env python3
"""Disposable PostgreSQL + Go HTTPS handler QA. No SMTP provider, Docker, VPS, or media process."""
import argparse, contextlib, crypt, hashlib, json, os, secrets, shutil, socket, subprocess as sp, sys, tempfile, time
from pathlib import Path
ROOT=Path(__file__).resolve().parents[1]
sys.path.insert(0,str(ROOT/'deploy'))
import dialogctl as op

def rollback_login(a,d,rollback_dsn,legacy,blob_dir,env):
 rt=a.old_runtime.resolve();rt_sha=op.verify_runtime(rt);edge_bin=a.caddy.resolve()
 def run(args,**kw): return sp.run(list(map(str,args)),check=True,**kw)
 def free():
  with socket.socket() as sock:sock.bind(('127.0.0.1',0));return sock.getsockname()[1]
 app,edge=free(),free();assert app!=edge
 host='dialog-auth-rollback.localhost';origin=f'https://{host}:{edge}'
 d=d/'rollback-http';d.mkdir();cert=d/'leaf.pem';key=d/'leaf.key';ca=d/'ca.pem'
 run(['openssl','req','-x509','-newkey','rsa:2048','-nodes','-days','1','-keyout',d/'ca.key','-out',ca,'-subj','/CN=Rollback QA CA','-addext','basicConstraints=critical,CA:TRUE','-addext','keyUsage=critical,keyCertSign,cRLSign'],stdout=sp.DEVNULL,stderr=sp.DEVNULL)
 run(['openssl','req','-new','-newkey','rsa:2048','-nodes','-keyout',key,'-out',d/'leaf.csr','-subj','/CN='+host],stdout=sp.DEVNULL,stderr=sp.DEVNULL)
 (d/'ext').write_text('subjectAltName=DNS:'+host+'\nbasicConstraints=critical,CA:FALSE\nextendedKeyUsage=serverAuth\nkeyUsage=critical,digitalSignature,keyEncipherment\n')
 run(['openssl','x509','-req','-in',d/'leaf.csr','-CA',ca,'-CAkey',d/'ca.key','-CAcreateserial','-out',cert,'-days','1','-sha256','-extfile',d/'ext'],stdout=sp.DEVNULL,stderr=sp.DEVNULL)
 cfg=op.caddy(origin).replace(host+':8443 {',host+':'+str(edge)+' {\n    bind 127.0.0.1').replace('/run/tls/cert.pem',str(cert)).replace('/run/tls/key.pem',str(key)).replace('127.0.0.1:18787','127.0.0.1:'+str(app));(d/'Caddyfile').write_text(cfg)
 appenv=dict(env,DIALOG_PROFILE='public-https',DIALOG_PUBLIC_ORIGIN=origin,LISTEN_ADDR=f'127.0.0.1:{app}',DATABASE_URL=rollback_dsn,STATIC_DIR=str(rt/'web'),DIALOG_STORAGE_DIR=blob_dir,DIALOG_REGISTRATION_POLICY_FILE=str(d/'registration'))
 (d/'registration').write_text('closed\n');cenv=dict(env,XDG_CONFIG_HOME=str(d/'config'),XDG_DATA_HOME=str(d/'data'))
 procs=[]
 try:
  with (d/'app.log').open('wb') as l:procs.append(sp.Popen([str(rt/'dialog-alpha')],env=appenv,stdout=l,stderr=l))
  with (d/'edge.log').open('wb') as l:procs.append(sp.Popen([str(edge_bin),'run','--config',str(d/'Caddyfile'),'--adapter','caddyfile'],env=cenv,stdout=l,stderr=l))
  def req(path,data=None,auth=False):
   args=['curl','-sS','--noproxy','*','--cacert',str(ca),'--resolve',f'{host}:{edge}:127.0.0.1','--max-time','5','-H','Origin: '+origin,'-o',str(d/'response'),'-w','%{http_code}','-c',str(d/'jar')]
   if auth:args+=['-b',str(d/'jar')]
   if data is not None:args+=['-H','Content-Type: application/json','--data-binary','@-']
   q=sp.run(args+[origin+path],input=None if data is None else json.dumps(data).encode(),capture_output=True);return (q.returncode,q.stdout.decode())
  for _ in range(60):
   if req('/api/health')==(0,'200'):break
   time.sleep(.15)
  else:raise AssertionError('old runtime HTTPS health unavailable')
  assert req('/api/login',{'email':'legacy-one@example.invalid','password':legacy})==(0,'200')
  assert req('/api/me',auth=True)==(0,'200') and json.loads((d/'response').read_bytes())['email']=='legacy-one@example.invalid'
  assert req('/api/logout',{},auth=True)==(0,'200') and req('/api/me',auth=True)==(0,'401')
  print('OLD_RUNTIME_ROLLBACK_HTTPS_LOGIN_PASS',rt_sha)
 finally:
  for pr in reversed(procs):
   pr.terminate()
   try:pr.wait(timeout=8)
   except sp.TimeoutExpired:pr.kill();pr.wait(timeout=4)
def main():
 p=argparse.ArgumentParser(description=__doc__);p.add_argument('--db-only',action='store_true',help='PG + unencrypted manifest fixture; OpenPGP NOT RUN')
 for opt in ('pg-bin','pg-tools','pg-share','go','gomodcache','work'):p.add_argument('--'+opt,type=Path,required=True)
 p.add_argument('--old-runtime',type=Path);p.add_argument('--caddy',type=Path)
 a=p.parse_args();os.umask(0o077)
 assert os.getuid()!=0,'nonroot isolated environment only';assert a.work.is_dir();assert bool(a.old_runtime)==bool(a.caddy)
 def call(args,**kw): return sp.run(list(map(str,args)),check=True,**kw)
 with tempfile.TemporaryDirectory(prefix='d08auth.',dir=a.work) as tmp, tempfile.TemporaryDirectory(prefix='d08gpg.') as ghome:
  d=Path(tmp);g=Path(ghome);(d/'blobs').mkdir()
  with socket.socket() as sock:sock.bind(('127.0.0.1',0));port=sock.getsockname()[1]
  admin,pw,legacy=secrets.token_urlsafe(24),secrets.token_urlsafe(24),secrets.token_urlsafe(24)
  (d/'secret').write_text(admin+'\n');(d/'pgpass').write_text(f'127.0.0.1:{port}:*:postgres:{admin}\n');env={k:v for k,v in os.environ.items() if not k.startswith(('PG','DIALOG_','GPG'))};env.update(PGHOST='127.0.0.1',PGPORT=str(port),PGUSER='postgres',PGPASSFILE=str(d/'pgpass'),GNUPGHOME=str(g))
  path=a.pg_bin.resolve();tools=a.pg_tools.resolve();ctl=path/'pg_ctl';dbdir=d/'pg'
  call([path/'initdb','-D',dbdir,'-L',a.pg_share.resolve(),'--no-sync','--auth-local=reject','--auth-host=scram-sha-256','--pwfile='+str(d/'secret'),'--username=postgres','--locale=C','--encoding=UTF8'],stdout=sp.DEVNULL,stderr=sp.DEVNULL,env=env)
  call([ctl,'-D',dbdir,'-l',d/'pg.log','-o',f"-h 127.0.0.1 -k '' -p {port}",'-w','start'],stdout=sp.DEVNULL,env=env)
  try:
   sql=lambda db,s:call([path/'psql','-XAt','--set=ON_ERROR_STOP=1','--dbname='+db],input=s.encode(),stdout=sp.PIPE,env=env).stdout.decode().strip()
   names=['001','002','003','storage','004','005','006','007']
   sql('postgres',f"CREATE ROLE dialog LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE PASSWORD '{pw}'; CREATE DATABASE orig OWNER dialog; CREATE DATABASE guarded OWNER dialog; CREATE DATABASE rollback OWNER dialog; CREATE DATABASE restored8 OWNER dialog;")
   sql('orig','SET ROLE dialog;CREATE TABLE dialog_migrations(version integer PRIMARY KEY);INSERT INTO dialog_migrations SELECT generate_series(1,7);'+''.join((ROOT/'backend/migrations'/(n+'.sql')).read_text()+'\n' for n in names))
   print('PG_SERVER',sql('orig','SHOW server_version'))
   oldhash=crypt.crypt(legacy,crypt.mksalt(crypt.METHOD_BLOWFISH,rounds=4096));assert len(oldhash)==60
   key=secrets.token_hex(32);a_bytes=b'AUTH migration fixture\x00\x01\xff';oldsession=hashlib.sha256(secrets.token_bytes(32)).hexdigest()
   (d/'blobs'/key).write_bytes(a_bytes)
   sql('orig',f"""SET ROLE dialog;
    INSERT INTO users(name,username,email,password_hash) VALUES ('One','legacy_one','legacy-one@example.invalid',decode('{oldhash.encode().hex()}','hex')),('Two','legacy_two','legacy-two@example.invalid',decode('{oldhash.encode().hex()}','hex'));
    INSERT INTO contacts(a,b,requester,accepted) VALUES(1,2,1,true);
    INSERT INTO files(key,owner_id,name,mime,size,voice) VALUES ('{key}',1,'fixture.bin','application/octet-stream',{len(a_bytes)},false);
    INSERT INTO messages(sender,recipient,body,file_key) VALUES (1,2,'AUTH migration fixture','{key}');
    INSERT INTO sessions(digest,account,expires) VALUES (decode('{oldsession}','hex'),1,now()+interval '1 hour');""")
   cnt="select (select count(*) from users),(select count(*) from contacts),(select count(*) from messages),(select count(*) from files),(select count(*) from sessions)"
   assert sql('orig',cnt)=='2|1|1|1|1'
   sql('postgres','CREATE DATABASE eight_baseline WITH TEMPLATE orig OWNER dialog;')
   sql('eight_baseline',"SET ROLE dialog;"+(ROOT/'backend/migrations/008.sql').read_text()+";INSERT INTO dialog_migrations VALUES(8);UPDATE users SET email_verification_state='verified',email_verified_at=clock_timestamp() WHERE username='legacy_one';INSERT INTO auth_mail_attempts DEFAULT VALUES;")

   # Use the actual standard backup primitives and an independent one-day QA recipient.
   if not a.db_only:
    call(['gpg','--batch','--homedir',g,'--pinentry-mode','loopback','--passphrase','','--quick-generate-key','DIALOG AUTH fixture <backup@example.invalid>','rsa2048','cert','1d'],stdout=sp.DEVNULL,stderr=sp.DEVNULL,env=env)
    fpr=next(line.split(':')[9] for line in call(['gpg','--batch','--homedir',g,'--with-colons','--list-keys'],stdout=sp.PIPE,stderr=sp.DEVNULL,env=env).stdout.decode().splitlines() if line.startswith('fpr:'))
    call(['gpg','--batch','--homedir',g,'--pinentry-mode','loopback','--passphrase','','--quick-add-key',fpr,'rsa2048','encrypt','1d'],stdout=sp.DEVNULL,stderr=sp.DEVNULL,env=env)
   oldgpg=os.environ.get('GNUPGHOME');os.environ['GNUPGHOME']=str(g)
   def snapshot(db,schema):
    b=d/('bundle'+str(schema));b.mkdir();dump=b/'dump';tmpbox=b/'box';tmpbox.mkdir()
    with dump.open('xb') as f:call([tools/'pg_dump','--username=postgres','--dbname='+db,'--format=custom','--no-acl','--no-owner',*('--exclude-table-data=public.'+t for t in op.BEARER_TABLES)],stdout=f,env=env)
    call([tools/'pg_restore','--list',dump],stdout=sp.DEVNULL,env=env)
    tar=op.box(tmpbox,d,{'release':'auth-local-fixture','runtime':'0'*64,'origin':'https://dialog-auth.test','db_schema':schema},dump)
    data=b/'data'
    if a.db_only:info=op.unbox(tar,data)
    else:
     encrypted=b/'snapshot.gpg';op.encrypt_tar(tar,encrypted,fpr);digest=op.sha(encrypted);assert len(digest)==64
     op.decrypt_tar(encrypted,b/'decoded.tar');info=op.unbox(b/'decoded.tar',data)
    assert info['db_schema']==schema and (data/'blobs'/key).read_bytes()==a_bytes
    return data
   def restore(db,data):
    call([tools/'pg_restore','--single-transaction','--exit-on-error','--no-owner','--no-acl','--username=postgres','--role=dialog','--dbname='+db,data/'database.dump'],stdout=sp.DEVNULL,env=env)
    sql(db,op.CLEAR_BEARERS_SQL)
   try:
    old=snapshot('orig',7);restore('guarded',old);restore('rollback',old)
    assert sql('guarded',cnt)=='2|1|1|1|0' and sql('rollback',cnt)=='2|1|1|1|0' and sql('orig',cnt)=='2|1|1|1|1'
    assert sql('rollback','SELECT max(version) FROM dialog_migrations')=='7'
    print(('PRE_CUTOVER_PG_ARCHIVE_BACKUP_RESTORE_PASS GPG_NOT_RUN' if a.db_only else 'PRE_CUTOVER_PG_GPG_BACKUP_RESTORE_PASS')+' sessions excluded, original unchanged')
    build=d/'backend';shutil.copytree(ROOT/'backend',build,ignore=shutil.ignore_patterns('__pycache__','*.pyc','node_modules'));shutil.copyfile(ROOT/'qa/auth-guard-integration_test.go',build/'auth_guard_integration_test.go')
    src_manifest=''.join(op.sha(x)+'  '+x.relative_to(build).as_posix()+'\n' for x in sorted(build.rglob('*')) if x.is_file()); print('TESTED_BACKEND_FIXTURE_MANIFEST_SHA256',hashlib.sha256(src_manifest.encode()).hexdigest());
    for name in ('auth_flow.go','main.go','auth.go','auth_mail.go','auth_mail_quota.go','migrations/008.sql','migrations/009.sql'): print('TESTED_SHA',name,op.sha(build/name))
    g_env=dict(env,GOTOOLCHAIN='local',GOPROXY='off',GOSUMDB='off',GOMODCACHE=str(a.gomodcache.resolve()),GOCACHE=str(a.work/'go-cache-auth'),DIALOG_GUARD_TEST_DSN=f'postgres://dialog:{pw}@127.0.0.1:{port}/guarded?sslmode=disable',DIALOG_GUARD_TEST_PASS=legacy,DIALOG_STORAGE_DIR=str(d/'blobs'))
    call([a.go.resolve(),'test','-count=1','-run','^TestGuardianPGIntegration$','-v','-timeout','240s','.'],cwd=build,env=g_env)
    env8=dict(g_env,DIALOG_EIGHT_BASELINE_DSN=f'postgres://dialog:{pw}@127.0.0.1:{port}/eight_baseline?sslmode=disable')
    call([a.go.resolve(),'test','-count=1','-run','^TestFirst50SchemaEight$','-v','.'],cwd=build,env=env8)

    schema=sql('guarded','SELECT max(version) FROM dialog_migrations');assert schema=='9'
    assert sql('guarded','SELECT count(*) FROM users WHERE email_verification_state=\'legacy\'')=='2'
    assert sql('guarded','SELECT body FROM messages')=='AUTH migration fixture' and (d/'blobs'/key).read_bytes()==a_bytes
    # A fresh dump from schema 009 must exclude every bearer table while retaining active users and data.
    source=sql('guarded',cnt).split('|')[:4];budget=sql('guarded','SELECT count(*) FROM auth_mail_attempts');assert int(budget)>0;new=snapshot('guarded',9);restore('restored8',new)
    assert sql('restored8',cnt).split('|')==source+['0']
    assert sql('restored8','SELECT (SELECT count(*) FROM pending_registrations),(SELECT count(*) FROM password_reset_tokens)')=='0|0'
    assert sql('restored8','SELECT seat_limit,admitted,exhausted FROM public_beta_seats')==sql('guarded','SELECT seat_limit,admitted,exhausted FROM public_beta_seats')=='50|2|f'
    assert sql('restored8','SELECT purpose,count(*) FROM auth_mail_attempts GROUP BY purpose ORDER BY purpose')==sql('guarded','SELECT purpose,count(*) FROM auth_mail_attempts GROUP BY purpose ORDER BY purpose')
    assert sql('restored8','SELECT count(*) FROM auth_mail_attempts')==budget and sql('restored8','SELECT count(*) FROM users WHERE email_verification_state=\'verified\'')==sql('guarded','SELECT count(*) FROM users WHERE email_verification_state=\'verified\'')
    assert sql('restored8','SELECT body FROM messages')=='AUTH migration fixture' and sql('rollback',cnt)=='2|1|1|1|0' and sql('orig',cnt)=='2|1|1|1|1'
    print(('SCHEMA9_PG_ARCHIVE_RESTORE_PASS GPG_NOT_RUN' if a.db_only else 'SCHEMA9_PG_GPG_RESTORE_PASS')+' active accounts/messages/contacts/file preserved; bearer tables excluded')
    if a.old_runtime:rollback_login(a,d,rollback_dsn=f'postgres://dialog:{pw}@127.0.0.1:{port}/rollback?sslmode=disable',legacy=legacy,blob_dir=str(old/'blobs'),env=env)
    assert sql('rollback',cnt)=='2|1|1|1|0' and sql('rollback','SELECT max(version) FROM dialog_migrations')=='7'
    print('ROLLBACK_PRE_CUTOVER_SCHEMA7_PASS pre-copy unchanged; post-cutover writes intentionally not represented')
    print('AUTH_PG_HTTPS_INTEGRATION_PASS no Docker, SMTP provider or media assertion')
   finally:
    if oldgpg is None:os.environ.pop('GNUPGHOME',None)
    else:os.environ['GNUPGHOME']=oldgpg
  finally:
   call([ctl,'-D',dbdir,'-m','fast','-w','stop'],stdout=sp.DEVNULL,env=env)
   sp.run(['gpgconf','--homedir',str(g),'--kill','all'],stdout=sp.DEVNULL,stderr=sp.DEVNULL,env=env)
if __name__=='__main__':main()
