import {CallsLayer,ContactCall} from "./calls";
import {DeskLayout} from './desk-layout';
import {AccountSecurity} from './account-security';
import {BootPulse} from "./BootPulse";
import React, { useEffect, useRef, useState, FormEvent } from 'react';
import { createRoot } from 'react-dom/client';
import './style.css';
import './mobile-pilot.css';
import {ThemeControl,initLineTheme} from './line';
import {AuthFlow} from './auth-flow';
import {takeAuthLink,type AuthAction} from './auth-link';
import {OwnAvatar,UserCard} from './profiles';
import {useConversations} from './conversations';
import './calligraph.css';
if (window.dialogDesktop) document.documentElement.dataset.dialogDesktop = 'true';
export type U = {
    id: number;
    name: string;
    username: string;
    bio: string;
    email?: string;
    avatar?: string;
    online?: boolean;
};
export type M = {
    id: number;
    from: number;
    to: number;
    text: string;
    createdAt: string;
};
type C = {
    blocked?:U[];
    friends: U[];
    incoming: U[];
    outgoing: U[];
};
type Chat = {
    peer: U;
    last: M;
};
type Tab = 'Чаты' | 'Контакты' | 'Звонки' | 'Настройки' | 'Профиль';
const empty: C = { friends: [], incoming: [], outgoing: [] };
export async function api<T>(url: string, method = 'GET', data?: unknown): Promise<T> { const r = await fetch('/api/' + url, { method, credentials: 'same-origin', cache: 'no-store', headers: data === undefined ? {} : { 'Content-Type': 'application/json' }, body: data === undefined ? undefined : JSON.stringify(data) }); if (!r.ok) {
    const e = await r.json().catch(() => ({}));
    if (r.status === 401 && !['login', 'register', 'me'].includes(url))
        window.dispatchEvent(new Event('session-ended'));
    throw Object.assign(Error(e.error || ('Не удалось выполнить запрос (' + r.status + ')')),{status:r.status});
} return r.status === 204 ? undefined as T : r.json(); }
export const reason = (e: unknown) => e instanceof Error ? (e.message === 'Failed to fetch' ? 'Сервер недоступен. Проверьте соединение.' : e.message) : 'Не удалось выполнить запрос.';
const icons: Record<string, string> = { pin:'M9 3h6m-5 0v7l-4 4v1h12v-1l-4-4V3m-2 12v6', speaker:'M3 9h4l5-4v14l-5-4H3zM16 8a6 6 0 0 1 0 8m3-11a10 10 0 0 1 0 14', 'group-add':'M10 10a3 3 0 1 1 0-6 3 3 0 0 1 0 6M4 20v-2a6 6 0 0 1 12 0v2m3-15v6m-3-3h6',emoji:'M22 12a10 10 0 1 1-20 0 10 10 0 0 1 20 0M8 14q4 6 8 0M8 9h.01M16 9h.01',stickers:'M4 3h16v11l-7 7H4zM13 21v-7h7',gif:'M2 5h20v14H2zM8 9H5v6h3v-3H7m4-3v6m4 0V9h4m-4 3h3', plus:'M12 4v16M4 12h16',more:'M4 12h1m6 0h1m6 0h1',file:'M5 2h9l5 5v15H5zm9 0v6h5',poll:'M4 20h17M6 16v-4m6 4V5m6 11V8',calendar:'M3 5h18v16H3zM7 3v4m10-4v4M3 10h18',mic:'M9 5a3 3 0 0 1 6 0v7a3 3 0 1 1-6 0zM5 11v1a7 7 0 0 0 14 0v-1m-7 8v3', logo: 'M3 4h7v10H3zM14 4h7v16h-7zM3 18h7v2H3z', Чаты: 'M3 4h18v13H9l-5 4v-4H3z', Контакты: 'M14 9a4 4 0 1 1-8 0 4 4 0 0 1 8 0M3 21v-2a7 7 0 0 1 14 0v2m1-15a4 4 0 0 1 0 8m1 2q3 1 3 5', Звонки: 'M5 3l4 4-2 3q2 5 7 7l3-2 4 4q-1 4-5 2Q5 17 2 7q-1-3 3-4z', Настройки: 'M3 6h18M3 12h18M3 18h18M8 3v6m8 0v6m-6 0v6', Профиль: 'M16 7a4 4 0 1 1-8 0 4 4 0 0 1 8 0M4 21a8 8 0 0 1 16 0', search: 'M15 15l6 6M17 10a7 7 0 1 1-14 0 7 7 0 1 1 14 0', send: 'M3 3l19 9-19 9 3-9zm3 9h15' };
export function Icon({ k }: {
    k: string;
}) { return <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d={icons[k]}/></svg>; }
function Brand() { return <div className="brand"><Icon k="logo"/><b>DIALOG</b></div>; }
export function Av({ u, big = false }: {
    u: U;
    big?: boolean;
}) {
  const visual = u.avatar&&u.avatar.startsWith('/api/')
    ? <img className={'av avatar-image'+(big?' big':'')} alt="" src={u.avatar}/>
    : <i aria-hidden="true" className={'av av'+u.id%7+(big?' big':'')}>{u.name.split(/\s+/).slice(0,2).map(s=>Array.from(s)[0]).join('').toLocaleUpperCase()}</i>;
  return typeof u.online!=='boolean'?visual:<span className="avatar-status">{visual}<span className="avatar-status-dot" data-online={u.online} role="img" aria-label={u.online?'В сети':'Не в сети'} title={u.online?'В сети':'Не в сети'}/></span>;
}
const handle=(s:string)=>s.trim().replace(/^@/,'').toLowerCase();
function Handle({value,reg=false}:{value?:string,reg?:boolean}){return <><label className={reg?undefined:'field'}>Имя пользователя<input name="username" required maxLength={33} defaultValue={value} placeholder="@dialog_user" autoComplete="off" autoCapitalize="none" spellCheck={false} aria-describedby="handle-help" pattern={String.raw`@?[A-Za-z0-9_\-]{3,32}`} title="От 3 до 32 латинских букв, цифр, дефисов или подчёркиваний."/></label><p className="handle-hint" id="handle-help">Для поиска: 3–32 латинские буквы, цифры, дефис или подчёркивание.</p></>}
// Consumed synchronously before mounting the app. No token is kept in startup
// state after transferring it to the currently displayed auth workflow.
let startupAction=takeAuthLink();

const cmp = (a: M, b: M) => a.id - b.id;
function merge(a: M[], b: M[]) { return [...new Map([...a, ...b].map(m => [m.id, m])).values()].sort(cmp); }
export function clock(x: string) { return new Date(x).toLocaleTimeString('ru-RU', { hour: '2-digit', minute: '2-digit' }); }
export function Header({ title, sub, u }: {
    title: string;
    sub: string;
    u?: U;
}) { return <header>{u && <Av u={u}/>}<div><h2 data-testid={u ? 'peer-name' : undefined}>{title}</h2><label>{sub}</label></div></header>; }
function Desk({ me, setMe, exit }: {
    me: U;
    setMe: (u: U) => void;
    exit: () => void;
}) {
    const [tab,T]=useState<Tab>('Чаты'),[contacts,Cs]=useState<C>(empty),[query,Q]=useState(''),[found,Fd]=useState<U[]>([]),[searching,Sr]=useState(false),[err,E]=useState(''),[online,O]=useState(false),[busy,B]=useState(false),[version,V]=useState(0),[profileNote,N]=useState('');
    const [card,showCard]=useState<number|null>(null),[callSlot,CallSlot]=useState<HTMLDivElement|null>(null),[stageSlot,StageSlot]=useState<HTMLDivElement|null>(null);
    const [chatObscured,setChatObscured]=useState(false);
    const friendsSeq=useRef(0),alive=useRef(true);
    async function friends(){const n=++friendsSeq.current;const c=await api<C>('contacts');if(alive.current&&n===friendsSeq.current)Cs({friends:c.friends||[],incoming:c.incoming||[],outgoing:c.outgoing||[],blocked:c.blocked||[]});return c.friends||[]}
    const [mobileList,showMobileList]=useState(false);
    const threads=useConversations(me,contacts.friends,tab==='Чаты',()=>{showMobileList(false);T('Чаты')},E,showCard,chatObscured), latest=useRef(threads);latest.current=threads;
    const choose=threads.openDM;
    useEffect(()=>{
      if(!online)return;
      const update=()=>{if(!document.hidden&&(!window.dialogDesktop||document.hasFocus()))void friends().catch(()=>{})};
      const timer=window.setInterval(update,30000);
      document.addEventListener('visibilitychange',update);
      return()=>{window.clearInterval(timer);document.removeEventListener('visibilitychange',update)};
    },[online,me.id]);
    useEffect(()=>{alive.current=true;let done=false,timer:ReturnType<typeof setTimeout>,ws:WebSocket|undefined,tries=0;
      const warn=(e:unknown)=>{if(!done)E(reason(e))};
      function connect(){if(done)return;ws=new WebSocket((location.protocol==='https:'?'wss:':'ws:')+'//'+location.host+'/api/ws');
        ws.onopen=()=>{if(done)return;O(true);tries=0;Promise.all([friends(),latest.current.reconnect()]).catch(warn)};
        ws.onmessage=e=>{if(done)return;try{const v=JSON.parse(e.data);window.dispatchEvent(new Event("dialog-calls-refresh"));if(v.type==='contacts'){friends().then(list=>latest.current.reconcileFriends(list)).catch(warn);V(n=>n+1)}else latest.current.event(v).catch(warn)}catch(e){warn(e)}};
        ws.onclose=()=>{if(done)return;O(false);timer=setTimeout(connect,Math.min(8000,400*2**Math.min(tries++,5)))}}
      Promise.all([friends(),latest.current.refresh()]).catch(warn);connect();return()=>{done=true;alive.current=false;clearTimeout(timer);ws?.close()}},[me.id]);
    useEffect(() => { if (!query.trim() || tab !== 'Контакты') {
        Fd([]);
        Sr(false);
        return;
    } let ok = true; Fd([]); Sr(true); const t = setTimeout(() => { api<U[]>('users?q=' + encodeURIComponent(query.trim())).then(x => { if (ok)
        Fd((x || []).filter(y => y.id !== me.id)); }).catch(e => { if (ok)
        E(reason(e)); }).finally(() => { if (ok)
        Sr(false); }); }, 220); return () => { ok = false; clearTimeout(t); }; }, [query, tab, me.id, version]);
    async function action(u: U, act: string) { if (busy)
        return; B(true); E(''); try {
        await api('friends/' + u.id + '/' + act, 'POST', {});
        await friends();
        V(v => v + 1);
    }
    catch (e) {
        E(reason(e));
    }
    finally {
        B(false);
    } }
    async function logout() { try {
        const callId=sessionStorage.getItem('dialog.active.call');if(callId)await api('calls/'+callId+'/leave','POST',{}).catch(()=>{});
        await api('logout', 'POST', {});
        exit();
    }
    catch (e) {
        E(reason(e));
    } }
    async function saveProfile(e: FormEvent<HTMLFormElement>) { e.preventDefault(); if (busy)
        return; B(true); E(''); N(''); const f = Object.fromEntries(new FormData(e.currentTarget)); try {
        setMe(await api<U>('me', 'PATCH', {...f,username:handle(String(f.username))}));
        N('Профиль сохранён.');
    }
    catch (e) {
        E(reason(e));
    }
    finally {
        B(false);
    } }
    function change(t: Tab) { showMobileList(t==='Чаты'); T(t); E(''); N(''); }
    function entry(u: U) { const relation = contacts.friends.some(p => p.id === u.id) ? 'friend' : contacts.incoming.some(p => p.id === u.id) ? 'in' : contacts.outgoing.some(p => p.id === u.id) ? 'out' : 'none'; return <div key={u.id} data-testid={'user-' + u.id} className="entry"><button className="profile-open" aria-label={'Профиль: '+u.name} onClick={()=>showCard(u.id)}><Av u={u}/></button><div><button className="name-open" onClick={()=>showCard(u.id)}><b>{u.name}</b></button><p>@{u.username}</p></div><div className="entry-actions">{contacts.blocked?.some(x=>x.id===u.id)?<button onClick={()=>showCard(u.id)}>Разблокировать</button>:relation === 'friend' ? <><button onClick={() => choose(u)}>Написать</button><ContactCall id={u.id} disabled={busy}/></> : relation === 'in' ? <><button disabled={busy} onClick={() => action(u, 'accept')}>Принять</button><button disabled={busy} onClick={() => action(u, 'reject')}>Отклонить</button></> : relation === 'out' ? <small>Заявка отправлена</small> : <button disabled={busy} onClick={() => action(u, 'request')}>Добавить</button>}</div></div>; }
    return <CallsLayer me={me} online={online} history={tab==="Звонки"} settings={tab==="Настройки"} slot={callSlot}
      unreadTotal={threads.unreadTotal} unreadFor={threads.unreadFor} onChatObscuredChange={setChatObscured} stageSlot={stageSlot} selection={threads.selection} friends={contacts.friends}
      openThread={c=>{showCard(null);threads.openCall(c.kind,c.targetId)}} incomingCall={()=>showCard(null)}><nav aria-label="Разделы"><Brand />{(['Чаты', 'Контакты', 'Звонки', 'Настройки', 'Профиль'] as Tab[]).map(k => <div key={k} className={tab === k ? 'current' : ''}><button aria-label={k} title={k} aria-current={tab === k ? 'page' : undefined} onClick={() => change(k)}><Icon k={k}/><span>{k}</span></button></div>)}</nav><DeskLayout account={me.id} sidebar={React.cloneElement(threads.sidebar,{id:"dialog-chat-list"})}><main data-mobile-chat-list={tab==='Чаты'&&(mobileList||!threads.panel)}><div ref={StageSlot} className="eye-slot"/>{err && <div className="notice" role="alert">{err} <button onClick={() => E('')} aria-label="Закрыть уведомление">×</button></div>}<div data-testid="connection" role="status" className={online ? 'sr-only' : 'notice'}>{online ? 'На связи' : 'Восстанавливаем соединение…'}</div>
    {tab==='Чаты'&&(threads.panel||<><Header title="Переписки" sub="Нет открытой переписки"/><section className="sheet empty-thread"><h2>Выберите переписку</h2><p>Откройте диалог в списке слева или найдите человека в контактах.</p><button onClick={()=>change('Контакты')}>Открыть контакты</button></section></>)}
    {tab === 'Контакты' && <><Header title="Контакты" sub="Контакты и заявки"/><section className="sheet"><label className="search person-search"><Icon k="search"/><input aria-label="Поиск пользователей" placeholder="Имя или @пользователь" value={query} onChange={e => Q(e.target.value)}/></label>{query.trim() ? <><h5>Результаты поиска</h5>{found.map(entry)}{!found.length && <p className="hint">{searching ? 'Ищем…' : 'Никого не найдено.'}</p>}</> : <>{contacts.incoming.length > 0 && <><h5>Входящие заявки · {contacts.incoming.length}</h5>{contacts.incoming.map(entry)}</>}{contacts.outgoing.length > 0 && <><h5>Исходящие заявки · {contacts.outgoing.length}</h5>{contacts.outgoing.map(entry)}</>}{(contacts.blocked||[]).length>0&&<><h5>Заблокированные</h5>{contacts.blocked!.map(entry)}</>}<h5>Мои контакты</h5>{contacts.friends.map(entry)}{!contacts.friends.length && <p className="hint">Найдите человека по имени и отправьте заявку в друзья.</p>}</>}</section></>}
    {tab === 'Профиль' && <><Header title="Профиль" sub="Личная учётная запись"/><section className="sheet"><OwnAvatar me={me} update={setMe}/><h1>{me.name}</h1><p>@{me.username}</p><hr /><form onSubmit={saveProfile}><label className="field">Имя<input name="name" defaultValue={me.name} required maxLength={64}/></label><Handle value={me.username}/><label className="field">О себе<input name="bio" defaultValue={me.bio} maxLength={240}/></label><button className="primary" disabled={busy}>Сохранить</button></form><p role="status">{profileNote}</p><button onClick={logout}>Выйти из аккаунта</button></section></>}
    {tab === 'Настройки' ? <><Header title="Настройки" sub="Параметры DIALOG"/><div className="settings-scroll" data-testid="settings-sections">
      <section className="sheet" aria-labelledby="prefs-appearance"><h2 id="prefs-appearance">Оформление</h2><ThemeControl/></section>
      <section className="sheet" aria-labelledby="prefs-account"><h2 id="prefs-account">Учётная запись</h2><p>{me.name} · {me.email || '@' + me.username}</p><div className="settings-account-actions"><button onClick={()=>change('Профиль')}>Открыть профиль</button><button onClick={logout}>Выйти из аккаунта</button></div></section>
      {window.dialogDesktop?.openSettings&&<section className="sheet" aria-labelledby="prefs-windows"><h2 id="prefs-windows">Приложение Windows</h2><p>Настройте уведомления, рингтон и голосовой оверлей для оконных и безрамочных игр.</p><button onClick={()=>void window.dialogDesktop?.openSettings()}>Уведомления и голосовой оверлей</button></section>}<AccountSecurity/><div ref={CallSlot} className="eye-tools-host"/></div></> : <>{tab==="Звонки"&&<Header title="Звонки" sub="История вызовов"/>}<div ref={CallSlot} className="eye-tools-host"/></>}</main></DeskLayout>{card!==null&&<UserCard key={card} id={card} self={me.id} friend={contacts.friends.some(x=>x.id===card)} incoming={contacts.incoming.some(x=>x.id===card)} outgoing={contacts.outgoing.some(x=>x.id===card)} close={()=>showCard(null)} onChange={async()=>{const list=await friends();await threads.reconcileFriends(list);V(n=>n+1)}} openDM={choose}/>}</CallsLayer>;
}
function App() {
    const [me, M] = useState<U | null | undefined>(undefined), [err, E] = useState('');
    const [link,L]=useState<{seq:number;action?:AuthAction}|null>(()=>{const action=startupAction;startupAction=null;return action?{seq:0,action}:null;});
    const nextLink=useRef(0);
    const clearAction=()=>L(v=>v&&v.action?{seq:v.seq}:v);
    useEffect(()=>{
      const fromLink=()=>{const action=takeAuthLink();if(action)L({seq:++nextLink.current,action})};
      window.addEventListener('hashchange',fromLink);return ()=>window.removeEventListener('hashchange',fromLink);
    },[]);
    const sync = useRef<BroadcastChannel|null>(null), checkId=useRef(0);
    function changed(u:U|null){++checkId.current;M(u);sync.current?.postMessage('changed')}
    async function check() { const n=++checkId.current; E(''); try {
        const r = await fetch('/api/me', { cache: 'no-store' });
        if(n!==checkId.current)return;
        if (r.status === 401) M(null);
        else if (r.ok){const u=await r.json();if(n===checkId.current)M(u);}
        else
            throw Error('Сервер недоступен.');
    }
    catch (e) {
        E(reason(e));
    } }
    useEffect(() => { const ch=new BroadcastChannel('dialog.session.v1');sync.current=ch;ch.onmessage=()=>{M(undefined);void check()};check(); const off = () => {++checkId.current;M(null)}; const focus = (e: KeyboardEvent) => { if (e.key !== 'F6')
        return; const regions = [...document.querySelectorAll('nav,aside,main,.auth')]; if (!regions.length)
        return; e.preventDefault(); const i = regions.findIndex(el => el.contains(document.activeElement)); (regions[(i + (e.shiftKey ? -1 : 1) + regions.length) % regions.length].querySelector('button:not(:disabled),input,textarea') as HTMLElement | null)?.focus(); }; window.addEventListener('session-ended', off); document.addEventListener('keydown', focus); return () => { ch.close();sync.current=null;window.removeEventListener('session-ended', off); document.removeEventListener('keydown', focus); }; }, []);
    // Explicit email link takes precedence over an existing session without
    // changing it; verification/reset never signs the recipient into an account.
    if(link)return <AuthFlow key={'link-'+link.seq} action={link.action} clearAction={clearAction} brand={<Brand/>} handleField={<Handle reg/>} done={u=>{L(null);changed(u)}}/>;
    if(me===undefined&&!err)return <BootPulse/>;
    if (me === undefined)
        return <div className="auth"><Brand /><p role="status">{err || 'Подключение…'}</p>{err && <button onClick={check}>Повторить</button>}</div>;
    return me ? <Desk key={me.id} me={me} setMe={M} exit={() => changed(null)}/> : <AuthFlow brand={<Brand/>} handleField={<Handle reg/>} clearAction={()=>{}} done={changed}/>;
}
// Text fields can match :focus-visible after a mouse click in Chromium. Track
// navigation intent, not ordinary typing, and leave the browser in charge of focus.
document.documentElement.dataset.inputMode='pointer';
document.addEventListener('pointerdown',()=>{document.documentElement.dataset.inputMode='pointer'},true);
document.addEventListener('keydown',e=>{if(['Tab','F6'].includes(e.key)) document.documentElement.dataset.inputMode='keyboard'},true);
initLineTheme();
createRoot(document.getElementById('app')!).render(<App />);
