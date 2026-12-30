import React,{useEffect,useLayoutEffect,useRef,useState} from 'react';
import {createPortal} from 'react-dom';
import {Av,Icon,api,reason,type U} from './main';
import type {Call} from './call-events';


const paths:Record<string,string>={
 download:'M4 16v4h16v-4M7 10l5 5 5-5m-5 5V3',copy:'M3 3h12v4M3 3v12h4M8 8h13v13H8z',
 camera:'M3 5h11a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H3a2 2 0 0 1-2-2V7a2 2 0 0 1 2-2Zm13 5 6-4v12l-6-4',
 screen:'M3 4h18a1 1 0 0 1 1 1v12a1 1 0 0 1-1 1H3a1 1 0 0 1-1-1V5a1 1 0 0 1 1-1ZM8 21h8M12 18v3M8 11l4-4 4 4m-4-4v8',
 stop:'M3 4h18a1 1 0 0 1 1 1v12a1 1 0 0 1-1 1H3a1 1 0 0 1-1-1V5a1 1 0 0 1 1-1ZM8 21h8M12 18v3M9 8h6v6H9z',
 hang:'M2 14c3-7 17-7 20 0l-2 4-5-2v-3a10 10 0 0 0-6 0v3l-5 2z',
 collapse:'M5 15l7-7 7 7',expand:'M5 9l7 7 7-7',
 enlarge:'M9 4H4v5m11-5h5v5M4 15v5h5m6 0h5v-5',
 shrink:'M4 9h5V4m6 0v5h5m-16 6h5v5m6 0v-5h5',
 close:'M6 6l12 12M6 18 18 6',
 incoming:'M19 5 5 19M5 8v11h11',
 outgoing:'M5 19 19 5M8 5h11v11',
 speaking:'M4 10v4m4-8v12m4-15v18m4-15v12m4-8v4',
 headphones:'M3 13v-2a9 9 0 0 1 18 0v2M3 12h4v8H5a2 2 0 0 1-2-2Zm18 0h-4v8h2a2 2 0 0 0 2-2Z',
 micOff:'M2 2l20 20M9 5a3 3 0 0 1 6 0v6m-6-1v2a3 3 0 0 0 4 3m-8-4v1a7 7 0 0 0 11 6m3-7v1a7 7 0 0 1-.7 3M12 19v3',
 speakerOff:'M3 9h4l5-4v14l-5-4H3zM16 9l6 6m0-6-6 6'
};
export function Glyph({name}:{name:string}){
 return paths[name]?<svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor"
  strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d={paths[name]}/></svg>:<Icon k={name}/>;
}
export type Hint=[string,string];
export function tip([ru,en]:Hint){return document.documentElement.lang.startsWith('en')?en+' / '+ru:ru+' / '+en}
export function Round({icon,hint,test,press,onClick,disabled,style='',expanded}:{
 icon:string;hint:Hint;test:string;press?:boolean;onClick:React.MouseEventHandler<HTMLButtonElement>;
 disabled?:boolean;style?:string;expanded?:boolean
}){
 return <button type="button" className={'eye-round '+style} data-testid={test} aria-label={hint[0]}
  aria-pressed={press} aria-expanded={expanded} disabled={disabled} title={tip(hint)} onClick={onClick}>
  <Glyph name={icon}/><span className="sr-only">{hint[0]}</span></button>;
}

export function ScreenFeed({track,kind,id,local=false}:{track:MediaStreamTrack;kind:'camera'|'screen'|'preview';id:string;local?:boolean}){
 const ref=useRef<HTMLVideoElement>(null);
 useEffect(()=>{
  const el=ref.current;if(!el)return;
  // Removing the view (collapse, fullscreen exit) must never stop the publisher's track.
  const source=new MediaStream([track]);el.srcObject=source;
  void el.play().catch(()=>{ /* Browsers retry muted autoplay on the first frame. */ });
  return()=>{if(el.srcObject===source){el.pause();el.srcObject=null}};
 },[track]);
 return <video ref={ref} data-testid={kind==='preview'?'camera-preview-track':'call-'+kind+'-track'}
  data-pid={id} data-local={local} data-source={kind} playsInline muted autoPlay disablePictureInPicture/>;
}

export function MediaTile({person,local,status,speaking,muted=false,screen=false,track,fail}:{
 person:Call['participants'][number];local:boolean;status:string;speaking:boolean;muted?:boolean;screen?:boolean;track?:MediaStreamTrack;fail:(s:string)=>void
}){
 const ref=useRef<HTMLElement>(null),[full,F]=useState(false);
 const heading=screen?'Экран · '+person.name:person.name+(local?' · Вы':'');
 useEffect(()=>{const check=()=>F(document.fullscreenElement===ref.current);document.addEventListener('fullscreenchange',check);return()=>document.removeEventListener('fullscreenchange',check)},[]);
 async function toggle(){
  try{if(document.fullscreenElement===ref.current)await document.exitFullscreen();
   else if(ref.current?.requestFullscreen)await ref.current.requestFullscreen();
   else throw new Error();
  }catch{fail('Браузер не разрешил полноэкранный просмотр.')}
 }
 return <article ref={ref} className="eye-tile" data-pid={person.id} data-speaking={speaking&&!muted} data-muted={muted} data-has-video={!!track} data-screen={screen}>
  {track?<ScreenFeed track={track} id={String(person.id)} local={local} kind={screen?'screen':'camera'}/>:<div className="eye-avatar-wrap">
   <Av big u={{...person,bio:''}}/>
   {muted&&<span className="eye-mic-marker" title="Микрофон выключен"><Glyph name="micOff"/></span>}
  </div>}
  <div className="eye-caption">
   {speaking&&!muted&&<Glyph name="speaking"/>}{muted&&track&&<Glyph name="micOff"/>}<strong title={heading}>{heading}</strong><small title={status}>{status}</small>
  </div>
  {(track||full)&&<button type="button" className="eye-maximize" data-testid={(screen?'screen':'participant')+'-full-'+person.id}
   onClick={()=>void toggle()} aria-label={(full?'Свернуть: ':'На весь экран: ')+heading}
   title={full?'Выйти из полноэкранного режима / Exit fullscreen':'На весь экран / Fullscreen'}>
   <Glyph name={full?'shrink':'enlarge'}/></button>}
 </article>;
}

export function Incoming({call,ready,prime,answer,reject}:{
 call:Call;ready:boolean;prime:()=>void;answer:(camera:boolean)=>void;reject:()=>void
}){
 const by=call.participants.find(x=>x.id===(call.inviterId||call.callerId));
 const group=call.kind==='group',video=call.mode==='video';
 const name=by?.name||call.title||'Входящий звонок';
 const dialog=useRef<HTMLElement>(null);
 useLayoutEffect(()=>{
  const el=dialog.current;if(!el)return;
  const previous=document.activeElement;
  el.focus({preventScroll:true});
  return()=>{if(previous instanceof HTMLElement&&previous.isConnected&&(el.contains(document.activeElement)||document.activeElement===document.body))previous.focus({preventScroll:true})};
 },[]);
 return <section ref={dialog} tabIndex={-1} className="call-card call-incoming" role="dialog" aria-label="Входящий звонок" data-testid="incoming-call">
  <div className="eye-ring-type"><Glyph name={video?'camera':'Звонки'}/>{group?'Групповой ':''}{video?(group?'видеозвонок':'Видеозвонок'):(group?'голосовой звонок':'Голосовой звонок')}</div>
  {by?<Av big u={{...by,bio:''}}/>:<i className="av big"><Icon k="Контакты"/></i>}
  <h2 title={name}>{name}</h2><p>{by?.username?'@'+by.username:'Входящий звонок'}</p>
  {group&&<p className="eye-ring-group" title={call.title}>{call.title}</p>}
  {call.inviteOnly&&<p className="eye-consent">Приняв приглашение, вы войдёте в группу. Прежняя переписка недоступна.</p>}
  <button className="call-ring-opt-in" type="button" data-primed={ready} disabled={ready}
   aria-hidden={ready||undefined} onClick={prime}>Включить звуковые уведомления</button>
  <div className="eye-answer">
   <div><Round icon={video?'camera':'Звонки'} test={group?'call-join':'call-accept'} style="eye-accept"
    hint={video?['Принять с камерой','Answer with video']:group?['Присоединиться','Join']:['Принять','Answer']} onClick={()=>answer(video)}/>
    <span aria-hidden="true">{video?'С камерой':'Принять'}</span></div>
   {video&&<div><Round icon="Звонки" test="call-accept-voice" style="eye-answer-voice"
    hint={['Принять без камеры','Answer without video']} onClick={()=>answer(false)}/><span aria-hidden="true">Без камеры</span></div>}
   <div><Round icon="hang" test="call-decline" style="call-stop" hint={['Отклонить','Decline']} onClick={reject}/>
    <span aria-hidden="true">Отклонить</span></div>
  </div>
 </section>;
}

// Popovers exist outside the stage grid: changing a device cannot move any call button.
export function ToolPanel({anchor,close,title,children}:{anchor:HTMLElement;close:()=>void;title:string;children:React.ReactNode}){
 const ref=useRef<HTMLDivElement>(null),dismiss=useRef(close);dismiss.current=close;
 useLayoutEffect(()=>{
  const el=ref.current;if(!el)return;
  const place=()=>{
   if(!anchor.isConnected){dismiss.current();return}
   const r=anchor.getBoundingClientRect(),width=el.offsetWidth,h=el.offsetHeight;
   const controls=anchor.closest('.call-actions'),first=controls?.firstElementChild?.getBoundingClientRect()??r,last=controls?.lastElementChild?.getBoundingClientRect()??r;
   const side=last.right+width+12<innerWidth?last.right+6:first.left-width-6;
   const above=r.top>=h+12;
   const x=above?Math.min(innerWidth-width-8,Math.max(8,r.left+(r.width-width)/2)):Math.max(8,side);
   el.style.left=x+'px';el.style.top=Math.max(8,Math.min(innerHeight-h-8,above?r.top-h-8:r.top-h/2))+'px';
  };place();const obs=new ResizeObserver(place);obs.observe(el);window.addEventListener('resize',place);
  const outside=(e:PointerEvent)=>{const t=e.target as Node;if(!el.contains(t)&&!anchor.contains(t))dismiss.current()};
  const esc=(e:KeyboardEvent)=>{if(e.key==='Escape'){e.preventDefault();dismiss.current();anchor.focus({preventScroll:true})}};
  document.addEventListener('pointerdown',outside,true);document.addEventListener('keydown',esc,true);
  (el.querySelector<HTMLElement>('[data-first],input:not(:disabled),select:not(:disabled)')||el).focus({preventScroll:true});
  return()=>{obs.disconnect();window.removeEventListener('resize',place);document.removeEventListener('pointerdown',outside,true);document.removeEventListener('keydown',esc,true)};
 },[anchor]);
 return createPortal(<div role="dialog" aria-label={title} className="line-pop eye-panel" ref={ref} tabIndex={-1}>
  <div className="eye-panel-title"><strong>{title}</strong><button type="button" onClick={()=>{close();anchor.focus({preventScroll:true})}} aria-label="Закрыть"><Glyph name="close"/></button></div>
  {children}</div>,document.body);
}

export function InvitePicker({friends,call,sent}:{friends:U[];call:Call;sent:()=>void}){
 const [query,Q]=useState(''),[picked,Pick]=useState<number[]>([]),[busy,B]=useState(false),[error,E]=useState('');
 const pending=useRef(false),alive=useRef(true);
 useEffect(()=>{alive.current=true;return()=>{alive.current=false}},[]);
 const known=new Set(call.participants.map(p=>p.id)),choices=friends.filter(f=>!known.has(f.id));
 const selected=picked.filter(id=>choices.some(f=>f.id===id));
 const visible=choices.filter(u=>(u.name+' @'+u.username).toLocaleLowerCase().includes(query.trim().toLocaleLowerCase()));
 async function invite(){
  if(!selected.length||pending.current)return;pending.current=true;B(true);E('');
  try{await api('calls/'+call.id+'/invite','POST',{userIds:selected});if(alive.current)sent()}
  catch(e){if(alive.current)E(reason(e))}
  finally{pending.current=false;if(alive.current)B(false)}
 }
 return <div className="eye-invite">
  <p>{call.kind==='dm'?'После первого согласия появится отдельный групповой чат. Личная переписка останется у вас двоих.':'Друзья войдут в группу только после согласия.'}</p>
  <label className="search"><Icon k="search"/><input type="search" value={query} onChange={e=>Q(e.target.value)}
   placeholder="Имя или @пользователь" aria-label="Поиск друзей для звонка"/></label>
  <div className="eye-friends">{visible.map(person=><label key={person.id}>
   <Av u={person}/><span><b>{person.name}</b><small>@{person.username}</small></span>
   <input type="checkbox" data-testid={'invite-friend-'+person.id} checked={selected.includes(person.id)} disabled={busy||(selected.length>=8&&!selected.includes(person.id))}
    onChange={e=>Pick(e.target.checked?[...selected,person.id]:selected.filter(id=>id!==person.id))}/></label>)}
   {!visible.length&&<p>{query?'Никого не найдено.':'Нет других друзей для приглашения.'}</p>}</div>
  {error&&<p role="alert">{error}</p>}
  <button type="button" className="primary" data-testid="invite-confirm" disabled={busy||!selected.length}
   onClick={()=>void invite()}>Пригласить{selected.length?' · '+selected.length:''}</button>
 </div>;
}
