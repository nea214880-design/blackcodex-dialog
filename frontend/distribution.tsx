import React,{useEffect,useRef,useState} from 'react';
import {windowsDownloads, type WindowsDownloads} from './windows-downloads';
import './distribution.css';

// Downloads stay hidden unless an operator installs the approved release manifest.
export function DesktopDistribution(){
 const [downloads,setDownloads]=useState<WindowsDownloads|null>(null);
 const trigger=useRef<HTMLButtonElement>(null),modal=useRef<HTMLDialogElement>(null),closeButton=useRef<HTMLButtonElement>(null);
 useEffect(()=>{
  if(window.dialogDesktop)return;
  const controller=new AbortController();
  fetch('/windows-downloads.json',{cache:'no-store',credentials:'same-origin',signal:controller.signal})
   .then(r=>r.ok?r.json():null).then(m=>setDownloads(windowsDownloads(m))).catch(()=>{});
  return()=>controller.abort();
 },[]);
 if(window.dialogDesktop||!downloads)return null;
 function open(){
  const d=modal.current;if(!d||d.open)return;
  d.showModal();closeButton.current?.focus({preventScroll:true});
 }
 function containFocus(e:React.KeyboardEvent<HTMLDialogElement>){
  if(e.key!=='Tab')return;
  const items=Array.from(e.currentTarget.querySelectorAll<HTMLElement>('button:not([disabled]),a[href]'));
  const first=items[0],last=items[items.length-1];
  if(e.shiftKey&&document.activeElement===first){e.preventDefault();last?.focus();}
  else if(!e.shiftKey&&document.activeElement===last){e.preventDefault();first?.focus();}
 }
 return <div className="dialog-distribution" aria-label="Приложение Windows">
   <button ref={trigger} type="button" className="distribution-trigger" aria-haspopup="dialog" aria-controls="windows-download-dialog" onClick={open}>Скачать для Windows</button>
   <dialog id="windows-download-dialog" ref={modal} className="distribution-modal" aria-labelledby="windows-download-title" aria-describedby="windows-download-warning" onKeyDown={containFocus} onClose={()=>trigger.current?.focus({preventScroll:true})}>
    <div className="distribution-modal-heading">
     <h2 id="windows-download-title">DIALOG для Windows</h2>
     <button ref={closeButton} type="button" className="distribution-close" aria-label="Закрыть окно скачивания" onClick={()=>modal.current?.close()}>×</button>
    </div>
    <p className="distribution-version">Версия {downloads.tag} · Windows x64</p>
    <a className="distribution-download" href={downloads.portable} referrerPolicy="no-referrer">Скачать Portable x64</a>
    <p className="distribution-help">Распакуйте ZIP и запустите BlackCodexDialog.exe.</p>
    <div className="distribution-checksum"><span>SHA-256 · Portable</span><code>{downloads.portableSha256}</code></div>
    {downloads.setup&&<>
     <a className="distribution-download" href={downloads.setup} referrerPolicy="no-referrer">Скачать Setup x64</a>
     <div className="distribution-checksum"><span>SHA-256 · Setup</span><code>{downloads.setupSha256}</code></div>
     <a href="blackcodex-dialog-08://open" referrerPolicy="no-referrer">Открыть в приложении</a>
    </>}
    <p id="windows-download-warning" className="distribution-warning"><strong>UNSIGNED.</strong> Приложение пока без цифровой подписи. Windows может показать предупреждение SmartScreen. Не отключайте системную защиту.</p>
   </dialog>
 </div>;
}
