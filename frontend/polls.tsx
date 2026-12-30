import React, {useEffect, useRef, useState, useId} from 'react';
import {api, reason} from './main';
import './polls.css';

type PollInput = {question:string; options:string[]; multiple:boolean};
export type Poll = Omit<PollInput,'options'> & {
  options:{text:string; votes:number}[]; choices:number[] | null; closed:boolean; voters:number;
};
type Task = () => Promise<void>;
function useTask(){
  const lock=useRef(false);
  const [busy,B]=useState(false), [error,E]=useState('');
  async function run(task:Task){
    if(lock.current) return;
    lock.current=true; B(true); E('');
    try { await task(); } catch(e){ E(reason(e)) } finally {lock.current=false; B(false)}
  }
  return {busy,error,run};
}

export function PollForm({onCreate,onClose}:{onCreate:(p:PollInput)=>Promise<void>;onClose:()=>void}){
  const [question,Q]=useState(''), [options,O]=useState(['','']), [multiple,M]=useState(false);
  const {busy,error,run}=useTask();
  const normalized=options.map(x=>x.trim());
  const names=normalized.filter(Boolean).map(x=>x.toLocaleLowerCase('ru'));
  const duplicate=new Set(names).size!==names.length;
  const valid=question.trim() && normalized.every(Boolean) && !duplicate;
  return <form className="dialog-panel" aria-label="Новый опрос" onSubmit={e=>{
    e.preventDefault(); if(valid) void run(()=>onCreate({question:question.trim(),options:normalized,multiple}));
  }}>
    <div className="panel-line"><strong>Новый опрос</strong><button disabled={busy} type="button" onClick={onClose}>Закрыть</button></div>
    <input autoFocus aria-label="Вопрос" placeholder="Вопрос" required maxLength={250} disabled={busy} value={question} onChange={e=>Q(e.target.value)}/>
    {options.map((val,i)=><div className="panel-line" key={i}>
      <input aria-label={'Вариант '+(i+1)} placeholder={'Вариант '+(i+1)} required maxLength={120} disabled={busy} value={val}
        onChange={e=>O(options.map((s,k)=>k===i?e.target.value:s))}/>
      {options.length>2 && <button type="button" disabled={busy} aria-label={'Удалить вариант '+(i+1)} onClick={()=>O(options.filter((_,k)=>k!==i))}>Удалить</button>}
    </div>)}
    {duplicate && <p role="alert">Ответы должны отличаться.</p>}
    <div className="panel-line">
      {options.length<10 && <button type="button" disabled={busy} onClick={()=>O([...options,''])}>Добавить вариант</button>}
      <label><input type="checkbox" checked={multiple} disabled={busy} onChange={e=>M(e.target.checked)}/> Несколько ответов</label>
      <button className="panel-primary" disabled={busy||!valid}>Создать опрос</button>
    </div>
    {error && <p role="alert">{error}</p>}
  </form>;
}

export function PollView({poll,isAuthor,onVote,onClose}:{poll:Poll;isAuthor:boolean;onVote:(choices:number[])=>Promise<void>;onClose:Task}){
  const group=useId();
  const {busy,error,run}=useTask();
  const [pending,P]=useState<number[]|null>(null), [confirm,C]=useState(false);
  const previous=poll.choices||[];
  const choices=poll.closed?previous:(pending??previous);
  const unchanged=choices.length===previous.length && choices.every(n=>previous.includes(n));
  const top=poll.voters||0; const percent=(n:number)=>top?Math.round(n*100/top):0;
  return <section className="dialog-poll" aria-label={'Опрос: '+poll.question}>
    <strong>{poll.question}</strong>
    <span>{poll.closed?'Опрос завершён':poll.multiple?'Несколько ответов':'Один ответ'} · Участников: {top}</span>
    {poll.options.map(({text,votes},i)=><label key={i} data-chosen={choices.includes(i)}>
      <input name={group} type={poll.multiple?'checkbox':'radio'} aria-label={text} checked={choices.includes(i)} disabled={busy||poll.closed}
        onChange={e=>P(!poll.multiple?[i]:e.target.checked?[...choices,i]:choices.filter(n=>n!==i))}/>
      <span>{text}</span><b data-testid="poll-result" aria-label={'Голосов: '+votes+', '+percent(votes)+'%'}>{percent(votes)}% · {votes}</b>
      <i aria-hidden style={{width:percent(votes)+'%'}}/>
    </label>)}
    {!poll.closed && <div className="panel-line">
      {confirm ? <><span>Завершить опрос?</span>
        <button type="button" disabled={busy} onClick={()=>void run(onClose)}>Подтвердить</button>
        <button type="button" disabled={busy} onClick={()=>C(false)}>Назад</button></> :
      <><button type="button" className="panel-primary" disabled={busy||unchanged||!choices.length} onClick={()=>void run(async()=>{await onVote(choices); P(null)})}>{previous.length?'Изменить голос':'Проголосовать'}</button>
      {isAuthor && <button type="button" disabled={busy} onClick={()=>C(true)}>Завершить опрос</button>}</>}
    </div>}
    {error && <p role="alert">{error}</p>}
  </section>;
}

type Scheduled={id:number;text:string;scheduledAt:string};
function localTime(date:Date){
  return new Date(+date-date.getTimezoneOffset()*60000).toISOString().slice(0,16);
}
export function SchedulePanel({base,draft,onSent,onClose,onError}:{
  base:string;draft:string;onSent:()=>void;onClose:()=>void;onError:(s:string)=>void
}){
  return <ScheduleEditor key={base} url={base.replace(/^\/api\//,'')} draft={draft} onSent={onSent} onClose={onClose}/>;
}
function ScheduleEditor({url,draft,onSent,onClose}:{url:string;draft:string;onSent:()=>void;onClose:()=>void}){
  const [items,I]=useState<Scheduled[]|null>(null), [edit,A]=useState<number|null>(null), [cancel,C]=useState<number|null>(null);
  const [text,T]=useState(draft), [at,D]=useState(()=>localTime(new Date(Date.now()+3600000)));
  const [notice,N]=useState(''),[loadError,L]=useState('');
  const {busy,error,run}=useTask();
  const serial=useRef(0),saved=useRef({text,at}), mounted=useRef(false);
  const queue=url+'/scheduled';
  async function reload(){
    const seq=++serial.current;
    try{
      const data=await api<Scheduled[]>(queue);
      if(mounted.current && seq===serial.current){I(data||[]);L('')}
    }catch(e){if(mounted.current && seq===serial.current)L(reason(e))}
  }
  useEffect(()=>{
    mounted.current=true;void reload();
    const id=setInterval(()=>{if(!document.hidden)void reload()},5000);
    return ()=>{mounted.current=false;serial.current++;clearInterval(id)}
  },[queue]);
  function reset(){
    A(null);T(saved.current.text);D(saved.current.at);
  }
  async function save(){
    N('');
    const date=new Date(at);
    if(!Number.isFinite(+date)||+date<=Date.now()||localTime(date)!==at)throw Error('Выберите дату и время в будущем.');
    const data={text:text.trim(),scheduledAt:date.toISOString()};
    if(edit!==null){
      await api(queue+'/'+edit,'PATCH',data);reset();N('Изменения сохранены.');
    }else{
      await api(url,'POST',data);
      T('');N('Отправка запланирована.');if(mounted.current && text===draft)onSent();
    }
    await reload();
  }
  return <div className="dialog-panel" role="region" aria-label="Отложенные сообщения">
    <div className="panel-line"><strong>{edit!==null?'Изменить сообщение':'Отложенные сообщения'}</strong>
      <button type="button" disabled={busy} onClick={onClose}>Закрыть</button></div>
    <form onSubmit={e=>{e.preventDefault();if(text.trim())void run(save)}}>
      <textarea aria-label="Текст сообщения" required autoFocus rows={2} placeholder="Текст сообщения" disabled={busy} maxLength={4000} value={text} onChange={e=>T(e.target.value)}/>
      <div className="panel-line">
        <label>Местное время <input type="datetime-local" aria-label="Дата и время" required disabled={busy} value={at} onChange={e=>D(e.target.value)}/></label>
        {edit!==null && <button type="button" disabled={busy} onClick={reset}>Назад</button>}
        <button className="panel-primary" disabled={busy||!text.trim()||!at}>{edit!==null?'Сохранить':'Запланировать'}</button>
      </div>
    </form>
    {error && <p role="alert">{error}</p>}
    {notice && <p role="status">{notice}</p>}
    {loadError?<p role="alert">{loadError}<button type="button" onClick={()=>void reload()}>Обновить</button></p>:
      !items?<span>Загрузка…</span>:!items.length?<span>Нет отложенных сообщений</span>:null}
    {items?.map(item=><div key={item.id} className="scheduled-row">
      <time dateTime={item.scheduledAt}>{new Date(item.scheduledAt).toLocaleString('ru-RU',{dateStyle:'medium',timeStyle:'short'})}</time>
      <p>{item.text}</p>
      <div className="panel-line">
      {cancel===item.id ? <><span>Отменить отправку?</span><button type="button" disabled={busy} onClick={()=>void run(async()=>{
        N('');await api(queue+'/'+item.id,'DELETE',{});C(null);N('Отправка отменена.');await reload();
      })}>Подтвердить</button><button type="button" disabled={busy} onClick={()=>C(null)}>Назад</button></> :
      <><button type="button" disabled={busy||edit!==null} onClick={e=>{
        saved.current={text,at};A(item.id);C(null);N('');T(item.text);D(localTime(new Date(item.scheduledAt)));
        e.currentTarget.closest('.dialog-panel')?.querySelector('textarea')?.focus();
      }}>Изменить</button><button type="button" disabled={busy||edit!==null} onClick={()=>C(item.id)}>Отменить отправку</button></>}
      </div>
    </div>)}
  </div>;
}
