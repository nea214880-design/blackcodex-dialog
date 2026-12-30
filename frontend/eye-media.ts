// BLACK CODEX DIALOG · 0.4. One media owner per joined room, outside the movable stage.
// Track capture is local, with explicit intent. Only the existing LK Room publishes.
import {useCallback, useEffect, useRef, useState} from 'react';
import {mediaMark} from './media-diagnostics';

export const SCREEN_PROFILES = [
 {id:'720-15',label:'720p · 15 FPS',width:1280,height:720,fps:15,bps:1_500_000},
 {id:'720-30',label:'720p · 30 FPS',width:1280,height:720,fps:30,bps:2_000_000},
 {id:'1080-30',label:'1080p · 30 FPS',width:1920,height:1080,fps:30,bps:5_000_000},
 {id:'1080-60',label:'1080p · до 60 FPS',width:1920,height:1080,fps:60,bps:8_000_000},
];
type Kind='camera'|'screen';
export type EyeVideo={id:string,kind:Kind,local:boolean,track:MediaStreamTrack};
type VideoPub={source?:string,isMuted?:boolean,isSubscribed?:boolean,
 track?:{mediaStreamTrack:MediaStreamTrack,replaceTrack?:(t:MediaStreamTrack,userProvidedTrack?:boolean)=>Promise<unknown>}};
type MediaRoom={
 localParticipant:{identity:string,publishTrack(t:MediaStreamTrack,o:object):Promise<VideoPub>,unpublishTrack(t:MediaStreamTrack):Promise<unknown>};
 remoteParticipants:Map<string,{identity:string,videoTrackPublications:Map<string,VideoPub>}>;
 on(name:string,f:()=>void):unknown;off(name:string,f:()=>void):unknown;
};
const videoEvents=['trackSubscribed','trackMuted','trackUnmuted','participantDisconnected','reconnected'];
const blank=()=>({videos:[] as EyeVideo[],cameraOn:false,sharing:false,shareAudio:false,actual:'',
 cameraBusy:false,screenBusy:false,previewBusy:false,previewTrack:null as MediaStreamTrack|null});
const live=(t?:MediaStreamTrack|null):t is MediaStreamTrack=>!!t&&t.readyState==='live';
const stop=(stream?:MediaStream)=>stream?.getTracks().forEach(t=>t.stop());
const videoOptions=(deviceId:string)=>({audio:false,video:{
 ...(deviceId?{deviceId:{exact:deviceId}}:{}),width:{ideal:1280},height:{ideal:720},frameRate:{ideal:30,max:30}
}});
function setting(track:MediaStreamTrack){
 const {width,height,frameRate}=track.getSettings();
 const size=width&&height?width+'×'+height:'';
 const frames=frameRate?Math.round(frameRate*10)/10+' FPS':'';
 return [size,frames].filter(Boolean).join(' · ');
}

class MediaSession {
 private closed=false;
 private camera?:MediaStreamTrack;
 private camPub?:VideoPub;
 private preview?:MediaStreamTrack;
 private screen?:MediaStreamTrack;
 private displayCapture?:MediaStream;
 private system?:MediaStreamTrack;
 private pending=new Set<MediaStreamTrack>();
 private cameraBusy=false;
 private previewBusy=false;
 private screenBusy=false;
 private camSeq=0;
 private shareSeq=0;
 private previewSeq=0;
 constructor(private room:MediaRoom,private notify:(x:ReturnType<typeof blank>)=>void,private error:(s:string)=>void,private resetCamera:()=>void){
  for(const name of videoEvents)room.on(name,this.repaint);
  room.on('trackUnsubscribed',this.repaintAfterUnsubscribe);
  room.on('disconnected',this.dispose);
  window.addEventListener('pagehide',this.dispose);
  this.repaint();
 }
 // SDK 2.23.0 emits before clearing the publication's current track.
 private repaintAfterUnsubscribe=()=>queueMicrotask(this.repaint);
 private repaint=()=>{
  if(this.closed)return;
  const videos:EyeVideo[]=[];
  const id=this.room.localParticipant.identity;
  if(live(this.camera))videos.push({id,kind:'camera',local:true,track:this.camera});
  if(live(this.screen))videos.push({id,kind:'screen',local:true,track:this.screen});
  for(const peer of this.room.remoteParticipants.values()){
   for(const p of peer.videoTrackPublications.values()){
    const track=p.track?.mediaStreamTrack;
    if(!live(track)||track.kind!=='video'||p.isMuted||p.isSubscribed===false)continue;
    const kind=p.source==='camera'?'camera':p.source==='screen_share'?'screen':null;
    if(kind&&!videos.some(v=>v.id===peer.identity&&v.kind===kind))
     videos.push({id:peer.identity,kind,local:false,track});
   }
  }
  this.notify({videos,cameraOn:live(this.camera),sharing:live(this.screen),shareAudio:live(this.system),
   actual:live(this.screen)?setting(this.screen):'',cameraBusy:this.cameraBusy,screenBusy:this.screenBusy,
   previewBusy:this.previewBusy,previewTrack:live(this.preview)?this.preview:null});
 };
 private forget(t?:MediaStreamTrack) {
  if(!t)return;
  this.pending.delete(t);
  // Release capture synchronously, including source loss and a slow/disconnected SFU.
  t.stop();
  void this.room.localParticipant.unpublishTrack(t).catch(()=>mediaMark('unpublish-failed'));
 }
 cancelPreview(){
  ++this.previewSeq;this.previewBusy=false;this.preview?.stop();this.preview=undefined;this.repaint();
 }
 async showPreview(device:string) {
  this.cancelPreview();
  if(this.closed||this.cameraBusy||this.camera)return;
  const token=this.previewSeq;
  this.previewBusy=true;this.repaint();
  try{
   const stream=await navigator.mediaDevices.getUserMedia(videoOptions(device));
   const track=stream.getVideoTracks()[0];
   if(this.closed||token!==this.previewSeq){stop(stream);return}
   if(!live(track)){stop(stream);throw Error()}
   this.preview=track;
   track.addEventListener('ended',()=>{if(this.preview===track){this.cancelPreview();this.resetCamera();this.error('Камера отключена. Выберите камеру и повторите проверку.')}},{once:true});
  }catch(e){if(!this.closed&&token===this.previewSeq){mediaMark('preview-failed',e);this.error('Предпросмотр недоступен. Проверьте камеру и разрешения.')}}
  finally{if(token===this.previewSeq){this.previewBusy=false;this.repaint()}}
 }
 togglePreview(device:string){if(this.previewBusy||this.preview)this.cancelPreview();else void this.showPreview(device)}
 stopCamera(){
  ++this.camSeq;
  const old=this.camera;this.camera=undefined;this.camPub=undefined;this.cameraBusy=false;
  this.forget(old);this.repaint();
 }
 async enableCamera(device:string,replace=false):Promise<boolean>{
  if(this.closed||this.cameraBusy||(!replace&&this.camera))return false;
  const cached=this.preview;
  this.preview=undefined;this.cancelPreview();
  const token=++this.camSeq,valid=()=>!this.closed&&token===this.camSeq;
  this.cameraBusy=true;this.repaint();
  let next:MediaStreamTrack|undefined;
  try{
   if(live(cached))next=cached;
   else{
    const stream=await navigator.mediaDevices.getUserMedia(videoOptions(device));
    next=stream.getVideoTracks()[0];
    if(!valid()){stop(stream);return false}
    if(!live(next)){stop(stream);throw Error()}
   }
   const candidate=next;
   this.pending.add(candidate);
   candidate.addEventListener('ended',()=>{
    if(!this.closed&&this.camera===candidate){
     this.stopCamera();this.resetCamera();this.error('Камера отключена. Звук остаётся активным. Выберите камеру и включите её снова.');
    }
   },{once:true});
   const old=this.camera;
   const local=this.camPub?.track;
   if(old&&local?.replaceTrack){
    // User-provided track: ownership of both old and new sources remains here.
    await local.replaceTrack(candidate,true);
    if(!valid()||!live(candidate)){
     this.forget(candidate);
     if(valid())this.stopCamera();
     return false;
    }
    old.stop();
   }else{
    if(old){this.camera=undefined;this.camPub=undefined;this.forget(old)}
    const pub=await this.room.localParticipant.publishTrack(candidate,{source:'camera',videoCodec:'vp8',simulcast:true,
     videoEncoding:{maxBitrate:1_700_000,maxFramerate:30},degradationPreference:'balanced'});
    if(!valid()||!live(candidate)){this.forget(candidate);return false}
    this.camPub=pub;
   }
   this.pending.delete(candidate);this.camera=candidate;mediaMark('camera-published');return true;
  }catch(e){
   if(next){this.pending.delete(next);next.stop()}
   if(valid()){
    mediaMark('camera-failed',e);this.error(this.camera?'Не удалось переключить камеру. Предыдущая камера остаётся включённой.':'Камера недоступна. Проверьте устройство и разрешения. Звонок продолжается.');
   }
   return false;
  }finally{if(valid()){this.cameraBusy=false;this.repaint()}}
 }
 toggleCamera(device:string){if(this.camera)this.stopCamera();else void this.enableCamera(device)}
 async changeDevice(device:string){
  if(this.camera)return this.enableCamera(device,true);
  if(this.previewBusy||this.preview)await this.showPreview(device);
  return true;
 }
 stopScreen(){
  ++this.shareSeq;
  const screen=this.screen,audio=this.system;
  this.screen=undefined;this.system=undefined;this.screenBusy=false;
  stop(this.displayCapture);this.displayCapture=undefined;
  this.forget(screen);this.forget(audio);this.repaint();
 }
 async share(profile:string,withAudio:boolean) {
  if(this.closed)return;
  if(this.screen||this.displayCapture){this.stopScreen();return}
  if(this.screenBusy)return;
  const choice=SCREEN_PROFILES.find(x=>x.id===profile)??SCREEN_PROFILES[0];
  const token=++this.shareSeq,valid=()=>!this.closed&&token===this.shareSeq;
  this.screenBusy=true;this.repaint();
  let stream:MediaStream|undefined;
  try{
   // Invoke the system picker in the original click event. Never auto-select or retry capture.
   // A best-effort W3C constraint is not proof of self-audio suppression.
   const sourceAudio:MediaTrackConstraints&{restrictOwnAudio:boolean}={restrictOwnAudio:true};
   const opts={video:{width:{ideal:choice.width,max:choice.width},height:{ideal:choice.height,max:choice.height},
    frameRate:{ideal:choice.fps,max:choice.fps}},audio:withAudio?sourceAudio:false,systemAudio:withAudio?'include':'exclude',
    selfBrowserSurface:'exclude',surfaceSwitching:'include'};
   stream=await navigator.mediaDevices.getDisplayMedia(opts);
   const screen=stream.getVideoTracks()[0],audio=stream.getAudioTracks()[0];
   if(!valid()){stop(stream);return}
   if(!live(screen)){stop(stream);throw Error()}
   this.displayCapture=stream;
   for(const t of stream.getTracks())if(t!==screen&&(t!==audio||!withAudio))t.stop();
   this.pending.add(screen);if(withAudio&&audio)this.pending.add(audio);
   screen.addEventListener('ended',()=>{
    if(valid())this.stopScreen()
   },{once:true});
   screen.contentHint=choice.fps>=30?'motion':'detail';
   await this.room.localParticipant.publishTrack(screen,{source:'screen_share',videoCodec:'vp8',simulcast:true,
    screenShareEncoding:{maxBitrate:choice.bps,maxFramerate:choice.fps,priority:'medium'},
    degradationPreference:choice.fps>=30?'balanced':'maintain-resolution'});
   if(!valid()||!live(screen)){this.forget(screen);stop(stream);if(valid())this.stopScreen();return}
   this.pending.delete(screen);this.screen=screen;this.screenBusy=false;mediaMark('screen-published');this.repaint();
   if(withAudio&&live(audio)){
    audio.addEventListener('ended',()=>{
     if(this.system===audio){this.system=undefined;this.forget(audio);this.repaint()}
    },{once:true});
    try{
     await this.room.localParticipant.publishTrack(audio,{source:'screen_share_audio',audioPreset:{maxBitrate:96_000},dtx:false,red:true});
     if(!valid()||!live(audio)||!live(screen)){this.forget(audio);return}
     this.pending.delete(audio);this.system=audio;mediaMark('screen-audio-published');
    }catch(e){
     this.pending.delete(audio);audio.stop();
     if(valid()){mediaMark('screen-audio-failed',e);this.error('Показ экрана продолжается без звука источника.')}
    }
   }else if(withAudio)this.error('Браузер или выбранный источник не предоставил звук. Экран передаётся без него.');
  }catch(e){
   stop(stream);
   if(valid()){
    this.displayCapture=undefined;
    mediaMark('screen-failed',e);
    this.error(e instanceof DOMException&&e.name==='NotAllowedError'?'Показ экрана отменён или не разрешён.':'Не удалось начать показ экрана. Звонок продолжается.');
   }
  }finally{
   for(const t of stream?.getTracks()??[])this.pending.delete(t);
   if(valid()){this.screenBusy=false;this.repaint()}
  }
 }
 dispose=()=>{
  if(this.closed)return;
  this.closed=true;
  for(const name of videoEvents)this.room.off(name,this.repaint);
  this.room.off('trackUnsubscribed',this.repaintAfterUnsubscribe);
  this.room.off('disconnected',this.dispose);window.removeEventListener('pagehide',this.dispose);
  this.cancelPreview();this.stopCamera();this.stopScreen();
  for(const t of this.pending)t.stop();this.pending.clear();this.notify(blank());
 };
}

export function useEyeMedia(room:unknown,active:boolean,initialCamera:boolean,onError:(s:string)=>void){
 const [state,setState]=useState(blank);
 const [cameraId,setDevice]=useState(''),[profile,setProfile]=useState<string>(SCREEN_PROFILES[0].id),[withAudio,setWithAudio]=useState(false);
 const session=useRef<MediaSession|null>(null),latest=useRef({onError,cameraId,initialCamera});
 latest.current={onError,cameraId,initialCamera};
 useEffect(()=>{
  if(!room||!active)return;
  const owner=new MediaSession(room as MediaRoom,setState,s=>latest.current.onError(s),()=>setDevice(''));
  session.current=owner;
  if(latest.current.initialCamera)void owner.enableCamera(latest.current.cameraId);
  return()=>{session.current=null;owner.dispose()};
 },[room,active]);
 // Source audio is a one-picker choice, never inherited by the next call.
 useEffect(()=>{if(!active)setWithAudio(false)},[active]);
 const cancelPreview=useCallback(()=>session.current?.cancelPreview(),[]);
 return {...state,cameraId,profile,setProfile,withAudio,setWithAudio,
  screenSupported:typeof navigator.mediaDevices?.getDisplayMedia==='function',
  setCameraId:(id:string)=>{
   const owner=session.current;if(!owner){setDevice(id);return}
   void owner.changeDevice(id).then(ok=>{if(ok&&session.current===owner)setDevice(id)});
  },
  togglePreview:()=>session.current?.togglePreview(cameraId),cancelPreview,
  toggleCamera:()=>session.current?.toggleCamera(cameraId),
  toggleScreen:()=>{void session.current?.share(profile,withAudio);setWithAudio(false)}
 };
}

