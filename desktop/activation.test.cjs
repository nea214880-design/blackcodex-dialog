'use strict';
const test=require('node:test'),assert=require('node:assert/strict'),A=require('./activation.cjs');
test('launch/tray and exact foreground URI only',()=>{
 for(const a of [[],['--in-tray']])assert.equal(A.fromArgs(['app',...a]),'normal');
 for(const u of ['blackcodex-dialog://open','blackcodex-dialog://open/','blackcodex-dialog-08://open','blackcodex-dialog-08://open/'])assert.equal(A.fromArgs(['app','--dialog-open','--',u]),'open');
 for(const u of ['', 'https://x','blackcodex-dialog://open/private','blackcodex-dialog://open?secret=x','blackcodex-dialog://open/#x','blackcodex-dialog://user@open','blackcodex-dialog://open:55','blackcodex-dialog-08://open?x=1','blackcodex-dialog-08://other','blackcodex-dialog://other','BLACKCODEX-DIALOG://open',' blackcodex-dialog://open'])assert.equal(A.fromArgs(['app','--dialog-open','--',u]),'reject');
 for(const a of [['blackcodex-dialog://open'],['--dialog-open'],['--dialog-open','--','blackcodex-dialog://open','extra'],['unexpected','--dialog-open','blackcodex-dialog://open']])assert.equal(A.fromArgs(['app',...a]),'reject')
});
