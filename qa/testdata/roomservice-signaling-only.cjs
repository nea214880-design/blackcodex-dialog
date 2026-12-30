// Test-only RoomService boundary. No JWT, media, ports, network, or release inclusion.
'use strict';
const fs=require('node:fs'),path=require('node:path');
const p=path.join(__dirname,'r1-test-sfu-state.json');
const {action,room,identity}=JSON.parse(fs.readFileSync(0,'utf8'));
let state={};if(fs.existsSync(p))state=JSON.parse(fs.readFileSync(p,'utf8'));
if(action==='create'){
 if(!/^dialog-[A-Za-z0-9_-]+$/.test(room)) throw Error('test room id');
 state[room]=true;
}else if(action==='delete')delete state[room];
else if(action==='remove'){
 if(!state[room])process.exit(1);
}else if(action==='list'){
 process.stdout.write(JSON.stringify({rooms:Object.keys(state)}));process.exit(0);
}else if(action==='token'){
 // Intentionally refuse. This fixture must never be treated as an audio-capable SFU.
 process.exit(1);
}else process.exit(1);
fs.writeFileSync(p,JSON.stringify(state),{mode:0o600});
process.stdout.write('{"ok":true}');
