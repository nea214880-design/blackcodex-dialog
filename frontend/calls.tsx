/// <reference types="vite/client" />
import React,{useCallback,useContext,useMemo,useEffect,useRef,useState} from 'react';
import {createPortal} from 'react-dom';
import {api,reason,type U} from './main';
import './calls.css';
import {voiceMeter,attachMediaDiagnostics,beginMediaAttempt,connectionError,diagnosticsEnabled,downloadMediaReport,mediaMark,mediaReportText} from './media-diagnostics';
import {Incoming,Glyph} from './call-elements';
import {CallStage,Devices,type Pref} from './call-stage';
import {useEyeMedia} from './eye-media';
import {voicePublishOptions} from './voice-profile';
import {label,callCtx,waiting,terminal,callDuration,statusOf,type Call,type Mode} from './call-events';
import {EchoCheck} from './eye-echo';
import {microphoneLevel} from './wave-level';
import {useDesktopCall} from './desktop-bridge';
export {ContactCall} from './call-events';
export function SoundCheck({id}:{id:number}){
 const {echoBusy}=useContext(callCtx);
 return <EchoCheck active={echoBusy} userId={id}/>;
}
type Track={source?:string;attach:()=>HTMLMediaElement;detach:()=>HTMLElement[];mediaStreamTrack:MediaStreamTrack;setVolume:(v:number)=>void};
type Participant={identity:string;audioTrackPublications:Map<string,{track?:Track;source?:string}>;audioLevel:number;isSpeaking:boolean;isMicrophoneEnabled:boolean};
type Room={on:(ev:string,cb:(...args:any[])=>void)=>Room;connect:(url:string,jwt:string,options?:{rtcConfig:RTCConfiguration})=>Promise<void>;disconnect:()=>Promise<void>;startAudio:()=>Promise<void>;localParticipant:Participant & {setMicrophoneEnabled:(on:boolean,opts?:object)=>Promise<unknown>;publishTrack:(track:MediaStreamTrack,opts:object)=>Promise<unknown>;unpublishTrack:(track:MediaStreamTrack)=>Promise<unknown>};remoteParticipants:Map<string,Participant>;switchActiveDevice:(kind:string,id:string)=>Promise<boolean>};
const sdk=()=> (window as Window & {LivekitClient?:{Room:new(o:object)=>Room;Track:{Source:{Microphone:string}}}}).LivekitClient;
// External artifact only: accept ICE from our HTTPS origin's WSS signaling.
// Local builds (and localhost even in the external artifact) keep the accepted empty list.
function sameOriginExternalSignal(value:string):boolean{
 const page=window.location;
 if(page.protocol!=='https:' || /(?:^|\.)localhost\.?$|^127(?:\.\d{1,3}){3}$|^\[::1\]$/i.test(page.hostname))return false;
 try{const signal=new URL(value);return signal.protocol==='wss:' && signal.host===page.host && !signal.username && !signal.password}
 catch{return false}
}
const defaults:Pref={mic:'',output:'',gain:100,vol:100,echo:true,noise:true,agc:true,peers:{}};
const hh=(secs:number)=>[Math.floor(secs/60),secs%60].map(n=>String(n).padStart(2,'0')).join(':');
const acOpts=(p:Pref)=>({deviceId:p.mic?{exact:p.mic}:undefined,echoCancellation:p.echo,noiseSuppression:p.noise,autoGainControl:p.agc});
const outputSupported=typeof (HTMLMediaElement.prototype as any).setSinkId==='function';
// Keep the fallback out of the call layout. No clipboard access without a user click.
function CopyDiagnostics(){
 const dialog=useRef<HTMLDialogElement>(null),field=useRef<HTMLTextAreaElement>(null);
 const [copied,Copied]=useState(false);
 useEffect(()=>{if(copied){const timer=setTimeout(()=>Copied(false),2200);return()=>clearTimeout(timer)}},[copied]);
 async function copy(){
  const text=mediaReportText();
  try{await navigator.clipboard.writeText(text);Copied(true)}
  catch{
   if(!dialog.current||!field.current)return;
   field.current.value=text;dialog.current.showModal();field.current.focus();field.current.select();
  }
 }
 return <><button type="button" className="call-copy" data-testid="call-copy" title={copied?'Скопировано':'Копировать отчёт'} aria-label="Копировать отчёт" onClick={()=>void copy()}><Glyph name="copy"/>
  <span aria-live="polite">{copied?'Скопировано':'Копировать отчёт'}</span>
 </button>{createPortal(<dialog className="call-copy-dialog" aria-label="Диагностика звонка" ref={dialog} onClose={()=>{if(field.current)field.current.value=''}}>
   <p>Нажмите Ctrl+C, чтобы скопировать отчёт.</p>
   <textarea aria-label="Диагностика звонка" readOnly ref={field}/>
   <button type="button" onClick={()=>dialog.current?.close()}>Закрыть</button>
 </dialog>,document.body)}</>;
}
type LayerProps={
 me:U;friends:U[];children:React.ReactNode;history:boolean;settings:boolean;online:boolean;
 slot:HTMLElement|null;stageSlot:HTMLElement|null;selection:string;
 openThread:(c:Call)=>void;incomingCall:()=>void;
 unreadFor?:(kind:Call['kind'],targetId:number)=>number;
 unreadTotal?:number;
 onChatObscuredChange?:(obscured:boolean)=>void
};
export function CallsLayer({me,friends,children,history,settings,online,slot,stageSlot,selection,openThread,incomingCall,unreadFor,unreadTotal=0,onChatObscuredChange}:LayerProps){
 const [calls,C]=useState<Call[]>([]),[err,E]=useState(''),[full,F]=useState(true),[mic,M]=useState(true),[sound,S]=useState(true),[media,V]=useState(''),[connectedId,Connected]=useState(0),[retry,Retry]=useState(0),[living,L]=useState<string[]>([]),[speakers,T]=useState<string[]>([]),[mutes,Umut]=useState<string[]>([]),[now,N]=useState(Date.now()),[devices,D]=useState<MediaDeviceInfo[]>([]),[peak,P]=useState(0),[probe,Probe]=useState(false),[autoplay,A]=useState(false),[ringReady,RingReady]=useState(false),[remoteLevel,RemoteLevel]=useState(0);
 const key='dialog.sound.v1.'+me.id,[prefs,Prefs]=useState<Pref>(()=>{try{const saved=JSON.parse(localStorage.getItem(key)||'{}');delete saved.bitrate;return {...defaults,...saved}}catch{return defaults}});
 const pref=useRef(prefs),audible=useRef(sound),micOn=useRef(mic);pref.current=prefs;audible.current=sound;micOn.current=mic;
 const waveLocal=useRef(0),waveIds=useRef<string[]>([]),waveEnabled=useRef(false);
 useEffect(()=>{const b=window.dialogDesktop;if(!b?.overlayLevels)return;let live=true,changed=false;
  const off=b.onPrefs?.(p=>{changed=true;waveEnabled.current=p.overlay===true});
  void b.getPrefs?.().then(p=>{if(live&&!changed)waveEnabled.current=p.overlay===true}).catch(()=>{});
  return()=>{live=false;waveEnabled.current=false;off?.()};
 },[]);
 const room=useRef<Room|null>(null), audio=useRef(new Map<Track,{el:HTMLMediaElement,id:string}>()), lock=useRef(false), seq=useRef(0), audioCtx=useRef<AudioContext|null>(null), micGain=useRef<GainNode|null>(null), micTrack=useRef<MediaStreamTrack|null>(null), raw=useRef<MediaStreamTrack|null>(null), ring=useRef<AudioContext|null>(null);
 const joined=calls.find(c=>!terminal(c)&&c.state==='joined');
 const [openChatId,OpenChatId]=useState(0);
 const chatOpen=!!joined&&openChatId===joined.id;
 const chatObscured=!!joined&&full&&!chatOpen;
 useEffect(()=>{onChatObscuredChange?.(chatObscured)},[chatObscured,onChatObscuredChange]);
 useEffect(()=>{if(!joined)OpenChatId(0)},[joined?.id]);
 const invitations=calls.filter(c=>!terminal(c)&&c.state==='invited');
 const incoming=joined?undefined:invitations.find(c=>c.kind==='dm')||invitations[0];
 const [answering,Answering]=useState(0),[approved,Approve]=useState(()=>Number(sessionStorage.getItem('dialog.active.call')||0));
 const [cameraFor,CameraFor]=useState(0);
 const route=useRef({selection,openThread,incomingCall});route.current={selection,openThread,incomingCall};
 const prior=useRef<{id:number;key:string}|null>(null);
 const showCall=(c:Call)=>{if(c.targetId&&!c.inviteOnly)route.current.openThread(c);F(true)};
 // A promotion updates only the visible conversation. The media hook below depends
 // on the accepted call id, never on this route, the participants, or the chat key.
 useEffect(()=>{
  if(!joined){prior.current=null;return}
  const key=joined.kind+':'+joined.targetId,old=prior.current;
  if(!old||old.id!==joined.id){showCall(joined)}
  else if(old.key!==key&&route.current.selection===old.key)showCall(joined);
  prior.current={id:joined.id,key};
 },[joined?.id,joined?.kind,joined?.targetId]);
 useEffect(()=>{const reveal=()=>{if(joined){F(false);OpenChatId(joined.id)}};window.addEventListener('dialog:reveal-thread',reveal);return()=>window.removeEventListener('dialog:reveal-thread',reveal)},[joined?.id]);
 const lastSelection=useRef(selection);
 useEffect(()=>{
  const previous=lastSelection.current;lastSelection.current=selection;
  if(joined&&previous===joined.kind+':'+joined.targetId&&previous!==selection)F(false);
 },[selection]);
 useEffect(()=>{if(incoming)route.current.incomingCall()},[incoming?.id]);
 useEffect(()=>{if(joined||incoming||!settings)Probe(false)},[joined?.id,incoming?.id,settings]);
 const refresh=useCallback(async()=>{const n=++seq.current;try{const data=await api<{calls:Call[]}>('calls');if(n===seq.current)C(data.calls)}catch{}},[]);
 useEffect(()=>{void refresh();const f=()=>void refresh();window.addEventListener('dialog-calls-refresh',f);const t=window.dialogDesktop?.getVisibility?undefined:setInterval(f,3000);return()=>{window.removeEventListener('dialog-calls-refresh',f);clearInterval(t)}},[refresh,online]);
 useEffect(()=>{
  if(!joined||joined.id!==approved){sessionStorage.removeItem('dialog.active.call');return}
  sessionStorage.setItem('dialog.active.call',String(joined.id));
  const timer=setInterval(()=>api('calls/'+joined.id+'/heartbeat','POST',{}).then(refresh).catch(()=>{}),10000);
  return()=>clearInterval(timer);
 },[joined?.id,approved,refresh]);
 useEffect(()=>{if(!joined)return;N(Date.now());const t=setInterval(()=>N(Date.now()),1000);return()=>clearInterval(t)},[joined?.id]);
 useEffect(()=>{localStorage.setItem(key,JSON.stringify(prefs));if(micGain.current)micGain.current.gain.value=prefs.gain/100;for(const {el,id} of audio.current.values()){el.volume=(prefs.vol/100)*((prefs.peers[id]??100)/100);if(outputSupported)void (el as any).setSinkId(prefs.output).catch(()=>E('Не удалось выбрать устройство воспроизведения.'))}},[prefs,key]);
 useEffect(()=>{for(const {el} of audio.current.values())el.muted=!sound},[sound]);
 async function enumerate(){try{D(await navigator.mediaDevices.enumerateDevices())}catch{}}
 useEffect(()=>{void enumerate();navigator.mediaDevices?.addEventListener('devicechange',enumerate);return()=>navigator.mediaDevices?.removeEventListener('devicechange',enumerate)},[]);
 useEffect(()=>{if(!probe)return;let done=false,ctx:AudioContext|undefined,stream:MediaStream|undefined,t:number|undefined;(async()=>{try{stream=await navigator.mediaDevices.getUserMedia({audio:acOpts(pref.current)});if(done){stream.getTracks().forEach(x=>x.stop());return}ctx=new AudioContext();await ctx.resume();if(done)return;const ana=ctx.createAnalyser(),data=new Float32Array(ana.fftSize);ctx.createMediaStreamSource(stream).connect(ana);void enumerate();t=window.setInterval(()=>{ana.getFloatTimeDomainData(data);P(Math.min(1,Math.sqrt(data.reduce((s,n)=>s+n*n,0)/data.length)*(pref.current.gain/100)*3))},50)}catch{if(!done){E('Не удалось проверить микрофон.');Probe(false)}}})();return()=>{done=true;clearInterval(t);stream?.getTracks().forEach(x=>x.stop());void ctx?.close();P(0)}},[probe,prefs.mic,prefs.echo,prefs.noise,prefs.agc]);
 useEffect(()=>{
  if(window.dialogDesktop||!incoming||incoming.id===answering||!ringReady||!ring.current)return;
  const ctx=ring.current,nodes=new Set<OscillatorNode>();
  const beep=()=>{
   if(ctx.state!=='running')return;
   for(const delay of [0,.23]){
    const osc=ctx.createOscillator(),gain=ctx.createGain(),start=ctx.currentTime+delay;
    osc.frequency.value=delay?590:490;gain.gain.setValueAtTime(.09,start);gain.gain.exponentialRampToValueAtTime(.001,start+.16);
    osc.connect(gain).connect(ctx.destination);nodes.add(osc);
    osc.onended=()=>{nodes.delete(osc);osc.disconnect();gain.disconnect()};
    osc.start(start);osc.stop(start+.17);
   }
  };
  beep();const timer=setInterval(beep,2200);
  return()=>{clearInterval(timer);for(const osc of nodes){osc.disconnect();osc.stop()}nodes.clear()};
 },[incoming?.id,answering,ringReady]);
 const primeRing=useCallback(async()=>{try{ring.current||=new AudioContext();const ctx=ring.current;await ctx.resume();if(ring.current===ctx)RingReady(ctx.state==='running')}catch{RingReady(false)}},[]);
 useEffect(()=>{if(window.dialogDesktop)return;const prime=()=>void primeRing();/* Prime after native button activation, not on press: hiding the opt-in can move the answer buttons before release. Keyboard button activation also emits click. */window.addEventListener('click',prime,{once:true});return()=>{window.removeEventListener('click',prime);void ring.current?.close();ring.current=null}},[primeRing]);
 useEffect(()=>attachMediaDiagnostics(()=>room.current),[]);
 function updateParticipants(r:Room,active?:Participant[]){
  if(r!==room.current)return;
  const peers=[r.localParticipant,...r.remoteParticipants.values()];
  L([...r.remoteParticipants.keys()]);
  T((active??peers.filter(x=>x.isSpeaking)).map(x=>x.identity));
  Umut(peers.filter(x=>!x.isMicrophoneEnabled).map(x=>x.identity));
 }
 const [version,Version]=useState(0);
 // A group can be "active" while the initiator is alone. Never acquire a device,
 // request a token or connect until an actual answer AND local intent exist.
 const mediaNeeded=joined?.status==='active'&&joined.startedAt&&approved===joined.id?joined.id:0;
 const connected=!!mediaNeeded&&connectedId===mediaNeeded;
 const eye=useEyeMedia(room.current,connected,cameraFor!==0&&mediaNeeded===cameraFor,E);
 // Video consent applies only to the initial acquisition, never to a later retry.
 useEffect(()=>{if(connected&&cameraFor===mediaNeeded)CameraFor(0)},[connected,cameraFor,mediaNeeded]);
 useEffect(()=>{if(eye.previewTrack||eye.cameraOn)void enumerate()},[eye.previewTrack,eye.cameraOn]);
 useEffect(()=>{if(!mediaNeeded){V('');Connected(0);return}beginMediaAttempt();const lk=sdk();if(!lk){mediaMark('sdk-missing');V('Не удалось загрузить модуль звонков');return}let off=false;const r=new lk.Room({adaptiveStream:false});room.current=r;V('Соединение');
 const a=audio.current;
 const detach=(t:Track)=>{if(!a.has(t))return;mediaMark('track-unsubscribed');t.detach().forEach(x=>x.remove());const old=a.get(t);old?.el.remove();a.delete(t)};
 r.on('trackSubscribed',(t:Track,publication:{source?:string},p:Participant)=>{
  if(off||t.mediaStreamTrack.kind!=='audio'||a.has(t))return;
  mediaMark('track-subscribed');
  const el=t.attach(),screen=(publication?.source||t.source)==='screen_share_audio';
  if(screen)el.dataset.dialogScreenAudio=p.identity;
  else el.dataset.dialogRemoteAudio=p.identity;
  el.dataset.testid=(screen?'screen-audio-':'call-audio-')+p.identity;
  el.autoplay=true;el.muted=!audible.current;el.volume=(pref.current.vol/100)*((pref.current.peers[p.identity]??100)/100);
  if(outputSupported)void (el as any).setSinkId(pref.current.output).catch(()=>{});
  document.body.appendChild(el);a.set(t,{el,id:p.identity});mediaMark('remote-attached');
  void el.play().catch(e=>{if(!off){mediaMark('play-blocked',e);A(true)}});updateParticipants(r)
 })
 .on('connectionStateChanged',()=>mediaMark('connection-state')).on('trackSubscriptionFailed',()=>mediaMark('subscription-failed')).on('mediaDevicesError',(e:unknown)=>mediaMark('sdk-media-error',e)).on('trackUnsubscribed',detach).on('participantConnected',()=>updateParticipants(r)).on('participantDisconnected',()=>updateParticipants(r)).on('trackMuted',()=>updateParticipants(r)).on('trackUnmuted',()=>updateParticipants(r)).on('activeSpeakersChanged',(p:Participant[])=>updateParticipants(r,p)).on('reconnecting',()=>{mediaMark('reconnecting');V('Переподключение')}).on('signalReconnecting',()=>{mediaMark('reconnecting');V('Переподключение')}).on('reconnected',()=>{mediaMark('reconnected');V('Разговор');updateParticipants(r)}).on('disconnected',()=>{mediaMark('disconnected');if(!off){Connected(0);V('Соединение прервано')}});
 (async()=>{let stage='token';try{mediaMark('token-start');const x=await api<{url:string,token:string}>('calls/'+mediaNeeded+'/token','POST',{});mediaMark('token-ok');if(off)return;stage='connect';mediaMark('connect-start');await r.connect(x.url,x.token,import.meta.env.MODE==='external-turn' && sameOriginExternalSignal(x.url) ? undefined : {rtcConfig:{iceServers:[]}});mediaMark('connect-ok');if(off){await r.disconnect();return}Connected(mediaNeeded);V('Разговор');updateParticipants(r);await r.startAudio().catch(()=>A(true))}catch(e){mediaMark(stage==='token'?'token-failed':'connect-failed',e);if(!off)V(connectionError(stage,e))}})();
 return()=>{off=true;Connected(0);for(const t of a.keys())detach(t);room.current=null;void r.disconnect();L([]);T([]);Umut([]);A(false)}},[mediaNeeded,retry]);
 useEffect(()=>{if(!connected||!room.current){RemoteLevel(0);return}const r=room.current;const timer=window.setInterval(()=>{let level=0;for(const p of r.remoteParticipants.values())if(p.isMicrophoneEnabled && Number.isFinite(p.audioLevel))level=Math.max(level,p.audioLevel);RemoteLevel(Math.min(1,Math.max(0,level)));
  // Piggyback on the existing meter tick; no animation state in React, new timer, capture or processing graph.
  if(waveEnabled.current&&room.current===r&&waveIds.current.length){
   const rows=waveIds.current.flatMap(id=>{const self=id===r.localParticipant.identity,p=self?r.localParticipant:r.remoteParticipants.get(id);
    if(!p||!p.isMicrophoneEnabled||self&&!micOn.current)return [];
    return [{id,level:self?waveLocal.current:microphoneLevel(p)}]});
   if(rows.length)window.dialogDesktop?.overlayLevels?.(rows);
  }
 },150);return()=>clearInterval(timer)},[connected,mediaNeeded]);
 const [captureFailed,CaptureFailed]=useState(false);
 useEffect(()=>{
  if(!connected||!room.current)return;
  CaptureFailed(false);
  let off=false,released=false,stream:MediaStream|undefined,processed:MediaStreamTrack|undefined,
   ctx:AudioContext|undefined,meter:number|undefined;
  const r=room.current;
  const unpublish=(t:MediaStreamTrack)=>{void r.localParticipant.unpublishTrack(t).catch(()=>{})};
  const release=()=>{
   if(released)return;
   released=true;clearInterval(meter);waveLocal.current=0;P(0);
   if(processed){unpublish(processed);processed.stop()}
   stream?.getTracks().forEach(t=>t.stop());
   void ctx?.close().catch(()=>{});
   micGain.current=null;micTrack.current=null;voiceMeter(null);raw.current=null;audioCtx.current=null;
  };
  (async()=>{
   let stage='capture';
   try{
    mediaMark('capture-start');
    stream=await navigator.mediaDevices.getUserMedia({audio:acOpts(pref.current)});
    mediaMark('capture-ok');
    if(off){stream.getTracks().forEach(t=>t.stop());return}
    raw.current=stream.getAudioTracks()[0];ctx=new AudioContext();audioCtx.current=ctx;
    mediaMark('audio-context-start');await ctx.resume();
    if(off)return;
    mediaMark('audio-context-running');
    const g=ctx.createGain();g.gain.value=pref.current.gain/100;micGain.current=g;
    const dest=ctx.createMediaStreamDestination(),ana=ctx.createAnalyser(),data=new Float32Array(ana.fftSize);
    ctx.createMediaStreamSource(stream).connect(g).connect(dest);g.connect(ana);
    meter=window.setInterval(()=>{
     ana.getFloatTimeDomainData(data);
     voiceMeter(raw.current,ctx,g.gain.value,data);
     const rms=micOn.current?Math.sqrt(data.reduce((s,n)=>s+n*n,0)/data.length):0;
     waveLocal.current=rms;P(Math.min(1,rms*3));
    },100);
    processed=dest.stream.getAudioTracks()[0];micTrack.current=processed;processed.enabled=micOn.current;
    stage='publish';mediaMark('publish-start');
    await r.localParticipant.publishTrack(processed,voicePublishOptions());
    if(off){unpublish(processed);return}
    mediaMark('publish-ok');
    if(!micOn.current)void ([...r.localParticipant.audioTrackPublications.values()].find(x=>x.source==='microphone')?.track as (Track&{mute?:()=>Promise<void>})|undefined)?.mute?.().catch(()=>{});
    void enumerate();
   }catch(e){
    if(off)return;
    mediaMark(stage==='capture'?'capture-failed':'publish-failed',e);
    release();CaptureFailed(true);M(false);
    E(stage==='capture'?'Микрофон недоступен. Проверьте разрешение и выбранное устройство.':'Не удалось передать звук микрофона.');
   }
  })();
  return()=>{off=true;release()};
 },[mediaNeeded,connected,prefs.mic,prefs.echo,prefs.noise,prefs.agc,version]);
 useEffect(()=>{
  if(micTrack.current)micTrack.current.enabled=mic;
  const pubs=room.current?.localParticipant.audioTrackPublications;
  for(const pub of pubs?.values()??[]){
   if(pub.source!=='microphone')continue;
   const track=pub.track as (Track&{mute?:()=>Promise<void>;unmute?:()=>Promise<void>})|undefined;
   void (mic?track?.unmute?.():track?.mute?.())?.catch(()=>{});
  }
 },[mic]);

 useEffect(()=>{if(!mediaNeeded)return;const f=()=>{if(raw.current?.readyState==='ended'){Prefs(p=>({...p,mic:''}));Version(n=>n+1)}};navigator.mediaDevices?.addEventListener('devicechange',f);return()=>navigator.mediaDevices?.removeEventListener('devicechange',f)},[mediaNeeded,version]);

 async function act(c:Call,action:'join'|'decline'|'leave',withCamera=false){
  if(lock.current)return;
  lock.current=true;E('');
  if(action==='join'||action==='decline')Answering(c.id);
  if(action==='leave'){Approve(0);CameraFor(0)}
  try{
   await api('calls/'+c.id+'/'+action,'POST',{});
   if(action==='join'){CameraFor(withCamera&&c.mode==='video'?c.id:0);Approve(c.id);F(true)}
   await refresh();
  }catch(e){E(reason(e));await refresh()}
  finally{lock.current=false;Answering(0)}
 }
 async function start(kind:Call['kind'],targetId:number,mode:Mode='voice'){
  if(lock.current)return;lock.current=true;E('');
  try{
   const c=await api<Call>('calls','POST',{kind,targetId,mode,requestId:crypto.randomUUID()});
   if(terminal(c))E(label[c.status]||'Вызов завершён');
   else{CameraFor(mode==='video'?c.id:0);Approve(c.id);F(true)}
   await refresh();
  }catch(e){E(reason(e))}
  finally{lock.current=false}
 }
 const caller=incoming?.participants.find(x=>x.id===(incoming.inviterId||incoming.callerId));
 const waveRoster=joined&&connected&&media==='Разговор'?joined.participants.filter(p=>
    p.state==='joined'&&speakers.includes(String(p.id))&&!mutes.includes(String(p.id))&&(p.id!==me.id||mic))
    .slice(0,6).map(p=>({id:p.id,name:p.name,avatar:p.avatar})):[];
 waveIds.current=waveRoster.map(p=>String(p.id));
 const desktop=useDesktopCall({
   inCall:!!joined&&connected,
   incoming:incoming&&online?{id:incoming.id,name:caller?.name||incoming.title||'Входящий звонок',avatar:caller?.avatar,
     mode:incoming.mode==='video'?'video':'voice',group:incoming.kind==='group',inviteOnly:incoming.inviteOnly===true}:null,
   speakers:waveRoster,
   unread:unreadTotal
 },message=>{
   if(!online||!incoming||String(incoming.id)!==String(message.id))return;
   if(message.action==='accept')void act(incoming,'join',false);
   if(message.action==='decline')void act(incoming,'decline');
 },async()=>{
   if(!joined||joined.id!==approved)return;
   await api('calls/'+joined.id+'/leave','POST',{}).catch(()=>{});
 });
 function join(c:Call){if(c.state==='joined')showCall(c);else void act(c,'join')}
 function set<K extends keyof Pref>(k:K,v:Pref[K]){Prefs(p=>({...p,[k]:v}))}
 const canRetry=!!mediaNeeded&&!connected&&!!media&&media!=='Соединение'&&media!=='Переподключение';
 const elapsed=joined?.startedAt?hh(Math.max(0,Math.floor((now-Date.parse(joined.startedAt))/1000))):'';
 const config={devices,prefs,set,peak,remoteLevel,me,active:joined,eye,connected,canSelectOutput:outputSupported,
  probe,startProbe:Probe,disableProbe:!!incoming};
 const echoBusy=!!joined||!!incoming||probe;
 const context=useMemo(()=>({calls,start,join,echoBusy}),[calls,echoBusy]);
 const optional=<div className="call-optional-actions">
  <button title="Повторить подключение звука" data-available={canRetry} disabled={!canRetry} onClick={()=>{CameraFor(0);Retry(n=>n+1)}}>Повторить подключение звука</button>
  <button title="Разрешить звук" data-available={autoplay} disabled={!autoplay} onClick={()=>{void room.current?.startAudio().then(()=>A(false)).catch(e=>{mediaMark('play-blocked',e);E('Браузер заблокировал воспроизведение звука.')})}}>Разрешить звук</button>
 </div>;
 return <callCtx.Provider value={context}>
  {children}
  {err&&<div className="call-notice" role="alert">{err}<button aria-label="Закрыть" onClick={()=>E('')}><Glyph name="close"/></button></div>}
  {slot&&history&&createPortal(<section className="call-tab">
   {!calls.length&&<p>Пока нет звонков.</p>}
   {[...new Map(calls.map(c=>[c.id,c])).values()].map(c=><div key={c.id} data-call-id={c.id} className="call-history-row">
    <Glyph name={c.mode==='video'?'camera':'Звонки'}/>
    <div><strong>{c.title||'Звонок'}</strong>
     <small>{c.kind==='group'?'Групповой · ':''}{c.callerId===me.id?'Исходящий':'Входящий'} · {label[statusOf(c)]||'Звонок'} · {new Date(c.createdAt).toLocaleString('ru-RU')}{callDuration(c)&&' · '+callDuration(c)}</small>
    </div>
    {c.canCall&&!joined&&terminal(c)&&<button onClick={()=>start(c.kind,c.targetId,c.mode)}>Перезвонить</button>}
   </div>)}
  </section>,slot)}
  {slot&&settings&&createPortal(<section className="call-tab eye-preferences"><h2>Звук и устройства</h2>
   <Devices {...config} active={undefined} disableProbe={!!incoming||!!joined}/>
   <SoundCheck id={me.id}/>
  </section>,slot)}
  {incoming&&<Incoming key={incoming.id} call={incoming} ready={desktop||ringReady} prime={()=>void primeRing()}
   answer={camera=>void act(incoming,'join',camera)} reject={()=>void act(incoming,'decline')}/>}
  {joined&&stageSlot&&createPortal(<CallStage key={joined.id} config={config} call={joined} friends={friends}
   full={full} matchingThread={selection===joined.kind+':'+joined.targetId||!selection}
   chatOpen={chatOpen} canOpenChat={!joined.inviteOnly&&joined.targetId>0} unread={unreadFor?.(joined.kind,joined.targetId)??0}
   toggleChat={()=>{if(chatOpen){OpenChatId(0);return}OpenChatId(joined.id);showCall(joined)}}
   collapse={()=>F(false)} open={()=>showCall(joined)} returnToChat={()=>{OpenChatId(joined.id);showCall(joined)}} leave={()=>void act(joined,'leave')}
   mic={mic} sound={sound} toggleMic={()=>{if(!mic&&captureFailed)Version(n=>n+1);M(!mic)}} toggleSound={()=>S(!sound)}
   living={living} speakers={speakers} mutes={mutes} elapsed={elapsed} fail={E} refresh={()=>void refresh()}
   status={waiting(joined)?'Вызов':canRetry?<span data-testid="call-media-error">{media}</span>:
    approved!==joined.id&&!lock.current?'Нет подключения в этом окне':media||'Соединение'}
   diagnostic={diagnosticsEnabled&&<div className="eye-diagnostic"><button type="button" data-testid="call-diagnostics" aria-label="Скачать диагностику" title="Скачать диагностику" onClick={downloadMediaReport}><Glyph name="download"/><span>Скачать диагностику</span></button>
     <CopyDiagnostics key={joined.id}/></div>} optional={optional}/>,stageSlot)}
 </callCtx.Provider>;
}
