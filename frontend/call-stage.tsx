import React,{useEffect,useRef,useState} from 'react';
import {Glyph,MediaTile,Round,ToolPanel,InvitePicker,ScreenFeed} from './call-elements';
import {SCREEN_PROFILES,type useEyeMedia} from './eye-media';
import {waiting,type Call} from './call-events';
import type {U} from './main';

export type Pref={mic:string;output:string;gain:number;vol:number;echo:boolean;noise:boolean;agc:boolean;peers:Record<string,number>};
type Eye=ReturnType<typeof useEyeMedia>;
type Config={
 devices:MediaDeviceInfo[];prefs:Pref;set:<K extends keyof Pref>(k:K,v:Pref[K])=>void;
 peak:number;remoteLevel:number;me:U;active?:Call;eye:Eye;connected:boolean;canSelectOutput:boolean;
 probe:boolean;startProbe:(on:boolean)=>void;disableProbe:boolean
};
function Source({list,kind,label,test,value,change,disabled}:{
 list:MediaDeviceInfo[];kind:MediaDeviceKind;label:string;test:string;value:string;disabled?:boolean;change:(v:string)=>void
}){
 const options=list.filter(d=>d.kind===kind&&d.deviceId&&d.deviceId!=='default');
 return <label className="eye-source">{label}
  <select disabled={disabled} value={value} data-testid={test} onChange={e=>change(e.target.value)}>
   <option value="">По умолчанию</option>
   {value&&!options.some(d=>d.deviceId===value)&&<option value={value} disabled>Устройство недоступно</option>}
   {options.map((d,i)=><option key={d.deviceId} value={d.deviceId}>{d.label||label+' '+(i+1)}</option>)}
  </select>
 </label>;
}
export function Devices({devices,prefs,set,peak,remoteLevel,me,active,eye,connected,canSelectOutput,probe,startProbe,disableProbe}:Config){
 const local=eye.videos.find(v=>v.local&&v.kind==='camera')?.track??eye.previewTrack;
 const supported=navigator.mediaDevices?.getSupportedConstraints();
 return <div className="call-audio-settings">
  <Source list={devices} kind="audioinput" value={prefs.mic} label="Микрофон" test="mic-source" change={v=>set('mic',v)}/>
  {(active||probe)&&<label className="call-level">Микрофон <meter aria-label="Уровень микрофона" min={0} max={1} value={peak}/></label>}
  <label className="call-volume">Чувствительность<input type="range" min="0" max="200" value={prefs.gain} onChange={e=>set('gain',+e.target.value)}/><output>{prefs.gain}%</output></label>
  {!active&&<button type="button" disabled={disableProbe} onClick={()=>startProbe(!probe)}>{probe?'Завершить проверку':'Проверить микрофон'}</button>}
  {canSelectOutput?<Source list={devices} kind="audiooutput" value={prefs.output} label="Воспроизведение" test="speaker-source" change={v=>set('output',v)}/>:<p>Для смены динамиков используйте настройки системы.</p>}
  {active&&<label className="call-level">Входящий звук <meter aria-label="Уровень входящего звука" min={0} max={1} value={remoteLevel}/></label>}
  <label className="call-volume">Общая громкость <input type="range" min="0" max="100" value={prefs.vol} onChange={e=>set('vol',+e.target.value)}/><output>{prefs.vol}%</output></label>
  {active?.participants.filter(p=>p.id!==me.id&&p.state==='joined').map(p=>{
   const volume=prefs.peers[p.id]??100;
   return <label key={p.id} className="call-volume"><span title={p.name}>{p.name}</span>
    <input aria-label={'Громкость: '+p.name} type="range" min="0" max="100" value={volume} onChange={e=>set('peers',{...prefs.peers,[p.id]:+e.target.value})}/><output>{volume}%</output></label>
  })}
  {([['echo','Подавление эха','echoCancellation'],['noise','Шумоподавление','noiseSuppression'],['agc','Автоматическое усиление','autoGainControl']] as const)
   .filter(([, ,constraint])=>supported?.[constraint]).map(([k,l])=><label key={k}>
   <input type="checkbox" checked={prefs[k]} onChange={e=>set(k,e.target.checked)}/>{l}</label>)}
  {active&&<>
   <Source list={devices} kind="videoinput" value={eye.cameraId} label="Камера" test="camera-source" change={eye.setCameraId} disabled={eye.cameraBusy||eye.previewBusy}/>
   {!eye.cameraOn&&<button type="button" data-testid="camera-preview" disabled={!connected||eye.previewBusy||eye.cameraBusy}
     onClick={eye.togglePreview}>{eye.previewTrack?'Закрыть предпросмотр':'Предпросмотр без передачи'}</button>}
   {local&&<ScreenFeed track={local} id={String(me.id)} kind="preview" local/>}
   <p>{eye.cameraOn?'Собеседники видят вашу камеру.':eye.previewTrack?'Сейчас изображение видно только вам.':'Выбор камеры не включает передачу видео.'}</p>
  </>}
 </div>;
}

function SharePicker({eye,start}:{eye:Eye;start:()=>void}){
 return <div className="eye-share">
  <p>В следующем окне выберите экран, окно приложения или вкладку, если браузер её поддерживает.</p>
  <label className="eye-source">Разрешение и частота, до
   <select data-testid="share-quality" value={eye.profile} onChange={e=>eye.setProfile(e.target.value)}>
    {SCREEN_PROFILES.map(p=><option key={p.id} value={p.id}>{p.label}</option>)}
   </select>
  </label>
  <p>Значения могут быть ниже: они зависят от источника и компьютера.</p>
  <label><input data-testid="share-audio" type="checkbox" checked={eye.withAudio} onChange={e=>eye.setWithAudio(e.target.checked)}/> Запросить звук источника</label>
  {eye.withAudio&&<p>Отметьте передачу звука и в окне выбора. Поддерживается не везде. Если собеседник слышит себя, выключите звук показа и выберите только вкладку.</p>}
  <button type="button" className="primary" data-testid="share-start" disabled={eye.screenBusy} onClick={start}>Выбрать источник</button>
 </div>;
}

const minimum=132;
const maximum=()=>Math.max(minimum,Math.floor(Math.min(720,innerHeight*.53,innerHeight-470)));
const clamp=(height:number)=>Math.max(minimum,Math.min(maximum(),Math.round(height)));
function useResize(){
 const [height,H]=useState(()=>clamp(innerHeight*.32)),drag=useRef<{at:number;height:number;pointer:number}|null>(null);
 useEffect(()=>{const fit=()=>H(x=>clamp(x));window.addEventListener('resize',fit);return()=>window.removeEventListener('resize',fit)},[]);
 const handle=<div className="eye-resize" data-testid="call-resize" role="separator" aria-label="Высота медиазоны" aria-orientation="horizontal"
  tabIndex={0} aria-valuemin={minimum} aria-valuemax={maximum()} aria-valuenow={height}
  onPointerDown={e=>{if(e.button!==0)return;e.currentTarget.setPointerCapture(e.pointerId);drag.current={at:e.clientY,height,pointer:e.pointerId}}}
  onPointerMove={e=>{const d=drag.current;if(d&&e.pointerId===d.pointer)H(clamp(d.height+e.clientY-d.at))}}
  onLostPointerCapture={()=>{drag.current=null}}
  onKeyDown={e=>{if(!['Home','End','ArrowUp','ArrowDown'].includes(e.key))return;e.preventDefault();
   H(h=>clamp(e.key==='Home'?minimum:e.key==='End'?maximum():h+(e.key==='ArrowDown'?20:-20)))}}/>;
 return {height,handle};
}

type Tool='share'|'invite'|'devices';
type StageProps={
 config:Config;call:Call;friends:U[];full:boolean;collapse:()=>void;open:()=>void;
 matchingThread:boolean;chatOpen:boolean;canOpenChat:boolean;unread:number;toggleChat:()=>void;returnToChat:()=>void;
 leave:()=>void;toggleMic:()=>void;toggleSound:()=>void;mic:boolean;sound:boolean;
 living:string[];speakers:string[];mutes:string[];elapsed:string;status:React.ReactNode;
 diagnostic:React.ReactNode;optional:React.ReactNode;fail:(text:string)=>void;refresh:()=>void;
};
export function CallStage({config,call,friends,full,matchingThread,chatOpen,canOpenChat,unread,toggleChat,returnToChat,collapse,open,leave,mic,sound,toggleMic,toggleSound,
 living,speakers,mutes,elapsed,status,diagnostic,optional,fail,refresh}:StageProps){
 const {eye,me,connected}=config;
 const [tool,ToolTo]=useState<{name:Tool;anchor:HTMLElement}|null>(null);
 const active=useRef(eye);active.current=eye;
 const {height,handle}=useResize();
 const close=()=>{ToolTo(null);active.current.cancelPreview()};
 const toggle=(name:Tool,anchor:HTMLElement)=>{if(tool?.name==='devices')active.current.cancelPreview();ToolTo(tool?.name===name?null:{name,anchor})};
 useEffect(()=>{close()},[full,call.id]);
 useEffect(()=>()=>active.current.cancelPreview(),[]);
 useEffect(()=>{if(tool?.name==='share'&&!connected)close()},[tool?.name,connected]);
 const members=call.participants.filter(p=>p.state==='joined'||(waiting(call)&&p.state==='invited'));
 const screens=eye.videos.filter(v=>v.kind==='screen'&&members.some(p=>String(p.id)===v.id));
 const isWaiting=waiting(call),total=members.length+screens.length;
 const spotlight=screens.length===1&&members.length>=2&&members.length<=6;
 const columns=spotlight?(members.length===2?2:3):total<4?total:total===4?2:total<=6?3:4;
 const rows=Math.min(3,Math.max(1,spotlight?Math.ceil(members.length/(columns-1)):Math.ceil(total/Math.max(1,columns))));
 const mayInvite=call.canInvite===true&&!isWaiting;
 function statusFor(id:string,invited:boolean,self:boolean){
  if(invited)return 'Ждём ответа';
  if(!connected)return isWaiting?'Вызов':typeof status==='string'?status:'Нет соединения';
  if(!self&&!living.includes(id))return 'Подключение';
  if((self&&!mic)||mutes.includes(id))return 'Микрофон выключен';
  return speakers.includes(id)?'Говорит':'На связи';
 }
 const heading=call.title||(call.kind==='group'?'Групповой звонок':'Разговор');
 const voiceOnly=!eye.videos.some(v=>members.some(p=>String(p.id)===v.id));
 return <section className="call-screen" data-testid="call-workspace" data-compact={!full} data-chat-open={chatOpen} data-matching-thread={matchingThread} data-voice-only={voiceOnly} aria-label={call.mode==='video'?'Видеозвонок':'Голосовой звонок'}>
  <div className="call-card" data-kind={call.kind}>
   <div className="eye-call-title">
    <button type="button" data-testid="call-return" title="Открыть переписку звонка / Return to call" disabled={!canOpenChat} onClick={returnToChat}>
     <Glyph name={call.mode==='video'?'camera':'Звонки'}/><strong>{heading}</strong>
    </button>
    <span role="status">{status}</span><time>{elapsed}</time>
    {eye.sharing&&<span className="eye-sharing" title={'Захват: '+eye.actual+' (настройки источника, не частота у получателя)'}>
     {eye.actual||'Экран'} · {eye.shareAudio?'со звуком':'без звука'}</span>}
    {optional}{diagnostic}
    <button className="eye-fold" type="button" data-testid={full?'call-collapse':'call-expand'}
     aria-label={full?'Свернуть звонок':'Развернуть звонок'}
     title={full?'Свернуть звонок / Collapse':'Развернуть звонок / Expand'} onClick={full?collapse:open}>
     <Glyph name={full?'collapse':'expand'}/></button>
   </div>
   {full&&<div className="call-participants" data-tiles={total} data-spotlight={spotlight} style={{height,gridTemplateColumns:spotlight?'minmax(0,2fr) repeat('+(columns-1)+',minmax(0,1fr))':'repeat('+Math.max(1,columns)+', minmax(0, 1fr))',gridTemplateRows:'repeat('+rows+', minmax(0, 1fr))'}}>
    {screens.map(screen=>{
     const p=members.find(x=>String(x.id)===screen.id)!;
     return <MediaTile key={'screen-'+screen.id} person={p} local={screen.local} screen track={screen.track}
      speaking={false} status="Показ экрана" fail={fail}/>;
    })}
    {members.map(p=>{
     const id=String(p.id),self=p.id===me.id;
     const track=eye.videos.find(v=>v.kind==='camera'&&v.id===id)?.track;
     return <MediaTile key={id} person={p} local={self} track={track} speaking={speakers.includes(id)}
      muted={(self&&!mic)||mutes.includes(id)} status={statusFor(id,p.state==='invited',self)} fail={fail}/>;
    })}
   </div>}
   <div className="call-controls">
   {full&&<button type="button" className="call-chat-toggle" data-testid="call-chat-toggle" disabled={!canOpenChat}
    aria-expanded={chatOpen} aria-label={chatOpen?'Скрыть чат':'Открыть чат'+(unread>0?' · Непрочитано: '+unread:'')} onClick={toggleChat}>
    <Glyph name="Чаты"/><span>Чат</span>
    {unread>0&&<b data-testid="call-unread" aria-hidden="true">{unread>99?'99+':unread}</b>}
   </button>}
   <div className="call-actions">
    <Round icon={mic?'mic':'micOff'} test="call-mute" press={!mic} onClick={toggleMic}
     hint={mic?['Выключить микрофон','Mute microphone']:['Включить микрофон','Unmute microphone']}/>
    <Round icon={sound?'speaker':'speakerOff'} test="call-sound" press={!sound} onClick={toggleSound}
     hint={sound?['Выключить звук','Mute speakers']:['Включить звук','Unmute speakers']}/>
    <Round icon="camera" test="call-camera" press={eye.cameraOn} disabled={!connected||eye.cameraBusy}
     hint={eye.cameraOn?['Выключить камеру','Stop video']:['Включить камеру','Start video']} onClick={eye.toggleCamera}/>
    <Round icon={eye.sharing?'stop':'screen'} test="call-screen-share" press={eye.sharing} expanded={tool?.name==='share'}
     disabled={!connected||eye.screenBusy||!eye.screenSupported}
     hint={!eye.screenSupported?['Браузер не поддерживает показ экрана','Sharing unavailable']:eye.sharing?['Остановить показ','Stop sharing']:['Показать экран','Share screen']}
     onClick={e=>eye.sharing?eye.toggleScreen():toggle('share',e.currentTarget)}/>
    <Round icon="group-add" test="call-add" expanded={tool?.name==='invite'} disabled={!mayInvite}
     hint={mayInvite?['Добавить участника','Add participant']:['Приглашение недоступно','Inviting unavailable']}
     onClick={e=>toggle('invite',e.currentTarget)}/>
    <Round icon="Настройки" test="call-settings" expanded={tool?.name==='devices'} hint={['Настроить звук','Audio and video settings']}
     onClick={e=>toggle('devices',e.currentTarget)}/>
    <Round icon="hang" test="call-leave" style="call-stop" onClick={leave}
     hint={isWaiting?['Отменить вызов','Cancel call']:['Завершить звонок','End call']}/>
   </div>
   </div>
   {full&&chatOpen&&handle}
  </div>
  {tool&&<ToolPanel key={tool.name} anchor={tool.anchor} close={close}
   title={tool.name==='devices'?'Звук и камера':tool.name==='share'?'Демонстрация экрана':'Добавить в разговор'}>
   {tool.name==='devices'?<Devices {...config}/>:tool.name==='share'?<SharePicker eye={eye} start={()=>{eye.toggleScreen();close()}}/>:
    <InvitePicker friends={friends} call={call} sent={()=>{refresh();close()}}/>}
  </ToolPanel>}
 </section>;
}
