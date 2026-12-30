'use strict';
// A registered URI can only foreground the existing client. Do not parse,
// log, forward, or derive endpoints or user data from protocol arguments.
const accepted=new Set(['blackcodex-dialog://open','blackcodex-dialog://open/','blackcodex-dialog-08://open','blackcodex-dialog-08://open/']);
function fromArgs(argv){
 const a=argv.slice(1), n=a.indexOf('--dialog-open');
 if(n<0)return a.some(x=>/^blackcodex-dialog(?:-08)?:/i.test(x))?'reject':'normal';
 if(n!==0)return 'reject';
 const args=a[n+1]==='--'?a.slice(n+2):a.slice(n+1);
 return args.length===1&&accepted.has(args[0])?'open':'reject';
}
module.exports={fromArgs};
