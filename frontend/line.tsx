import React,{useEffect,useRef,useState} from 'react';
import './line.css';
import {DesktopDistribution} from './distribution';
type Theme='system'|'light'|'dark';
const preference='dialog.line.theme.v1';
type NativeThemeBridge={getPrefs?:()=>Promise<{theme?:unknown}|null>;onPrefs?:(fn:(p:{theme?:unknown})=>void)=>()=>void;setTheme?:(s:Theme)=>Promise<boolean>};
const desktopTheme=()=>window.dialogDesktop as NativeThemeBridge|undefined;
let themeBound=false;
function syncNativeTheme(){
 const d=desktopTheme();if(themeBound||!d?.getPrefs||!d.onPrefs)return;themeBound=true;
 let changed=false;
 function apply(v:{theme?:unknown}|null){const t=v?.theme;if(t!=='dark'&&t!=='light'&&t!=='system')return;
  try{localStorage.setItem(preference,t)}catch{}
  if(t==='system')delete document.documentElement.dataset.theme;else document.documentElement.dataset.theme=t;
  window.dispatchEvent(new CustomEvent('dialog:theme-sync',{detail:t}));}
 d.onPrefs(v=>{changed=true;apply(v)});
 void d.getPrefs().then(v=>{if(changed||!v)return;
  // R2 had separate Web and native selectors. Preserve explicit Web preference
  // on the first R3 launch if the native selector was left at its OS default.
  let saved=null;try{saved=localStorage.getItem(preference)}catch{}
  if(v.theme==='system'&&(saved==='dark'||saved==='light')&&d.setTheme){void d.setTheme(saved).catch(()=>{});return}apply(v);
 }).catch(()=>{});
}
export function initLineTheme():Theme {
  syncNativeTheme();
  try {
    const saved=localStorage.getItem(preference);
    if(saved==='light'||saved==='dark') {
      document.documentElement.dataset.theme=saved;
      return saved;
    }
  } catch { /* Optional local preference. */ }
  delete document.documentElement.dataset.theme;
  return 'system';
}
export function ThemeControl(){
  const [selected,update]=useState<Theme>(initLineTheme);
  function set(next:Theme){
    if(next==='system') delete document.documentElement.dataset.theme;
    else document.documentElement.dataset.theme=next;
    update(next);
    void desktopTheme()?.setTheme?.(next).catch(()=>{});
  }
  useEffect(()=>{
    function sync(event:StorageEvent){if(event.key===preference||event.key===null)update(initLineTheme());}
    window.addEventListener('storage',sync);
    const native=(e:Event)=>{const t=(e as CustomEvent<Theme>).detail;if(['light','dark','system'].includes(t))update(t)};
    window.addEventListener('dialog:theme-sync',native);return ()=>{window.removeEventListener('storage',sync);window.removeEventListener('dialog:theme-sync',native)};
  },[]);
  return <label className="line-theme-control">Тема оформления
    <select value={selected} onChange={event=>{
      const next=event.target.value as Theme;
      set(next);
      try {localStorage.setItem(preference,next)} catch { /* Keep current selection. */ }
    }}>
      <option value="system">Как в системе</option>
      <option value="light">Светлая</option>
      <option value="dark">Тёмная</option>
    </select>
  </label>;
}
export function LineButton({tone='neutral',className,...props}:React.ComponentPropsWithoutRef<'button'>&{tone?:'neutral'|'primary'}){
  return <button className={['line-button',tone==='primary'?'primary':'',className].filter(Boolean).join(' ')} {...props}/>;
}
export function AuthView({brand,mode,title,intro,busy,actions,children}:{
  brand:React.ReactNode;mode:string;title:string;intro:string;busy:boolean;actions:React.ReactNode;children:React.ReactNode;
}){
 const heading=useRef<HTMLHeadingElement>(null),initial=useRef(true);
 useEffect(()=>{
  if(!initial.current||mode!=='login')heading.current?.focus({preventScroll:true});
  initial.current=false;
 },[mode]);
 return <div className="auth line-auth auth-gate" data-mode={mode}>
  <div className="line-auth-cover" aria-hidden="true">
   <div className="auth-cover-brand">
    <span className="line-auth-mark"><svg viewBox="0 0 128 128" fill="none" stroke="currentColor" strokeWidth="2"><path d="M29 36h27v34H29zM72 36h27v56H72zM29 82h27v10H29z"/></svg></span>
    <div><small>BLACK CODEX</small><strong>DIALOG</strong></div>
   </div>
   <div className="auth-cover-message"><strong>Всегда на связи.</strong><p>Разговоры, сообщения и файлы<br/>в одном пространстве.</p></div>
   <span className="auth-cover-rule"/>
  </div>
  <section className="line-auth-main" aria-labelledby="dialog-auth-title">
   {brand}
   <h1 id="dialog-auth-title" tabIndex={-1} ref={heading}>{title}</h1>
   <p className="line-auth-intro">{intro}</p>
   {children}
   <div className="auth-navigation" aria-label="Действия с аккаунтом">{actions}</div>
   {(mode==='login'||mode==='register')&&<DesktopDistribution/>}
   <footer className="auth-legal" aria-label="Документы">
    <a target="_blank" rel="noopener noreferrer" referrerPolicy="no-referrer" href="/privacy.html">Конфиденциальность</a>
    <a target="_blank" rel="noopener noreferrer" referrerPolicy="no-referrer" href="/terms.html">Условия использования</a>
   </footer>
  </section>
 </div>;
}
