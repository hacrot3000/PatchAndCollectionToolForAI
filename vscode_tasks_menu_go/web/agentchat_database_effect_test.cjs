'use strict';
const test=require('node:test'),assert=require('node:assert/strict'),fs=require('node:fs'),vm=require('node:vm');
const effectRequest={profile_id:'db',database:'fixture',reason:'review',tables:[{table:'parent',operations:['delete']}],review_delete_effects:'parent'};
const effectChoice={source:'parent',event:'delete',target:'child',operation:'update',constraint:'fk_child',rule:'SET NULL'};
function effectResponse(digest='a'.repeat(64)){
 return {effect_review:{graph_digest:digest,effects:[{...effectChoice}]},effect_metadata:{version:'mysql-delete-single-hop-v1',catalog:'fixture',source:'parent',event:'delete',graph_digest:digest,effects:[{target:'child',operation:'update',constraint:'fk_child',rule:'SET NULL',mappings:[{parent:'id',child:'parent_id',ordinal:1}]}]}};
}

class FakeElement{
 constructor(tag){this.tagName=tag;this.children=[];this.listeners={};this.attributes={};this.textContent='';}
 append(...nodes){this.children.push(...nodes);}
 replaceChildren(...nodes){this.children=nodes;}
 setAttribute(k,v){this.attributes[k]=v;}
 addEventListener(k,fn){(this.listeners[k]??=[]).push(fn);}
}
test('Legacy indirect review validates metadata, clears stale graph selections and supports denial',async()=>{
 const src=fs.readFileSync(require.resolve('./featuremods/agentchat.js'),'utf8');
 const start=src.indexOf('const agentDBPermissionDrafts=new Map();'),end=src.indexOf('async function showAgentDatabasePermissions()',start);
 assert.ok(start>=0&&end>start);
 const session={id:'conv',revision:7,status:'waiting_tool',history:[]},item={call_id:'call',arguments:JSON.stringify(effectRequest)},record={status:'pending',arguments_sha256:'digest'};
 let challenge='one',graph='a'.repeat(64),bad=false,requests=[];
 const local={agentActive:session.id,agentCurrentSession:session,agentSessionBusy:()=>false,agentHasRecordedToolOutput:()=>false,
  agentEl:(tag,cls,text)=>{const n=new FakeElement(tag);n.textContent=text||'';return n;},
  agentButton:(text,fn)=>{const n=new FakeElement('button');n.textContent=text;n.onclick=fn;return n;},
  agentApp:{jsonFetch:async(url,opts)=>{const body=JSON.parse(opts.body);requests.push(body);if(body.action==='prepare'){const result=effectResponse(graph);if(bad)result.effect_metadata.effects[0].target='unreviewed';return {challenge,review_revision:7,profile_name:'Fixture',...result};}return {};}},
  markAgentSessionBusy:()=>{},agentStartProgressPoll:()=>{},agentStopProgressPoll:()=>{},selectAgentSession:async()=>{},setAgentStatusNotice:()=>{},showAgentError:e=>{throw e;}
 };
 vm.runInNewContext(src.slice(start,end)+'\nthis.render=renderAgentDatabasePermission;',local);
 const make=()=>local.render(session,item,record,new FakeElement('div'));
 const walk=n=>[n,...n.children.flatMap(walk)],checks=n=>walk(n).filter(x=>x.tagName==='input'),button=(n,p)=>walk(n).find(x=>x.tagName==='button'&&x.textContent.startsWith(p)),tick=()=>new Promise(r=>setImmediate(r));
 let card=make();await tick();
 assert.equal(checks(card).length,2);assert.ok(checks(card).every(x=>!x.checked));assert.ok(walk(card).some(x=>x.textContent.includes('columns: id → parent_id')));
 const old=checks(card)[1],oldGrant=button(card,'Grant selected');card=make();old.checked=true;old.listeners.change[0]();await oldGrant.onclick();
 assert.equal(requests.length,1);assert.equal(checks(card)[1].checked,false);
 checks(card)[1].checked=true;checks(card)[1].listeners.change[0]();
 challenge='two';graph='b'.repeat(64);await button(card,'Refresh review').onclick();assert.ok(checks(card).every(x=>!x.checked));
 checks(card)[1].checked=true;checks(card)[1].listeners.change[0]();
 await button(card,'Grant selected').onclick();
 assert.deepEqual(requests.at(-1).selected,[]);assert.deepEqual(requests.at(-1).selected_effects,[effectChoice]);assert.equal(requests.at(-1).effect_graph_digest,graph);
 bad=true;card=make();await tick();assert.equal(checks(card).length,1);assert.ok(button(card,'Grant selected').disabled);
 await button(card,'Deny all').onclick();assert.equal(requests.at(-1).action,'decide');assert.deepEqual(requests.at(-1).selected,[]);assert.ok(!('selected_effects' in requests.at(-1)));
});
