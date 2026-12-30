// Original vector artwork for BLACK CODEX DIALOG. MIT, see LICENSES/Line-Stickers.txt.
import React from 'react';
import {ravenSticker,ravenStickers} from './ravenStickers';

const cat = ['Привет','Люблю','Смеюсь','Ого','Отлично','Грустно'];
const bit = ['Ура','Спасибо','Сплю','Думаю','Да','Нет'];
export const packs = [
  {name:'Кот Линия', ids:['line-hello','line-love','line-laugh','line-wow','line-ok','line-sad']},
  {name:'Робот Бит', ids:['line-party','line-thanks','line-sleep','line-think','line-yes','line-no']},
];
const ids=packs.flatMap(p=>p.ids);
packs.push({name:'Киберворон · Новый год 2027',ids:ravenStickers.map(s=>s.id)});
export function stickerEmoji(id:string){return ravenSticker(id)?.emoji}
export function stickerLabel(id:string){const s=ravenSticker(id);return s?s.emoji+' '+s.label:[...cat,...bit][ids.indexOf(id)]||'Неизвестный стикер'}

const ink='#14213b', blue='#2856c9', sky='#a3c8fd', shell='#f5fbff', coral='#ff8586', gold='#ffc659';
function Love({x,y}:{x:number;y:number}){
 return <path transform={'translate('+x+' '+y+')'} fill={coral} d="M0 10C-22-4 -5-15 0-5C5-15 22-4 0 10Z"/>;
}
function Kitten({n}:{n:number}){
 return <>
  <path fill={gold} d="M28 52Q25 37 29 21Q30 15 36 18L55 33Q66 31 76 33L94 18Q99 15 100 22L102 52C120 89 96 107 64 107C31 107 9 87 28 52Z"/>
  <path fill={coral} strokeWidth="2" d="M35 42L36 29L46 37ZM83 37L94 29L93 43Z"/>
  <path d="M57 34L59 42M68 34L67 43M79 34L76 41"/>
  <ellipse cx="64" cy="85" rx="32" ry="18" fill="#fff3d4" stroke="none"/>
  <path d="M31 76L14 71M30 82L13 84M96 76L113 72M97 82L114 84" strokeWidth="3"/>
  {n===1?<><Love x={46} y={61}/><Love x={82} y={61}/><Love x={64} y={14}/></>:
   n===2?<><path d="M36 55L53 61L37 67M91 55L76 61L91 67"/><path fill={sky} d="M31 62Q15 63 18 70Q25 75 31 62M98 62Q113 63 111 70Q104 75 98 62"/></>:
   n===3?<><circle cx="45" cy="60" r="13" fill="white"/><circle cx="83" cy="60" r="13" fill="white"/><path strokeWidth="6" d="M48 61h1M79 61h1"/></>:
   n===4?<><path d="M36 62Q45 50 53 62M77 62L91 58"/><path d="M90 10L92 3M103 15L111 7" stroke={blue}/></>:
   <><path d="M45 59v6M83 59v6" strokeWidth="7"/>
    {n===5?<><path d="M37 50L50 46M78 46L91 50"/><path fill={sky} d="M87 71Q76 86 87 86Q98 86 87 71Z"/></>:<path stroke={coral} d="M36 72h7M85 72h7"/>}</>}
  <path fill={ink} strokeWidth="2" d="M59 69Q64 66 69 69L64 74Z"/>
  {n===3?<ellipse cx="64" cy="86" rx="6" ry="8" fill={coral}/>:n===2?<path fill={coral} d="M51 78H77Q75 96 64 95Q53 95 51 78Z"/>:
    <path d={n===5?'M56 84Q64 76 72 84':'M49 78Q54 86 64 76Q74 86 79 78'}/>}
  {n===0&&<><path d="M112 30q12 4 11 18M111 40l4 7" stroke={blue}/>
    <g transform="rotate(18 100 90)"><path fill={gold} d="M84 106L84 77C84 56 113 56 113 77V100Q111 114 94 114Q85 113 84 106Z"/>
    <path d="M92 75h.5M99 71h.5M106 75h.5" strokeWidth="5"/><ellipse cx="99" cy="86" rx="7" ry="6" fill={coral} stroke="none"/></g></>}
  {n===4&&<><circle cx="96" cy="95" r="22" fill={blue}/><path stroke="white" strokeWidth="6" d="M85 96l7 7 15-17"/></>}
 </>;
}
function Robot({n}:{n:number}){
 return <>
  <path d="M64 37V21"/><circle cx="64" cy="17" r="7" fill={n===5?coral:gold}/>
  <rect x="7" y="52" width="114" height="32" rx="8" fill={blue}/>
  <rect x="17" y="33" width="94" height="74" rx="20" fill={sky}/>
  <rect x="17" y="29" width="94" height="71" rx="20" fill={shell}/>
  <rect x="26" y="40" width="76" height="50" rx="16" fill={ink}/>
  <g stroke={shell} strokeWidth="5">
   {n<2?<path d="M38 60q7-14 14 0M76 60q7-14 14 0"/>:
    n===2?<path d="M38 59q7 8 14 0M76 59q7 8 14 0"/>:
    n===3?<path d="M49 53v5M84 53v5M76 46h14"/>:
    n===4?<path d="M37 59l7 6 11-14M73 59l7 6 11-14"/>:
    <path d="M39 52l12 12M39 64l12-12M77 52l12 12M77 64l12-12" stroke={coral}/>}
    <path stroke={gold} d={n===2?'M62 75h4':n===3?'M61 74h13':n===5?'M56 78q8-10 16 0':'M55 73q9 10 18 0'}/>
  </g>
  {n===0&&<><path d="M7 25l9 5M25 10l5 8M104 10l-6 10M114 32l9-4" stroke={blue}/><path fill={coral} d="M30 37L7 6L53 24Z"/><circle fill={gold} cx="10" cy="9" r="6"/></>}
  {n===1&&<g transform="translate(64 99) scale(1.86)" strokeWidth="2"><Love x={0} y={0}/></g>}
  {n===2&&<path stroke={blue} strokeWidth="5" d="M76 15h12L76 27h12M98 6h19L98 25h19"/>}
  {n===3&&<><path stroke={blue} d="M95 13c0-14 23-10 15 1l-6 5v4M104 30v1"/><path fill={sky} d="M55 110Q48 98 61 95L78 91Q89 92 85 102L74 109Q68 122 55 110Z"/></>}
  {n>=4&&<><circle cx="97" cy="97" r="22" fill={n===4?blue:coral}/>
    <path d={n===4?'M85 98l8 7 15-17':'M88 88l18 18M106 88l-18 18'} stroke={n===4?shell:ink} strokeWidth="6"/></>}
 </>;
}
export function Sticker({id}:{id:string}){
 const raven=ravenSticker(id);
 if(raven)return <img className="line-sticker" src={raven.src} width={148} height={148} alt={'Стикер: '+stickerLabel(id)} loading="lazy" decoding="async" draggable={false}/>;
 const k=ids.indexOf(id);
 if(k===-1)return <span>Неизвестный стикер</span>;
 return <svg className="line-sticker" role="img" aria-label={'Стикер: '+stickerLabel(id)} width="148" height="148" viewBox="-6 -6 140 140" stroke={ink} fill="none" strokeLinecap="round" strokeLinejoin="round" strokeWidth="3.8">
  <g transform={'rotate('+[-6,-4,7,0,-6,5,-6,4,8,-7,4,-5][k]+' 64 64)'}>{k<6?<Kitten n={k}/>:<Robot n={k-6}/>}</g>
 </svg>;
}
