#!/usr/bin/env python3
"""Offline operator guardrail checks, not Docker or real SMTP evidence."""
import json,os,sys,tempfile,unittest
from pathlib import Path
sys.path.insert(0,str(Path(__file__).resolve().parents[1]/'deploy'))
import dialogctl as op

class AuthDeploy(unittest.TestCase):
 def setUp(self):
  self.tmp=tempfile.TemporaryDirectory();self.addCleanup(self.tmp.cleanup);self.p=Path(self.tmp.name)
 def private(self,p,data):
  f=self.p/p; f.write_bytes(data);f.chmod(0o600);return str(f)
 def config(self,**changes):
  c=dict(mode='implicit-tls',host='smtp.example.invalid',from_='noreply@example.invalid');c['from']=c.pop('from_');c.update(changes);return self.private('mail.json',json.dumps(c).encode())
 def test_no_mail(self):
  self.assertEqual(op.mail_config(None,None),({},b''))
  with self.assertRaises(ValueError):op.mail_config(None,self.private('pw',b'fixture'))
 def test_two_modes(self):
  for mode,port in [('implicit-tls',465),('starttls',587)]:
   env,password=op.mail_config(self.config(mode=mode),None)
   self.assertEqual(env['DIALOG_AUTH_SMTP_MODE'],mode);self.assertEqual(env['DIALOG_AUTH_SMTP_PORT'],str(port));self.assertEqual(password,b'')
   self.assertNotIn('DIALOG_AUTH_SMTP_PASSWORD_FILE',env)
 def test_secret_only_file(self):
  pw=b'Disposable!fixture\n';env,raw=op.mail_config(self.config(username='qa@example.invalid'),self.private('credential',pw))
  self.assertEqual(raw,pw);self.assertEqual(env['DIALOG_AUTH_SMTP_PASSWORD_FILE'],'/run/dialog-email/password');self.assertFalse(any(pw.strip().decode() in v for v in env.values()))
 def test_bad_mode_host_port_and_username(self):
  for change in [dict(mode='plaintext'),dict(host='127.0.0.1'),dict(port=25),dict(host='SMTP.example.invalid'),dict(username='qa\nINJECT'),{'from':'x@y.example\nINJECT=1'},dict(password='wrong-param')]:
   with self.subTest(change=change),self.assertRaises(ValueError):op.mail_config(self.config(**change),None)
 def test_password_validation(self):
  cfg=self.config(username='qa')
  for raw in [b'\n',b'secret\x00extra',b'\xff',b'x'*4097]:
   with self.subTest(raw_len=len(raw)),self.assertRaises(ValueError):op.mail_config(cfg,self.private('bad',raw))
  with self.assertRaises(ValueError):op.mail_config(cfg,None)
 def test_permission_and_symlink(self):
  cfg=self.config(username='qa');pw=Path(self.private('pw',b'fixture'));pw.chmod(0o644)
  with self.assertRaises(ValueError):op.mail_config(cfg,str(pw))
  pw.chmod(0o600);link=self.p/'link';link.symlink_to(pw)
  with self.assertRaises(ValueError):op.mail_config(cfg,str(link))
 def test_no_open_without_mail(self):
  d=self.p/'policy';d.mkdir(mode=0o700);(d/'registration').write_text('closed\n');(self.p/'operated').write_text('started')
  with self.assertRaises(ValueError):op.policy(self.p,{'email_mode':'disabled'},'open')
  self.assertEqual((d/'registration').read_text(),'closed\n')
 def test_bearer_exclusion_and_seal(self):
  self.assertEqual(set(op.BEARER_TABLES),{'sessions','pending_registrations','password_reset_tokens'});self.assertIn('cfg/smtp-password',op.SEALED);self.assertIn('DELETE FROM public.password_reset_tokens',op.CLEAR_BEARERS_SQL);self.assertEqual(op.SCHEMA,9)
if __name__=='__main__':unittest.main()
