#!/usr/bin/env python3
"""Read-only IPv4 port/subnet inventory for a separate, loopback-only DIALOG slot."""
import ipaddress as ip, json, os, shutil, socket, subprocess, sys
from pathlib import Path
DOCKER = ['docker','--host','unix:///var/run/docker.sock']
PRIVATE = tuple(map(ip.ip_network, ('10.0.0.0/8','172.16.0.0/12','192.168.0.0/16')))
def parse_pair(a,b):
    if not (a and b): raise ValueError('Specify both the front and private IPv4 /28 subnets')
    nets = tuple(ip.ip_network(x,strict=True) for x in (a,b))
    if any(n.version!=4 or n.prefixlen!=28 or not any(n.subnet_of(p) for p in PRIVATE) for n in nets) or nets[0].overlaps(nets[1]):
        raise ValueError('Two distinct RFC1918 IPv4 /28 subnets required')
    return nets
SPLIT_DEFAULT = frozenset(map(ip.ip_network, ('0.0.0.0/1','128.0.0.0/1')))
def route_networks(rows, metadata):
    """Only a complete split-default in one verified forwarding context is equivalent to /0.

    This is route inventory, not VPN reconfiguration. Preserve all more specific,
    unpaired, ambiguous and duplicate routes. Never call this on Docker IPAM.
    """
    groups, candidates = {}, []
    for r in rows:
        prefix = r.get('dst',r.get('DestinationPrefix'))
        if prefix in ('default','0.0.0.0/0'): continue
        if prefix is None: raise ValueError('Unrecognized route inventory row')
        n=ip.ip_network(prefix,strict=False)
        if n.version!=4: raise ValueError('Unexpected non-IPv4 route')
        k=metadata(r) if n in SPLIT_DEFAULT else None
        if k is not None: groups.setdefault(k,[]).append(n)
        candidates.append((n,k))
    pairs={k for k,ns in groups.items() if len(ns)==2 and frozenset(ns)==SPLIT_DEFAULT}
    return [n for n,k in candidates if k not in pairs]
def linux_forwarding_context(r):
    # Match the entire metadata, including interface, gateway, table, metric,
    # protocol and scope, and reject special/multi-path or opaque route objects.
    if not r.get('dev') or r.get('type','unicast')!='unicast' or any(k in r for k in ('nexthops','nhid','encap','via')): return None
    return json.dumps({k:v for k,v in r.items() if k!='dst'},sort_keys=True)
def windows_forwarding_context(r):
    # Rows are from IPv4 ActiveStore only. Missing/ambiguous metadata is not proof.
    index,hop,metric,protocol,comp = (r.get(k) for k in ('InterfaceIndex','NextHop','RouteMetric','Protocol','CompartmentId'))
    if not isinstance(index,int) or index<=0 or not isinstance(metric,int) or metric<0 or protocol is None: return None
    try: hop=str(ip.IPv4Address(hop))
    except (ip.AddressValueError,TypeError): return None
    return (index,hop,metric,json.dumps(protocol,sort_keys=True),comp)
def pair_candidates(pool,used):
    # Subtract existing networks before enumerating /28s: a blocked /8 must not
    # trigger a million pointless per-subnet comparisons.
    pieces=[pool]
    for n in used:
        next_pieces=[]
        for p in pieces:
            if not p.overlaps(n): next_pieces.append(p)
            elif n.subnet_of(p) and n!=p: next_pieces.extend(p.address_exclude(n))
        pieces=next_pieces
        if not pieces: break
    for p in sorted(pieces):
        if p.prefixlen<=28:
            yield from p.subnets(new_prefix=28)
def choose(used):
    occupied=tuple(ip.collapse_addresses(used))
    preferred=tuple(map(ip.ip_network,('10.214.241.0/24','10.214.242.0/24','172.30.247.0/24','192.168.245.0/24')))
    selected=[]
    for pool in (*preferred,*PRIVATE):
        for s in pair_candidates(pool,occupied):
            if s not in selected: selected.append(s)
            if len(selected)==2: return selected
    raise ValueError('No verified free pair. Do not prune or change a VPN; choose a different isolated environment.')
def output(args):
    return subprocess.run(args,capture_output=True,text=True,check=True,timeout=40).stdout.strip()
def linux_routes():
    routes=json.loads(output(['ip','-j','-4','route','show','table','all']))
    if not isinstance(routes,list) or not routes: raise ValueError('Cannot inventory Linux routes')
    return route_networks(routes,linux_forwarding_context)
def desktop_routes():
    wsl='microsoft' in Path('/proc/sys/kernel/osrelease').read_text().lower() or bool(os.environ.get('WSL_DISTRO_NAME'))
    if not wsl: return [],set(),set()
    ps=shutil.which('powershell.exe')
    if not ps: raise ValueError('Windows route/port inventory unavailable; enable local WSL interop for this check or use an isolated Linux host.')
    cmd = """$ErrorActionPreference='Stop'; $p=@(Get-NetRoute -AddressFamily IPv4 -PolicyStore ActiveStore | Select-Object DestinationPrefix,InterfaceIndex,NextHop,RouteMetric,Protocol,CompartmentId);$t=@(Get-NetTCPConnection -State Listen | Select-Object -ExpandProperty LocalPort);$u=@(Get-NetUDPEndpoint | Select-Object -ExpandProperty LocalPort);[PSCustomObject]@{routes=$p;tcp=$t;udp=$u} | ConvertTo-Json -Depth 5 -Compress"""
    data=json.loads(output([ps,'-NoLogo','-NoProfile','-NonInteractive','-Command',cmd]).lstrip('\ufeff'))
    if not data['routes']: raise ValueError('No Windows routes returned; stop')
    return route_networks(data['routes'],windows_forwarding_context),set(data['tcp']),set(data['udp'])
def inventory():
    if os.getuid()==0 or any(os.environ.get(k) for k in ('SSH_CONNECTION','SSH_CLIENT','SSH_TTY')):
        raise ValueError('Use a local unprivileged Linux/WSL shell, not a VPS/root/SSH session')
    version=output([*DOCKER,'version','--format','{{.Server.Os}}/{{.Server.Arch}} {{.Server.Version}}'])
    platform,ver=version.split()
    if platform!='linux/amd64' or int(ver.split('.')[0])<28: raise ValueError('Local linux/amd64 Docker Engine 28+ required')
    compose=output([*DOCKER,'compose','version','--short'])
    ids=output([*DOCKER,'network','ls','--quiet','--no-trunc']).split()
    if not ids: raise ValueError('Cannot inventory Docker networks')
    nets=linux_routes()
    for line in output([*DOCKER,'network','inspect','--format','{{json .IPAM.Config}}',*ids]).splitlines():
        for cfg in json.loads(line) or []:
            if cfg.get('Subnet'):
                n=ip.ip_network(cfg['Subnet'],strict=False)
                if n.version==4: nets.append(n)
    wn,tcp,udp=desktop_routes(); nets+=wn
    ids=output([*DOCKER,'ps','--all','--quiet','--no-trunc']).split()
    if ids:
        for line in output([*DOCKER,'inspect','--format','{{json .HostConfig.PortBindings}}',*ids]).splitlines():
            for port,binds in (json.loads(line) or {}).items():
                for b in binds or []:
                    value=b.get('HostPort','')
                    if not value: continue
                    bounds=value.split('-'); lo,hi=int(bounds[0]),int(bounds[-1])
                    if not 0<=lo<=hi<=65535: raise ValueError('Unexpected Docker binding')
                    (udp if port.endswith('/udp') else tcp).update(range(lo,hi+1))
    return nets,tcp,udp,version,compose
def port_free(p,proto):
    try:
        with socket.socket(socket.AF_INET,proto) as s: s.bind(('127.0.0.1',p))
        return True
    except OSError: return False
def main():
    nets,tcp,udp,version,compose=inventory(); first,second=choose(nets)
    # Do not reuse the existing 0.7 ports 18452/17892 or BCV staging.
    p=next((x for x in range(18580,18600) if x not in tcp and port_free(x,socket.SOCK_STREAM)),None)
    m=next((x for x in range(17980,18000) if x not in udp and port_free(x,socket.SOCK_DGRAM)),None)
    if not (p and m): raise ValueError('No candidate ports are free; stop')
    print(json.dumps(dict(front=str(first),private=str(second),https=p,udp=m,engine=version,compose=compose)))
if __name__=='__main__':
    try: main()
    except (OSError,ValueError,RuntimeError,subprocess.SubprocessError,KeyError) as e:
        print('PREFLIGHT_BLOCKED:',str(e) if not isinstance(e,subprocess.SubprocessError) else 'read-only inventory command failed: '+str(e.cmd[0]),file=sys.stderr)
        sys.exit(1)
