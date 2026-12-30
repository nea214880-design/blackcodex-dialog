#!/usr/bin/env python3
"""Read-only Stage III-A snapshot. Aggregates only; no logs, identities or URLs."""
import argparse, datetime, json, math, os, re, subprocess as sp, time
from pathlib import Path
import dialogctl

SERVICES = ("edge", "db", "sfu", "app")
APP_SCALARS = ("registered", "online_unique_app_ws", "app_ws_active", "app_ws_opened_total",
               "active_dm_calls", "active_group_calls", "call_members_joined_state",
               "rtc_reconnect_signaling_requested_total", "rtc_reconnect_signaling_upgraded_total",
               "rtc_signaling_upstream_errors_total")
APP_ARRAYS = {"http_classes_1xx_through_5xx_total":5, "http_duration_counts_nonoverlapping":9,
              "http_duration_bounds_ms":8}
PROM_SUM = {"livekit_room_total":"rooms", "livekit_participant_total":"participants",
            "livekit_track_published_total":"published_tracks",
            "livekit_track_subscribed_total":"subscriptions",
            "livekit_session_join_latency_ms_sum":"join_latency_ms_sum",
            "livekit_session_join_latency_ms_count":"join_latency_samples",
            "livekit_rtt_ms_sum":"rtt_ms_sum", "livekit_rtt_ms_count":"rtt_samples"}
JS = """const http=require('node:http');
const p=process.argv[1]; const on=p==='app';
if(!on && p!=='sfu')process.exit(2);
const q=http.get({hostname:'127.0.0.1',port:on?19091:19092,path:on?'/snapshot':'/metrics'},r=>{
if(r.statusCode!==200){r.resume();process.exitCode=2;return;}let bs=0;
r.on('data',c=>{bs+=c.length;if(bs>262144)q.destroy(Error());else process.stdout.write(c);});});
q.setTimeout(3000,()=>q.destroy(Error()));q.on('error',()=>{process.exitCode=2;});"""

def size_num(s):
    m=re.fullmatch(r'\s*(\d+(?:\.\d+)?)\s*(B|kB|KB|MB|GB|TB|KiB|MiB|GiB|TiB)\s*',s)
    if not m: return None
    scale={"B":1,"kB":1000,"KB":1000,"MB":1000**2,"GB":1000**3,"TB":1000**4,
           "KiB":1024,"MiB":1024**2,"GiB":1024**3,"TiB":1024**4}
    return round(float(m[1])*scale[m[2]])
def pair(s):
    return [size_num(x) for x in s.split("/",1)] if "/" in s else [None,None]
def pct(s):
    return float(s.rstrip("%")) if re.fullmatch(r"\d+(?:\.\d+)?%",s) else None

def app_stats(text):
    o=json.loads(text)
    def val(n):
        if type(n) is not int or n<0: raise ValueError("metric must be non-negative integer")
        return n
    result={k:val(o[k]) for k in APP_SCALARS}
    for key,count in APP_ARRAYS.items():
        data=o[key]
        if not isinstance(data,list) or len(data)!=count: raise ValueError("metric shape")
        result[key]=[val(i) for i in data]
    return result

def sfu_stats(text):
    out={}
    for line in text.splitlines():
        m=re.fullmatch(r"([a-zA-Z0-9_:]+)(?:\{([^}]*)\})?\s+([-+.0-9eE]+)(?:\s+\d+)?",line)
        if not m or m[1] not in PROM_SUM and m[1] not in ("livekit_participant_join_total","livekit_packet_bytes"): continue
        try: v=float(m[3])
        except ValueError: continue
        if not math.isfinite(v) or v<0: continue
        key=PROM_SUM.get(m[1])
        if m[1]=="livekit_participant_join_total":
            st=re.search(r'(?:^|,)state="(signal_failed|signal_validation_failed|signal_upgrade_failed|signal_write_initial_response_failed|rtc_failure)"(?:,|$)',m[2] or "")
            if st: key="join_"+st[1]+"_total"
        if m[1]=="livekit_packet_bytes":
            st=re.search(r'(?:^|,)direction="(incoming|outgoing|in|out)"(?:,|$)',m[2] or "")
            if st: key="media_bytes_"+{"in":"incoming","out":"outgoing"}.get(st[1],st[1])
        if key: out[key]=out.get(key,0)+v
    return out

def cpu_ticks():
    ticks=[int(x) for x in Path("/proc/stat").read_text().splitlines()[0].split()[1:9]]
    return sum(ticks),ticks[3]+ticks[4]

def host_stats(slot, oldcpu):
    mem={}
    for ln in Path("/proc/meminfo").read_text().splitlines():
        name,_,rest=ln.partition(":")
        if name in ("MemTotal","MemAvailable"): mem[name]=int(rest.split()[0])*1024
    rx=tx=0
    for ln in Path("/proc/net/dev").read_text().splitlines()[2:]:
        name,_,data=ln.partition(":")
        if name.strip()=="lo": continue
        a=data.split()
        if len(a)>=16: rx+=int(a[0]);tx+=int(a[8])
    f=os.statvfs(slot); used=(f.f_blocks-f.f_bfree)*f.f_frsize; avail=f.f_bavail*f.f_frsize
    now=cpu_ticks(); delta=now[0]-oldcpu[0]
    return {"cpu_busy_percent":round(100*(delta-(now[1]-oldcpu[1]))/delta,2) if delta>0 else None,
            "logical_cpus":os.cpu_count(), "ram_bytes":mem.get("MemTotal"),
            "ram_available_bytes":mem.get("MemAvailable"),"slot_used_bytes":used,
            "slot_available_bytes":avail,"non_lo_rx_total":rx,"non_lo_tx_total":tx}

def pressure(host,components):
    flags=[]; cpu=host["cpu_busy_percent"]; total=host["ram_bytes"]; mem=host["ram_available_bytes"]
    disk=host["slot_used_bytes"]+host["slot_available_bytes"]
    if cpu is not None and cpu>=70: flags.append("host_cpu_ge_70pct")
    if total and mem is not None and mem/total<=.25: flags.append("host_ram_headroom_le_25pct")
    if disk and (host["slot_available_bytes"]/disk<=.20 or host["slot_available_bytes"]<2*1024**3): flags.append("slot_disk_low")
    for service,x in components.items():
        if x.get("mem_pct") is not None and x["mem_pct"]>=75: flags.append(service+"_memory_ge_75pct_reported_limit")
    return flags

def docker(args):
    env={k:os.environ[k] for k in ("PATH","HOME","LANG","XDG_RUNTIME_DIR") if k in os.environ}
    return sp.run(["docker","--host","unix:///var/run/docker.sock",*args],env=env,check=True,
                  capture_output=True,text=True,timeout=12).stdout
def cmd(slot,m,*args):
    return docker(["compose","--project-name",m["project"],"--project-directory",str(slot),
                   "--env-file","/dev/null","-f",str(slot/"compose.yaml"),*args])
def one(slot,m):
    old=cpu_ticks();components={}; unavailable=[]
    ids={}
    for svc in SERVICES:
        try:
            values=cmd(slot,m,"ps","--status","running","-q",svc).split()
            if len(values)==1 and re.fullmatch(r"[a-f0-9]{12,64}",values[0]): ids[values[0]]=svc
            else: unavailable.append(svc+"_not_running")
        except (OSError,sp.SubprocessError): unavailable.append(svc+"_status")
    if ids:
        try:
            for ln in docker(["stats","--no-stream","--no-trunc","--format","{{json .}}",*ids]).splitlines():
                x=json.loads(ln);svc=ids.get(x.get("ID"))
                if not svc: continue
                components[svc]={"cpu_percent_one_core":pct(x.get("CPUPerc","")),
                                 "ram_bytes_used_and_limit":pair(x.get("MemUsage","")),
                                 "mem_pct":pct(x.get("MemPerc","")),
                                 "docker_network_io_bytes_rx_tx":pair(x.get("NetIO","")),
                                 "docker_block_io_bytes_read_write":pair(x.get("BlockIO",""))}
            if len(components)!=len(ids): unavailable.append("some_docker_stats")
        except (OSError,ValueError,sp.SubprocessError): unavailable.append("docker_stats")
    app=None; sfu=None
    for label,parse in (("app",app_stats),("sfu",sfu_stats)):
        try:
            if "app" not in ids.values() or label not in ids.values(): raise ValueError("not running")
            data=parse(cmd(slot,m,"exec","-T","app","node","-e",JS,label))
            if not data: raise ValueError("empty")
            if label=="app": app=data
            else: sfu=data
        except (OSError,KeyError,ValueError,sp.SubprocessError): unavailable.append(label+"_private_metrics")
    h=host_stats(slot,old)
    return {"utc":datetime.datetime.now(datetime.timezone.utc).isoformat(),"format":1,
            "status":"PARTIAL" if unavailable else "OK","host_linux_view":h,"services":components,
            "app":app,"livekit":sfu,"pressure_flags":pressure(h,components),"unavailable":unavailable}

def main():
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument("--slot",required=True)
    p.add_argument("--samples",type=int,default=1)
    p.add_argument("--interval",type=float,default=30)
    a=p.parse_args()
    if not 1<=a.samples<=120 or not 10<=a.interval<=3600: p.error("samples 1–120, interval 10–3600")
    try:
        s,m=dialogctl.load(a.slot)
        for i in range(a.samples):
            if i: time.sleep(a.interval)
            print(json.dumps(one(s,m),allow_nan=False),flush=True)
    except (OSError,ValueError,KeyError,sp.SubprocessError):
        p.exit(2,"Could not verify/read isolated slot; no service changed.\n")
if __name__=="__main__":main()
