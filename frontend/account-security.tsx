import React, {FormEvent,useCallback,useEffect,useState} from 'react';
import {api,reason} from './main';

type Session = {id:string;current:boolean;createdAt:string|null;expires:string};
const format=(value:string)=>new Date(value).toLocaleString('ru-RU');

export function AccountSecurity(){
 const [sessions,setSessions]=useState<Session[]|null>(null);
 const [busy,setBusy]=useState(false),[error,setError]=useState(''),[note,setNote]=useState('');
 const refresh=useCallback(async()=>setSessions(await api<Session[]>('sessions')),[]);
 useEffect(()=>{void refresh().catch(e=>setError(reason(e)));},[refresh]);
 async function revoke(id:string){
  setBusy(true);setError('');setNote('');
  try{
   await api('sessions/'+encodeURIComponent(id),'DELETE',{});
   setNote(id==='others'?'Остальные сеансы завершены.':'Сеанс завершён.');
   await refresh();
  } catch(e){setError(reason(e));}
  finally{setBusy(false);}
 }
 async function password(e:FormEvent<HTMLFormElement>){
  e.preventDefault();
  const form=e.currentTarget, values=new FormData(form);
  setError('');setNote('');
  if(values.get('newPassword')!==values.get('confirmPassword')){
   setError('Новые пароли не совпадают.');
   return;
  }
  setBusy(true);
  try{
   await api('me/password','POST',{currentPassword:values.get('currentPassword'),newPassword:values.get('newPassword')});
   form.reset();
   window.dispatchEvent(new Event('session-ended'));
  } catch(e){setError(reason(e));}
  finally{setBusy(false);}
 }
 return <section className="sheet" aria-label="Безопасность аккаунта">
  <h2>Безопасность</h2>
  <h5>Активные сеансы</h5>
  {sessions?.map(s=><div className="entry" key={s.id}><div>
    <b>{s.current?'Этот сеанс':'Другой сеанс'}</b>
    <p>{s.createdAt?'Вход: '+format(s.createdAt):'Дата входа неизвестна'} · До {format(s.expires)}</p>
  </div>{!s.current&&<button type="button" disabled={busy} onClick={()=>void revoke(s.id)} aria-label={'Завершить сеанс до '+format(s.expires)}>Завершить</button>}</div>)}
  <button type="button" disabled={busy||!sessions?.some(s=>!s.current)} onClick={()=>void revoke('others')}>Завершить все остальные сеансы</button>
  <hr/>
  <h5>Сменить пароль</h5>
  <p className="hint">После смены пароля понадобится войти заново на всех устройствах.</p>
  <form onSubmit={password}>
   <label className="field">Текущий пароль<input name="currentPassword" type="password" autoComplete="current-password" required/></label>
   <label className="field">Новый пароль<input name="newPassword" type="password" autoComplete="new-password" minLength={8} required/></label>
   <label className="field">Повтори новый пароль<input name="confirmPassword" type="password" autoComplete="new-password" minLength={8} required/></label>
   <button className="primary" disabled={busy}>Сменить пароль</button>
  </form>
  {error&&<p role="alert">{error}</p>}
  {note&&<p role="status">{note}</p>}
 </section>;
}
