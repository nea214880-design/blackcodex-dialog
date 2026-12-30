import React,{Fragment,useEffect,useLayoutEffect,useRef,useState,FormEvent} from 'react';
import {Thread,excerpt,type Rich} from './thread';
import {api,reason,Icon,Av,Header,clock,type U,type M} from './main';
import {useChatMarks} from './chat-marks';
import './chat-marks.css';
type Key=`dm:${number}`|`group:${number}`;
type GM=Omit<M,'to'>&{groupId:number,fromName:string};
type Msg=(M|GM)&Rich;
type Group={id:number,name:string,ownerId:number,createdAt:string,members:(U&{role:string})[],last:GM|null,unread:number};
type DM={peer:U,last:M|null,unread:number};
type Item={key:Key,name:string,peer?:U,group?:Group,last:Msg|null,unread:number,when:string};
type Selection={key:Key,name:string,peer?:U};
const dm=(id:number):Key=>'dm:'+id as Key,gr=(id:number):Key=>'group:'+id as Key;
const idOf=(k:Key)=>Number(k.split(':')[1]);
const path=(k:Key)=>k.startsWith('group:')?'groups/'+idOf(k)+'/messages':'messages/'+idOf(k);
function merge(a:Msg[],b:Msg[]){return [...new Map([...a,...b].map(m=>[m.id,m])).values()].sort((x,y)=>x.id-y.id)}
export function localDate(s:string){const d=new Date(s);return [d.getFullYear(),d.getMonth(),d.getDate()].join('-')}
export function dayLabel(s:string){const now=new Date(),y=new Date();y.setDate(y.getDate()-1);const d=localDate(s);return d===localDate(now.toISOString())?'Сегодня':d===localDate(y.toISOString())?'Вчера':new Date(s).toLocaleDateString('ru-RU',{day:'numeric',month:'long',year:'numeric'})}
function GroupAv(){return <i className="av av1" aria-hidden="true"><Icon k="Контакты"/></i>}
export function Composer({value,change,send,busy,leading,trailing}:{value:string,change:(value:string)=>void,send:()=>void,busy:boolean,leading?:React.ReactNode,trailing?:React.ReactNode}){
 const field=useRef<HTMLTextAreaElement>(null);
 function fit(){
   const t=field.current;if(!t)return;
   const cs=getComputedStyle(t),line=parseFloat(cs.lineHeight),pad=parseFloat(cs.paddingTop)+parseFloat(cs.paddingBottom),max=5*line+pad;
   t.style.overflowY='hidden';t.style.height='0px';
   const natural=t.scrollHeight;
   t.style.height=Math.min(max,Math.max(line+pad,natural))+'px';
   t.style.overflowY=natural>max?'auto':'hidden';
 }
 useLayoutEffect(fit,[value]);
 useLayoutEffect(()=>{const t=field.current;if(!t)return;let width=t.getBoundingClientRect().width;
   const watch=new ResizeObserver(()=>{const next=t.getBoundingClientRect().width;if(next!==width){width=next;fit()}});watch.observe(t);return()=>watch.disconnect()},[]);
 return <div className="composer">{leading}<textarea ref={field} aria-label="Черновик сообщения" placeholder="Написать сообщение…" maxLength={4000} rows={1} value={value} onChange={e=>change(e.target.value)} onKeyDown={e=>{if(e.key==='Enter'&&!e.shiftKey&&!e.nativeEvent.isComposing){e.preventDefault();send()}}}/>{trailing}<button disabled={busy||!value.trim()} aria-label="Отправить сообщение" onClick={send}><Icon k="send"/></button></div>;
}
export function useConversations(me:U,friends:U[],active:boolean,go:()=>void,error:(s:string)=>void,openProfile:(id:number)=>void,chatObscured=false){
 const {marks,toggle}=useChatMarks(me.id),[listFilter,ListFilter]=useState<'all'|'favorites'>('all');
 const [items,setItems]=useState<Item[]>([]),[chosen,setChosen]=useState<Selection|null>(null),[filter,setFilter]=useState(''),[mode,setMode]=useState<'thread'|'create'|'info'>('thread'),[store,setStore]=useState<Partial<Record<Key,Msg[]>>>({}),[drafts,setDrafts]=useState<Partial<Record<Key,string>>>({}),[loaded,setLoaded]=useState<Partial<Record<Key,boolean>>>({}),[busy,B]=useState(false),[sending,S]=useState(false),[vis,V]=useState(!window.dialogDesktop?.getVisibility&&!document.hidden);
 const [confirm,Confirm]=useState<{act:string,id?:number,label:string}|null>(null);
 const seq=useRef(0),life=useRef(true),known=useRef<Set<Key>>(new Set()),ref=useRef<Selection|null>(null),versions=useRef<Partial<Record<Key,number>>>({}),restore=useRef(true),end=useRef<HTMLDivElement>(null),readPending=useRef(new Set<string>());
 const snapshots=useRef(new Map<Key,{events:Msg[]}>());
 const [pendingThread,Pending]=useState<Key|null>(null);
 useEffect(()=>{const dismiss=(e:PointerEvent)=>{for(const panel of document.querySelectorAll<HTMLDetailsElement>('.chat-mark-actions[open]'))if(e.target instanceof Node&&!panel.contains(e.target))panel.open=false};document.addEventListener('pointerdown',dismiss);return()=>document.removeEventListener('pointerdown',dismiss)},[]);
 const desktop=window.dialogDesktop?.getVisibility?window.dialogDesktop:undefined;
 const highs=useRef(new Map<Key,number>()),baseline=useRef(false);
 function notify(k:Key,m:Msg|undefined|null,name:string){
  if(!desktop||!m||m.from===me.id||!Number.isSafeInteger(m.id)||m.id<=0||m.deleted)return;
  desktop.message({account:me.id,chat:k,id:m.id,from:m.from,sender:name||'Участник',text:excerpt(m)});
 }
 const sk='line-thread-v2-'+me.id;
 async function history(k:Key){
   const epoch=versions.current[k]||0,slot={events:[] as Msg[]};
   snapshots.current.set(k,slot);
   try {
     const records=await api<Msg[]>(path(k));
     if(!life.current||slot!==snapshots.current.get(k)||epoch!==(versions.current[k]||0)||k.startsWith('group:')&&!known.current.has(k))return;
     // A group member might have left and rejoined while offline. The server
     // snapshot, not an earlier membership's cached transcript, is authoritative.
     // Merge only authorized events received while THIS snapshot was pending.
     const current=merge(records||[],slot.events);
     setStore(p=>({...p,[k]:current}));setLoaded(p=>({...p,[k]:true}));
   } catch(e){if(life.current&&snapshots.current.get(k)===slot&&[403,404].includes(Number((e as {status?:number})?.status))){forget(k);return}throw e} finally {if(snapshots.current.get(k)===slot)snapshots.current.delete(k)}
 }
 function choose(x:Selection){Pending(null);restore.current=false;ref.current=x;setChosen(x);setMode('thread');Confirm(null);go();error('');sessionStorage.setItem(sk,x.key);void history(x.key).catch(e=>{if(ref.current?.key===x.key)error(reason(e))})}
 function forget(k:Key){snapshots.current.delete(k);versions.current[k]=(versions.current[k]||0)+1;setStore(p=>{const n={...p};delete n[k];return n});setDrafts(p=>{const n={...p};delete n[k];return n});setLoaded(p=>{const n={...p};delete n[k];return n});if(ref.current?.key===k){ref.current=null;setChosen(null);setMode('thread');Confirm(null);sessionStorage.removeItem(sk)}}
 async function refresh(){const n=++seq.current;const [d,g]=await Promise.all([api<DM[]>('chats'),api<Group[]>('groups')]);if(!life.current||n!==seq.current)return;const a:Item[]=[...(d||[]).map(x=>({key:dm(x.peer.id),name:x.peer.name,peer:x.peer,last:x.last,unread:x.unread||0,when:x.last?.createdAt||''})),...(g||[]).map(x=>({key:gr(x.id),name:x.name,group:x,last:x.last,unread:x.unread||0,when:x.last?.createdAt||x.createdAt}))];a.sort((x,y)=>(Date.parse(y.when)||0)-(Date.parse(x.when)||0)||x.key.localeCompare(y.key));const next=new Set(a.filter(x=>x.group).map(x=>x.key));for(const k of known.current)if(!next.has(k))forget(k);known.current=next;
 if(desktop){
  // The backend sends a generic refresh for stickers, files, replies and polls.
  // Reconcile only the newest unread item; never toast a whole historical snapshot.
  for(const item of a){const m=item.last;if(!m)continue;
   const last=highs.current.get(item.key)||0;
   if(baseline.current&&item.unread>0&&m.id>last)notify(item.key,m,item.peer?.name||(m as GM).fromName||item.group?.members.find(p=>p.id===m.from)?.name||'');
   highs.current.set(item.key,Math.max(last,m.id));
  }
  baseline.current=true;
  const keys=new Set(a.map(x=>x.key));for(const k of highs.current.keys())if(!keys.has(k))highs.current.delete(k);
 }
 setItems(a);if(restore.current){restore.current=false;const remembered=sessionStorage.getItem(sk)||('dm:'+sessionStorage.getItem('line-peer-'+me.id));const x=a.find(y=>y.key===remembered);if(x&&!ref.current)choose(x)}}
 function incoming(k:Key,m:Msg){if(k.startsWith('group:')&&!known.current.has(k))return;snapshots.current.get(k)?.events.push(m);setStore(p=>({...p,[k]:merge(p[k]||[],[m])}))}
 async function event(v:any){if(v.type==='refresh'){await reconnect();return}if(v.type==='message'){const m=v.message as M;if(m.from===me.id||m.to===me.id){const target=m.from===me.id?m.to:m.from;incoming(dm(target),m);notify(dm(target),m,friends.find(x=>x.id===m.from)?.name||items.find(x=>x.key===dm(target))?.name||'');}await refresh()}else if(v.type==='group_message'){const m=v.message as GM;incoming(gr(m.groupId),m);if(known.current.has(gr(m.groupId)))notify(gr(m.groupId),m,m.fromName);await refresh()}else if(v.type==='groups'||v.type==='chats'){await refresh();if(v.type==='groups'&&ref.current?.key===gr(v.groupId)&&known.current.has(gr(v.groupId)))await history(gr(v.groupId))}}
 async function reconnect(){await refresh();if(ref.current)await history(ref.current.key)}
 useEffect(()=>{life.current=true;let serial=0;
   const set=(visible:boolean)=>{if(life.current){serial++;V(visible===true)}};
   const h=()=>set(!document.hidden);
   const off=desktop?.onVisibility(set);
   if(desktop){const now=serial;void desktop.getVisibility().then(v=>{if(now===serial)set(v)}).catch(()=>{})}
   else document.addEventListener('visibilitychange',h);
   return()=>{life.current=false;serial++;off?.();document.removeEventListener('visibilitychange',h)};
 },[desktop]);
 const key=chosen?.key,row=items.find(i=>i.key===key),group=row?.group,rawPeer=row?.peer||chosen?.peer,peer=rawPeer?(friends.find(u=>u.id===rawPeer.id)||rawPeer):undefined,msgs=key?store[key]||[]:[],last=msgs.at(-1),k=key,unread=row?.unread||0;
 useEffect(()=>{if(!active||chatObscured||!vis||mode!=='thread'||!k||!last||!unread||!loaded[k])return;const marker=k+'/'+last.id;if(readPending.current.has(marker))return;readPending.current.add(marker);const url=k.startsWith('group:')?'groups/'+idOf(k)+'/read':'messages/'+idOf(k)+'/read';let timer:ReturnType<typeof setTimeout>;api(url,'POST',{messageId:last.id}).then(refresh).catch(e=>{if(ref.current?.key===k)error(reason(e));timer=setTimeout(()=>{if(life.current)refresh().catch(()=>{})},2000)}).finally(()=>readPending.current.delete(marker));return()=>clearTimeout(timer)},[active,chatObscured,vis,mode,k,last?.id,unread,loaded]);
 useEffect(()=>{if(active&&!chatObscured&&mode==='thread')end.current?.scrollIntoView({block:'end'})},[active,chatObscured,mode,key,last?.id]);
 async function send(replyTo?:number){if(!k||sending)return false;const orig=drafts[k]||'',txt=orig.trim(),epoch=versions.current[k]||0;if(!txt)return false;S(true);error('');try{const m=await api<Msg>(path(k),'POST',{text:txt,...(replyTo?{replyTo}:{})});if(epoch===(versions.current[k]||0)){incoming(k,m);setDrafts(p=>p[k]===orig?{...p,[k]:''}:p)}void refresh().catch(()=>error('Сообщение сохранено. Список обновится после восстановления связи.'));return true}catch(e){if(k===ref.current?.key)error(reason(e));return false}finally{S(false)}}
 async function create(e:FormEvent<HTMLFormElement>){e.preventDefault();if(busy)return;const f=new FormData(e.currentTarget),memberIds=f.getAll('member').map(Number);if(!memberIds.length){error('Выберите хотя бы один контакт.');return}B(true);error('');try{const g=await api<Group>('groups','POST',{name:String(f.get('name')||'').trim(),memberIds});known.current.add(gr(g.id));setItems(p=>[...p.filter(x=>x.key!==gr(g.id)),{key:gr(g.id),name:g.name,group:g,last:g.last,unread:0,when:g.createdAt}]);choose({key:gr(g.id),name:g.name});await refresh()}catch(e){error(reason(e))}finally{B(false)}}
 async function mutate(act:string,u?:number,title?:string){if(!group||busy)return;const gid=group.id;B(true);error('');try{if(act==='rename')await api('groups/'+gid,'PATCH',{name:title?.trim()});else await api('groups/'+gid+'/'+act,'POST',u?{userId:u}:{});if(act==='leave')forget(gr(gid));Confirm(null);await refresh()}catch(e){error(reason(e))}finally{B(false)}}
 const shown=items.filter(x=>(listFilter==='all'||marks.favorites.includes(x.key))&&(x.name+' '+(x.peer?.username||'')).toLocaleLowerCase().includes(filter.toLocaleLowerCase())).sort((x,y)=>Number(marks.pins.includes(y.key))-Number(marks.pins.includes(x.key)));
 const sidebar=<aside><h1>{active?'Чаты':'Недавние чаты'}</h1><label className="search"><Icon k="search"/><input aria-label="Поиск переписок" placeholder="Поиск переписки" value={filter} onChange={e=>setFilter(e.target.value)}/></label>
  <div className="chat-list-filters" role="group" aria-label="Вид списка переписок"><button aria-pressed={listFilter==='all'} onClick={()=>ListFilter('all')}>Все</button><button aria-pressed={listFilter==='favorites'} onClick={()=>ListFilter('favorites')}>Избранные</button></div>
  <button className="create-group" onClick={()=>{go();setMode('create');Confirm(null);error('')}}><Icon k="group-add"/>Создать группу</button><h5>{listFilter==='favorites'?'Избранные':'Недавние'}</h5>
  {shown.map(x=>{const pinned=marks.pins.includes(x.key),favorite=marks.favorites.includes(x.key);
  return <div key={x.key} className="marked-row"><button aria-current={active&&key===x.key&&mode!=='create'?'true':undefined} data-testid={(x.group?'group-':'chat-')+idOf(x.key)} className={'row '+(active&&key===x.key&&mode!=='create'?'sel':'')} onClick={()=>choose(x)}>{x.peer?<Av u={friends.find(u=>u.id===x.peer?.id)||x.peer}/>:<GroupAv/>}<span><b title={x.name}>{x.name}</b><label>{x.last?excerpt(x.last):x.group?'Групповой чат':'Пока нет сообщений'}</label></span>{pinned&&<i className="chat-pin" title="Закреплено"><Icon k="pin"/><span className="sr-only">Закреплено</span></i>}<i className="row-meta">{x.last&&<time>{clock(x.last.createdAt)}</time>}{x.unread>0&&<b data-testid="unread" aria-label={'Непрочитано: '+x.unread}>{x.unread}</b>}</i></button>
  <details className="chat-mark-actions" onKeyDown={e=>{if(e.key==='Escape'){e.currentTarget.open=false;e.currentTarget.querySelector('summary')?.focus()}}}><summary aria-label={'Действия: '+x.name} title="Действия с перепиской"><Icon k="more"/></summary><div className="chat-mark-panel">{([['pins',pinned?'Открепить':'Закрепить'],['favorites',favorite?'Убрать из избранных':'В избранные']] as const).map(([feat,label])=><button key={feat} onClick={e=>{toggle(feat,x.key);const details=e.currentTarget.closest('details');if(details){details.open=false;details.querySelector('summary')?.focus()}}}>{label}</button>)}</div></details></div>})}
  {!shown.length&&<p className="hint">{filter?'Переписка не найдена.':listFilter==='favorites'?'Нет избранных переписок.':'Здесь появятся ваши переписки.'}</p>}</aside>;
 function createPanel(){return <><Header title="Новая группа" sub="Групповой чат"/><section className="sheet"><form onSubmit={create}><label className="field">Название группы<input autoFocus name="name" required maxLength={64}/></label><h5>Выберите участников</h5>{friends.map(u=><label key={u.id} className="member-check"><input type="checkbox" name="member" value={u.id}/>{u.name} <span>@{u.username}</span></label>)}{!friends.length&&<p>Сначала добавьте человека в контакты.</p>}<div className="group-actions"><button className="primary" disabled={busy||!friends.length}>Создать</button><button type="button" onClick={()=>setMode('thread')}>Отмена</button></div></form></section></>}
 function info(){if(!group)return null;const isOwner=group.ownerId===me.id;const candidates=friends.filter(x=>!group.members.some(m=>m.id===x.id));return <><Header title={group.name} sub="Сведения о группе"/><section className="sheet"><button onClick={()=>{setMode('thread');Confirm(null)}}>Вернуться в чат</button>{isOwner&&<form key={group.name} onSubmit={e=>{e.preventDefault();void mutate('rename',undefined,String(new FormData(e.currentTarget).get('name')))}}><label className="field">Название группы<input name="name" required maxLength={64} defaultValue={group.name}/></label><button disabled={busy}>Сохранить название</button></form>}<h5>Участники · {group.members.length}</h5>{group.members.map(u=><div key={u.id} className="entry" data-testid={'member-'+u.id}><button className="profile-open" aria-label={'Профиль: '+u.name} onClick={()=>openProfile(u.id)}><Av u={u}/></button><div><button className="name-open" onClick={()=>openProfile(u.id)}><b>{u.name}</b></button><p>@{u.username}{u.id===group.ownerId?' · Владелец':''}</p></div>{isOwner&&u.id!==me.id&&<div className="entry-actions"><button onClick={()=>Confirm({act:'transfer',id:u.id,label:'Передать владение: '+u.name+'?'})}>Передать владение</button><button onClick={()=>Confirm({act:'remove',id:u.id,label:'Удалить участника '+u.name+'?'})}>Удалить</button></div>}</div>)}{isOwner&&candidates.length>0&&<form onSubmit={e=>{e.preventDefault();void mutate('add',Number(new FormData(e.currentTarget).get('user')))}}><label className="field">Контакт для добавления<select name="user" required defaultValue=""><option disabled value="">Выберите контакт</option>{candidates.map(u=><option key={u.id} value={u.id}>{u.name} · @{u.username}</option>)}</select></label><button disabled={busy}>Добавить участника</button></form>}<div className="group-actions"><button onClick={()=>Confirm({act:'leave',label:'Выйти из этой группы?'})}>Выйти из группы</button></div>{confirm&&<div className="confirm-actions" role="group" aria-label="Подтверждение"><p>{confirm.label}</p><button disabled={busy} onClick={()=>mutate(confirm.act,confirm.id)}>Подтвердить</button><button onClick={()=>Confirm(null)}>Отмена</button></div>}</section></>}
 const panel=mode==='create'?createPanel():mode==='info'&&group?info():!key||(!group&&!peer)?null:<Thread key={key} me={me} peer={peer} group={group} base={'/api/'+path(key)} msgs={msgs} loaded={!!loaded[key]} draft={drafts[key]||''} change={txt=>setDrafts(p=>({...p,[key]:txt}))} busy={sending} send={send} update={async()=>{await Promise.all([history(key),refresh()])}} error={error} openProfile={openProfile} groupInfo={()=>{setMode('info');Confirm(null)}}/>;
 async function reconcileFriends(list:U[]){for(const k of Object.keys({...store,...drafts}) as Key[]){if(k.startsWith('dm:')&&!list.some(u=>u.id===idOf(k)))forget(k)}const sel=ref.current?.key;if(sel?.startsWith('dm:')&&!list.some(u=>u.id===idOf(sel)))forget(sel);await refresh()}
 // Select the real conversation, never a copy of the active thread. For a promoted
 // DM the authorized group list may arrive a socket event later than the call.
 function openCall(kind:'dm'|'group',id:number){
  if(!id)return;
  const target=kind==='dm'?dm(id):gr(id);
  if(active&&mode==='thread'&&chosen?.key===target)return;
  const item=items.find(x=>x.key===target);
  if(item){choose(item);return}
  const friend=kind==='dm'?friends.find(u=>u.id===id):null;
  if(friend){choose({key:target,peer:friend,name:friend.name});return}
  Pending(target);void refresh().catch(e=>{if(life.current)error(reason(e))});
 }
 useEffect(()=>{
  if(!pendingThread)return;
  const item=items.find(x=>x.key===pendingThread);
  if(item)choose(item);
 },[items,pendingThread]);
 const openRef=useRef(openCall);openRef.current=openCall;
 useLayoutEffect(()=>{desktop?.chatState({account:me.id,active:active&&!chatObscured&&mode==='thread'?(k||''):''})},[desktop,me.id,active,chatObscured,mode,k]);
 useLayoutEffect(()=>{if(!desktop)return;const off=desktop.onChat(key=>{
   const match=/^(dm|group):([1-9][0-9]{0,14})$/.exec(key);if(!match)return;
   window.dispatchEvent(new Event('dialog:reveal-thread'));openRef.current(match[1] as 'dm'|'group',Number(match[2]));
  });return()=>{off();desktop.chatState(null)};
 },[desktop,me.id]);
 return {panel,sidebar,event,reconnect,refresh,reconcileFriends,openCall,
  unreadTotal:items.reduce((sum,item)=>sum+item.unread,0),
  unreadFor:(kind:'dm'|'group',id:number)=>items.find(i=>i.key===(kind==='dm'?dm(id):gr(id)))?.unread||0,
  selection:active&&mode==='thread'?chosen?.key||'':'',
  openDM:(u:U)=>choose({key:dm(u.id),peer:u,name:u.name})};
}
