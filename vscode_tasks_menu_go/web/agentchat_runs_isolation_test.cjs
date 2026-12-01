'use strict';
const test=require('node:test');
const assert=require('node:assert/strict');
require('./featuremods/agentproviderselector.js');
require('./featuremods/agentchat_runs_ui.js');

class FakeElement{
 constructor(tag){this.tag=tag;this.children=[];this.listeners={};this.value='';this.disabled=false;this.attributes={};this.hidden=false;this.textContent='';this.dataset={};}
 append(...nodes){this.children.push(...nodes);}
 replaceChildren(...nodes){this.children=[...nodes];}
 addEventListener(name,handler){(this.listeners[name]??=[]).push(handler);}
 setAttribute(name,value){this.attributes[name]=value;}
}

function deferred(){
 let resolve,reject;
 const promise=new Promise((res,rej)=>{resolve=res;reject=rej;});
 return {promise,resolve,reject};
}

function buildUI({jsonFetch}){
 const document={createElement:tag=>new FakeElement(tag),head:new FakeElement('head'),body:new FakeElement('body')};
 globalThis.document=document;
 const selectorMount=new FakeElement('div'),runsMount=new FakeElement('div');
 const ui=globalThis.TaskMenuAgentRunsUI.create({document,selectorMount,runsMount,jsonFetch});
 return {ui,document,selectorMount,runsMount};
}

test('a poll started for one conversation never renders another conversation data',async()=>{
 const runsResponse=deferred();
 const sessionResponse=deferred();
 const jsonFetch=async(url)=>{
  if(url==='/api/agent/runs')return await runsResponse.promise;
  if(url.startsWith('/api/agent/sessions/'))return await sessionResponse.promise;
  throw new Error('unexpected request '+url);
 };
 const {ui,runsMount}=buildUI({jsonFetch});
 const sessionA={id:'conv-a',provider_id:'composer',model_id:'composer-2.5'};
 const sessionB={id:'conv-b',provider_id:'gpt',model_id:'gpt-6.1-sol'};
  // The poll for conversation A stays in flight while the user switches away.
  const pendingA=ui.selectConversation(sessionA);
  await ui.selectConversation(sessionB);
  // Now let the stale conversation A responses arrive.
  runsResponse.resolve({runs:[{spec:{run_id:'run-a',conversation_id:'conv-a',provider_id:'composer',model_id:'composer-2.5'},status:'running',history:[],events:[]}]});
  sessionResponse.resolve({session:{tool_calls:[]}});
  await pendingA;
  await new Promise(resolve=>setTimeout(resolve,20));
  const rendered=runsMount.children.filter(node=>node.className==='agentchat-run-card');
  assert.equal(rendered.length,0,'a stale conversation poll painted run cards');
});


test('Run Manager database review uses independent unchecked checkboxes and exact partial selection',async()=>{
 const request={profile_id:'db',database:'main',reason:'fixture',tables:[{table:'items',operations:['insert','delete']}]};
 const spec={run_id:'run-db',conversation_id:'conv-db',attempt_id:'attempt-1',context_snapshot_id:'snapshot-1',provider_id:'gpt',model_id:'model',parent_turn_id:'turn-1'};
 const call={type:'function_call',call_id:'call-db',name:'taskdeck_database_permission',arguments:JSON.stringify(request),origin_run_id:spec.run_id,provider_id:spec.provider_id,model_id:spec.model_id,parent_turn_id:spec.parent_turn_id};
 const digest=require('node:crypto').createHash('sha256').update(call.arguments).digest('hex');
 const binding={attempt_id:spec.attempt_id,input_snapshot_id:spec.context_snapshot_id,call_id:call.call_id,arguments_sha256:digest};
 let reviewBinding=binding,run={spec,status:'waiting_tool',history:[call],events:[]},challenge='review-1',decision;
 const jsonFetch=async(url,opts)=>{
  if(url==='/api/agent/runs')return {runs:[run],database_tools_enabled:true,database_review_bindings:{[spec.run_id]:reviewBinding}};
  if(url==='/api/agent/sessions/conv-db')return {session:{revision:7,tool_calls:[]}};
  if(url.endsWith('/database-permission')){
   const body=JSON.parse(opts.body);
   assert.equal(body.attempt_id,spec.attempt_id);
   assert.equal(body.input_snapshot_id,spec.context_snapshot_id);
   assert.equal(body.expected_revision,7);
   assert.equal(body.arguments_sha256,require('node:crypto').createHash('sha256').update(call.arguments).digest('hex'));
   if(body.action==='prepare')return {challenge,review_revision:7,attempt_id:spec.attempt_id,input_snapshot_id:spec.context_snapshot_id,arguments_sha256:digest,profile_name:'Fixture',request};
   decision=body;run={...run,status:'completed',history:[call,{type:'function_call_output',call_id:call.call_id,content:'{}'}]};
   return {run};
  }
  throw new Error('unexpected '+url);
 };
 const {ui,runsMount}=buildUI({jsonFetch});
 const walk=node=>[node,...node.children.flatMap(walk)];
 const nodes=()=>walk(runsMount);
 const button=text=>nodes().find(n=>n.tag==='button'&&n.textContent===text);
 const checks=()=>nodes().filter(n=>n.type==='checkbox');
 try{
  await ui.selectConversation({id:'conv-db',provider_id:'gpt',model_id:'model'});
  assert.equal(checks().length,2);
  assert.ok(checks().every(n=>!n.checked&&n.disabled));
  await button('Review exact request').onclick();
  assert.ok(checks().every(n=>!n.checked&&!n.disabled));
  checks()[0].checked=true;checks()[0].onchange();
  await ui.refresh();
  assert.equal(checks()[0].checked,true);
  assert.equal(checks()[1].checked,false);
  reviewBinding={...binding,attempt_id:'stale-attempt'};await ui.refresh();
  assert.equal(button('Review exact request').disabled,true,'stale server binding must block review');
  assert.ok(checks().every(n=>!n.checked&&n.disabled),'stale binding clears selection');
  reviewBinding=binding;await ui.refresh();
  challenge='review-2';await button('Review exact request').onclick();
  assert.ok(checks().every(n=>!n.checked),'new challenge clears selections');
  checks()[0].checked=true;checks()[0].onchange();
  const reason=nodes().find(n=>n.tag==='textarea');reason.value='Only insert';reason.oninput();
  await ui.refresh();assert.equal(nodes().find(n=>n.tag==='textarea').value,'Only insert');
  await button('Grant selected').onclick();
  assert.deepEqual(decision.selected,[{table:'items',operation:'insert'}]);
  assert.equal(decision.challenge,'review-2');
  assert.equal(decision.owner_reason,'Only insert');
  assert.equal(decision.confirm_external,true);
 }finally{await ui.selectConversation(null);}
});
