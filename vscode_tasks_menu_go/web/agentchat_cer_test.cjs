'use strict';
// Exercise the actual production CER renderer in a small DOM fixture.
// All HTTP responses are synthetic; no command or provider is contacted.
const test=require('node:test');
const assert=require('node:assert/strict');
const vm=require('node:vm');
const fs=require('node:fs');
const path=require('node:path');
const source=fs.readFileSync(path.join(__dirname,'featuremods/agentchat.js'),'utf8');
const start=source.indexOf('const agentCommandRequestDrafts=new Map();');
const end=source.indexOf('\nfunction renderAgentTool(',start);
assert.ok(start>=0&&end>start);

class Element{
 constructor(tag,cls='',text=''){this.tag=tag;this.className=cls;this.textContent=text;this.children=[];this.dataset={};this.style={};this.scrolls=0;this.listeners={};this.value='';this.disabled=false;this.checked=false;this.isConnected=true;}
 append(...nodes){this.children.push(...nodes);}
 replaceChildren(...nodes){this.children=[...nodes];}
 insertBefore(node,ref){this.children.splice(this.children.indexOf(ref),0,node);}
 setAttribute(){}
 scrollIntoView(){this.scrolls++;}
 addEventListener(k,fn){(this.listeners[k]??=[]).push(fn);}
 input(value){this.value=value;for(const f of this.listeners.input||[])f();}
 querySelectorAll(selector){
  const matches=n=>{
   if(selector==='button'||selector==='textarea')return n.tag===selector;
   if(selector==='input,textarea,select')return ['input','textarea','select'].includes(n.tag);
   if(selector==='textarea[data-cer-script]')return n.tag==='textarea'&&'cerScript' in n.dataset;
   if(selector==='button[data-cer-outbound]')return n.tag==='button'&&'cerOutbound' in n.dataset;
   if(selector==='[data-cer-policy]')return 'cerPolicy' in n.dataset;
   if(selector==='[data-cer-review-dirty]')return 'cerReviewDirty' in n.dataset;
   throw Error('unsupported selector '+selector);
  };
  return walk(this).slice(1).filter(matches);
 }
}
const walk=n=>[n,...n.children.flatMap(walk)];
const tick=()=>new Promise(resolve=>setImmediate(resolve));
const button=(card,label)=>walk(card).find(n=>n.tag==='button'&&n.textContent===label);
const click=async(card,label)=>{
 const b=button(card,label);assert.ok(b,label);assert.equal(Boolean(b.disabled),false,label+' disabled');
 await b.onclick();await tick();await tick();
};
const clone=x=>JSON.parse(JSON.stringify(x));

for(const failure of [false,true])test(failure?'SSH unknown result sends directly and skips remaining block without replay':'CER sends directly with current notes and applied masks',async()=>{
 const block={id:'one',title:'Inspect',target:{type:'local'},shell:'sh',script:'printf fixture',timeout_seconds:10,capture:{mode:'full'}};
 let state={title:'Review',reason:'Fixture',revision:1,arguments_sha256:'args',ready_to_send:false,sealed:false,workspace_generation_changed:false,blocks:[{block,status:'pending',target_label:'Isolated local',can_execute:true,review_digest:'d1'}]};
 const requests=[];
 const confirmations=[];let consent=true;
 if(failure)state.blocks.push({block:{...block,id:'two',title:'Remaining'},status:'pending',target_label:'Isolated local',can_execute:true,review_digest:'other'});
 const session={id:'session',owner:'user:alice',project_id:'p',workspace:'/fixture',status:'waiting_tool',history:[]};
 const item={call_id:'call'};
 const record={status:'pending'};
 const endpoint='/api/agent/sessions/session/tools/call/command-request';
 const local={
  Map,Set,JSON,Array,Object,String,Boolean,Number,Math,encodeURIComponent,
  agentActive:session.id,agentSessionBusy:()=>false,agentHasRecordedToolOutput:()=>false,
  agentEl:(...a)=>new Element(...a),
  agentButton:(text,fn)=>{const b=new Element('button','',text);b.onclick=fn;return b;},
  agentOption:(value,label)=>{const n=new Element('option','',label);n.value=value;return n;},
  agentToolIO:(label,content)=>new Element('pre','',label+' '+content),
  window:{confirm:message=>{confirmations.push(message);return consent;}},setTimeout:()=>1,clearTimeout:()=>{},
  selectAgentSession:async()=>{},agentRunUI:{refresh:async()=>{}},continueAgentTool:async()=>{},showAgentError:e=>{throw e;},
  agentApp:{sharedMode:true,currentUser:{user_id:'alice',project_id:'rbac'},jsonFetch:async(url,opts)=>{
   assert.equal(url,endpoint);
   if(!opts){requests.push({method:'GET'});return clone(state);}
   const a=JSON.parse(opts.body);requests.push(a);
   assert.equal(a.revision,state.revision);assert.equal(a.arguments_sha256,state.arguments_sha256);
   if(a.action==='edit'){
    state.blocks[0].block=a.edited_block;state.blocks[0].review_digest='d2';
   }else if(a.action==='execute'){
    assert.equal(a.review_digest,'d2');assert.equal(a.confirm_execution,true);
    state.blocks[0]={...state.blocks[0],status:failure?'unknown':'success',can_execute:false,can_review_console:true,console:{console:'fixture\n',capture_mode:'full',returned_lines:1,total_lines:1},reviewed_capture:{mode:'full'},note:''};
    state.ready_to_send=!failure;
   }else if(a.action==='ack_unknown'){
    assert.equal(failure,true);assert.equal(a.note,'authentication denied');state.blocks[0].unknown_acknowledged=true;
   }else if(a.action==='finalize_review'){
    assert.equal(failure,true);assert.equal(a.confirm_finalize,true);assert.equal(state.blocks[0].unknown_acknowledged,true);state.blocks[1].status='rejected';state.ready_to_send=true;
   }else if(a.action==='review_console'){
    assert.equal(a.note,'operator checked');assert.deepEqual(a.redact,['fixture']);state.blocks[0].note=a.note;
   }else if(a.action==='preview'){
    assert.equal(state.ready_to_send,true);assert.equal(a.note,'final note');return {submission_digest:'sealed-preview',result:{note:a.note}};
   }else if(a.action==='send'){
    assert.equal(a.submission_digest,'sealed-preview');assert.equal(a.confirm_external,true);return {status:'accepted'};
   }else throw Error('unexpected '+a.action);
   state.revision++;return clone(state);
  }}
 };
 vm.runInNewContext(source.slice(start,end)+'\nthis.render=renderAgentCommandRequest;',local);
 const card=local.render(session,item,record,new Element('div'));await tick();
 assert.equal(requests.length,1,'shared renderer must consult the authenticated endpoint');
 const batchRow=walk(card).find(n=>n.className.split(' ').includes('agentchat-cer-batch-actions'));
 assert.ok(batchRow,'single batch action row');
 assert.deepEqual(batchRow.children.map(n=>n.textContent),failure?['Execute all pending','Execute all & send after finish','Reject all pending','Refresh request']:['Save edited script','Execute','Execute & auto send','Reject','Refresh request']);
 if(!failure){
  const fields=walk(card).filter(n=>n.tag==='fieldset');
  assert.equal(fields.length,1);
  assert.ok(fields[0].children.includes(batchRow),'single command has one action row inside its review');
  assert.ok(walk(fields[0]).some(n=>n.placeholder==='Additional notes for AI'));
  assert.equal(button(card,'Execute all pending'),undefined);
  assert.equal(button(card,'Reject all pending'),undefined);
 }
 assert.ok(batchRow.children.every(n=>n.tag==='button'),'no notes interrupt the button row');
 for(const removed of ['Command Execution Request','Review each exact script and target. Execute and Send are independent.','Unchecked: continue in one shell, preserving variables, exports and working directory. Checked: shell -e stops on unhandled errors.','Execute & send sends captured console output and current notes to the AI without another review. Cancel leaves the current block running.']){
  assert.ok(!walk(card).some(n=>n.textContent===removed),'obsolete label: '+removed);
 }
 assert.match(source,/agentchat-cer-batch-actions\{flex-wrap:nowrap;/);
 assert.match(source,/agentchat-cer-notice:empty\{display:none\}/);

 assert.equal(card.scrolls,1,'new CER card focused after loading');
 assert.equal(button(card,'Send results to AI').disabled,true,'no completed data yet');
 assert.equal(button(card,'Review results to send'),undefined,'no intermediate button');
 let script=walk(card).find(n=>n.dataset.cerScript==='one');
 const policy=walk(card).find(n=>n.dataset.cerPolicy==='one');
 policy.checked=true;for(const listener of policy.listeners.change||[])listener();
 assert.equal(button(card,'Execute').disabled,true,'policy change requires saving');
 assert.equal(button(card,failure?'Execute all pending':'Execute & auto send').disabled,true,'combined execution cannot bypass unsaved policy');
 script.input('printf edited');
 assert.equal(button(card,'Execute').disabled,true);assert.equal(button(card,failure?'Execute all pending':'Execute & auto send').disabled,true);
 await click(card,'Refresh request');
 script=walk(card).find(n=>n.dataset.cerScript==='one');assert.equal(script.value,'printf edited');
 assert.equal(walk(card).find(n=>n.dataset.cerPolicy==='one').checked,true,'policy draft retained');
 assert.equal(card.scrolls,1,'refresh must not steal scroll');
 await click(card,'Save edited script');
 assert.equal(state.blocks[0].block.script,'printf edited');
 assert.equal(state.blocks[0].block.stop_on_error,true);
 await click(card,'Execute');
 assert.equal(requests.filter(a=>a.action==='send').length,0);
 assert.equal(button(card,'Send results to AI').disabled,false,'completed result can be sent immediately');
 if(failure)walk(card).find(n=>n.placeholder==='What was verified / why the result is unknown').input('authentication denied');
 let review=walk(card).find(n=>n.tag==='details');
 let note=walk(review).find(n=>n.tag==='textarea'&&n.placeholder!=='One literal to redact per line; leave blank to keep saved rules');
 let mask=walk(review).find(n=>n.tag==='textarea'&&n!==note);
 note.input('operator checked');mask.input('fixture');
 assert.equal(button(card,'Send results to AI').disabled,true);
 await click(card,'Refresh request');
 review=walk(card).find(n=>n.tag==='details');
 note=walk(review).find(n=>n.tag==='textarea'&&n.placeholder!=='One literal to redact per line; leave blank to keep saved rules');
 mask=walk(review).find(n=>n.tag==='textarea'&&n!==note);
 assert.equal(note.value,'operator checked');assert.equal(mask.value,'fixture');
 assert.equal(button(card,'Send results to AI').disabled,true);
 await click(card,'Apply console review');
 walk(card).find(n=>n.placeholder==='Additional notes for AI').input('final note');
 assert.equal(button(card,'Review results to send'),undefined);
 assert.equal(requests.filter(a=>a.action==='preview'||a.action==='send').length,0);
 consent=false;
 await click(card,'Send results to AI');
 assert.equal(requests.filter(a=>a.action==='preview'||a.action==='send'||a.action==='finalize_review').length,0,'declining confirmation must not finalize or send');
 consent=true;
 await click(card,'Send results to AI');
 assert.equal(requests.filter(a=>a.action==='preview').length,1);
 assert.equal(requests.filter(a=>a.action==='finalize_review').length,failure?1:0);
 assert.equal(requests.filter(a=>a.action==='ack_unknown').length,failure?1:0);
 if(failure){assert.equal(state.blocks[0].status,'unknown');assert.equal(state.blocks[1].status,'rejected');assert.match(confirmations.at(-1),/UNKNOWN/);}

 assert.equal(requests.filter(a=>a.action==='execute').length,1);
 assert.equal(requests.filter(a=>a.action==='send').length,1);
});


for(const cancel of [false,true])test(cancel?'combined execute/send cancels future blocks without interrupting current':'combined execute/send uses one approval and no extra confirmation',async()=>{
 const b={id:'one',title:'First',target:{type:'local'},shell:'sh',script:'printf one',timeout_seconds:10,capture:{mode:'full'}};
 const state={title:'Batch',reason:'Fixture',revision:1,arguments_sha256:'args',ready_to_send:false,sealed:false,blocks:[{block:b,status:'pending',target_label:'Local',can_execute:true,review_digest:'one'},{block:{...b,id:'two'},status:'pending',target_label:'Local',can_execute:true,review_digest:'two'}]};
 let finish,nextPoll=null,nextDelay=0,failedReads=0;
 const posts=[],gets=[];let confirms=0,refreshes=0;let consoleLines=['line2','line3','line4','line5'];
 const session={id:'batch-session',status:'waiting_tool'};
 const endpoint='/api/agent/sessions/batch-session/tools/batch-call/command-request';
 const ctx={Map,Set,JSON,Array,Object,String,Boolean,Number,Math,Date,encodeURIComponent,
  agentActive:session.id,agentSessionBusy:()=>false,agentHasRecordedToolOutput:()=>false,
  agentEl:(...a)=>new Element(...a),agentButton:(label,fn)=>{const n=new Element('button','',label);n.onclick=fn;return n;},
  agentOption:(v,l)=>{const n=new Element('option','',l);n.value=v;return n;},agentToolIO:(l,v)=>new Element('pre','',l+' '+v),
  window:{confirm:()=>{confirms++;return true;}},setTimeout:(fn,delay)=>{nextPoll=fn;nextDelay=delay;return 1;},clearTimeout:()=>{nextPoll=null;},
  selectAgentSession:async()=>{refreshes++;},agentApp:{jsonFetch:async(url,opts)=>{
   if(!opts){gets.push(url);if(failedReads>0){failedReads--;throw Error('synthetic temporary disconnect');}const result=clone(state);if(url===endpoint+'?live_console=one'){result.live_console_block='one';result.live_console={lines:consoleLines};}return result;}
   const a=JSON.parse(opts.body);posts.push(a);
   if(url===endpoint+'-cancel'){
    assert.equal(a.batch_id,state.auto_batch_id);assert.equal(a.confirm_cancel,true);
    state.auto_batch_phase='cancelled';return {auto_batch_phase:'cancelled'};
   }
   assert.equal(url,endpoint);assert.equal(a.action,'execute_all_send');
   assert.equal(a.confirm_execution,true);assert.equal(a.confirm_external,true);
   assert.deepEqual(a.review_digests,{one:'one',two:'two'});assert.equal(a.note,'batch note');
   state.auto_batch_id=a.batch_id;state.auto_batch_phase='running';state.blocks[0].status='running';
   return new Promise(resolve=>{finish=()=>{
    delete state.auto_batch_id;delete state.auto_batch_phase;
    state.blocks[0].status='success';state.blocks[0].can_execute=false;state.revision++;
    if(cancel)resolve(clone(state));else resolve({session_id:session.id,status:'idle'});
   };});
  }}
 };
 vm.runInNewContext(source.slice(start,end)+'\nthis.render=renderAgentCommandRequest;',ctx);
 const card=ctx.render(session,{call_id:'batch-call'},{status:'pending'},new Element('div'));await tick();
 walk(card).find(n=>n.placeholder==='Additional notes for AI').input('batch note');
 const startButton=button(card,'Execute all & send after finish');assert.ok(startButton);assert.equal(startButton.disabled,false);
 const running=startButton.onclick();await tick();
 assert.equal(startButton.textContent,'Cancel auto-send');assert.equal(startButton.disabled,false);
 const progress=()=>walk(card).filter(n=>n.className==='agentchat-cer-progress-row').map(n=>[n.dataset.status,n.children[1].textContent]);
 assert.deepEqual(progress(),[['running','Running · 0s'],['pending','Pending']]);
 const panel=()=>walk(card).find(n=>n.className==='agentchat-cer-live-console');
 const toggle=()=>walk(card).find(n=>n.dataset.cerLiveToggle==='true');
 assert.equal(panel(),undefined,'console hidden by default');
 assert.ok(gets.every(url=>url===endpoint),'no live output requested while collapsed');
 assert.equal(toggle().disabled,false);
 toggle().onclick();assert.ok(panel());assert.ok(nextPoll);await nextPoll();await tick();
 assert.equal(gets.at(-1),endpoint+'?live_console=one');
 assert.equal(panel().textContent,'line2\nline3\nline4\nline5');
 const notice=()=>walk(card).find(n=>n.className.split(' ').includes('agentchat-cer-notice')).textContent;
 failedReads=6;
 for(let i=0;i<6;i++){
  assert.ok(nextPoll,'temporary disconnect must never stop active polling');
  await nextPoll();await tick();
  assert.deepEqual(progress(),[['running','Running · 0s'],['pending','Pending']]);
  assert.equal(panel().textContent,'line2\nline3\nline4\nline5','last confirmed console remains visible');
  assert.equal(posts.length,1,'status retries must never replay execution');
  assert.equal(nextDelay,Math.min(15000,1200*2**Math.min(i,4)));
  assert.doesNotMatch(notice(),/Live status unavailable|refresh to reconcile/i);
  if(i>=2)assert.match(notice(),/Reconnecting/);
 }
 assert.ok(nextPoll,'polling continues even after six failed reads');
 consoleLines=['line3','line4','line5','line6'];
 await nextPoll();await tick();assert.equal(panel().textContent,'line3\nline4\nline5\nline6');
 assert.equal(nextDelay,1200,'normal cadence restored after reconnect');assert.doesNotMatch(notice(),/Reconnecting/);
 toggle().onclick();assert.equal(panel(),undefined);
 await nextPoll();await tick();assert.equal(gets.at(-1),endpoint);
 toggle().onclick();await nextPoll();await tick();assert.ok(panel(),'can reopen live log');
 const row=walk(card).find(n=>n.className.split(' ').includes('agentchat-cer-batch-actions'));
 const progressPanel=walk(card).find(n=>n.className==='agentchat-cer-progress');
 assert.ok(walk(card).some(n=>n.children.includes(row)&&n.children[n.children.indexOf(row)-1]===progressPanel),'progress directly above controls');
 if(cancel){await startButton.onclick();assert.match(startButton.textContent,/cancelled/);}
 else{
  state.blocks[0].status='success';state.blocks[0].exit_code=0;state.blocks[1].status='running';state.blocks[1].elapsed_ms=2500;
  assert.ok(nextPoll);await nextPoll();await tick();
  assert.deepEqual(progress(),[['success','Completed · exit 0'],['running','Running · 2s']]);
  assert.equal(panel(),undefined,'completed block closes live console; next block remains collapsed');
  state.blocks[1].status='success';state.auto_batch_phase='sending';
  assert.ok(nextPoll);await nextPoll();await tick();
  assert.match(progressPanel.children[0].textContent,/Sending results.*2\/2/);
  assert.equal(startButton.disabled,true);
 }
 finish();await running;await tick();
 assert.equal(confirms,0,'combined action requires no extra confirmation');
 assert.equal(posts.length,cancel?2:1,'no second execute or send HTTP action');
 if(cancel){assert.equal(state.blocks[1].status,'pending');assert.equal(refreshes,0);assert.ok(button(card,'Send results to AI'));}
 else assert.equal(refreshes,1);
});

for(const switchChat of [false,true])test(switchChat?'CER batch completion never scrolls another conversation':'CER target badges, compact policy and one post-batch scroll',async()=>{
 const localBlock={id:'local',title:'Inspect local',target:{type:'local'},shell:'bash',script:'printf local',timeout_seconds:10,capture:{mode:'full'}};
 const sshBlock={...localBlock,id:'remote',title:'Inspect remote',target:{type:'ssh',profile_id:'m3'},script:'printf remote',timeout_seconds:70};
 const state={title:'Batch',reason:'Fixture',revision:1,arguments_sha256:'args',ready_to_send:false,sealed:false,blocks:[
  {block:localBlock,status:'pending',target_label:'Local workspace',can_execute:true,review_digest:'local-digest'},
  {block:sshBlock,status:'pending',target_label:'SSH: m3-local1 (root@m3-local1:22)',can_execute:true,review_digest:'remote-digest'}
 ]};
 const session={id:'cer-batch',status:'waiting_tool'};
 const jumps=[],posts=[];let finish;
 const ctx={Map,Set,JSON,Array,Object,String,Boolean,Number,Math,encodeURIComponent,
  agentActive:session.id,agentSessionBusy:()=>false,agentHasRecordedToolOutput:()=>false,
  agentEl:(...a)=>new Element(...a),agentButton:(label,fn)=>{const n=new Element('button','',label);n.onclick=fn;return n;},
  agentOption:(v,l)=>{const n=new Element('option','',l);n.value=v;return n;},agentToolIO:(l,v)=>new Element('pre','',l+' '+v),
  agentScrollToLatest:id=>jumps.push(id),
  window:{confirm:()=>true},setTimeout:()=>1,clearTimeout:()=>{},
  agentApp:{jsonFetch:async(url,opts)=>{
   if(!opts)return clone(state);
   const a=JSON.parse(opts.body);posts.push(a);
   assert.equal(a.action,'execute_all');assert.equal(a.confirm_execution,true);
   assert.deepEqual(a.review_digests,{local:'local-digest',remote:'remote-digest'});
   return new Promise(resolve=>{finish=()=>{
    state.blocks=state.blocks.map(v=>({...v,status:'success',can_execute:false}));
    state.revision++;state.ready_to_send=true;resolve(clone(state));
   };});
  }}
 };
 vm.runInNewContext(source.slice(start,end)+'\nthis.render=renderAgentCommandRequest;',ctx);
 const card=ctx.render(session,{call_id:'batch-call'},{status:'pending'},new Element('div'));await tick();
 const targets=walk(card).filter(n=>n.className==='agentchat-cer-target');
 assert.equal(targets.length,2);
 assert.equal(targets[0].dataset.targetType,'local');
 assert.equal(targets[0].children[0].textContent,'LOCAL');
 assert.equal(targets[1].dataset.targetType,'ssh');
 assert.equal(targets[1].children[0].textContent,'SSH');
 assert.equal(targets[1].children[1].textContent,state.blocks[1].target_label);
 assert.equal(targets[1].children[2].textContent,'bash · 70s');
 const policies=walk(card).filter(n=>n.className==='agentchat-cer-policy');
 assert.equal(policies.length,2);
 for(const p of policies){
  assert.equal(p.tag,'label');assert.equal(p.children.length,2);
  assert.equal(p.children[0].type,'checkbox');
  assert.equal(p.children[1].textContent,'Stop on error (dependent commands)');
 }
 await click(card,'Refresh request');
 assert.deepEqual(jumps,[],'refresh must not jump to latest');
 const executing=button(card,'Execute all pending').onclick();await tick();
 assert.equal(posts.length,1);assert.deepEqual(jumps,[],'no jump before execution finishes');
 if(switchChat)ctx.agentActive='another-conversation';
 finish();await executing;await tick();
 assert.deepEqual(jumps,switchChat?[]:[session.id]);
 assert.equal(button(card,'Execute all pending'),undefined);
 assert.ok(button(card,'Send results to AI'));
});


test('single command auto-send uses the reviewed digest and current notes exactly once',async()=>{
 const block={id:'one',title:'Inspect',target:{type:'local'},shell:'sh',script:'printf fixture',timeout_seconds:10,capture:{mode:'full'}};
 const state={title:'Review',reason:'Fixture',revision:1,arguments_sha256:'args',ready_to_send:false,sealed:false,blocks:[{block,status:'pending',target_label:'Local',can_execute:true,review_digest:'d1'}]};
 const session={id:'single-auto',status:'waiting_tool'};
 const posts=[];let finish,refreshes=0;
 const ctx={Map,Set,JSON,Array,Object,String,Boolean,Number,Math,Date,encodeURIComponent,
  agentActive:session.id,agentSessionBusy:()=>false,agentHasRecordedToolOutput:()=>false,
  agentEl:(...a)=>new Element(...a),agentButton:(label,fn)=>{const n=new Element('button','',label);n.onclick=fn;return n;},
  agentOption:(v,l)=>{const n=new Element('option','',l);n.value=v;return n;},agentToolIO:(l,v)=>new Element('pre','',l+' '+v),
  window:{confirm:()=>{throw Error('unexpected extra confirmation');}},setTimeout:()=>1,clearTimeout:()=>{},
  selectAgentSession:async()=>{refreshes++;},agentApp:{jsonFetch:async(url,opts)=>{
   if(!opts)return clone(state);
   const a=JSON.parse(opts.body);posts.push(a);
   assert.equal(a.action,'execute_all_send');assert.deepEqual(a.review_digests,{one:'d1'});
   assert.equal(a.note,'single note');assert.equal(a.confirm_execution,true);assert.equal(a.confirm_external,true);
   state.auto_batch_id=a.batch_id;state.auto_batch_phase='running';state.blocks[0].status='running';
   return new Promise(resolve=>{finish=()=>resolve({session_id:session.id,status:'idle'});});
  }}
 };
 vm.runInNewContext(source.slice(start,end)+'\\nthis.render=renderAgentCommandRequest;',ctx);
 const card=ctx.render(session,{call_id:'single-call'},{status:'pending'},new Element('div'));await tick();
 walk(card).find(n=>n.placeholder==='Additional notes for AI').input('single note');
 const startButton=button(card,'Execute & auto send');assert.ok(startButton);assert.equal(startButton.disabled,false);
 const running=startButton.onclick();await tick();
 assert.equal(startButton.textContent,'Cancel auto-send');assert.equal(posts.length,1);
 finish();await running;await tick();assert.equal(posts.length,1);assert.equal(refreshes,1);
});
