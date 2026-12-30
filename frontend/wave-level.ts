// No audio is captured here. Prefer the current microphone RTP receiver's reported level;
 // the SDK participant.audioLevel is the SFU's measured fallback when the RTP extension is unavailable.
type Publication={source?:string,track?:{source?:string;receiver?:RTCRtpReceiver}};
export function microphoneLevel(peer:{audioTrackPublications:Map<string,Publication>,audioLevel:number},now=performance.now()):number{
 let microphone=false,otherAudio=false;
 for(const pub of peer.audioTrackPublications.values()){
  if(!pub.track)continue;
  if((pub.source??pub.track.source)!=='microphone'){otherAudio=true;continue}
  microphone=true;
  const rx=pub.track?.receiver;
  if(!rx?.getSynchronizationSources)continue;
  try{
   const measured=rx.getSynchronizationSources().filter(s=>typeof s.audioLevel==='number'&&Number.isFinite(s.audioLevel));
   const fresh=measured.filter(s=>Number.isFinite(s.timestamp)&&now>=s.timestamp&&now-s.timestamp<=350);
   if(fresh.length)return Math.max(0,Math.min(1,Math.max(...fresh.map(s=>s.audioLevel!))));
   if(measured.length)return 0; // Do not sustain a stale packet's meter through a network gap.
  }catch{/* Receiver may have closed between an unsubscribe event and this tick. */}
 }
 return microphone&&!otherAudio&&Number.isFinite(peer.audioLevel)?Math.max(0,Math.min(1,peer.audioLevel)):0;
}
