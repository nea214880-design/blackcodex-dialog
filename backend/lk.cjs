// One local SDK RPC over anonymous pipes. Never log the input or JWT.
const {RoomServiceClient, AccessToken, TrackSource, TrackType} = require('livekit-server-sdk');
async function run(){
 const {url,key,secret,room,identity,action} = JSON.parse(require('node:fs').readFileSync(0,'utf8'));
 // Go passes a canonical loopback WS origin. Keep the one-shot SDK process
 // pinned to the same plaintext local HTTP origin, including on redirects.
 const match = typeof url === 'string' && /^ws:\/\/(127\.0\.0\.1|\[::1\]):([1-9][0-9]{0,4})$/.exec(url);
 if (!match || match[0] !== url || Number(match[2]) > 65535) throw Error();
 const origin = new URL(url.replace('ws:', 'http:')).origin;
 const baseFetch = globalThis.fetch.bind(globalThis);
 globalThis.fetch = (input,init) => {
   const target = new URL(input);
   if (target.protocol !== 'http:' || target.origin !== origin || target.username || target.password || target.hash) throw Error();
   return baseFetch(target,{...init,redirect:'error'});
 };
 const sdk = new RoomServiceClient(origin,key,secret,{failover:false});
 switch(action){
 case "list": return {rooms:(await sdk.listRooms()).map(r=>r.name)};
 case 'inspect': { // Private QA summary, never an HTTP endpoint or a token export.
   const rooms=await sdk.listRooms();
   const summary=[];
   for(const r of rooms){
     const peers=await sdk.listParticipants(r.name);
     summary.push({participants:peers.map(p=>({
       identity:/^[1-9][0-9]{0,15}$/.test(p.identity)?p.identity:'',
       audioTracks:p.tracks.filter(t=>t.type===TrackType.AUDIO).length,
       micTracks:p.tracks.filter(t=>t.type===TrackType.AUDIO&&t.source===TrackSource.MICROPHONE).length,
       cameraTracks:p.tracks.filter(t=>t.type===TrackType.VIDEO&&t.source===TrackSource.CAMERA).length,
       screenTracks:p.tracks.filter(t=>t.type===TrackType.VIDEO&&t.source===TrackSource.SCREEN_SHARE).length,
       screenAudioTracks:p.tracks.filter(t=>t.type===TrackType.AUDIO&&t.source===TrackSource.SCREEN_SHARE_AUDIO).length
     }))});
   }
   return {rooms:summary};
 }

 case 'create': await sdk.createRoom({name:room, emptyTimeout:120, departureTimeout:90,maxParticipants:64}); break;
 case 'delete': try{await sdk.deleteRoom(room)}catch(e){if(e.code!=='not_found')throw e} break;
 case 'remove':
   await sdk.removeParticipant(room,identity,{revokeTokenTs:BigInt(Math.floor(Date.now()/1000)+2)});
   if((await sdk.listParticipants(room)).some(p=>p.identity===identity))throw Error();
   break;
 case 'token': {
   if(!(await sdk.listRooms([room])).some(r=>r.name===room))throw Error();
   const t=new AccessToken(key,secret,{identity,ttl:60});
   // Fixed allow-list; room, active membership and consent verified by Go before this private RPC.
   t.addGrant({room,roomJoin:true,canPublish:true,canSubscribe:true,canPublishData:false,canPublishSources:[TrackSource.MICROPHONE,TrackSource.CAMERA,TrackSource.SCREEN_SHARE,TrackSource.SCREEN_SHARE_AUDIO],canUpdateOwnMetadata:false});
   return {token:await t.toJwt(),url,identity};
 }
 default: throw Error()
 }
 return {ok:true};
}
run().then(result=>process.stdout.write(JSON.stringify(result))).catch(()=>{process.exitCode=1});
