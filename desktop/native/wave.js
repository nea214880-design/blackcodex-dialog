'use strict';
// Time-domain envelope history, not a spectrum or procedural animation. No sampling or audio graph here.
(function(root){
 const N=17,STEP=50,HOLD=220,FADE=200; // 20 visual steps/s max, then completely idle
 const clamp=v=>Number.isFinite(v)?Math.max(0,Math.min(1,v)):0;
 function build(){return {values:Array(N).fill(0),last:-Infinity,now:-Infinity,advanced:-Infinity,to:0,smooth:0,alpha:0}}
 function push(s,level,time){if(!Number.isFinite(time))return;const a=clamp(level);s.to=Math.sqrt(a);s.now=time;if(a>0)s.last=time}
 function step(s,time){
  if(time-s.advanced<STEP)return s.alpha>0;
  const dt=Number.isFinite(s.advanced)?Math.max(1,Math.min(150,time-s.advanced)):STEP;
  s.advanced=time;
  const age=time-s.last,target=time-s.now<=HOLD?s.to:0;
  s.smooth+= (target-s.smooth)*(1-Math.exp(-dt/(target>s.smooth?45:105)));
  if(age>HOLD+FADE){s.smooth=0;s.alpha=0;s.values.fill(0);return false}
  s.alpha=clamp(1-Math.max(0,age-HOLD)/FADE);
  s.values.shift();s.values.push(s.smooth);return s.alpha>0;
 }
 const api={N,STEP,HOLD,FADE,build,push,step};
 if(typeof module!=='undefined'&&module.exports)module.exports=api;else root.DialogWave=api;
})(globalThis);
