#!/usr/bin/env python3
"""Read-only, bounded 72-hour DIALOG pilot collector. No credentials, account IDs, or logs."""
import argparse, datetime as dt, json, math, os, re, statistics, subprocess as sp, sys, time
from pathlib import Path
import monitor07 as m

SERVICES=m.SERVICES
# The existing private inspection bridge sends credentials via stdin only,
# in the app container, and returns aggregate counts from this wrapper.
MEDIA_JS=r"""
const cp=require('node:child_process');
const e=process.env;
const p={url:e.DIALOG_LK_URL,key:e.DIALOG_LK_KEY,secret:e.DIALOG_LK_SECRET,action:'inspect'};
if(!/^ws:\/\/(127\.0\.0\.1|localhost):[0-9]+$/.test(p.url||'') ||
 !['/usr/local/bin/node','/usr/bin/node'].includes(e.DIALOG_LK_NODE)||e.DIALOG_LK_BRIDGE!='/runtime/lk-bridge.cjs'||!p.key||!p.secret)process.exit(2);
const z=cp.spawnSync(e.DIALOG_LK_NODE,[e.DIALOG_LK_BRIDGE],{input:JSON.stringify(p),
 encoding:'utf8',timeout:6000,maxBuffer:262144,env:{PATH:'/usr/bin:/bin',LANG:'C.UTF-8',NO_PROXY:'*'}});
if(z.error||z.status!==0)process.exit(2);
try{
 const a=JSON.parse(z.stdout); const out={rooms:a.rooms.length,participants:0,camera_tracks:0,screen_tracks:0,screen_audio_tracks:0,rooms_with_camera:0,rooms_with_screen:0};
 for(const room of a.rooms){let c=0,s=0;for(const p of room.participants){
   for(const k of ['cameraTracks','screenTracks','screenAudioTracks'])if(!Number.isSafeInteger(p[k])||p[k]<0)throw Error();
   out.participants++; c+=p.cameraTracks;s+=p.screenTracks;out.screen_audio_tracks+=p.screenAudioTracks;
 }out.camera_tracks+=c;out.screen_tracks+=s;out.rooms_with_camera+=Number(c>0);out.rooms_with_screen+=Number(s>0)}
 process.stdout.write(JSON.stringify(out));
}catch{process.exit(2)}
"""
def utc():return dt.datetime.now(dt.timezone.utc).isoformat()
def docker(*args):return m.docker(list(args))
def selected(project,workdir):
    ids={}
    for line in docker('ps','-a','--no-trunc','--filter','label=com.docker.compose.project='+project,
       '--format','{{.ID}}|{{.Label "com.docker.compose.service"}}|{{.Label "com.docker.compose.project.working_dir"}}').splitlines():
        ident,svc,wd=line.split('|')
        if svc not in SERVICES or wd!=str(workdir) or not re.fullmatch('[a-f0-9]{64}',ident) or svc in ids:
            raise ValueError('ambiguous project identity')
        ids[svc]=ident
    if set(ids)!=set(SERVICES):raise ValueError('project service inventory mismatch')
    return ids
def uint(n):
    if type(n)!=int or n<0:raise ValueError('bad counter')
    return n
def interface(name):
    for line in Path('/proc/net/dev').read_text().splitlines()[2:]:
        n,_,data=line.partition(':')
        if n.strip()==name:
            fields=data.split()
            return {'rx_bytes':int(fields[0]),'tx_bytes':int(fields[8])}
    raise ValueError('selected external interface missing')
def collect(project,wd,iface,db_port):
    old=m.cpu_ticks()
    ids=selected(project,wd)
    # Container recreation is measured separately; project labels and directory are revalidated on each sample.
    missing=[];status={};components={}
    for svc,cid in ids.items():
        try:
            s=docker('inspect','--format','{{.State.Status}}|{{.RestartCount}}|{{.State.OOMKilled}}|{{.State.ExitCode}}|{{.State.StartedAt}}',cid).strip().split('|')
            if len(s)!=5 or s[0] not in ('created','running','paused','restarting','removing','exited','dead') or s[2] not in ('true','false'):raise ValueError()
            status[svc]={'container_id':cid,'status':s[0],'restart_count':int(s[1]),'oom_killed':s[2]=='true','exit_code':int(s[3]),'started_at':s[4]}
            if s[0]!='running':missing.append(svc+'_not_running')
        except (OSError,ValueError,sp.SubprocessError):missing.append(svc+'_inspect')
    running={v:k for k,v in ids.items() if status.get(k,{}).get('status')=='running'}
    if running:
        try:
            for ln in docker('stats','--no-stream','--no-trunc','--format','{{json .}}',*running).splitlines():
                x=json.loads(ln);svc=running.get(x.get('ID'))
                if svc:components[svc]={'cpu_percent_one_core':m.pct(x.get('CPUPerc','')),'ram_bytes_used_and_limit':m.pair(x.get('MemUsage','')),'mem_pct':m.pct(x.get('MemPerc',''))}
            if len(components)!=len(running):missing.append('docker_stats_partial')
        except (OSError,ValueError,sp.SubprocessError):missing.append('docker_stats')
    app=sfu=media=admission=None
    for label,parse in [('app',m.app_stats),('sfu',m.sfu_stats),('media',json.loads)]:
        try:
            if status.get('app',{}).get('status')!='running':raise ValueError()
            code=MEDIA_JS if label=='media' else m.JS
            v=parse(docker('exec',ids['app'],'node','-e',code,*([] if label=='media' else [label])))
            if not v:raise ValueError()
            if label=='media':
                names=('rooms','participants','camera_tracks','screen_tracks','screen_audio_tracks','rooms_with_camera','rooms_with_screen')
                if set(v)!=set(names):raise ValueError()
                media={k:uint(v[k]) for k in names}
            elif label=='app':app=v
            else:sfu=v
        except (OSError,ValueError,KeyError,sp.SubprocessError):missing.append(label+'_private_metrics')
    try:
        # Count only seats consumed by the new verified cohort. Existing users are excluded by schema009.
        q="""SELECT seat_limit,admitted,exhausted,
          (SELECT count(*) FROM voice_calls WHERE NOT closed AND data->>'status'='active' AND COALESCE(NULLIF(data->>'mode',''),'voice')='voice'),
          (SELECT count(*) FROM voice_calls WHERE NOT closed AND data->>'status'='active' AND data->>'mode'='video')
          FROM public.public_beta_seats WHERE singleton;"""
        raw=docker('exec',ids['db'],'psql','-p',str(db_port),'-XAt','--set=ON_ERROR_STOP=1','-U','postgres','-d','dialog','-c',q).strip().split('|')
        if len(raw)!=5 or raw[2] not in ('t','f'):raise ValueError()
        admission={'seat_limit':uint(int(raw[0])),'admitted':uint(int(raw[1])),'exhausted':raw[2]=='t','active_voice_mode_calls':uint(int(raw[3])),'active_video_mode_calls':uint(int(raw[4]))}
    except (OSError,ValueError,sp.SubprocessError):missing.append('beta_admission_and_call_modes')
    host=m.host_stats(wd,old)
    # m.host_stats non-lo totals include bridges: omit them; use explicit NIC.
    host.pop('non_lo_rx_total',None);host.pop('non_lo_tx_total',None)
    try:net=interface(iface)
    except (OSError,ValueError):net=None;missing.append('uplink')
    return {'format':1,'utc':utc(),'status':'PARTIAL' if missing else 'OK','host':host,
            'external_interface':iface,'external_bytes_total':net,'services':components,
            'container_state':status,'app':app,'livekit':sfu,'media':media,'admission':admission,
            'pressure_flags':m.pressure(host,components),'unavailable':missing}
def summarize(rows,seconds):
    def stats(values):
        v=[x for x in values if isinstance(x,(int,float)) and not isinstance(x,bool) and math.isfinite(x)]
        return {'n':len(v),'average':round(statistics.fmean(v),2),'peak':max(v),'min':min(v)} if v else None
    def field(section,key):return [(r.get(section) or {}).get(key) for r in rows]
    valid=[r for r in rows if r.get('format')==1 and r.get('utc') and r.get('host')]
    if not valid:return {'status':'NO_SAMPLES'}
    a=[r for r in valid if r.get('app')]
    elapsed=max(0,(dt.datetime.fromisoformat(valid[-1]['utc'])-dt.datetime.fromisoformat(valid[0]['utc'])).total_seconds())
    counts={'registered_first':a[0]['app']['registered'] if a else None,'registered_last':a[-1]['app']['registered'] if a else None}
    # Absolute counts alone are not new-account evidence: subtract explicit baseline only.
    counts['registered_delta']=counts['registered_last']-counts['registered_first'] if a else None
    admissions=[r['admission'] for r in valid if r.get('admission')]
    counts['new_verified_admitted_first']=admissions[0]['admitted'] if admissions else None
    counts['new_verified_admitted_last']=admissions[-1]['admitted'] if admissions else None
    counts['seat_limit_final']=admissions[-1]['seat_limit'] if admissions else None
    counts['active_voice_mode_peak']=max((x['active_voice_mode_calls'] for x in admissions),default=None)
    counts['active_video_mode_peak']=max((x['active_video_mode_calls'] for x in admissions),default=None)
    counts['online_peak']=max((x['app']['online_unique_app_ws'] for x in a),default=None)
    counts['active_calls_peak']=max((x['app']['active_dm_calls']+x['app']['active_group_calls'] for x in a),default=None)
    totals={k:0 for k in ('rx_bytes','tx_bytes')}
    hist=[0]*9; http=[0]*5; resets=0; edges=0; gaps=0
    restarts={s:0 for s in SERVICES};recreations={s:0 for s in SERVICES};oom={s:0 for s in SERVICES}
    last=None
    for r in valid:
        if last:
            gap=(dt.datetime.fromisoformat(r['utc'])-dt.datetime.fromisoformat(last['utc'])).total_seconds()
            if gap>seconds*2.5:gaps+=1
            old,new=last.get('external_bytes_total'),r.get('external_bytes_total')
            if old and new and last.get('external_interface')==r.get('external_interface'):
                if all(new[k]>=old[k] for k in totals):
                    for k in totals:totals[k]+=new[k]-old[k]
                else:resets+=1
            for s in SERVICES:
                x,y=last.get('container_state',{}).get(s),r.get('container_state',{}).get(s)
                if x and y:
                    if x['container_id']!=y['container_id']:recreations[s]+=1
                    elif y['restart_count']>=x['restart_count']:restarts[s]+=y['restart_count']-x['restart_count']
                    if y['oom_killed'] and not (x['oom_killed'] and x['container_id']==y['container_id']):oom[s]+=1
            x,y=last.get('app'),r.get('app')
            xs,ys=last.get('container_state',{}).get('app',{}),r.get('container_state',{}).get('app',{})
            if x and y and xs.get('container_id')==ys.get('container_id') and xs.get('started_at')==ys.get('started_at'):
                d1=[b-a for a,b in zip(x['http_classes_1xx_through_5xx_total'],y['http_classes_1xx_through_5xx_total'])]
                d2=[b-a for a,b in zip(x['http_duration_counts_nonoverlapping'],y['http_duration_counts_nonoverlapping'])]
                if min(d1+d2)>=0:
                    http=[a+b for a,b in zip(http,d1)];hist=[a+b for a,b in zip(hist,d2)];edges+=1
                else:resets+=1
            elif x and y:resets+=1
        else:
            for s,v in r.get('container_state',{}).items():
                if v['oom_killed']:oom[s]+=1
        last=r
    p95=None
    if sum(hist):
        n=math.ceil(.95*sum(hist));running=0;bound=a[-1]['app']['http_duration_bounds_ms']
        for i,k in enumerate(hist):
            running+=k
            if running>=n:p95=bound[i] if i<len(bound) else '>3000';break
    return {'status':'PARTIAL' if elapsed<72*3600-seconds*2 or len(valid)!=len(rows) or any(r['status']!='OK' for r in valid) or gaps else '72H_SAMPLED',
            'sample_count':len(valid),'observed_seconds':round(elapsed),'gap_count':gaps,
            'users_and_calls':counts,
            'host_cpu_percent':stats(field('host','cpu_busy_percent')),
            'host_ram_available_bytes':stats(field('host','ram_available_bytes')),
            'host_disk_available_bytes':stats(field('host','slot_available_bytes')),
            'external_rx_tx_observed_deltas':totals,'counter_resets':resets,
            'camera_tracks':stats(field('media','camera_tracks')),'camera_rooms':stats(field('media','rooms_with_camera')),
            'screen_tracks':stats(field('media','screen_tracks')),'screen_rooms':stats(field('media','rooms_with_screen')),
            'http_1xx_to_5xx_observed_delta':http,'http_histogram_observed_delta':hist,'http_p95_upper_bound_ms':p95,'http_valid_intervals':edges,
            'container_restart_observed_deltas':restarts,'container_recreations':recreations,'oom_flags_observed':oom,
            'pressure_flag_samples':sum(bool(r.get('pressure_flags')) for r in valid),
            'component_cpu_ram':{s:{'cpu':stats([(r.get('services',{}).get(s) or {}).get('cpu_percent_one_core') for r in valid]),'ram':stats([((r.get('services',{}).get(s) or {}).get('ram_bytes_used_and_limit') or [None])[0] for r in valid])} for s in SERVICES},
            'sampled_peaks_not_continuous_maxima':True}
def main():
    p=argparse.ArgumentParser(description=__doc__);sub=p.add_subparsers(dest='cmd',required=True)
    c=sub.add_parser('collect');c.add_argument('--project',required=True);c.add_argument('--workdir',type=Path,required=True);c.add_argument('--interface',required=True)
    c.add_argument('--db-port',type=int,required=True);c.add_argument('--interval',type=int,default=60);c.add_argument('--seconds',type=int,default=72*3600);c.add_argument('--output',type=Path,required=True)
    r=sub.add_parser('report');r.add_argument('input',type=Path);r.add_argument('--interval',type=int,default=60)
    a=p.parse_args()
    if a.cmd=='report':
        if not 30<=a.interval<=300:p.error('interval 30..300')
        rows=[]
        with a.input.open() as f:
            for ln in f:
                try:rows.append(json.loads(ln))
                except ValueError:rows.append({})
        print(json.dumps(summarize(rows,a.interval),indent=2,ensure_ascii=False,allow_nan=False));return
    if not 1<=a.db_port<=65535 or not 30<=a.interval<=300 or not a.interval<=a.seconds<=72*3600:p.error('bounded interval/duration')
    if not re.fullmatch(r'dialog[0-9a-z_-]{1,63}',a.project):p.error('explicit DIALOG compose project required')
    if not re.fullmatch(r'[A-Za-z0-9_.-]{1,15}',a.interface) or a.interface=='lo':p.error('explicit external interface required')
    wd=a.workdir.resolve(strict=True);selected(a.project,wd);interface(a.interface)
    start=time.monotonic();i=0
    # Exclusive new file; 0600; no overwrite, no indefinite polling.
    fd=os.open(a.output,os.O_WRONLY|os.O_CREAT|os.O_EXCL|os.O_NOFOLLOW,0o600)
    with os.fdopen(fd,'w') as f:
        while time.monotonic()-start<=a.seconds+1:
            try:row=collect(a.project,wd,a.interface,a.db_port)
            except (OSError,ValueError,KeyError,sp.SubprocessError):row={'format':1,'utc':utc(),'status':'PARTIAL','unavailable':['project_or_host_sample']}
            f.write(json.dumps(row,allow_nan=False)+'\n');f.flush()
            i+=1;deadline=start+i*a.interval
            if deadline>start+a.seconds:break
            time.sleep(max(0,deadline-time.monotonic()))
if __name__=='__main__':main()
