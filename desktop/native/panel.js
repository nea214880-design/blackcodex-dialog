'use strict';
const ring=document.querySelector('#ring'),list=document.querySelector('#speakers'),audio=document.querySelector('audio');
const accept=document.querySelector('.accept'),decline=document.querySelector('.decline'),api=window.dialogNative;
let latest=null,stamp='';
function avatar(spot,p){
 const initials=(p.name.match(/\S+/g)||[]).slice(0,2).map(v=>Array.from(v)[0]).join('').toLocaleUpperCase('ru-RU');
 const aria=document.createElement('span');aria.textContent=initials;spot.replaceChildren(aria);spot.setAttribute('aria-hidden','true');
 if(p.avatar&&p.avatar.length<=32768&&p.avatar.startsWith('data:image/png;base64,')){
  const img=document.createElement('img');img.alt='';img.onerror=()=>img.remove();img.src=p.avatar;spot.append(img);
 }
}
const wave=globalThis.DialogWave,rows=new Map(),NS='http://www.w3.org/2000/svg';
let timer=0,painted=-Infinity;
function item(p){
 const li=document.createElement('li'),icon=document.createElement('span'),txt=document.createElement('span');
 icon.className='avatar';txt.textContent=p.name;txt.title=p.name;txt.className='speaker-name';avatar(icon,p);
 const svg=document.createElementNS(NS,'svg');svg.setAttribute('viewBox','0 0 68 28');svg.classList.add('voice-wave');svg.setAttribute('aria-hidden','true');
 const bars=Array.from({length:wave.N},(_,i)=>{const line=document.createElementNS(NS,'line');line.setAttribute('x1',String(2+4*i));line.setAttribute('x2',String(2+4*i));svg.append(line);return line});
 li.append(icon,txt,svg);li.style.opacity='0';return {li,icon,txt,bars,env:wave.build(),person:p};
}
function draw(){
 timer=0;const now=performance.now();painted=now;let awake=false;
 for(const {li,bars,env} of rows.values()){
  const moving=wave.step(env,now);li.style.opacity=String(Math.round(env.alpha*100)/100);
  if(!moving)continue;awake=true;
  bars.forEach((b,i)=>{const h=+(env.values[i]*13).toFixed(2);b.setAttribute('y1',String(14-h));b.setAttribute('y2',String(14+h))});
 }
 if(awake)schedule();
}
function schedule(){if(!timer&&rows.size)timer=setTimeout(draw,Math.max(1,Math.ceil(wave.STEP-(performance.now()-painted))))}
function roster(entries){
 const ids=new Set(entries.map(p=>p.id));
 for(const [id,r] of rows){if(!ids.has(id)){r.li.remove();rows.delete(id)}}
 for(const p of entries){let r=rows.get(p.id);
  if(!r){r=item(p);rows.set(p.id,r);list.append(r.li)}
  else if(r.person.name!==p.name||r.person.avatar!==p.avatar){r.txt.textContent=p.name;r.txt.title=p.name;avatar(r.icon,p);r.person=p}
 }
 if(!rows.size&&timer){clearTimeout(timer);timer=0;painted=-Infinity}
}
api?.onLevels?.(values=>{const now=performance.now();let work=false;
 for(const {id,level} of values){const row=rows.get(id);if(row){wave.push(row.env,level,now);if(level>0||row.env.alpha>0)work=true}}
 if(work)schedule();
});
function choose(action){if(latest!=null&&!accept.disabled)api.action(latest,action)}
accept.addEventListener('click',()=>choose('accept'));decline.addEventListener('click',()=>choose('decline'));
api?.onState(s=>{
 if(s.theme==='dark'||s.theme==='light')document.documentElement.dataset.theme=s.theme;else delete document.documentElement.dataset.theme;
 if(s.kind==='overlay'){
  ring.hidden=true;list.hidden=!s.entries.length;audio.pause();
  document.body.dataset.size=s.size;
  if(stamp!==JSON.stringify(s.entries)){stamp=JSON.stringify(s.entries);roster(s.entries)}
  return;
 }
 if(s.kind==='incoming'){
  list.hidden=true;ring.hidden=false;const p=s.entry;
  if(latest!==p.id){audio.pause();audio.currentTime=0}
  latest=p.id;
  document.querySelector('#type').textContent=(p.group?'Групповой ':'Входящий ')+(p.mode==='video'?'видеозвонок':'голосовой звонок');
  document.querySelector('#name').textContent=p.name;
  document.querySelector('#consent').hidden=!p.inviteOnly;
  avatar(document.querySelector('#avatar'),p);
  accept.querySelector('span').textContent=p.mode==='video'?'Без камеры':'Принять';
  accept.setAttribute('aria-label',p.mode==='video'?'Принять без камеры':'Принять');
  accept.disabled=decline.disabled=s.pending;
  audio.volume=s.volume/100;
  if(s.ringing&&!s.pending&&s.volume>0){if(audio.paused)void audio.play().catch(()=>{})}
  else {audio.pause();audio.currentTime=0}
 }
});
