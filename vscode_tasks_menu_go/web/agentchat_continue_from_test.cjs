'use strict';
const test=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs');
const path=require('node:path');
const vm=require('node:vm');
const source=fs.readFileSync(path.join(__dirname,'featuremods/agentchat.js'),'utf8');
const start=source.indexOf('async function agentStopAndContinueFrom(');
const end=source.indexOf('// The current canonical revision',start);
assert.ok(start>=0&&end>start);
const ctx={};
vm.runInNewContext(source.slice(start,end)+'\nthis.continueFrom=agentStopAndContinueFrom;',ctx);
const item={type:'assistant',content:'correct response'};
const input={id:'source',index:1,item,keepAssistant:true};
const history=[{type:'user',content:'correct prompt'},item,{type:'user',content:'wrong prompt'}];
const snapshot=(revision,status,phase)=>({session:{id:'source',revision,status,provider_run:{phase},history}});
const conflict=message=>Object.assign(Error(message),{httpStatus:409});
const fixture=({reads,posts=[],cancelResult={cancelled:true,status:'requesting_ai'},busy=()=>false})=>{
 const calls=[],notices=[];let i=0,j=0;
 const deps={isCurrent:()=>true,isBusy:busy,notice:m=>notices.push(m),wait:async()=>{},fetch:async(url,opts)=>{
  calls.push({url,method:opts.method||'GET',body:opts.body?JSON.parse(opts.body):null});
  if(url.endsWith('/cancel'))return cancelResult;
  if(url.endsWith('/continue-from')){const result=posts[j++];if(result instanceof Error)throw result;return result||{session:{id:'fork'}};}
  if(!opts.method)return reads[Math.min(i++,reads.length-1)];
  throw Error('unexpected request');
 }};
 return {calls,notices,deps};
};
test('stop active inference once, wait, retry explicit busy admission with fresh revision',async()=>{
 const f=fixture({reads:[snapshot(1,'requesting_ai','sending'),snapshot(2,'requesting_ai','sending'),snapshot(3,'cancelled','unknown'),snapshot(4,'cancelled','unknown')],posts:[conflict('provider request is still stopping; retry when local cancellation finishes'),{session:{id:'fork'}}]});
 const result=await ctx.continueFrom(input,f.deps);
 assert.equal(result.session.id,'fork');
 const posts=f.calls.filter(c=>c.method==='POST');
 assert.deepEqual(posts.map(c=>c.url),['/api/agent/sessions/source/cancel','/api/agent/sessions/source/continue-from','/api/agent/sessions/source/continue-from']);
 assert.deepEqual(posts.slice(1).map(c=>c.body.expected_revision),[3,4]);
 assert.ok(posts.slice(1).every(c=>c.body.history_index===1&&c.body.keep_assistant));
});
test('settled conversation continues without Stop',async()=>{
 const f=fixture({reads:[snapshot(5,'completed','completed')]});
 await ctx.continueFrom(input,f.deps);
 assert.equal(f.calls.filter(c=>c.method==='POST').length,1);
 assert.match(f.calls.at(-1).url,/continue-from$/);
});
test('ambiguous continuation failure is never retried',async()=>{
 const f=fixture({reads:[snapshot(5,'completed','completed')],posts:[Error('network disconnected')]});
 await assert.rejects(ctx.continueFrom(input,f.deps),/network disconnected/);
 assert.equal(f.calls.filter(c=>c.method==='POST').length,1);
});
test('native operation is not cancelled or hidden by the continuation',async()=>{
 const f=fixture({reads:[snapshot(5,'requesting_ai','sending')],cancelResult:{cancelled:false,status:'waiting_tool',patch_execution_untouched:true,note:'review native work'}});
 await assert.rejects(ctx.continueFrom(input,f.deps),/review native work/);
 assert.deepEqual(f.calls.filter(c=>c.method==='POST').map(c=>c.url),['/api/agent/sessions/source/cancel']);
});
test('changed anchor after cancellation aborts without creating a fork',async()=>{
 const changed=snapshot(2,'cancelled','unknown');changed.session.history=[history[0],{...item,content:'other answer'}];
 const f=fixture({reads:[snapshot(1,'requesting_ai','sending'),changed]});
 await assert.rejects(ctx.continueFrom(input,f.deps),/selected message changed/);
 assert.equal(f.calls.filter(c=>c.method==='POST').length,1);
});
test('a non-retryable native or database conflict is shown immediately',async()=>{
 const f=fixture({reads:[snapshot(5,'cancelled','unknown')],posts:[conflict('database write outcome is unresolved; reconcile it first')]});
 await assert.rejects(ctx.continueFrom(input,f.deps),/database write outcome/);
 assert.equal(f.calls.filter(c=>c.method==='POST').length,1);
});


test('incomplete archive requires explicit confirmation before retrying',async()=>{
 const f=fixture({reads:[snapshot(5,'cancelled','unknown'),snapshot(5,'cancelled','unknown')],posts:[conflict('ordered history archive cannot be fully restored: legacy_order_unavailable; original retained'),{session:{id:'fork'}}]});
 let asked=0;f.deps.confirmPartial=reason=>{asked++;assert.match(reason,/legacy_order_unavailable/);return true;};
 await ctx.continueFrom(input,f.deps);
 assert.equal(asked,1);
 assert.deepEqual(f.calls.filter(c=>c.method==='POST').map(c=>c.body.allow_partial_archive),[false,true]);
});
test('declined partial archive does not retry or create a fork',async()=>{
 const f=fixture({reads:[snapshot(5,'cancelled','unknown')],posts:[conflict('ordered history archive cannot be fully restored: archive_unavailable; original retained')]});
 f.deps.confirmPartial=()=>false;
 await assert.rejects(ctx.continueFrom(input,f.deps),/archive_unavailable/);
 assert.equal(f.calls.filter(c=>c.method==='POST').length,1);
});
