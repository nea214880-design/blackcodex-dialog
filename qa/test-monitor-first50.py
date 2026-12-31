#!/usr/bin/env python3
"""Synthetic parser/aggregation tests; no Docker/VPS access."""
from pathlib import Path
import copy, importlib.util,sys,datetime as dt
base=Path(__file__).resolve().parents[1]
sys.path.insert(0,str(base/'deploy'))
spec=importlib.util.spec_from_file_location('monitorfirst',base/'deploy/monitor-first50.py')
m=importlib.util.module_from_spec(spec);spec.loader.exec_module(m)
assert m.summarize([],60)=={'status':'NO_SAMPLES'}
ids={s:{'container_id':str(i)*64,'started_at':'start1','restart_count':0,'oom_killed':False,'status':'running'}for i,s in enumerate(m.SERVICES,1)}
def row(t,reg,online,calls,rx,tx,http,hist,admitted):
    return {'format':1,'utc':(dt.datetime(2026,1,1,tzinfo=dt.timezone.utc)+dt.timedelta(seconds=t)).isoformat(),'status':'OK',
            'host':{'cpu_busy_percent':25,'ram_available_bytes':2_000_000_000,'slot_available_bytes':30_000_000_000},
            'external_interface':'ens3','external_bytes_total':{'rx_bytes':rx,'tx_bytes':tx},
            'app':{'registered':reg,'online_unique_app_ws':online,'active_dm_calls':calls,'active_group_calls':0,'http_classes_1xx_through_5xx_total':http,
                   'http_duration_counts_nonoverlapping':hist,'http_duration_bounds_ms':[5,15,50,100,250,500,1000,3000]},
            'media':{'camera_tracks':1,'rooms_with_camera':1,'screen_tracks':2,'rooms_with_screen':1},
            'admission':{'seat_limit':50,'admitted':admitted,'exhausted':False,'active_voice_mode_calls':calls,'active_video_mode_calls':0},
            'container_state':copy.deepcopy(ids),'services':{},'pressure_flags':[]}
a=row(0,4,0,0,100,200,[0,10,0,1,0],[10,1,0,0,0,0,0,0,0],0)
b=row(60,5,3,2,130,260,[0,29,0,1,1],[10,21,0,0,0,0,0,0,0],1)
b['container_state']['db']['restart_count']=2;b['container_state']['sfu']['oom_killed']=True
r=m.summarize([a,b],60)
assert r['status']=='PARTIAL' and r['users_and_calls']['new_verified_admitted_last']==1
assert r['users_and_calls']['online_peak']==3 and r['users_and_calls']['active_calls_peak']==2
assert r['external_rx_tx_observed_deltas']=={'rx_bytes':30,'tx_bytes':60}
assert r['http_1xx_to_5xx_observed_delta']==[0,19,0,0,1]
assert r['http_p95_upper_bound_ms']==15 and r['http_valid_intervals']==1
assert r['container_restart_observed_deltas']['db']==2 and r['oom_flags_observed']['sfu']==1
c=row(2000,5,1,0,1,1,[0,1,0,0,0],[1,0,0,0,0,0,0,0,0],1)
c['container_state']['app']['started_at']='restart';c['container_state']['app']['container_id']='9'*64
r=m.summarize([a,b,c],60)
assert r['counter_resets']==2 and r['gap_count']==1 and r['container_recreations']['app']==1
assert r['external_rx_tx_observed_deltas']=={'rx_bytes':30,'tx_bytes':60}
r=m.summarize([a,{}],60);assert r['status']=='PARTIAL'
print('MONITOR_AGGREGATION_FIXTURES_PASS')
assert m.m.cpu_ticks()[0]>0
# No network or Docker; just read the current host's Linux counters.
host=m.m.host_stats(base,m.m.cpu_ticks());assert host['ram_bytes']>0 and host['slot_available_bytes']>0
print('LOCAL_PROC_FILESYSTEM_READ_PASS')

# Execute the actual aggregate wrapper with an in-process fake spawn, not Docker
# or LiveKit. Only the two exact verified runtime Node locations may dispatch.
import os,subprocess
fixture = """
const cpFixture=require('node:child_process');
cpFixture.spawnSync=(bin,args,opts)=>{
 if(bin!==process.env.DIALOG_LK_NODE || JSON.stringify(args)!=='["/runtime/lk-bridge.cjs"]')process.exit(91);
 const job=JSON.parse(opts.input);
 if(job.action!=='inspect'||job.key!=='fixture-key'||job.secret!=='fixture-secret'||opts.env.DIALOG_LK_SECRET)process.exit(92);
 return {status:0,stdout:JSON.stringify({rooms:[{participants:[{cameraTracks:1,screenTracks:2,screenAudioTracks:1}]}]})};
};
"""
wanted={'rooms':1,'participants':1,'camera_tracks':1,'screen_tracks':2,'screen_audio_tracks':1,'rooms_with_camera':1,'rooms_with_screen':1}
for binary in ('/usr/local/bin/node','/usr/bin/node','node','/tmp/node','/usr/bin/node/', '/usr/bin/../bin/node',''):
    env={'PATH':os.environ.get('PATH','/usr/bin:/bin'),'DIALOG_LK_NODE':binary,
         'DIALOG_LK_URL':'ws://127.0.0.1:7880','DIALOG_LK_BRIDGE':'/runtime/lk-bridge.cjs',
         'DIALOG_LK_KEY':'fixture-key','DIALOG_LK_SECRET':'fixture-secret'}
    result=subprocess.run(['node','-e',fixture+m.MEDIA_JS],env=env,capture_output=True,timeout=10)
    if binary in ('/usr/local/bin/node','/usr/bin/node'):
        assert result.returncode==0 and m.json.loads(result.stdout)==wanted,binary
    else:assert result.returncode==2 and not result.stdout,binary
print('MONITOR_NODE_EXACT_PATH_ALLOWLIST_PASS')
