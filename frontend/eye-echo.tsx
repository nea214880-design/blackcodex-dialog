import React,{useEffect,useRef,useState} from 'react';
import {Icon} from './main';
import './eye-echo.css';

type Phase='idle'|'requesting'|'recording'|'playing'|'done'|'error';
const maxSeconds=8;
const maxBytes=3*1024*1024;
type SoundPrefs={mic?:string;output?:string;echo?:boolean;noise?:boolean;agc?:boolean};
const formats=['audio/webm;codecs=opus','audio/ogg;codecs=opus','audio/mp4'];
export function EchoCheck({active=false,userId}:{active?:boolean;userId?:number}){
 const [open,Open]=useState(false),[phase,PhaseTo]=useState<Phase>('idle'),[remaining,Remaining]=useState(maxSeconds);
 const [clip,Clip]=useState(''),[hint,Hint]=useState('');
 const recorder=useRef<MediaRecorder>(),stream=useRef<MediaStream>(),url=useRef(''),timer=useRef<number>(),generation=useRef(0),player=useRef<HTMLAudioElement>(null);
 const activeRef=useRef(active);activeRef.current=active;
 const clearClock=()=>{window.clearInterval(timer.current);timer.current=undefined};
 const stopStream=()=>{stream.current?.getTracks().forEach(t=>t.stop());stream.current=undefined};
 const dispose=()=>{
  generation.current++;clearClock();
  if(recorder.current?.state==='recording'){recorder.current.onstop=null;recorder.current.stop()}
  recorder.current=undefined;stopStream();player.current?.pause();
  if(url.current){URL.revokeObjectURL(url.current);url.current=''}
 };
 useEffect(()=>()=>dispose(),[]);
 useEffect(()=>{if(active&&open){dispose();Clip('');PhaseTo('idle');Hint('Проверка остановлена: начался звонок.')}},[active]);
 useEffect(()=>{
  if(!clip||!player.current||!userId)return;
  try{
   const output=(JSON.parse(localStorage.getItem('dialog.sound.v1.'+userId)||'{}') as SoundPrefs).output;
   const el=player.current as HTMLAudioElement & {setSinkId?:(x:string)=>Promise<void>};
   if(output&&el.setSinkId)void el.setSinkId(output).catch(()=>Hint('Выбранный выход недоступен. Проверьте устройство воспроизведения в системе.'));
  }catch{/* never expose saved device IDs */}
 },[clip,userId]);
 function close(){dispose();Open(false);Clip('');Hint('');PhaseTo('idle')}
 function finish(){if(recorder.current?.state==='recording')recorder.current.stop()}
 async function start(){
  if(phase==='requesting'||phase==='recording')return;
  if(activeRef.current||sessionStorage.getItem('dialog.active.call')){
   Hint('Сначала завершите разговор. Проверка не вмешивается в микрофон активного звонка.');return
  }
  dispose();Clip('');Hint('');Remaining(maxSeconds);
  if(!globalThis.MediaRecorder||!navigator.mediaDevices?.getUserMedia){
   PhaseTo('error');Hint('В этом браузере запись недоступна.');return
  }
  const id=generation.current;
  PhaseTo('requesting');
  let captured:MediaStream|undefined;
  try{
   let pref:SoundPrefs={};
   if(userId)try{pref=JSON.parse(localStorage.getItem('dialog.sound.v1.'+userId)||'{}')}catch{}
   captured=await navigator.mediaDevices.getUserMedia({video:false,audio:{
    ...(typeof pref.mic==='string'&&pref.mic?{deviceId:{exact:pref.mic}}:{}),
    echoCancellation:pref.echo!==false,noiseSuppression:pref.noise!==false,autoGainControl:pref.agc!==false,
   }});
   if(id!==generation.current || activeRef.current || sessionStorage.getItem('dialog.active.call')){
    captured.getTracks().forEach(t=>t.stop());if(id===generation.current){PhaseTo('idle');Hint('Начался звонок. Проверка остановлена.')}return
   }
   stream.current=captured;
   const mime=formats.find(x=>MediaRecorder.isTypeSupported(x));
   const r=new MediaRecorder(captured,mime?{mimeType:mime}:undefined);recorder.current=r;
   let size=0,large=false;
   const bits:Blob[]=[];
   r.ondataavailable=ev=>{
    if(id!==generation.current||large||!ev.data.size)return;
    size+=ev.data.size;
    if(size>maxBytes){large=true;finish();return}
    bits.push(ev.data)
   };
   r.onerror=()=>{if(id===generation.current){dispose();PhaseTo('error');Hint('Не удалось записать тестовую фразу.')}};
   r.onstop=()=>{
    if(id!==generation.current)return;
    clearClock();stopStream();recorder.current=undefined;
    if(large||!bits.length){PhaseTo('error');Hint('Нет записи для воспроизведения. Попробуйте ещё раз.');return}
    url.current=URL.createObjectURL(new Blob(bits,{type:r.mimeType||bits[0].type}));
    Clip(url.current);PhaseTo('done');
   };
   const end=performance.now()+maxSeconds*1000;
   r.start(250);PhaseTo('recording');
   timer.current=window.setInterval(()=>{
    if(activeRef.current || sessionStorage.getItem('dialog.active.call')){
     dispose();PhaseTo('idle');Clip('');Hint('Проверка остановлена: начался звонок.');return
    }
    const seconds=Math.max(0,Math.ceil((end-performance.now())/1000));
    Remaining(seconds);if(seconds===0){clearClock();finish()}
   },125);
  }catch{
   captured?.getTracks().forEach(t=>t.stop());
   if(id===generation.current){dispose();PhaseTo('error');Hint('Не удалось открыть микрофон. Проверьте разрешение и выбранное устройство.')}
  }
 }
 return <section className="eye-echo" aria-label="Проверка звука">
  {!open?<button type="button" className="eye-echo-entry" data-testid="echo-contact" onClick={()=>Open(true)}>
   <Icon k="Звонки"/><span><strong>Проверить звук</strong><small>Локальная проверка микрофона и динамиков</small></span>
  </button>:<>
   <header><span><strong>Проверка звука</strong><small>Локальная проверка устройств</small></span><button type="button" data-testid="echo-cancel" onClick={close}>Закрыть</button></header>
   <p>Произнесите короткую фразу и прослушайте запись. Она не сохраняется и не отправляется. Эта проверка не проверяет LiveKit или сеть.</p>
   <div className="eye-echo-actions" data-testid="echo-status" data-phase={phase}>
    {phase==='recording'?<button type="button" onClick={finish}>Завершить запись</button>:<button type="button" data-testid="echo-start" disabled={phase==='requesting'||active} onClick={()=>void start()}>{phase==='requesting'?'Ожидание разрешения':clip?'Записать ещё раз':'Записать фразу'}</button>}
    {phase==='recording'&&<output aria-live="polite">Осталось: {remaining} с</output>}
    {clip&&<audio ref={player} src={clip} controls autoPlay onPlay={()=>PhaseTo('playing')} onEnded={()=>PhaseTo('done')} onPause={()=>{if(url.current)PhaseTo('done')}} aria-label="Тестовая запись"/>}
   </div>
   {hint&&<p role="status">{hint}</p>}
  </>}
 </section>
}
