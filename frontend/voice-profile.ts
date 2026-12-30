// Retain the former 64 kbit/s preset, without application-side bandwidth locking.
export const VOICE_MAX_BPS=64_000;
export function voicePublishOptions(){
 return {source:'microphone',audioPreset:{maxBitrate:VOICE_MAX_BPS},forceStereo:false,red:true,dtx:true};
}
