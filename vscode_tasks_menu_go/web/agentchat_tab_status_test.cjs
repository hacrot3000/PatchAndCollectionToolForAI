'use strict';
const test=require('node:test'),assert=require('node:assert/strict'),vm=require('node:vm'),fs=require('node:fs');
require('./featuremods/agentchat_tab_status.js');
const {create,summarize,prefix}=globalThis.TaskMenuAgentTabStatus;
test('aggregate all conversations, prioritize owner input, ignore old terminal states while active',()=>{
 const c=summarize([{id:'a',state:'input'},{id:'b',state:'running'},{id:'c',state:'completed'}]);
 assert.equal(prefix(c),'❗1 ▶1');assert.equal(prefix(c,true),'🔔1 ▶1');
 assert.equal(prefix(summarize([{id:'c',state:'completed'}])),'✓1');
 assert.equal(prefix(summarize([{id:'d',state:'stopped'}])),'■1');
 assert.throws(()=>summarize([{id:'a',state:'input'},{id:'a',state:'running'}]));
});
function events(){const listeners=new Map();return {listeners,addEventListener(k,fn){listeners.set(k,fn);},removeEventListener(k){listeners.delete(k);}};}
test('hidden title pulses without fetching or losing state; focus refreshes and clears pulse',async()=>{
 const doc={...events(),hidden:true},win={...events(),matchMedia:()=>({matches:false})},timers=new Map();let n=0,fetches=0,shown='';
 let rows=[{id:'a',state:'input'},{id:'b',state:'running'}];
 const c=create({app:{taskData:{workspace:'w'},jsonFetch:async url=>{assert.equal(url,'/api/agent/conversations?activity=1');fetches++;return {activity:rows};}},doc,win,title:{setAgentPrefix:v=>shown=v},setTimer:(fn,ms)=>{timers.set(++n,{fn,ms});return n;},clearTimer:id=>timers.delete(id)});
 await c.refresh();assert.equal(shown,'❗1 ▶1');
 const blink=[...timers].find(([,v])=>v.ms===1500);assert.ok(blink);timers.delete(blink[0]);blink[1].fn();assert.equal(shown,'🔔1 ▶1');assert.equal(fetches,1);
 doc.hidden=false;rows=[{id:'a',state:'completed'}];doc.listeners.get('visibilitychange')();await new Promise(setImmediate);
 assert.equal(shown,'✓1');assert.ok(![...timers.values()].some(v=>v.ms===1500));
 c.dispose();assert.equal(timers.size,0);assert.equal(shown,'');
});
test('title suffix is preserved across activity and saved title changes',async()=>{
 let value='TaskDeck - Alpha',body;
 const doc={title:value,querySelector:()=>null};
 const win={...events(),prompt:()=> 'Beta'};
 const ctx={document:doc,window:win,localStorage:{removeItem(){}},setTimeout:()=>0,TaskMenuApp:{taskData:{workspace:'w'},jsonFetch:async(url,opts)=>{if(opts){body=JSON.parse(opts.body);value='Beta';}return {title:value};}}};
 vm.runInNewContext(fs.readFileSync(require.resolve('./featuremods/pagetitle.js'),'utf8')+'\nthis.edit=editConfiguredTitle;',ctx);
 ctx.TaskMenuPageTitle.setAgentPrefix('❗2');assert.equal(doc.title,'❗2 · TaskDeck - Alpha');
 await ctx.edit();assert.deepEqual(body,{title:'Beta'});assert.equal(doc.title,'❗2 · TaskDeck - Beta');
 ctx.TaskMenuPageTitle.setAgentPrefix('');assert.equal(doc.title,'TaskDeck - Beta');
});
