import React,{useEffect,useLayoutEffect,useRef,useState} from 'react';
import './desk-polish.css';

const clamp=(value:number,min:number,max:number)=>Math.max(min,Math.min(max,value));
function limits(width:number){
 const min=Math.min(200,Math.max(112,width-216)), max=Math.max(min,Math.min(500,width-320));
 const base=clamp(Math.round(width*(width<850?.36:.265)),Math.min(242,max),Math.min(370,max));
 return {min,max,base};
}
function load(key:string):number|null{
 try{const raw=localStorage.getItem(key);if(!raw)return null;const n=Number(raw);return Number.isSafeInteger(n)&&n>=112&&n<=500?n:null}catch{return null}
}
// A preference is not overwritten when a smaller window temporarily clamps its width.
export function DeskLayout({account,sidebar,children}:{account:number;sidebar:React.ReactNode;children:React.ReactNode}){
 const key='dialog.line.sidebar.v2.'+account;
 const host=useRef<HTMLDivElement>(null),drag=useRef<{id:number;start:number;width:number}|null>(null);
 const [available,size]=useState(800),[choice,setChoice]=useState<number|null>(()=>load(key)),[live,setLive]=useState<number|null>(null);
 useLayoutEffect(()=>{const el=host.current;if(!el)return;const sample=()=>size(Math.round(el.getBoundingClientRect().width));
 sample();const ro=new ResizeObserver(sample);ro.observe(el);return()=>ro.disconnect()},[]);
 useEffect(()=>{setChoice(load(key));setLive(null);drag.current=null;
 const sync=(e:StorageEvent)=>{if(e.key===key||e.key===null)setChoice(load(key))};
 addEventListener('storage',sync);return()=>removeEventListener('storage',sync)},[key]);
 const {min,max,base}=limits(available),width=clamp(live??choice??base,min,max);
 function save(value:number|null){setChoice(value);setLive(null);try{if(value===null)localStorage.removeItem(key);else localStorage.setItem(key,String(value))}catch{}}
 function stop(e:React.PointerEvent<HTMLDivElement>,commit:boolean){
  if(e.pointerId!==drag.current?.id)return;const d=drag.current;drag.current=null;
  if(commit)save(clamp(Math.round(d.width+e.clientX-d.start),min,max));else setLive(null);
  if(e.currentTarget.hasPointerCapture(e.pointerId))e.currentTarget.releasePointerCapture(e.pointerId);
 }
 return <div ref={host} className="body desk-layout" style={{'--chat-list-width':width+'px'} as React.CSSProperties}>{sidebar}
  <div className="chat-split" role="separator" aria-controls="dialog-chat-list" aria-orientation="vertical" aria-label="Ширина списка чатов" aria-valuemin={min} aria-valuemax={max} aria-valuenow={width} aria-valuetext={width+' пикселей'} tabIndex={0} data-testid="chat-list-resize" title="Ширина списка чатов · стрелки влево и вправо"
   onPointerDown={e=>{if(e.button!==0||!e.isPrimary)return;e.currentTarget.setPointerCapture(e.pointerId);drag.current={id:e.pointerId,start:e.clientX,width}}}
   onPointerMove={e=>{const d=drag.current;if(d&&e.pointerId===d.id)setLive(clamp(Math.round(d.width+e.clientX-d.start),min,max))}}
   onPointerUp={e=>stop(e,true)} onPointerCancel={e=>stop(e,false)} onLostPointerCapture={()=>{drag.current=null;setLive(null)}}
   onDoubleClick={()=>save(null)} onKeyDown={e=>{const next=e.key==='Home'?min:e.key==='End'?max:e.key==='ArrowLeft'?width-12:e.key==='ArrowRight'?width+12:undefined;
    if(next!==undefined){e.preventDefault();save(clamp(next,min,max))}}}/>{children}</div>
}
