import React,{createContext,useContext,useEffect,useState} from 'react';
import {api,clock,Icon} from './main';
import {Glyph} from './call-elements';

export type Mode='voice'|'video';
export type Call={
 id:number;kind:'dm'|'group';targetId:number;title:string;callerId:number;createdAt:string;
 startedAt:string|null;endedAt:string|null;status:string;state:string;
 participants:{id:number;name:string;username:string;state:string;avatar?:string}[];canCall:boolean;
 mode?:Mode;acceptedAt?:string|null;durationSeconds?:number|null;canInvite?:boolean;
 inviterId?:number;inviteOnly?:boolean;groupContextId?:number
};
export const terminal=(c:Call)=>c.status!=='ringing'&&c.status!=='active';
export const waiting=(c:Call)=>!terminal(c)&&!c.startedAt;
export const callCtx=createContext({
 calls:[] as Call[],start:(_kind:Call['kind'],_id:number,_mode:Mode='voice')=>{},join:(_c:Call)=>{},
 echoBusy:false
});
export const label:Record<string,string>={ringing:'Вызов',active:'Разговор',ended:'Завершён',busy:'Абонент занят',missed:'Пропущен',cancelled:'Отменён',declined:'Отклонён'};
export function statusOf(c:Call){
 if(c.kind==='group'&&c.state==='declined')return 'declined';
 if(c.kind==='group'&&c.state==='missed'&&c.status==='ended')return 'missed';
 return waiting(c)?'ringing':c.status;
}
export function callDuration(c:Call){
 const seconds=c.durationSeconds;
 if(typeof seconds!=='number'||!Number.isFinite(seconds)||seconds<0||statusOf(c)!=='ended')return '';
 return (seconds>=60?Math.floor(seconds/60)+' мин ':'')+Math.floor(seconds%60)+' сек';
}
export function ContactCall({id,close,disabled=false}:{id:number;close?:()=>void;disabled?:boolean}){
 const c=useContext(callCtx);
 const current=c.calls.find(x=>!terminal(x)&&x.state==='joined');
 const existing=c.calls.find(x=>!terminal(x)&&x.kind==='dm'&&x.targetId===id&&(x.state==='joined'||x.state==='invited'));
 const busy=!!current&&current.id!==existing?.id;
 const text=existing?.state==='invited'?'Принять без камеры':existing?'Открыть звонок':'Позвонить';
 return <button type="button" className="contact-call" data-testid={close?'profile-call':'contact-call'}
  title={busy?'Сначала завершите текущий звонок':text} disabled={disabled||busy}
  onClick={()=>{close?.();existing?c.join(existing):c.start('dm',id)}}><Icon k="Звонки"/>{text}</button>;
}
export function ThreadCall({kind,id}:{kind:Call['kind'];id:number}){
 const c=useContext(callCtx);
 const active=c.calls.find(x=>x.kind===kind&&x.targetId===id&&!terminal(x)&&x.state!=='declined');
 const busy=c.calls.some(x=>x.state==='joined'&&!terminal(x)&&x.id!==active?.id);
 const action=active?(active.state==='joined'?'Открыть звонок':'Присоединиться без камеры'):'Позвонить';
 return <div className="thread-call-actions">
  {!active&&<button type="button" className="thread-call" title="Видеозвонок / Video call" data-testid="call-video-start"
   aria-label="Видеозвонок" disabled={busy} onClick={()=>c.start(kind,id,'video')}><Glyph name="camera"/></button>}
  <button type="button" className="thread-call" title={action+' / '+(active?'Open call':'Voice call')} data-testid="call-start"
   aria-label={action} disabled={busy} onClick={()=>active?c.join(active):c.start(kind,id)}><Icon k="Звонки"/></button>
 </div>;
}

export type CallEvent={call:Call;phase:string;createdAt:string};
function events(c:Call):CallEvent[]{
 const result:CallEvent[]=[];
 const add=(phase:string,at?:string|null)=>{
  if(at&&Number.isFinite(Date.parse(at)))result.push({call:c,phase,createdAt:at});
 };
 // R3 group.startedAt represented creation, not acceptance. Never infer a historical
 // answer or duration from it. The API supplies acceptedAt only when verifiable.
 const answered=c.acceptedAt||(c.kind==='dm'?c.startedAt:null),phase=statusOf(c);
 if(answered&&!['missed','declined','busy','cancelled'].includes(phase))add('accepted',answered);
 if(terminal(c))add(phase,c.endedAt);
 else if(!answered&&phase==='ringing')add('ringing',c.createdAt);
 return result;
}
export function useCallHistory(kind:Call['kind'],id:number){
 const {calls}=useContext(callCtx);
 const [stored,Set]=useState<Call[]>([]),[unavailable,ErrorState]=useState(false);
 const [pageState,Pages]=useState({key:'',count:1}),[earlier,More]=useState(false);
 const key=kind+':'+id,pages=pageState.key===key?pageState.count:1;
 const current=calls.filter(c=>c.kind===kind&&c.targetId===id);
 const revision=current.map(c=>[c.id,c.status,c.state,c.startedAt,c.endedAt,c.canCall].join(':')).join('|');
 useEffect(()=>{
  let alive=true;
  const load=async()=>{
   let before=0,more=false;
   const byId=new Map<number,Call>();
   for(let page=0;page<pages;page++){
    const data=await api<{calls:Call[]}>('calls/history?kind='+kind+'&targetId='+id+(before?'&before='+before:''));
    if(!alive)return;
    const items=data.calls||[];
    for(const c of items)if(c.kind===kind&&c.targetId===id)byId.set(c.id,c);
    const cursor=items.at(-1)?.id;
    more=items.length>=100&&!!cursor&&(!before||cursor<before);
    if(!more)break;
    before=cursor!;
   }
   Set([...byId.values()]);More(more);ErrorState(false);
  };
  void load().catch(()=>{if(alive){Set([]);More(false);ErrorState(true)}});
  return()=>{alive=false};
 },[kind,id,revision,pages]);
 // The history endpoint returns closed intervals. Add only the current authorized
 // live interval, and use a Map to survive multiple notifications for the same call.
 const timeline=React.useMemo(()=>{
  const byId=new Map(stored.filter(c=>c.kind===kind&&c.targetId===id).map(c=>[c.id,c]));
  for(const c of current)if(!terminal(c)&&c.state==='joined')byId.set(c.id,c);
  return [...byId.values()].flatMap(events);
 },[kind,id,stored,revision]);
 return {timeline,unavailable,earlier,loadEarlier:()=>{More(false);Pages({key,count:pages+1})}};
}
export function CallRow({entry,self}:{entry:CallEvent;self:number}){
 const {call:c,phase,createdAt}=entry,{start,calls}=useContext(callCtx);
 const outgoing=c.callerId===self,group=c.kind==='group',video=c.mode==='video';
 const name=group?(video?'Групповой видеозвонок':'Групповой голосовой звонок'):(video?'Видеозвонок':'Голосовой звонок');
 const direction=outgoing?'Исходящий':'Входящий';
 const captions:Record<string,string>={
  accepted:name+' принят',ended:name+' завершён',declined:name+' отклонён',cancelled:name+' отменён',
  missed:outgoing?name+' без ответа':'Пропущенный '+name.toLocaleLowerCase(),busy:name+' · Занято',
  ringing:(outgoing?'Исходящий ':'Входящий ')+name.toLocaleLowerCase()
 };
 const duration=phase==='ended'?callDuration(c):'';
 const callback=terminal(c)&&phase!=='accepted'&&c.canCall&&!calls.some(x=>!terminal(x)&&x.state==='joined');
 return <div className="eye-event" data-testid="call-event" data-call-id={c.id} data-status={phase}>
  <span className="eye-event-icon" data-missed={phase==='missed'&&!outgoing}><Glyph name={video?'camera':'Звонки'}/></span>
  <div><b>{captions[phase]||name}</b>
   <div><Glyph name={outgoing?'outgoing':'incoming'}/>{direction}{duration&&' · '+duration}
    {' · '}<time dateTime={createdAt}>{clock(createdAt)}</time></div>
  </div>
  {callback&&<button type="button" onClick={()=>start(c.kind,c.targetId,c.mode||'voice')}
   title={video?'Перезвонить с видео / Video call back':'Перезвонить / Call back'}>Перезвонить</button>}
 </div>;
}
