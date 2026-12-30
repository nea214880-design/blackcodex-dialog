#!/usr/bin/env python3
"""Verify live container state by inspecting only the slot's project. Never print env."""
import json,re,subprocess,sys
from pathlib import Path
from urllib.parse import urlsplit
from dialogctl import load, DOCKER, DB, EDGE, NODE
def check(ok,msg):
 if not ok: raise SystemExit('FAIL: '+msg)
def out(*argv):return subprocess.check_output([*DOCKER,*argv],text=True).strip()
def main():
 s,m=load(sys.argv[1]); name=m['project']
 ids=out('ps','--quiet','--filter','label=com.docker.compose.project='+name).split()
 check(len(ids)==4,'expected four running containers')
 services={}
 for cid in ids:
  f='{{index .Config.Labels "com.docker.compose.service"}}|{{.Config.Image}}|{{json .NetworkSettings.Ports}}|{{json .NetworkSettings.Networks}}|{{.State.Running}}|{{if .State.Health}}{{.State.Health.Status}}{{end}}'
  service,image,bind,nets,running,health=out('inspect','--format',f,cid).split('|')
  check(service not in services,'duplicate service'); ports=json.loads(bind) or {}; nets=json.loads(nets) or {}
  check(running=='true' and image=={'db':DB,'edge':EDGE,'app':NODE,'sfu':NODE}.get(service),'running pinned image mismatch')
  published={p:[(a['HostIp'],a['HostPort']) for a in b] for p,b in ports.items() if b}
  expect={'8443/tcp':[('127.0.0.1',str(urlsplit(m['origin']).port))]}
  if m['media_udp']: expect[str(m['media_udp'])+'/udp']=[('127.0.0.1',str(m['media_udp']))]
  check(published==(expect if service=='edge' else {}),'unexpected published port for '+service)
  if service=='db': check(set(nets)=={name+'_private'} and health=='healthy','database must be healthy on private network only')
  if service=='edge': check(set(nets)=={name+'_front',name+'_private'},'edge network attachments mismatch')
  services[service]=cid
 check(set(services)=={'app','db','edge','sfu'},'unexpected service set')
 for service in ('app','sfu'):
  check(out('inspect','--format','{{.HostConfig.NetworkMode}}',services[service])=='container:'+out('inspect','--format','{{.Id}}',services['edge']),'network namespace mismatch')
 cfg=json.loads((s/'compose.yaml').read_text())
 for n in ('front','private'):
  value=out('network','inspect','--format','{{.Internal}}|{{json .IPAM.Config}}',name+'_'+n)
  flag,ipam=value.split('|')
  check(flag==('true' if n=='private' else 'false') and [x['Subnet'] for x in json.loads(ipam)]==[cfg['networks'][n]['ipam']['config'][0]['subnet']],'unexpected IPAM or internal network flag')
 print('DOCKER_BINDINGS_AND_ISOLATION_OK (host binding evidence, not an external network probe)')
if __name__=='__main__': main()
