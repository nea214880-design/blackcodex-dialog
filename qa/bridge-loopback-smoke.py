#!/usr/bin/env python3
"""Exercise the actual bundled SDK entrypoint over stdin in the candidate server runtime.
Local Twirp fixtures are not a real SFU nor a media test. Tokens never logged.
"""
import base64,json,os,pathlib,secrets,subprocess as S,time,hmac,hashlib,threading,socket
from http.server import BaseHTTPRequestHandler,ThreadingHTTPServer
import argparse
a=argparse.ArgumentParser(description=__doc__);a.add_argument('bridge',type=pathlib.Path);args=a.parse_args();bridge=args.bridge.resolve(strict=True)
assert bridge.is_file()
key='nodeqa'+secrets.token_hex(4);sec=secrets.token_hex(32)
rooms={};requests=[]; failures=[];redirect=[None];trap=[]
def unb(v):return base64.urlsafe_b64decode(v+'='*(-len(v)%4))
def verify(t):
 p=t.split('.');assert len(p)==3 and hmac.compare_digest(unb(p[2]),hmac.new(sec.encode(),('.'.join(p[:2])).encode(),hashlib.sha256).digest())
 return json.loads(unb(p[1]))
class H(BaseHTTPRequestHandler):
 def log_message(self,*a):pass
 def do_GET(self):self.do_POST()
 def do_POST(self):
  try:
   if self.path=='/trap':trap.append(self.server.server_address[0]);self.send_response(200);self.send_header('content-type','application/json');self.end_headers();self.wfile.write(b'{"rooms":[]}');return
   if self.server==trapserver:
    trap.append('alternate port');self.send_response(200);self.send_header('content-type','application/json');self.end_headers();self.wfile.write(b'{"rooms":[]}');return
   n=min(int(self.headers['content-length']),65536); j=json.loads(self.rfile.read(n));method=self.path.rsplit('/',1)[1]
   token=self.headers['authorization'].split(' ',1)[1];ver=verify(token);assert ver['iss']==key
   requests.append(method)
   if redirect[0]:
    self.send_response(307);self.send_header('Location',redirect[0]);self.end_headers();return
   if method=='ListRooms':
    want=j.get('names',[]);r={'rooms':[{'name':name}for name in rooms if not want or name in want]}
   elif method=='CreateRoom':rooms[j['name']]=[];r={'name':j['name']}
   elif method=='DeleteRoom':rooms.pop(j['room'],None);r={}
   elif method=='RemoveParticipant':rooms[j['room']]=[p for p in rooms[j['room']]if p['identity']!=j['identity']];r={}
   elif method=='ListParticipants':r={'participants':rooms[j['room']]}
   else:raise ValueError('unexpected fixture request')
   body=json.dumps(r).encode();self.send_response(200);self.send_header('content-type','application/json');self.send_header('content-length',str(len(body)));self.end_headers();self.wfile.write(body)
  except Exception as e:
   failures.append(str(type(e).__name__));self.send_response(403);self.end_headers()
server=ThreadingHTTPServer(('127.0.0.1',0),H);trapserver=ThreadingHTTPServer(('127.0.0.1',0),H);listeners=[server,trapserver]
class S6(ThreadingHTTPServer):address_family=socket.AF_INET6
try:
 v6=S6(('::1',0),H);listeners.append(v6)
except OSError:v6=None
for s in listeners:threading.Thread(target=s.serve_forever,daemon=True).start()
def check(what,b):
 if not b: raise RuntimeError(what)
 print(what,'PASS',flush=True)
def node(action,room='nodeqa_test',identity='42',url=None,expect=True):
 p=dict(url=url or f'ws://127.0.0.1:{server.server_port}',key=key,secret=sec,action=action,room=room,identity=identity)
 cmd=['node',str(bridge)]
 t=time.monotonic();z=S.run(cmd,input=json.dumps(p).encode(),capture_output=True,timeout=2.4,env={'PATH':os.environ['PATH'],'LANG':'C.UTF-8','NO_PROXY':'*'});d=time.monotonic()-t
 assert d<2.4
 if expect:
  if z.returncode!=0: raise RuntimeError(f'{action} nonzero ({z.returncode}); observed fixture RPC={requests}')
  j=json.loads(z.stdout);print(action,'bridge PASS',round(d*1000),'ms',flush=True);return j
 check(action+' refused',z.returncode!=0 and not z.stdout);return None
try:
 check('initial list',node('list')=={'rooms':[]})
 check('create',node('create')['ok'])
 check('list created',node('list')['rooms']==['nodeqa_test'])
 check('inspect empty',node('inspect')=={'rooms':[{'participants':[]}]})
 rooms['nodeqa_test']=[{'identity':'42','tracks':[{'type':'AUDIO','source':'MICROPHONE'},{'type':'VIDEO','source':'CAMERA'}]}]
 p=node('inspect');check('inspect aggregates',p=={'rooms':[{'participants':[{'identity':'42','audioTracks':1,'micTracks':1,'cameraTracks':1,'screenTracks':0,'screenAudioTracks':0}]}]})
 token=node('token')['token'];cl=verify(token)
 check('JWT signature + grant',cl['sub']=='42' and cl['video']['room']=='nodeqa_test'and cl['video']['roomJoin'] and cl['video']['canPublishData'] is False)
 check('remove',node('remove')['ok']);check('participant removed',rooms['nodeqa_test']==[])
 check('delete',node('delete')['ok']);check('list empty',node('list')['rooms']==[])
 node('token',expect=False);node('invalid',expect=False)
 if v6:check('IPv6 accepted',node('list',url=f'ws://[::1]:{v6.server_port}')=={'rooms':[]})
 else:print('IPv6 runtime BLOCKED: loopback listener unavailable',flush=True)
 port=server.server_port
 bad=[f'ws://127.0.0.1:{port}/other',f'ws://127.0.0.1:{port}?','ws://127.0.0.1:0','ws://127.0.0.1:65536',f'ws://x@127.0.0.1:{port}',f'ws://127.0.0.1:{port}#fragment',f'ws://127.0.0.1:{port}\n',f'ws://localhost:{port}',f'ws://127.1:{port}',f'ws://2130706433:{port}',f'ws://[::ffff:127.0.0.1]:{port}',f'wss://127.0.0.1:{port}']
 n=len(requests)
 for i,u in enumerate(bad):node('list',url=u,expect=False)
 check('12 malformed/noncanonical input cases never reached any fixture',len(requests)==n and not trap)
 # No redirect may issue a second RPC, regardless of its destination.
 redirect[0]=f'http://127.0.0.1:{trapserver.server_port}/trap';n=len(trap)
 node('list',expect=False);check('patched SDK refuses cross-port redirect before second request',len(trap)==n)
 redirect[0]='/trap';node('list',expect=False);check('patched SDK refuses same-origin redirect before second request',len(trap)==n)
 redirect[0]=None
 check('all RPC accepted by fixture',not failures)
 print('SDK_LOOPBACK_GUARD_PASS_TWIRP_FIXTURE_NOT_LIVEKIT_OR_MEDIA',flush=True)
finally:
 for s in listeners:s.shutdown();s.server_close()
