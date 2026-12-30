import {useEffect,useRef,useState} from 'react';
export type DesktopPerson={id:number,name:string,avatar?:string};
type DesktopIncoming=DesktopPerson&{mode:'voice'|'video';group:boolean;inviteOnly:boolean};
type NativeAction={id:string;action:'accept'|'decline'};
type Snapshot={inCall?:boolean;incoming:(DesktopIncoming&{avatar?:string})|null;speakers:DesktopPerson[];unread:number};
type Raw={inCall?:boolean;incoming:DesktopIncoming|null;speakers:DesktopPerson[];unread:number};
type Bridge={
 getVisibility:()=>Promise<boolean>;
 overlayLevels?:(rows:{id:string,level:number}[])=>void;
 getPrefs?:()=>Promise<{overlay?:boolean}>;
 onPrefs?:(fn:(prefs:{overlay?:boolean})=>void)=>()=>void;
 onVisibility:(cb:(visible:boolean)=>void)=>()=>void;
 openSettings:()=>Promise<boolean>;
 chatState:(s:{account:number;active:string}|null)=>void;
 message:(s:{account:number;chat:string;id:number;from:number;sender:string;text:string})=>void;
 onChat:(cb:(key:string)=>void)=>()=>void;
 publish:(state:Snapshot)=>void;
 onAction:(callback:(message:NativeAction)=>void)=>()=>void;
 onPrepareQuit?:(callback:()=>void)=>()=>void;
 quitReady?:()=>void;
};
declare global{interface Window{dialogDesktop?:Bridge}}
const thumbs=new Map<string,Promise<string|undefined>>();
function thumb(path:string){
 const key=path;
 if(thumbs.has(key))return thumbs.get(key)!;
 // Only process the existing account avatar endpoint through this renderer's
 // current origin. A packaged window never receives URLs or auth material.
 if(!/^\/api\/avatars\/[a-f0-9]{64}$/.test(path)&&!/^\/api\/files\/[a-f0-9]{64}$/.test(path))
  return Promise.resolve(undefined);
 const work=new Promise<string|undefined>(resolve=>{
  const img=new Image();
  let complete=false;
  const finish=(value?:string)=>{if(complete)return;complete=true;clearTimeout(timer);img.onload=null;img.onerror=null;resolve(value)};
  const timer=window.setTimeout(()=>finish(),950);
  img.onerror=()=>finish();
  img.onload=()=>{
   try{
    const c=document.createElement('canvas');c.width=64;c.height=64;
    const context=c.getContext('2d');const side=Math.min(img.naturalWidth,img.naturalHeight);
    if(!context||!side){finish();return}
    context.drawImage(img,(img.naturalWidth-side)/2,(img.naturalHeight-side)/2,side,side,0,0,64,64);
    const png=c.toDataURL('image/png');finish(png.length<32768?png:undefined);
   }catch{finish()}
  };
  img.src=path;
 });
 if(thumbs.size>=24)thumbs.delete(thumbs.keys().next().value!);
 thumbs.set(key,work);
 return work;
}
function noURL<T extends DesktopPerson>(person:T){return {...person,avatar:undefined}}
export function useDesktopCall(current:Raw,act:(message:NativeAction)=>void,onQuit:()=>Promise<void>){
 const bridge=window.dialogDesktop;
 const handler=useRef(act),quit=useRef(onQuit),data=useRef(current);handler.current=act;quit.current=onQuit;data.current=current;
 const [enhanced,Enhanced]=useState(false);
 const key=bridge?JSON.stringify(current):'';
 useEffect(()=>{
  if(!bridge)return;
  const off=bridge.onAction(v=>handler.current(v));
  const stop=bridge.onPrepareQuit?.(()=>{void quit.current().catch(()=>{}).finally(()=>bridge.quitReady?.())});
  Enhanced(true);
  return ()=>{off?.();stop?.();bridge.publish({incoming:null,speakers:[],unread:0});thumbs.clear()};
 },[bridge]);
 useEffect(()=>{
  if(!bridge)return;
  const x=data.current, snapshot:Snapshot={inCall:x.inCall===true,incoming:x.incoming?noURL(x.incoming):null,
   speakers:x.speakers.slice(0,6).map(noURL),unread:Math.min(999,Math.max(0,x.unread))};
  bridge.publish(snapshot);
  const candidates=[...(x.incoming?[x.incoming]:[]),...x.speakers.slice(0,6)];
  if(!candidates.some(p=>p.avatar))return;
  let live=true;
  void Promise.all(candidates.map(async p=>[p.id,p.avatar?await thumb(p.avatar):undefined] as const)).then(entries=>{
   if(!live||!entries.some(([,v])=>v))return;
   const by=new Map(entries);
   bridge.publish({inCall:snapshot.inCall,unread:snapshot.unread,incoming:snapshot.incoming?{...snapshot.incoming,avatar:by.get(snapshot.incoming.id)}:null,
    speakers:snapshot.speakers.map(p=>({...p,avatar:by.get(p.id)}))});
  });
  return()=>{live=false};
 },[bridge,key]);
 return enhanced;
}
