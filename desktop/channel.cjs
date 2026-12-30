'use strict';
const path=require('node:path');
const NAME='BLACK CODEX DIALOG 0.8';
function layout(exe,appData,channel,paths=path){
 if(channel!=='installed'&&channel!=='portable')throw Error('Unknown DIALOG package type');
 const portable=channel==='portable';
 const profile=portable?paths.join(paths.dirname(exe),'Dialog08-Data'):paths.join(appData,NAME);
 return {portable,profile,name:NAME};
}
module.exports={layout,NAME};
