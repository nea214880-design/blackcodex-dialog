import React,{useEffect,useState} from 'react';
import {windowsDownloads, type WindowsDownloads} from './windows-downloads';
import './distribution.css';

// Downloads stay hidden unless an operator installs the approved release manifest.
export function DesktopDistribution(){
 const [downloads,setDownloads]=useState<WindowsDownloads|null>(null);
 useEffect(()=>{
  if(window.dialogDesktop)return;
  const controller=new AbortController();
  fetch('/windows-downloads.json',{cache:'no-store',credentials:'same-origin',signal:controller.signal})
   .then(r=>r.ok?r.json():null).then(m=>setDownloads(windowsDownloads(m))).catch(()=>{});
  return()=>controller.abort();
 },[]);
 if(window.dialogDesktop||!downloads)return null;
 return <div className="dialog-distribution" aria-label="Приложение Windows">
   <a href="blackcodex-dialog-08://open" referrerPolicy="no-referrer">Открыть в приложении</a>
   {downloads&&<>
     <a href={downloads.portable} referrerPolicy="no-referrer">Скачать Portable x64</a>
     <a href={downloads.setup} referrerPolicy="no-referrer">Скачать Setup x64</a>
     <small>UNSIGNED · Windows может показать предупреждение SmartScreen. Не отключайте системную защиту.</small>
   </>}
 </div>;
}
