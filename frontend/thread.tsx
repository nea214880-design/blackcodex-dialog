import {ThreadCall,CallRow,useCallHistory,type CallEvent} from "./call-events";
import React,{Fragment,useEffect,useRef,useState} from 'react';
import {api,Av,Icon,clock,reason,type U} from './main';
import {Floating,ReactionPopover,type Pop,type Reaction} from './reaction-controls';
import {ExpressionPicker,Sticker,stickerLabel} from './expressions';
import {AttachmentsComposer,AttachmentView,downloadAttachment,type Attachment} from './attachments';
import {PollView,PollForm,SchedulePanel,type Poll} from './polls';
import {Composer,localDate,dayLabel} from './conversations';
export type Rich={sticker?:string,reactions?:Reaction[],editedAt?:string,deleted?:boolean,replyTo?:number,attachment?:Attachment,poll?:Poll};
export type ThreadMessage=Rich&{id:number,from:number,text:string,createdAt:string,fromName?:string};
export function excerpt(m?:ThreadMessage){return !m?'Сообщение недоступно':m.deleted?'Сообщение удалено':m.sticker?'Стикер: '+stickerLabel(m.sticker):m.text||m.poll?.question||(m.attachment?.voice?'Голосовое сообщение':m.attachment?.name)||'Сообщение'}
type ThreadProps={me:U,peer?:U,group?:{name:string,members:U[]},base:string,msgs:ThreadMessage[],loaded:boolean,draft:string,change:(s:string)=>void,busy:boolean,send:(reply?:number)=>Promise<boolean>,update:()=>Promise<void>,error:(s:string)=>void,openProfile:(n:number)=>void,groupInfo:()=>void};
const actions=[['file','file','Отправить файл'],['poll','poll','Создать опрос'],['schedule','calendar','Запланировать отправку'],['voice','mic','Записать голосовое сообщение']] as const;
export function Thread(t:ThreadProps){
 const {me,peer,group,base,msgs}=t;const callType=peer?"dm":"group",callTarget=peer?.id??Number(base.split("/")[3]);
 const {timeline,unavailable,earlier,loadEarlier}=useCallHistory(callType,callTarget);
 const rows=React.useMemo(()=>{
  // Show one compact entry per call. Keep the final outcome in preference to
  // an earlier ring/accept entry without changing stored history or timestamps.
  const calls=new Map<number,CallEvent>();
  for(const entry of timeline){
   const prior=calls.get(entry.call.id);
   if(!prior||Date.parse(entry.createdAt)>Date.parse(prior.createdAt)||
      (entry.createdAt===prior.createdAt&&entry.phase!=='ringing'&&entry.phase!=='accepted'))calls.set(entry.call.id,entry);
  }
  return ([...msgs,...calls.values()] as (ThreadMessage|CallEvent)[])
   .sort((a,b)=>Date.parse(a.createdAt)-Date.parse(b.createdAt));
 },[msgs,timeline]);
 const [menu,B]=useState(false),[extra,X]=useState<null|'file'|'poll'|'schedule'|'voice'|'gif'>(null),[reply,R]=useState<number|undefined>(),[actionsId,A]=useState<number|null>(null),[editing,Ed]=useState<number|null>(null),[deleting,Del]=useState<number|null>(null),[editText,Txt]=useState(''),[busy,Busy]=useState(false);
 const [pop,PopTo]=useState<Pop|null>(null),caret=useRef([0,0]),rxLock=useRef(false);
 const host=useRef<HTMLDivElement>(null),end=useRef<HTMLDivElement>(null),plus=useRef<HTMLDivElement>(null),msgMenu=useRef<HTMLDivElement>(null),alive=useRef(true);
 useEffect(()=>{alive.current=true;const hide=(e:PointerEvent)=>{if(!(e.target as HTMLElement).closest('.extension-host,.compose-menu,.plus-button,.line-pop'))X(v=>v==='poll'||v==='schedule'?null:v);if(!plus.current?.contains(e.target as Node))B(false);if(!msgMenu.current?.contains(e.target as Node)&&!(e.target as HTMLElement).closest?.('.actions-trigger'))A(null)};const esc=(e:KeyboardEvent)=>{if(e.key==='Escape'){A(null);B(false);Del(null);Ed(null);X(v=>v==='poll'||v==='schedule'?null:v)}};document.addEventListener('pointerdown',hide,true);document.addEventListener('keydown',esc);return()=>{alive.current=false;document.removeEventListener('pointerdown',hide,true);document.removeEventListener('keydown',esc)}},[]);
 useEffect(()=>{end.current?.scrollIntoView({block:'end'})},[msgs.at(-1)?.id,rows.at(-1)?.createdAt]);
 useEffect(()=>{
  const el=end.current?.parentElement;if(!el)return;
  let pinned=true;
  const onScroll=()=>{pinned=el.scrollHeight-el.scrollTop-el.clientHeight<16};
  const watch=new ResizeObserver(()=>{if(pinned)el.scrollTop=el.scrollHeight});
  watch.observe(el);el.addEventListener('scroll',onScroll);
  return()=>{watch.disconnect();el.removeEventListener('scroll',onScroll)};
 },[]);
 const target=msgs.find(x=>x.id===reply);
 async function reload(){await t.update()}
 async function mutate(mid:number,method:string,body:unknown,suffix=''){if(busy)return;Busy(true);try{await api(base.slice(5)+'/'+mid+suffix,method,body);if(!alive.current)return;Ed(null);Del(null);A(null);await reload()}catch(e){if(alive.current)t.error(reason(e));throw e}finally{if(alive.current)Busy(false)}}
 async function copy(s:string){try{await navigator.clipboard.writeText(s);A(null)}catch{t.error('Браузер не разрешил копирование. Выделите текст сообщения и нажмите Ctrl+C.');A(null)}}
 async function send(){if(await t.send(reply))R(undefined)}
 const field=()=>host.current?.querySelector<HTMLTextAreaElement>('textarea[aria-label="Черновик сообщения"]');
 function toggle(kind:'emoji'|'stickers'|'gif',el:HTMLButtonElement){
   B(false);A(null);
   if(kind==='gif'){PopTo(null);X('gif');return}
   X(null);const f=field();caret.current=[f?.selectionStart??t.draft.length,f?.selectionEnd??t.draft.length];
   PopTo(p=>p?.type===kind?null:{type:kind,anchor:el});
 }
 function insertEmoji(v:string){
   const [start,finish]=caret.current,text=t.draft.slice(0,start)+v+t.draft.slice(finish);
   if(text.length>4000){t.error('В сообщении может быть не больше 4000 символов.');return}
   t.change(text);PopTo(null);requestAnimationFrame(()=>{const f=field();if(!f)return;f.focus({preventScroll:true});f.setSelectionRange(start+v.length,start+v.length)});
 }
 async function sendSticker(id:string){await api(base.slice(5),'POST',{sticker:id,...(reply?{replyTo:reply}:{})});R(undefined);await reload()}
 async function reaction(mid:number,v:string){if(rxLock.current)return;rxLock.current=true;try{await api(base.slice(5)+'/'+mid+'/reactions','POST',{emoji:v,requestId:crypto.randomUUID()});await reload()}finally{rxLock.current=false}}
 const trailing=<div className="composer-tools">{([['stickers','Стикеры'],['gif','GIF'],['emoji','Эмодзи']] as const).map(([kind,label])=><button type="button" key={kind} aria-label={label} title={label} aria-haspopup="dialog" aria-expanded={pop?.type===kind||extra===kind} onClick={e=>toggle(kind,e.currentTarget)}><Icon k={kind}/></button>)}</div>;
 const popMessage=pop?.mid?msgs.find(x=>x.id===pop.mid&&!x.deleted):null;
 const overlay=pop&&(pop.type==='emoji'||pop.type==='stickers'?<Floating anchor={pop.anchor} onClose={()=>PopTo(null)} label={pop.type==='emoji'?'Выбор эмодзи':'Выбор стикера'}><ExpressionPicker key={pop.type} mode={pop.type} userId={me.id} onEmoji={insertEmoji} onSticker={sendSticker} onClose={()=>PopTo(null)}/></Floating>:popMessage?<ReactionPopover key={String(pop.mid)} pop={pop} me={me.id} rx={popMessage.reactions||[]} choose={v=>reaction(popMessage.id,v)} onMore={()=>PopTo({...pop,type:'react-more'})} close={()=>PopTo(null)}/>:null);
 const plusMenu=<div className="plus-wrap" ref={plus}><button aria-label="Добавить" title="Дополнительные действия" aria-expanded={menu} className="plus-button" onClick={()=>{B(!menu);A(null);PopTo(null)}}><Icon k="plus"/></button>{menu&&<div className="compose-menu" aria-label="Дополнительные действия">{actions.map(([k,icon,label])=><button key={k} onClick={()=>{X(k);B(false)}}><Icon k={icon}/>{label}</button>)}</div>}</div>;
 return <div className="thread-shell" ref={host}>{overlay}{peer?<header><button aria-label="Открыть профиль собеседника" className="dm-identity" onClick={()=>t.openProfile(peer.id)}><Av u={peer}/><span><b data-testid="peer-name">{peer.name}</b><small>@{peer.username}</small></span></button><ThreadCall kind={callType} id={callTarget}/></header>:<header><i className="av av1" aria-hidden="true"><Icon k="Контакты"/></i><div><h2 data-testid="group-title">{group?.name}</h2><label>Групповой чат · {group?.members.length} уч.</label></div><section><button aria-label="Открыть сведения о группе" onClick={t.groupInfo}>Участники</button></section><ThreadCall kind={callType} id={callTarget}/></header>}
 <div className="thread compact-thread">
 {earlier&&<button type="button" className="eye-older" onClick={loadEarlier}>Предыдущие звонки</button>}
 {unavailable&&<p className="hint" role="status">История звонков сейчас недоступна.</p>}
 {!rows.length&&<p className="hint">{t.loaded?'Сообщений пока нет.':'Загрузка истории…'}</p>}{rows.map((m,i)=>{
 const day=(!i||localDate(rows[i-1].createdAt)!==localDate(m.createdAt))&&<div className="day-mark" data-testid="day-separator">{dayLabel(m.createdAt)}</div>;
 if('call' in m)return <Fragment key={'call-'+m.call.id+'-'+m.phase}>{day}<CallRow entry={m} self={me.id}/></Fragment>;
 const sameRun=(neighbour:ThreadMessage|CallEvent|undefined)=>!!neighbour&&
  !('call' in neighbour)&&!m.deleted&&!neighbour.deleted&&m.from===neighbour.from&&localDate(m.createdAt)===localDate(neighbour.createdAt);
 const startsRun=!sameRun(rows[i-1]),endsRun=!sameRun(rows[i+1]);
 const mine=m.from===me.id,actionOpen=actionsId===m.id,edit=editing===m.id;
 const messageClasses=[mine?'mine':'',endsRun?'bubble-run-end':'',startsRun?'':'bubble-run-next'].filter(Boolean).join(' ');
 return <Fragment key={m.id}>{day}<article data-testid="message" data-message-id={m.id} className={messageClasses} onContextMenu={e=>{if(!m.deleted){e.preventDefault();A(m.id);B(false)}}}><div className="bubble">{group&&!mine&&startsRun&&<button className="author-link" onClick={()=>t.openProfile(m.from)}>{m.fromName||group.members.find(x=>x.id===m.from)?.name||'Участник'}</button>}{m.deleted?<p className="hint">Сообщение удалено</p>:<>{m.replyTo&&<blockquote className="reply-quote">{excerpt(msgs.find(x=>x.id===m.replyTo))}</blockquote>}{edit?<form onSubmit={e=>{e.preventDefault();if(editText.trim())void mutate(m.id,'PATCH',{text:editText.trim()}).catch(()=>{})}}><label>Новый текст<textarea autoFocus aria-label="Новый текст сообщения" value={editText} maxLength={4000} onChange={e=>Txt(e.target.value)}/></label><div><button disabled={busy||!editText.trim()}>Сохранить</button><button type="button" onClick={()=>Ed(null)}>Отмена</button></div></form>:!m.poll&&!m.sticker&&m.text&&<p>{m.text}</p>}{m.sticker&&<Sticker id={m.sticker}/>}{m.attachment&&<AttachmentView attachment={m.attachment}/>} {m.poll&&<PollView poll={m.poll} isAuthor={mine} onVote={choices=>mutate(m.id,'POST',{choices},'/vote')} onClose={()=>mutate(m.id,'POST',{},'/close')}/>}</>}
 <time dateTime={m.createdAt}>{m.editedAt&&!m.deleted&&<span className="edited">Изменено · </span>}{clock(m.createdAt)}</time>{!m.deleted&&!!m.reactions?.length&&<div className="reaction-chips">{m.reactions.map(rx=><div key={rx.emoji} className={'reaction-pair '+(rx.mine?'my-reaction':'')}><button type="button" data-testid="reaction-chip" aria-pressed={rx.mine} aria-label={'Реакция '+rx.emoji+': '+rx.count} title={rx.mine?'Снять реакцию':'Поставить реакцию'} onClick={()=>reaction(m.id,rx.emoji).catch(e=>t.error(reason(e)))}>{rx.emoji} <span>{rx.count}</span></button><button type="button" className="roster-open" aria-label={'Кто поставил реакцию '+rx.emoji} title="Кто поставил реакцию" onClick={e=>PopTo({type:'roster',anchor:e.currentTarget,mid:m.id,emoji:rx.emoji})}><Icon k="Контакты"/></button></div>)}</div>}</div>{!m.deleted&&<button aria-label="Действия с сообщением" className="actions-trigger" aria-expanded={actionOpen} onClick={()=>A(actionOpen?null:m.id)}><Icon k="more"/></button>}{actionOpen&&!m.deleted&&<div ref={msgMenu} className="msg-menu"><button onClick={e=>{const el=e.currentTarget.closest('article')?.querySelector<HTMLElement>('.actions-trigger');if(el)PopTo({type:'react',mid:m.id,anchor:el});A(null)}}>Поставить реакцию</button>{m.attachment&&<button onClick={()=>{downloadAttachment(m.attachment!);A(null)}}>Скачать</button>}<button onClick={()=>{R(m.id);A(null);host.current?.querySelector('textarea[aria-label="Черновик сообщения"]')?.scrollIntoView({block:'nearest'});(host.current?.querySelector('textarea[aria-label="Черновик сообщения"]') as HTMLTextAreaElement)?.focus()}}>Ответить</button>{m.text&&<button onClick={()=>copy(m.text)}>Копировать текст</button>}{mine&&!m.attachment&&!m.poll&&!m.sticker&&<button onClick={()=>{Txt(m.text);Ed(m.id);A(null)}}>Редактировать</button>}{mine&&<button onClick={()=>{Del(m.id);A(null)}}>Удалить</button>}</div>}{deleting===m.id&&!m.deleted&&<div className="delete-confirm"><span>Удалить сообщение?</span><button disabled={busy} onClick={()=>mutate(m.id,'DELETE',{}).catch(()=>{})}>Подтвердить</button><button onClick={()=>Del(null)}>Отмена</button></div>}</article></Fragment>})}<div ref={end}/></div>
 <div className="extension-host">{extra==='poll'&&<PollForm onClose={()=>X(null)} onCreate={async poll=>{await api(base.slice(5),'POST',{text:'',poll,...(reply?{replyTo:reply}:{})});R(undefined);X(null);await reload()}}/>}{extra==='schedule'&&<SchedulePanel base={base} draft={t.draft} onClose={()=>X(null)} onSent={()=>t.change('')} onError={t.error}/>}
 <AttachmentsComposer base={base} onSent={()=>{R(undefined);void reload().catch(e=>t.error(reason(e)))}} onError={t.error} action={extra==='file'||extra==='voice'||extra==='gif'?extra:null} onActionDone={()=>X(prev=>prev==='file'||prev==='voice'||prev==='gif'?null:prev)} replyTo={reply} captureRoot={host}/>
 </div>{reply&&<div className="reply-marker"><span>Ответ: {excerpt(target)}</span><button aria-label="Отменить ответ" onClick={()=>R(undefined)}>Отмена</button></div>}
 <Composer value={t.draft} change={t.change} send={send} busy={t.busy} leading={plusMenu} trailing={trailing}/>
 </div>
}
