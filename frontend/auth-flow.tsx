import React,{useEffect,useRef,useState,FormEvent} from 'react';
import {AuthView,LineButton} from './line';
import type {AuthAction} from './auth-link';
import type {U} from './main';
import './auth-gate.css';

type Mode='login'|'register'|'registerSent'|'resend'|'resendSent'|'forgot'|'forgotSent'|'verify'|'verified'|'reset'|'resetDone'|'invalid';
const content:Record<Mode,[string,string]>={
 login:['Вход','Войдите, чтобы продолжить общение.'],
 register:['Регистрация','Создайте аккаунт и подтвердите электронную почту.'],
 registerSent:['Проверьте почту','Если регистрацию можно завершить, вы получите письмо с подтверждением. Откройте ссылку и введите пароль, выбранный при регистрации.'],
 resend:['Письмо подтверждения','Укажите адрес электронной почты, который использовали при регистрации.'],
 resendSent:['Проверьте почту','Если подтверждение доступно, вы получите новое письмо. Проверьте также папку «Спам».'],
 forgot:['Восстановление пароля','Укажите электронную почту, связанную с аккаунтом.'],
 forgotSent:['Проверьте почту','Если восстановление доступно, вы получите письмо со ссылкой для смены пароля. Проверьте также папку «Спам».'],
 verify:['Подтверждение почты','Введите пароль, который выбрали при регистрации, чтобы подтвердить аккаунт.'],
 verified:['Почта подтверждена','Теперь можно войти в веб-версию или Windows-клиент.'],
 reset:['Новый пароль','Создайте новый пароль для своего аккаунта.'],
 resetDone:['Пароль изменён','Снова войдите в аккаунт с новым паролем.'],
 invalid:['Ссылка недействительна','Запросите новое письмо и откройте ссылку из него.']
};
const submitted:Partial<Record<Mode,string>>={login:'Войти',register:'Создать аккаунт',resend:'Отправить письмо',forgot:'Восстановить пароль',verify:'Подтвердить почту',reset:'Сохранить пароль'};
class AuthError extends Error{constructor(public status:number){super('Auth request not completed')}}
async function post<T>(path:string,data:unknown,status:number,signal:AbortSignal):Promise<T>{
 const r=await fetch('/api/'+path,{method:'POST',credentials:'same-origin',cache:'no-store',redirect:'error',referrerPolicy:'no-referrer',headers:{'Content-Type':'application/json'},body:JSON.stringify(data),signal});
 if(r.status!==status)throw new AuthError(r.status);
 return r.json();
}
function requireOK(v:{ok?:unknown}){if(v?.ok!==true)throw new AuthError(502)}
const loginRejected='Не удалось войти. Проверьте почту и пароль. Если почта не подтверждена, запросите новое письмо.';
function errorText(e:unknown,mode:Mode){
 if(!(e instanceof AuthError))return 'Не удалось связаться с сервером. Проверьте соединение и попробуйте снова.';
 const s=e.status;
 if(s===429)return 'Слишком много попыток. Попробуйте позже.';
 if(mode==='register'||mode==='verify'||mode==='resend'){
  if(s===423)return 'Набор временно приостановлен. Если у вас уже есть аккаунт, войдите.';
  if(s===409)return 'Все места публичной беты заняты. Если у вас уже есть аккаунт, войдите.';
  if(s===403)return 'Регистрация сейчас закрыта. Если у вас есть аккаунт, войдите.';
 }
 if(mode==='login'&&(s===400||s===401||s===403))return loginRejected;
 if(mode==='verify'&&s===400)return 'Не удалось подтвердить почту. Проверьте пароль и срок действия ссылки или запросите новое письмо.';
 if(mode==='reset'&&s===400)return 'Не удалось изменить пароль. Ссылка недействительна или истекла. Запросите новое письмо.';
 if(s===400)return 'Проверьте введённые данные.';
 return 'Не удалось выполнить запрос. Попробуйте позже.';
}
function PasswordField({name='password',title='Пароль',create=false,min=false,help}:{name?:string;title?:string;create?:boolean;min?:boolean;help?:React.ReactNode}){
 const [visible,V]=useState(false);
 const id='auth-'+name;
 return <div className="auth-password-field">
  <div className="auth-password-caption"><label htmlFor={id}>{title}</label>{help}</div>
  <div className="auth-password-wrap">
   <input id={id} type={visible?'text':'password'} name={name} autoComplete={create?'new-password':'current-password'} required minLength={min?8:undefined} maxLength={1024} autoCapitalize="none" spellCheck={false}/>
   <button type="button" className="auth-password-toggle" aria-label={(visible?'Скрыть ':'Показать ')+(name==='repeat'?'повтор пароля':'пароль')} aria-pressed={visible} aria-controls={id} title={visible?'Скрыть пароль':'Показать пароль'} onClick={()=>V(x=>!x)}>
    <svg aria-hidden="true" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round"><path d="M2 12s3.7-6 10-6 10 6 10 6-3.7 6-10 6S2 12 2 12Z"/><circle cx="12" cy="12" r="2.6"/>{visible&&<path d="M4 3l16 18"/>}</svg>
   </button>
  </div>
 </div>;
}
export function AuthFlow({brand,handleField,action,clearAction,done}:{brand:React.ReactNode;handleField:React.ReactNode;action?:AuthAction;clearAction:()=>void;done:(u:U)=>void}){
 const [mode,S]=useState<Mode>(action?.kind??'login'),[error,E]=useState(''),[busy,B]=useState(false);
 const [intake,setIntake]=useState<'open'|'full'|'closed'|'paused'|'unknown'>('unknown');
 useEffect(()=>{
  if(mode!=='register'&&mode!=='resend'&&mode!=='verify')return;
  const c=new AbortController();setIntake('unknown');
  void fetch('/api/registration-status',{credentials:'same-origin',cache:'no-store',redirect:'error',signal:c.signal})
   .then(async r=>{if(!r.ok)return;const v=await r.json();if(!c.signal.aborted&&['open','full','closed','paused'].includes(v.state))setIntake(v.state)})
   .catch(()=>{});return ()=>c.abort();
 },[mode]);
 const intakeStopped=(mode==='register'||mode==='resend'||mode==='verify')&&(intake==='full'||intake==='closed'||intake==='paused'&&mode!=='verify');
 const inFlight=useRef<AbortController|null>(null);
 useEffect(()=>()=>{inFlight.current?.abort();inFlight.current=null},[]);
 const go=(m:Mode)=>{if(m!=='verify'&&m!=='reset')clearAction();E('');S(m)};
 async function submit(e:FormEvent<HTMLFormElement>){
  e.preventDefault();if(inFlight.current)return;
  const form=e.currentTarget,f=Object.fromEntries(new FormData(form)) as Record<string,string>;
  if(mode==='register'||mode==='reset'){
   if(f.password!==f.repeat){E('Пароли не совпадают.');return}
   const bytes=new TextEncoder().encode(f.password).length;
   if(bytes>72){E('Пароль должен занимать не более 72 байт.');return}
  }
  if(mode==='verify'&&action?.kind!=='verify'||mode==='reset'&&action?.kind!=='reset'){go('invalid');return}
  const controller=new AbortController();inFlight.current=controller;B(true);E('');
  try{
   const signal=controller.signal;
   if(mode==='login'){
    const u=await post<U>('login',{email:f.email.trim(),password:f.password},200,signal);
    if(!Number.isSafeInteger(u?.id)||u.id<=0)throw new AuthError(502);
    if(!signal.aborted)done(u);
   }else if(mode==='register'){
    requireOK(await post('register',{name:f.name.trim(),username:f.username.trim().replace(/^@/,'').toLowerCase(),email:f.email.trim(),password:f.password},202,signal));if(!signal.aborted)go('registerSent');
   }else if(mode==='forgot'||mode==='resend'){
    requireOK(await post(mode==='forgot'?'auth/forgot':'auth/resend',{email:f.email.trim()},202,signal));if(!signal.aborted)go(mode==='forgot'?'forgotSent':'resendSent');
   }else if((mode==='verify'&&action?.kind==='verify')||(mode==='reset'&&action?.kind==='reset')){
    requireOK(await post('auth/'+mode,{token:action.token,password:f.password},200,signal));if(!signal.aborted)go(mode==='verify'?'verified':'resetDone');
   }
  }catch(e){if(!controller.signal.aborted)E(errorText(e,mode))}
  finally{
   if(!controller.signal.aborted){
    for(const n of ['password','repeat']){const el=form.elements.namedItem(n);if(el instanceof HTMLInputElement)el.value=''}
    inFlight.current=null;B(false);
   }
  }
 }
 const nav=(label:string,m:Mode,kind='')=><LineButton type="button" className={'line-auth-switch '+kind} disabled={busy} onClick={()=>go(m)}>{label}</LineButton>;
 const isRequest=mode==='login'||mode==='register'||mode==='forgot'||mode==='resend';
 const password=mode==='login'||mode==='register'||mode==='verify'||mode==='reset';
 const choosing=mode==='register'||mode==='reset';
 const [title,intro]=content[mode];
 const actions=<>
  {mode==='login'?<>{nav('Создать аккаунт','register','auth-nav-primary')}{error===loginRejected&&nav('Запросить новое письмо','resend')}</>:mode==='register'?<>{nav('Уже есть аккаунт? Войти','login','auth-nav-primary')}{nav('Не получили письмо?','resend')}</>:<>
   {(mode==='registerSent'||mode==='resendSent'||mode==='verify')&&nav('Запросить новое письмо','resend')}
   {mode==='forgotSent'||mode==='reset'?nav('Запросить новую ссылку','forgot'):null}
   {mode==='invalid'?<>{nav('Письмо подтверждения','resend')}{nav('Восстановить пароль','forgot')}</>:null}
   {nav('Вернуться ко входу','login','auth-nav-primary')}
  </>}
 </>;
 return <AuthView brand={brand} mode={mode} title={title} intro={intro} busy={busy} actions={actions}>
  {intakeStopped&&<p role="status">{intake==='full'?'Все места публичной беты заняты. Если у вас уже есть аккаунт, войдите.':intake==='paused'?'Набор временно приостановлен. Если у вас уже есть аккаунт, войдите.':'Регистрация сейчас закрыта. Если у вас есть аккаунт, войдите.'}</p>}
  {submitted[mode]&&!intakeStopped&&<form key={mode} data-register={mode==='register'} onSubmit={submit} aria-busy={busy}>
   <fieldset disabled={busy} className="auth-fields">
    {mode==='register'&&<><label>Имя<input name="name" required maxLength={64} autoComplete="name"/></label>{handleField}</>}
    {isRequest&&<label>Электронная почта<input name="email" type="email" required maxLength={320} autoComplete={mode==='login'?'username':'email'}/></label>}
    {password&&<PasswordField title={mode==='verify'?'Пароль при регистрации':mode==='reset'?'Новый пароль':'Пароль'} create={choosing} min={choosing} help={mode==='login'?nav('Забыли пароль?','forgot','auth-forgot-link'):undefined}/>}
    {choosing&&<PasswordField name="repeat" title="Повторите пароль" create min/>}
    {choosing&&<p className="auth-help">Не менее 8 символов, до 72 байт.</p>}
    {error&&<p role="alert" className="auth-error">{error}</p>}
    <LineButton disabled={busy} type="submit" tone="primary">{busy?'Пожалуйста, подождите…':submitted[mode]}</LineButton>
   </fieldset>
  </form>}
  {!submitted[mode]&&<span className="auth-state-mark" aria-hidden="true">{mode==='invalid'?'!':'✓'}</span>}
  {busy&&<p className="auth-loading" role="status" aria-live="polite">Выполняем запрос…</p>}
 </AuthView>;
}
