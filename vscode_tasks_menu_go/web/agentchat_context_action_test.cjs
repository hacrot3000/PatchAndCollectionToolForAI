'use strict';
const test=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs');
const path=require('node:path');
const vm=require('node:vm');
const source=fs.readFileSync(path.join(__dirname,'featuremods/agentchat.js'),'utf8');
function extract(name,next){
 const start=source.indexOf('function '+name+'('),end=source.indexOf(next,start);
 assert.ok(start>=0&&end>start);
 return source.slice(start,end);
}
const ctx={agentReceiptResendMatches:()=>false};
vm.runInNewContext(extract('agentContextActionLabel','function agentContinueFromControl')+extract('agentToolRenderVersion','// Auto-follow recent activity')+'\nthis.label=agentContextActionLabel;this.version=agentToolRenderVersion;',ctx);
const user={type:'user',content:'prompt'},reply={type:'assistant',content:'answer'};
test('last response offers start new conversation, earlier response offers continue',()=>{
 const history=[user,reply];
 assert.equal(ctx.label(history,1,true),'Start new conversation from here');
 history.push({type:'user',content:'later prompt'});
 assert.equal(ctx.label(history,1,true),'Continue from here');
 assert.equal(ctx.label(history,2,false),'Discard from here');
});
test('later tool history is also a suffix, not an empty context',()=>{
 const history=[user,reply,{type:'function_call',call_id:'x'}];
 assert.equal(ctx.label(history,1,true),'Continue from here');
});
test('virtualized row version changes when response stops being last',()=>{
 const session={history:[user,reply]};
 const before=ctx.version(reply,new Map(),new Map(),session);
 session.history.push({type:'user',content:'new prompt'});
 const after=ctx.version(reply,new Map(),new Map(),session);
 assert.notEqual(before,after);
 assert.match(after,/Continue from here$/);
 assert.equal(ctx.version(reply,new Map(),new Map(),session),after);
});
test('canonical index changes invalidate cached controls and missing items have no action',()=>{
 const session={history:[user,reply]};
 const before=ctx.version(reply,new Map(),new Map(),session);
 session.history.unshift({type:'user',content:'earlier'});
 assert.notEqual(ctx.version(reply,new Map(),new Map(),session),before);
 assert.equal(ctx.label(session.history,-1,true),'');
});
