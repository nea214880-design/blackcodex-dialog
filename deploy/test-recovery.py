#!/usr/bin/env python3
"""Historical schema007 offline fixture for the PG/GPG backup primitives. New schema008 tests in qa/auth-pg-https.py. Not Docker or production."""
import argparse, os, re, secrets, tempfile, subprocess as sub, json, shutil, socket
from pathlib import Path
import dialogctl as op
def run():
 p=argparse.ArgumentParser();p.add_argument('--db-only',action='store_true',help='No encryption check: database/blob subset only');p.add_argument('--pg-server-bin',required=True,type=Path);p.add_argument('--pg-client-bin',required=True,type=Path);p.add_argument('--pg-share',type=Path,required=True);p.add_argument('--schema',type=Path,required=True)
 a=p.parse_args(); os.umask(0o077)
 with tempfile.TemporaryDirectory(prefix='d07dr-') as tmp:
  d=Path(tmp);(d/'sock').mkdir();(d/'g').mkdir();
  with socket.socket() as sock: sock.bind(('127.0.0.1',0)); port=sock.getsockname()[1]
  os.environ.update(GNUPGHOME=str(d/'g'),PGHOST='127.0.0.1',PGPORT=str(port),PGUSER='postgres')
  os.environ.pop('PGSERVICE',None);os.environ.pop('PGPASSWORD',None);pw=secrets.token_hex(32);(d/'secret').write_text(pw+'\n');(d/'pgpass').write_text(f'127.0.0.1:{port}:*:postgres:{pw}\n');os.environ['PGPASSFILE']=str(d/'pgpass')
  call=lambda cmd,**kw:sub.run([str(x) for x in cmd],check=True,**kw)
  path=a.pg_server_bin.resolve();client=a.pg_client_bin.resolve();pgctl=path/'pg_ctl'; dbdir=d/'pg'
  call([path/'initdb','-D',dbdir,'-L',a.pg_share.resolve(),'--no-sync','--auth-local=reject','--auth-host=scram-sha-256','--pwfile='+str(d/'secret'),'--username=postgres','--locale=C','--encoding=UTF8'],stdout=sub.DEVNULL)
  try: call([pgctl,'-D',dbdir,'-l',d/'log','-o',f"-h 127.0.0.1 -k '' -p {port}",'-w','start'],stdout=sub.DEVNULL)
  except sub.CalledProcessError:
   print((d/'log').read_text()[-2000:]);raise
  try:
   sql=lambda db,s:call([client/'psql','-XAt','--set=ON_ERROR_STOP=1','--dbname='+db],input=s.encode(),stdout=sub.PIPE).stdout.decode().strip()
   sql('postgres','CREATE ROLE dialog; CREATE DATABASE orig OWNER dialog; CREATE DATABASE restored OWNER dialog;')
   names=['001','002','003','storage','004','005','006','007']
   sql('orig','SET ROLE dialog;'+''.join((a.schema/(n+'.sql')).read_text()+'\n' for n in names))
   key='a'*64; blob=b'Restore fixture only\x00\x01\xff'
   sql('orig',f"""SET ROLE dialog;
    INSERT INTO users(name,username,email,password_hash) VALUES ('One','one','one@example.invalid','xx'),('Two','two','two@example.invalid','xx');
    INSERT INTO contacts(a,b,requester,accepted) VALUES(1,2,1,true);
    INSERT INTO files(key,owner_id,name,mime,size,voice) VALUES ('{key}',1,'fixture.bin','application/octet-stream',{len(blob)},false);
    INSERT INTO messages(sender,recipient,body,file_key) VALUES (1,2,'round trip','{key}');
    INSERT INTO sessions(digest,account,expires) VALUES (decode(repeat('00',32),'hex'),1,now()+interval '1 hour');
   """)
   cnt="select (select count(*) from users),(select count(*) from contacts),(select count(*) from messages),(select count(*) from files),(select count(*) from sessions)"
   assert sql('orig',cnt)=='2|1|1|1|1'
   slot=d/'source';(slot/'blobs').mkdir(parents=True);(slot/'blobs'/key).write_bytes(blob)
   with (d/'fixture.dump').open('xb') as fp:
    call([client/'pg_dump','--username=postgres','--dbname=orig','--format=custom','--no-acl','--no-owner','--exclude-table-data=public.sessions'],stdout=fp)
   call([client/'pg_restore','--list',d/'fixture.dump'],stdout=sub.DEVNULL)
   tmpbox=d/'encode';tmpbox.mkdir();meta={'release':'0.7-stage-II','runtime':'5'*64,'origin':'https://dialog.test'}
   tar=op.box(tmpbox,slot,meta,d/'fixture.dump'); snap=d/'decoded'
   if not a.db_only:
    call(['gpg','--batch','--passphrase','','--quick-generate-key','test fixture <test@example.invalid>','rsa2048','cert','1d'],stdout=sub.DEVNULL,stderr=sub.DEVNULL)
    fpr=next(line.split(':')[9] for line in call(['gpg','--batch','--with-colons','--list-keys'],stdout=sub.PIPE,stderr=sub.DEVNULL).stdout.decode().splitlines() if line.startswith('fpr:'))
    call(['gpg','--batch','--passphrase','','--quick-add-key',fpr,'rsa2048','encrypt','1d'],stdout=sub.DEVNULL,stderr=sub.DEVNULL)
    encrypted=d/'snapshot.gpg';op.encrypt_tar(tar,encrypted,fpr)
    try:op.encrypt_tar(tar,encrypted,fpr);raise AssertionError('overwrote backup')
    except ValueError:pass
    op.decrypt_tar(encrypted,d/'again.tar');info=op.unbox(d/'again.tar',snap)
   else:info=op.unbox(tar,snap)
   assert info['source_runtime']==meta['runtime'] and (snap/'blobs'/key).read_bytes()==blob
   call([client/'pg_restore','--single-transaction','--exit-on-error','--no-owner','--no-acl','--username=postgres','--role=dialog','--dbname=restored',snap/'database.dump'])
   assert sql('restored',cnt)=='2|1|1|1|0'
   assert sql('restored','select body||\'|\'||file_key from messages')=='round trip|'+key
   print(json.dumps({'status':'PASS_PG_RECOVERY_SUBSET' if a.db_only else 'PASS_OFFLINE_PG_GPG_RECOVERY_PRIMITIVES','pg_server':sql('orig','SHOW server_version'),'pg_tools':call([client/'pg_dump','--version'],stdout=sub.PIPE).stdout.decode().strip(),'source_counts':[2,1,1,1,1],'restored_counts':[2,1,1,1,0],'order':['users','contacts','messages','files','sessions'],'blob_exact':True,'gpg_envelope_tested':not a.db_only,'refused_overwrite':not a.db_only,'docker_cli_or_volume_test':False}))
  finally:
   call([pgctl,'-D',dbdir,'-m','fast','-w','stop'],stdout=sub.DEVNULL)
   sub.run(['gpgconf','--kill','all'],stdout=sub.DEVNULL,stderr=sub.DEVNULL)
if __name__=='__main__':run()
