'use strict';
const test=require('node:test'),assert=require('node:assert/strict');
require('./featuremods/agentchat_notifications.js');
const {create,advance,parseSnapshot}=globalThis.TaskMenuAgentNotificationCore;
const scope='a'.repeat(32),other='b'.repeat(32);
const snapshot=(n,rows,s=scope)=>({scope:s,observed_at:new Date(1700000000000+n).toISOString(),activity:rows});
const row=(state,input_kind,event_key)=>({id:'conversation',state,input_kind,event_key});
function fixture(){
 const map=new Map(),storage={getItem:k=>map.get(k)||null,setItem:(k,v)=>map.set(k,v)};
 let lock=Promise.resolve();const locks={request:(_k,_o,fn)=>{const next=lock.then(fn);lock=next.catch(()=>{});return next;}};
 const sent=[],opened=[];let p='granted',hidden=true;
 const make=()=>create({storage,locks,permission:()=>p,requestPermission:async()=>p,background:()=>hidden,send:(title,options,click)=>sent.push({title,options,click}),open:(...args)=>opened.push(args)});
 return {make,sent,opened,storage,locks,setPermission:v=>p=v,setHidden:v=>hidden=v};
}
test('initial snapshot never notifies; exact transition deduplicates across tabs and reload',async()=>{
 const f=fixture(),a=f.make(),b=f.make();
 await a.observe(snapshot(1,[row('running')]),'w');
 await a.configure({enabled:true});
 await b.observe(snapshot(2,[row('running')]),'w');
 await Promise.all([a.observe(snapshot(3,[row('input','question','c'.repeat(32))]),'w'),b.observe(snapshot(4,[row('input','question','c'.repeat(32))]),'w')]);
 assert.equal(f.sent.length,1);assert.match(f.sent[0].title,/answer/);
 f.sent[0].click();assert.deepEqual(f.opened,[['conversation',scope,'w']]);
 const reload=f.make();await reload.observe(snapshot(5,[row('input','question','c'.repeat(32))]),'w');assert.equal(f.sent.length,1);
 await a.observe(snapshot(6,[row('input','approval','d'.repeat(32))]),'w');assert.equal(f.sent.length,2);
 await b.observe(snapshot(3,[row('running')]),'w');await b.observe(snapshot(7,[row('input','approval','d'.repeat(32))]),'w');assert.equal(f.sent.length,2);
 await a.observe(snapshot(8,[row('queued')]),'w');assert.equal(f.sent.length,2);
 await b.observe(snapshot(9,[row('completed')]),'w');assert.equal(f.sent.length,3);assert.match(f.sent[2].title,/turn finished/);
});
test('permission, background-only, preferences and scope isolation',async()=>{
 const f=fixture(),a=f.make();
 await a.observe(snapshot(1,[row('running')]),'w');await a.configure({enabled:true,failed:false});
 f.setHidden(false);await a.observe(snapshot(2,[row('input','question')]),'w');assert.equal(f.sent.length,0);
 f.setHidden(true);await a.observe(snapshot(3,[row('failed')]),'w');assert.equal(f.sent.length,0);
 await a.observe(snapshot(4,[row('attention')]),'w');assert.equal(f.sent.length,1);
 await a.observe(snapshot(5,[row('running')],other),'w');f.sent[0].click();assert.equal(f.opened.length,0);assert.equal(a.readPrefs().enabled,false);
 f.setPermission('denied');await assert.rejects(a.configure({enabled:true}));
});
test('no lock support means no notification and no opt-in; stale snapshot ignored',async()=>{
 const a=create({storage:{getItem:()=>null,setItem:()=>{throw Error('must not write');}},permission:()=> 'granted',background:()=>true,send:()=>{throw Error('must not send');}});
 await a.observe(snapshot(1,[row('running')]),'w');await assert.rejects(a.configure({enabled:true}));
 const s=parseSnapshot(snapshot(5,[row('completed')]));assert.equal(advance({at:s.at+1,rows:{}},s,false),null);
});
