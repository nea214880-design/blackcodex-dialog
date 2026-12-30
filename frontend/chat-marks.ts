import {useEffect,useState} from 'react';
export type ChatMarks={pins:string[],favorites:string[]};
const initial=():ChatMarks=>({pins:[],favorites:[]});
function parse(raw:string|null):ChatMarks{
 try{
  const o=JSON.parse(raw||'null');
  const list=(a:unknown)=>Array.isArray(a)?Array.from(new Set(a.filter((v):v is string=>typeof v==='string'&&/^(dm|group):[1-9]\d*$/.test(v)))): [];
  return {pins:list(o?.pins),favorites:list(o?.favorites)};
 } catch {return initial()}
}
export function useChatMarks(uid:number){
 const key='dialog.line2.chat-marks.'+uid;
 const [marks,setMarks]=useState<ChatMarks>(()=>{try{return parse(localStorage.getItem(key))}catch{return initial()}});
 useEffect(()=>{const sync=(e:StorageEvent)=>{if(e.key===key||e.key===null)setMarks(parse(e.newValue))};window.addEventListener('storage',sync);return()=>window.removeEventListener('storage',sync)},[key]);
 function toggle(type:keyof ChatMarks,id:string){
  const before=marks[type]; const next={...marks,[type]:before.includes(id)?before.filter(x=>x!==id):[...before,id]};
  try{localStorage.setItem(key,JSON.stringify(next))}catch{/* In a restricted browser keep marks for this view. */}
  setMarks(next);
 }
 return {marks,toggle};
}
