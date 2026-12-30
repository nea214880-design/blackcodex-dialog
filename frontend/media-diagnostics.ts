import {VOICE_MAX_BPS} from './voice-profile';
// Local, explicit opt-in. Never persist URLs, addresses, identifiers, SDP, tokens or SDK objects.
type Transport = {getConnectionState?:()=>string,getICEConnectionState?:()=>string,getStats?:()=>Promise<RTCStatsReport>|undefined};
type DiagPublication={source?:string,track?:unknown,isSubscribed?:boolean};
type DiagPeer={audioTrackPublications?:Map<string,DiagPublication>,videoTrackPublications?:Map<string,DiagPublication>};
type DiagRoom = {
 state?:string,
 localParticipant?:DiagPeer,
 remoteParticipants?:Map<string,DiagPeer>,
 engine?:{pcManager?:{publisher?:Transport,subscriber?:Transport}}
};
export const diagnosticsEnabled=new URLSearchParams(location.search).get('dialogMediaDiag')==='1';
const legalStates=new Set(['unknown','connected','connecting','disconnected','failed','reconnecting','signalReconnecting','new','checking','completed','closed','frozen','waiting','in-progress','succeeded']);
const safeState=(value:unknown)=>typeof value==='string'&&legalStates.has(value)?value:'unknown';
const safeErr=(e:unknown)=>{
 const name=e instanceof Error?e.name:'';
 return ['Error','TypeError','ConnectionError','TrackInvalidError','NotAllowedError','NotFoundError','OverconstrainedError','NotReadableError','NotSupportedError','AbortError','InvalidStateError','PublishTrackError','NegotiationError','SecurityError'].includes(name)?name:'UnknownError';
};
// Emit only fixed strings from this list, even if an SDK message also contains a URL/JWT.
const knownCauses=['could not establish pc connection','could not establish signal connection','room connection has been cancelled','Failed to fetch','Permission denied','Requested device not found','Could not start audio source','The request is not allowed by the user agent'];
const technicalCause=(e:unknown)=>e instanceof Error?knownCauses.find(text=>e.message?.includes(text)):undefined;
const httpStatus=(e:unknown)=>{
 const code=(e as {status?:unknown}|null)?.status;
 return typeof code==='number'&&Number.isInteger(code)&&code>=100&&code<=599?code:undefined;
};
export function connectionError(stage:string,e:unknown){
 if(stage==='token'){
  if(httpStatus(e)===403)return 'Доступ к звонку закрыт';
  if(httpStatus(e)===401)return 'Войдите в аккаунт заново';
  return 'Не удалось получить доступ к звонку';
 }
 if(technicalCause(e)==='could not establish pc connection')return 'Не удалось установить голосовое соединение';
 return 'Не удалось подключиться к серверу звонков';
}
const legalSignals=new Set(['sdk-missing','token-start','token-ok','token-failed','connect-start','connect-ok','connect-failed','connection-state','reconnecting','reconnected','disconnected','capture-start','capture-ok','capture-failed','audio-context-start','audio-context-running','publish-start','publish-ok','publish-failed','track-subscribed','track-unsubscribed','subscription-failed','remote-attached','play-blocked','sdk-media-error','camera-published','camera-failed','preview-failed','screen-published','screen-audio-published','screen-failed','screen-audio-failed','unpublish-failed']);
const events:{ms:number,event:string,error?:string,cause?:string,http?:number}[]=[];
export function mediaMark(event:string,error?:unknown){
 if(!diagnosticsEnabled||!legalSignals.has(event))return;
 if(events.length===96)events.shift();
 events.push({ms:Math.round(performance.now()),event,...(error===undefined?{}:{error:safeErr(error),cause:technicalCause(error),http:httpStatus(error)})});
}
const count=(n:unknown)=>typeof n==='number'&&Number.isFinite(n)&&n>=0?n:0;
const measure=(n:unknown)=>typeof n==='number'&&Number.isFinite(n)?n:null;
const pick=(v:unknown,allowed:string[])=>typeof v==='string'&&allowed.includes(v)?v:'unknown';
const yesNo=(value:unknown)=>typeof value==='boolean'?value:null;
const ms=(seconds:unknown)=>typeof seconds==='number'&&Number.isFinite(seconds)?Math.round(seconds*1e5)/100:null;
type CaptureTelemetry={sampleRate:number|null,channels:number|null,aec:boolean|null,ns:boolean|null,agc:boolean|null,
 graphRate:number|null,baseLatencyMs:number|null,outputLatencyMs:number|null,gain:number|null,requestedMaxKbps:number,
 peak:number|null,nearFullScale:number,observedSamples:number};
let capture:CaptureTelemetry|null=null;
// Called from the existing meter, never retaining sample arrays, labels or device IDs.
export function voiceMeter(track:MediaStreamTrack|null,context?:AudioContext,gain?:number,data?:Float32Array){
 if(!diagnosticsEnabled)return;
 if(!track||!context||!data){capture=null;return}
 try{
  const c=track.getSettings();
  let peak=0,near=0;
  for(let i=0;i<data.length;i++){const a=Math.abs(data[i]);peak=Math.max(a,peak);if(a>=0.995)++near}
  capture={sampleRate:measure(c.sampleRate),channels:measure(c.channelCount),aec:yesNo(c.echoCancellation),
   ns:yesNo(c.noiseSuppression),agc:yesNo(c.autoGainControl),graphRate:measure(context.sampleRate),
   baseLatencyMs:ms(context.baseLatency),outputLatencyMs:ms(context.outputLatency),
   gain:measure(gain),requestedMaxKbps:VOICE_MAX_BPS/1000,
   peak:measure(peak),nearFullScale:near,observedSamples:data.length};
 }catch{capture=null}
}
type Measure={ts:number,bytes:number};
let prev=new WeakMap<Transport,Map<string,Measure>>();
function payloadKbps(pc:Transport,r:Row,n:unknown){
 const ts=measure(r.timestamp),bytes=measure(n);
 if(typeof r.id!=='string'||ts===null||bytes===null)return null;
 const table=prev.get(pc)??new Map<string,Measure>();
 const old=table.get(r.id);
 if(old&&ts-old.ts<250)return null;
 if(table.size>=512)table.clear();
 table.set(r.id,{ts,bytes});prev.set(pc,table);
 return !old||bytes<old.bytes||ts-old.ts>5000?null:Math.round(800*(bytes-old.bytes)/(ts-old.ts))/100;
}
function streamSummary(pc:Transport,r:Row,c?:Row){
 const fmtp=typeof c?.sdpFmtpLine==='string'?c.sdpFmtpLine:'';
 const flag=(key:string)=>{const v=fmtp.match(new RegExp('(?:^|;)\\s*'+key+'=(0|1)\\s*(;|$)','i'))?.[1];return v===undefined?null:v==='1'};
 const inbound=r.type==='inbound-rtp',outbound=r.type==='outbound-rtp';
 const bytes=inbound?r.bytesReceived:outbound?r.bytesSent:null;
 return {flow:pick(r.type,['outbound-rtp','inbound-rtp','remote-inbound-rtp']),kind:pick(r.kind??r.mediaType,['audio','video']),
  codec:pick(typeof c?.mimeType==='string'?c.mimeType.toLowerCase():'',['audio/opus','audio/red','audio/pcmu','audio/pcma','video/vp8','video/vp9','video/av1','video/h264','video/h265','video/rtx','video/red']),
  rtpClock:measure(c?.clockRate),rtpChannels:measure(c?.channels),fmtpFec:flag('useinbandfec'),fmtpDtx:flag('usedtx'),fmtpStereo:flag('stereo'),
  bytes:measure(bytes),payloadKbps:payloadKbps(pc,r,bytes),targetBps:measure(r.targetBitrate),
  packets:measure(outbound?r.packetsSent:r.packetsReceived),lost:measure(r.packetsLost),jitterMs:ms(r.jitter),rttMs:ms(r.roundTripTime),
  concealed:measure(r.concealedSamples),samples:measure(r.totalSamplesReceived),fecReceived:measure(r.fecPacketsReceived),
  jitterBufferDelay:measure(r.jitterBufferDelay),jitterBufferEmitted:measure(r.jitterBufferEmittedCount),
  width:measure(r.frameWidth),height:measure(r.frameHeight),fps:measure(r.framesPerSecond),
  decoded:measure(r.framesDecoded),encoded:measure(r.framesEncoded),dropped:measure(r.framesDropped),
  efficient:yesNo(outbound?r.powerEfficientEncoder:r.powerEfficientDecoder),qualityLimit:pick(r.qualityLimitationReason,['none','cpu','bandwidth','other'])};
}
function senderSummary(p:DiagPublication){
 const source=pick(p.source,['camera','microphone','screen_share','screen_share_audio']);
 try{
  const t=p.track as {sender?:RTCRtpSender,mediaStreamTrack?:MediaStreamTrack}|undefined;
  const settings=t?.mediaStreamTrack?.getSettings();
  const limits=t?.sender?.getParameters().encodings?.slice(0,4).map(e=>({maxBps:measure(e.maxBitrate),maxFps:measure(e.maxFramerate)}))??[];
  return {source,limits,restrictOwnAudio:yesNo((settings as MediaTrackSettings&{restrictOwnAudio?:boolean}|undefined)?.restrictOwnAudio),channels:measure(settings?.channelCount),sampleRate:measure(settings?.sampleRate),
   sourceWidth:measure(settings?.width),sourceHeight:measure(settings?.height),sourceFps:measure(settings?.frameRate)};
 }catch{return {source,limits:[]}}
}
function addressClass(v:unknown){
 if(typeof v!=='string'||!v)return 'unknown';
 const ip=v.toLowerCase().replace(/^::ffff:/,'');
 if(ip.endsWith('.local'))return 'mdns';
 if(ip==='::1'||ip.startsWith('127.'))return 'loopback';
 if(/^(10\.|192\.168\.|172\.(1[6-9]|2\d|3[01])\.|f[cd][0-9a-f]{2}:)/.test(ip))return 'private';
 if(/^(169\.254\.|fe[89ab][0-9a-f]:)/.test(ip))return 'link-local';
 if(ip==='0.0.0.0'||ip==='::')return 'unknown';
 return 'other';
}
type Row=Record<string,unknown>;
function candidate(r?:Row){
 return r?{protocol:pick(r.protocol,['udp','tcp']),type:pick(r.candidateType,['host','srflx','prflx','relay']),
  addressClass:addressClass(r.address??r.ip),tcpType:pick(r.tcpType,['active','passive','so']),
  relayProtocol:pick(r.relayProtocol,['tcp','udp','tls'])}:null;
}
type Path={ice:string,dtls:string,srtpProfileReported:boolean,dtlsCipherReported:boolean,selected:{state:string,local:ReturnType<typeof candidate>,remote:ReturnType<typeof candidate>}|null};
async function stats(pc?:Transport){
 if(!pc)return null;
 const result={ice:'unknown',connection:'unknown',packetsSent:0,packetsReceived:0,bytesSent:0,bytesReceived:0,available:false,
  local:[] as ReturnType<typeof candidate>[],remote:[] as ReturnType<typeof candidate>[],transports:[] as Path[],
  checks:[] as {state:string,requestsSent:number|null,responsesReceived:number|null,local:ReturnType<typeof candidate>,remote:ReturnType<typeof candidate>}[],
  streams:[] as ReturnType<typeof streamSummary>[],
  received:[] as {samples:number|null,energy:number|null,concealed:number|null,lost:number|null}[]};
 try{
  result.ice=safeState(pc.getICEConnectionState?.());result.connection=safeState(pc.getConnectionState?.());
  const report=await pc.getStats?.();
  if(!report)return result;
  result.available=true;
  const row=(id:unknown):Row|undefined=>typeof id==='string'?report.get(id):undefined;
  report.forEach(r=>{
   if(r.type==='local-candidate'&&result.local.length<16)result.local.push(candidate(r));
   if(r.type==='remote-candidate'&&result.remote.length<16)result.remote.push(candidate(r));
   if(r.type==='candidate-pair'&&result.checks.length<16)result.checks.push({state:safeState(r.state),
    requestsSent:measure(r.requestsSent),responsesReceived:measure(r.responsesReceived),
    local:candidate(row(r.localCandidateId)),remote:candidate(row(r.remoteCandidateId))});
   if(r.type==='transport'){
    // A succeeded or nominated pair alone does not establish that it was selected.
    const pair=row(r.selectedCandidatePairId);
    result.transports.push({ice:safeState(r.iceState),dtls:safeState(r.dtlsState),
     srtpProfileReported:!!r.srtpCipher,dtlsCipherReported:!!r.dtlsCipher,
     selected:pair?.type==='candidate-pair'?{state:safeState(pair.state),
      local:candidate(row(pair.localCandidateId)),remote:candidate(row(pair.remoteCandidateId))}:null});
   }
   if(result.streams.length<128&&['outbound-rtp','inbound-rtp','remote-inbound-rtp'].includes(r.type)){
    result.streams.push(streamSummary(pc,r,row(r.codecId)));
   }
   if(r.kind!=='audio'&&r.mediaType!=='audio')return;
   if(r.type==='outbound-rtp'){result.packetsSent+=count(r.packetsSent);result.bytesSent+=count(r.bytesSent)}
   if(r.type==='inbound-rtp'){
    result.packetsReceived+=count(r.packetsReceived);result.bytesReceived+=count(r.bytesReceived);
    result.received.push({samples:measure(r.totalSamplesReceived),energy:measure(r.totalAudioEnergy),concealed:measure(r.concealedSamples),lost:measure(r.packetsLost)});
   }
  });
 }catch{/* never expose exception or its data */}
 return result;
}
async function snapshot(r:DiagRoom|null){
 const remote=[...r?.remoteParticipants?.values()??[]],pubs=remote.flatMap(p=>[...p.audioTrackPublications?.values()??[]]);
 const manager=r?.engine?.pcManager;
 const [publisher,subscriber]=await Promise.all([stats(manager?.publisher),stats(manager?.subscriber)]);
 return {ms:Math.round(performance.now()),state:safeState(r?.state),participants:r?1+remote.length:0,
  capture,senders:[...r?.localParticipant?.audioTrackPublications?.values()??[],...r?.localParticipant?.videoTrackPublications?.values()??[]].slice(0,8).map(senderSummary),
  published:r?.localParticipant?.audioTrackPublications?.size??0,
  remotePublished:pubs.length,subscribed:pubs.filter(p=>p.isSubscribed||p.track).length,
  audioElements:[...document.querySelectorAll<HTMLAudioElement>('audio[data-dialog-remote-audio]')].map(e=>({
   testid:/^call-audio-[0-9]{1,16}$/.test(e.dataset.testid??'')?e.dataset.testid:null,
   muted:e.muted,paused:e.paused,volume:e.volume,
   liveTracks:e.srcObject instanceof MediaStream?e.srcObject.getAudioTracks().filter(t=>t.readyState==='live').length:0
  })),publisher,subscriber
 };
}
type Sample=Awaited<ReturnType<typeof snapshot>>;
const samples:Sample[]=[];
let epoch=0;
export function beginMediaAttempt(){
 if(!diagnosticsEnabled)return;
 ++epoch;events.length=0;samples.length=0;capture=null;prev=new WeakMap();
}
export function attachMediaDiagnostics(read:()=>DiagRoom|null){
 if(!diagnosticsEnabled)return ()=>{};
 const w=window as Window & {__dialogMediaDiag?:unknown};
 const entry={async snapshot(){return {...await snapshot(read()),events:events.slice()}}};
 w.__dialogMediaDiag=entry;
 // Sample while negotiating, before LiveKit tears down a failed peer connection.
 // A bounded ring avoids retaining the whole call or mixing retries and sessions.
 let pending=false;
 const timer=setInterval(async()=>{
  const r=read(),request=epoch;
  if(!r||pending||!r.engine?.pcManager)return;
  pending=true;
  try{
   const sample=await snapshot(r);
   if(request===epoch&&r===read()&&(sample.publisher?.available||sample.subscriber?.available)){
    if(samples.length===16)samples.shift();
    samples.push(sample);
   }
  }catch{/* unavailable stats must not affect media */}finally{pending=false}
 },1000);
 return ()=>{clearInterval(timer);beginMediaAttempt();if(w.__dialogMediaDiag===entry)delete w.__dialogMediaDiag};
}
export function mediaReportText(){
 if(!diagnosticsEnabled)return '';
 // The QA API above retains its original numeric test IDs. Never export those to a support file.
 const report={version:'0.4',events,samples:samples.map(({audioElements,...rest})=>({
  ...rest,audioElements:audioElements.map(({liveTracks,muted,paused,volume})=>({liveTracks,muted,paused,volume}))
 }))};
 return JSON.stringify(report,null,2);
}
export function downloadMediaReport(){
 if(!diagnosticsEnabled)return;
 const href=URL.createObjectURL(new Blob([mediaReportText()],{type:'application/json'}));
 const a=document.createElement('a');a.href=href;a.download='DIALOG-04-media-'+Date.now()+'.json';
 a.click();setTimeout(()=>URL.revokeObjectURL(href),1000);
}

