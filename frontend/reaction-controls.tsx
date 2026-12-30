import React,{useEffect,useLayoutEffect,useRef,useState} from 'react';
import {createPortal} from 'react-dom';
import {ExpressionPicker} from './expressions';
import {Icon} from './main';
export type Reaction={emoji:string,count:number,mine:boolean,users:{id:number,name:string,username:string}[]};
export type Pop={type:'emoji'|'stickers'|'react'|'react-more'|'roster',anchor:HTMLElement,mid?:number,emoji?:string};
export function Floating({anchor,onClose,label,children}:{anchor:HTMLElement,onClose:()=>void,label:string,children:React.ReactNode}){
 const ref=useRef<HTMLDivElement>(null),[pos,P]=useState({top:8,left:8}),close=useRef(onClose);close.current=onClose;
 useLayoutEffect(()=>{const el=ref.current;if(!el)return;function place(){const a=anchor.getBoundingClientRect(),r=el!.getBoundingClientRect();const top=a.top>=r.height+14?a.top-r.height-6:Math.min(innerHeight-r.height-8,a.bottom+6);P({top:Math.max(8,top),left:Math.max(8,Math.min(innerWidth-r.width-8,a.right-r.width))})}place();const obs=new ResizeObserver(place);obs.observe(el);window.addEventListener('resize',place);document.addEventListener('scroll',place,true);return()=>{obs.disconnect();window.removeEventListener('resize',place);document.removeEventListener('scroll',place,true)}},[anchor]);
 useEffect(()=>{const el=ref.current;const dismiss=(e:PointerEvent)=>{if(!el?.contains(e.target as Node)&&!anchor.contains(e.target as Node))close.current()};const esc=(e:KeyboardEvent)=>{if(e.key==='Escape'){e.preventDefault();close.current();if(anchor.isConnected)anchor.focus()}};document.addEventListener('pointerdown',dismiss,true);document.addEventListener('keydown',esc,true);if(el&&!el.contains(document.activeElement)){(el.querySelector('input,button') as HTMLElement|null)?.focus({preventScroll:true})}return()=>{document.removeEventListener('pointerdown',dismiss,true);document.removeEventListener('keydown',esc,true)}},[anchor]);
 return createPortal(<div role="dialog" aria-label={label} ref={ref} className="line-pop" style={pos}>{children}</div>,document.body)
}
const quick=['👍','❤️','😂','😮','😢','🎉'];
export function ReactionPopover({pop,me,rx,choose,onMore,close}:{pop:Pop,me:number,rx:Reaction[],choose:(e:string)=>Promise<void>,onMore:()=>void,close:()=>void}){
 const [busy,B]=useState(false),[err,E]=useState(''),lock=useRef(false);
 async function pick(v:string){if(lock.current)return;lock.current=true;B(true);E('');try{await choose(v);close()}catch(e){E(e instanceof Error?e.message:'Не удалось сохранить реакцию.')}finally{lock.current=false;B(false)}}
 const roster=rx.find(x=>x.emoji===pop.emoji);
 return <Floating anchor={pop.anchor} onClose={close} label={pop.type==='roster'?'Участники реакции':'Выбор реакции'}>{pop.type==='roster'?<div className="reaction-roster"><strong>{pop.emoji} · {roster?.count||0}</strong>{roster?.users.map(u=><div key={u.id}><b>{u.name}</b> <span>@{u.username}</span></div>)}{!roster?.users.length&&<p>Пока нет реакций.</p>}<button onClick={close}>Закрыть</button></div>:pop.type==='react-more'?<ExpressionPicker mode="emoji" userId={me} onEmoji={v=>void pick(v)} onSticker={async()=>{}} onClose={close}/>:<div className="reaction-quick">{quick.map(e=><button key={e} disabled={busy} aria-label={'Реакция '+e} onClick={()=>void pick(e)}>{e}</button>)}<button aria-label="Другие эмодзи" disabled={busy} onClick={onMore}><Icon k="plus"/></button></div>}{err&&<p role="alert">{err}</p>}</Floating>
}
