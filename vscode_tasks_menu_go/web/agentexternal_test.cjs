'use strict';
const test=require('node:test'),assert=require('node:assert/strict'),fs=require('node:fs'),vm=require('node:vm'),path=require('node:path');
const ctx={};vm.runInNewContext(fs.readFileSync(path.join(__dirname,'featuremods/agentexternal.js'),'utf8'),ctx);
const {createClient,createController}=ctx.TaskMenuExternalAgent;
const id='ext_1234567890123456';
test('client sends only fresh input and explicit engine; no native fallback',async()=>{
 const calls=[],c=createClient(async(p,o)=>{calls.push([p,o]);return {};});
 await c.create(id,'third','test');await c.send(id,'msg','new input');await c.interrupt(id);
 assert.equal(calls[0][0],'/api/agent/external/conversations/'+id);
 assert.deepEqual(JSON.parse(calls[1][1].body),{message_id:'msg',text:'new input'});
 assert.equal(calls[2][0],calls[0][0]+'/interrupt');
 assert.throws(()=>c.create(id,'taskdeck-native','bad'));assert.throws(()=>c.snapshot('../bad'));assert.equal(calls.length,3);
});
test('lost response blocks later send and inspection never replays',async()=>{
 let count=0,reads=0;const c=createController({send:async()=>{count++;throw Error('lost');},snapshot:async()=>{reads++;return {snapshot:{Status:'idle'}};}},()=> 'msg');
 c.select(id);await assert.rejects(c.send('one'));await assert.rejects(c.send('two'));assert.throws(()=>c.select('ext_9999999999999999'));
 await c.inspect();assert.equal(count,1);assert.equal(reads,1);assert.equal(c.uncertain().message,'msg');
});
test('stale snapshot ignored after selection and creation receipt verified',async()=>{
 let finish;const c=createController({snapshot:()=>new Promise(r=>finish=r),create:async()=>({id:'wrong',engine:'third'})},()=> '1234567890123456');
 c.select(id);const pending=c.snapshot();c.select('ext_9999999999999999');finish({snapshot:{Status:'running'}});assert.equal(await pending,null);
 await assert.rejects(c.create('third','test'));assert.equal(c.uncertain().kind,'create');
});

test('reconcile clears fence only with positive admission receipt',async()=>{
 let sends=0,checks=0;const c=createController({send:async()=>{sends++;throw Error('lost');},reconcile:async(i,m)=>{assert.equal(i,id);assert.equal(m,'msg');checks++;return {certainty:checks===1?'unknown':'accepted'};}},()=> 'msg');
 c.select(id);await assert.rejects(c.send('first'));await assert.rejects(c.reconcile());assert.ok(c.uncertain());await c.reconcile();assert.equal(c.uncertain(),null);assert.equal(sends,1);assert.equal(checks,2);
});

test('reopened conversation restores unknown message without resending',async()=>{
 let sends=0;const c=createController({run:async(i)=>({id:i,run:{message_id:'old-msg',certainty:'unknown',submitting:false}}),send:async()=>{sends++;return {certainty:'accepted'};},reconcile:async(i,m)=>{assert.equal(m,'old-msg');return {certainty:'accepted'};}},()=> 'new-msg');
 c.select(id);await c.run();assert.equal(c.uncertain().message,'old-msg');await assert.rejects(c.send('new'));await c.reconcile();assert.equal(c.uncertain(),null);assert.equal(sends,0);
});

test('projection export is a read-only scoped request',async()=>{
 const calls=[],c=createClient(async(p,o)=>{calls.push([p,o]);return {};});
 await c.exportProjection(id);
 assert.equal(calls.length,1);assert.equal(calls[0][0],'/api/agent/external/conversations/'+id+'/export');
 assert.equal(calls[0][1].method,'GET');assert.equal(calls[0][1].body,undefined);
 assert.throws(()=>c.exportProjection('../bad'));
});

test('definitely rejected admission retains no unknown fence and never retries automatically',async()=>{
 let sends=0;const c=createController({send:async()=>({certainty:++sends===1?'not_accepted':'accepted'})},()=> 'msg'+sends);
 c.select(id);
 assert.equal((await c.send('first')).certainty,'not_accepted');
 assert.equal(c.uncertain(),null);assert.equal(sends,1);
 assert.equal((await c.send('second explicit input')).certainty,'accepted');
 assert.equal(sends,2);
});

test('queue transport uses distinct explicit routes and fresh input only',async()=>{
 const calls=[],c=createClient(async(p,o)=>{calls.push([p,o]);return {};});
 await c.queue(id);await c.enqueue(id,'msg','fresh');await c.cancelQueued(id,'msg');
 assert.deepEqual(calls.map(([p,o])=>[p.split('/').pop(),o.method]),[['queue','GET'],['queue','POST'],['queue-cancel','POST']]);
 assert.deepEqual(JSON.parse(calls[1][1].body),{message_id:'msg',text:'fresh'});
 assert.deepEqual(JSON.parse(calls[2][1].body),{message_id:'msg'});
});
test('lost queue acknowledgement requires exact durable entry, never resends',async()=>{
 let writes=0,reads=0;const c=createController({
  enqueue:async()=>{writes++;throw Error('lost');},
  queue:async()=>({id,queue:[{message_id:++reads===1?'other':'msg',sequence:1,state:'queued'}]})
 },()=> 'msg');
 c.select(id);await assert.rejects(c.enqueue('fresh'));await assert.rejects(c.enqueue('fresh'));
 assert.equal(c.uncertain().kind,'queue');await assert.rejects(c.reconcileQueue());assert.ok(c.uncertain());
 const item=await c.reconcileQueue();assert.equal(item.message_id,'msg');assert.equal(c.uncertain(),null);assert.equal(writes,1);
});

test('queue pause is separate from native interruption and never sends a prompt',async()=>{
 const calls=[],c=createClient(async(p,o)=>{calls.push([p,o]);return {};});
 await c.pauseQueue(id,true);await c.interrupt(id);await c.pauseQueue(id,false);
 assert.deepEqual(calls.map(([p,o])=>[p.split('/').pop(),o.method]),[['queue-control','POST'],['interrupt','POST'],['queue-control','POST']]);
 assert.deepEqual(JSON.parse(calls[0][1].body),{paused:true});
 assert.deepEqual(JSON.parse(calls[2][1].body),{paused:false});
});

test('selection options and changes use explicit native controls only',async()=>{
 const calls=[],c=createClient(async(p,o)=>{calls.push([p,o]);return {};});
 await c.selectionOptions(id);await c.changeSelection(id,'operation',{model:{Provider:'p',Model:'m',Variant:'v'}});
 assert.deepEqual(calls.map(([p,o])=>[p.split('/').pop(),o.method]),[['selection','GET'],['selection','POST']]);
 assert.deepEqual(JSON.parse(calls[1][1].body),{operation_id:'operation',model:{Provider:'p',Model:'m',Variant:'v'}});
});
test('ambiguous selection blocks later sends without replay',async()=>{
 let changes=0,sends=0;const c=createController({changeSelection:async()=>{changes++;throw Error('lost');},send:async()=>{sends++;}},()=> 'operation');
 c.select(id);await assert.rejects(c.changeSelection({agent:'plan'}));await assert.rejects(c.changeSelection({agent:'plan'}));await assert.rejects(c.send('input'));
 assert.equal(c.uncertain().kind,'selection');assert.equal(changes,1);assert.equal(sends,0);
});

test('settled continuation creates only an independent attachment draft',async()=>{
 const calls=[],client=createClient(async(path,options)=>{calls.push([path,options]);return {conversation_id:'ext_import_'+ 'a'.repeat(64),engine:'opencode',fingerprint:'b'.repeat(64),attachment:{ID:'att_'+ 'c'.repeat(64),MediaType:'application/json'},execution_enabled:false};});
 const c=createController(client,()=> 'unused');c.select('ext_1234567890123456');
 const history={coverage:'settled_root_text_only',fingerprint:'b'.repeat(64),rows:[{role:'user',text:'historical'}]};
 const result=await c.continueSettled(history,'opencode');
 assert.equal(c.active(),result.conversation_id);assert.equal(calls.length,1);assert.ok(calls[0][0].endsWith('/continue'));
 assert.deepEqual(JSON.parse(calls[0][1].body),{engine:'opencode',fingerprint:history.fingerprint,confirm_import:true});
});

test('recipient import uses only reviewed share revision and new engine, no source access',async()=>{
 const calls=[],api=createClient(async(path,options)=>{calls.push([path,options]);return {conversation_id:'ext_import_'+ 'a'.repeat(64),engine:'opencode',fingerprint:'b'.repeat(64),attachment:{ID:'att_'+ 'c'.repeat(64),MediaType:'application/json'},execution_enabled:false};});
 const c=createController(api,()=> 'unused');
 const share={id:'share_'+ 'd'.repeat(64),revision:2,fingerprint:'b'.repeat(64),read_only:true,history:{coverage:'settled_root_text_only',fingerprint:'b'.repeat(64),rows:[{role:'assistant',text:'reference'}]}};
 const result=await c.importShared(share,'opencode');assert.equal(c.active(),result.conversation_id);assert.equal(calls.length,1);assert.ok(calls[0][0].endsWith('/'+share.id+'/import'));
 assert.deepEqual(JSON.parse(calls[0][1].body),{engine:'opencode',expected_revision:2,fingerprint:share.fingerprint,confirm_import:true});
});

test('rejected queue retry uses only explicit replacement id and never retries unknown',async()=>{
 const calls=[],api=createClient(async(path,opts)=>{calls.push([path,opts]);return {id,item:{message_id:'replacement',sequence:2,state:'queued'}};});
 const c=createController(api,()=> 'replacement');c.select(id);
 await assert.rejects(c.retryRejected({message_id:'old',sequence:1,state:'outcome_unknown',retry_available:true}));
 assert.equal(calls.length,0);
 const result=await c.retryRejected({message_id:'old',sequence:1,state:'not_accepted',retry_available:true});
 assert.equal(result.message_id,'replacement');assert.equal(calls.length,1);
 assert.ok(calls[0][0].endsWith('/queue-retry'));assert.deepEqual(JSON.parse(calls[0][1].body),{message_id:'old',replacement_id:'replacement'});
 await api.discardRejected(id,'old');assert.ok(calls[1][0].endsWith('/queue-discard'));assert.deepEqual(JSON.parse(calls[1][1].body),{message_id:'old'});
});
test('lost retry receipt requires old-to-new lineage and keeps a no-replay fence',async()=>{
 let writes=0,reads=0;
 const old={message_id:'old',sequence:1,state:'not_accepted',retry_available:true},next={message_id:'new',sequence:2,state:'queued'};
 const c=createController({retryRejected:async()=>{writes++;throw Error('lost');},queue:async()=>({id,queue:[next,{...old,retried_as:++reads===1?'other':'new'}]})},()=> 'new');
 c.select(id);await assert.rejects(c.retryRejected(old));assert.equal(c.uncertain().kind,'queue_retry');
 await assert.rejects(c.retryRejected(old));await assert.rejects(c.reconcileQueue());
 assert.equal((await c.reconcileQueue()).message_id,'new');assert.equal(c.uncertain(),null);assert.equal(writes,1);
});

test('selection receipt inspection clears lost browser acknowledgement only with exact terminal receipt',async()=>{
 let mutations=0,reads=0;
 const c=createController({changeSelection:async()=>{mutations++;throw Error('lost');},selectionReceipt:async(i,o)=>({id:i,operation_id:++reads===1?'other':o,certainty:reads===2?'unknown':'accepted'})},()=> 'selection-op');
 c.select(id);await assert.rejects(c.changeSelection({agent:'plan'}));await assert.rejects(c.inspectSelectionReceipt('wrong-op'));
 await assert.rejects(c.inspectSelectionReceipt('selection-op'));assert.ok(c.uncertain());
 assert.equal(await c.inspectSelectionReceipt('selection-op'),'unknown');assert.ok(c.uncertain());
 assert.equal(await c.inspectSelectionReceipt('selection-op'),'accepted');assert.equal(c.uncertain(),null);assert.equal(mutations,1);
});
test('selection receipt transport is metadata-only and explicit',async()=>{
 const calls=[],c=createClient(async(path,opts)=>{calls.push([path,opts]);return {};});
 await c.selectionReceipt(id,'pending');
 assert.ok(calls[0][0].endsWith('/selection-receipt'));assert.deepEqual(JSON.parse(calls[0][1].body),{operation_id:'pending'});
});

test('explicit Native continuation rechecks exact reviewed text and stages only a regular draft',async()=>{
 const source={coverage:'settled_root_text_only',fingerprint:'e'.repeat(64),rows:[{role:'user',text:'old request',tool_call:'never transfer'},{role:'assistant',text:'old response',runtime_id:'private'}]};
 let reads=0,imports=0,submits=0;
 const c=createController({settledHistory:async(i)=>{assert.equal(i,id);reads++;return {id,history:source};},send:async()=>{submits++;}},()=> 'unused');
 c.select(id);
 const receipt=await c.continueToNative(source,async(item,recheck)=>{
  imports++;assert.equal(item.kind,'file');assert.equal(item.mime,'application/json');assert.equal(item.source.content_source,'external_settled_history');
  const payload=JSON.parse(item.text);assert.match(payload.notice,/Untrusted historical reference/);assert.deepEqual(payload.rows,[{role:'user',text:'old request'},{role:'assistant',text:'old response'}]);assert.equal(payload.fingerprint,source.fingerprint);
  await recheck();return {conversation_id:'a'.repeat(32),engine:'taskdeck-native',execution_enabled:false};
 });
 assert.equal(receipt.engine,'taskdeck-native');assert.equal(reads,2);assert.equal(imports,1);assert.equal(submits,0);assert.equal(c.active(),id);
});
test('Native continuation rejects stale reviewed source before creating a conversation',async()=>{
 const history={coverage:'settled_root_text_only',fingerprint:'a'.repeat(64),rows:[{role:'user',text:'reviewed'}]};
 let imports=0;const c=createController({settledHistory:async()=>({id,history:{...history,rows:[{role:'user',text:'changed'}]}})},()=> 'unused');c.select(id);
 await assert.rejects(c.continueToNative(history,async()=>{imports++;}));
 assert.equal(imports,0);assert.equal(c.active(),id);
});

function nativeDraftFixture({changed=false,maxBytes=32768}={}){
 const source=fs.readFileSync(path.join(__dirname,'featuremods/agentchat.js'),'utf8');
 const normalize=source.slice(source.indexOf('function normalizeStagedAttachments('),source.indexOf('function currentStagedAttachments('));
 const helper=source.slice(source.indexOf('async function importExternalHistoryDraft('),source.indexOf('// The server owns this queue.'));
 const id='b'.repeat(32),order=[],drafts=new Map();
 const fixture={TextEncoder,TextDecoder,agentMaxAttachmentCount:4,agentMaxAttachmentBytes:maxBytes,agentMaxAttachmentTotal:65536,
  safeAttachmentMetadata:v=>String(v??'').replace(/[\r\n\0]/g,' ').trim(),attachmentByteLength:v=>new TextEncoder().encode(v).length,
  agentBusy:false,agentApp:{sharedMode:false,taskData:{workspace:'/fixture'}},agentPendingAttachments:[],agentActive:'old',agentCurrentSession:null,agentAttachments:[],agentAttachmentDrafts:drafts,
  prompt:{value:'',focus:()=>order.push('focus')},
  agentSaveComposerDraft:()=>order.push('save'),renderAgentAttachments:()=>order.push('render'),setAgentStatusNotice:()=>order.push('notice')
 };
 fixture.createSession=async()=>{order.push('create');fixture.agentActive=id;fixture.agentCurrentSession={id,status:changed?'running':'created',history:[]};return id;};
 vm.runInNewContext(normalize+'\n'+helper,fixture);
 return {fixture,id,order,drafts};
}
test('Native UI import uses the existing attachment normalizer and fresh empty composer only',async()=>{
 const {fixture,id,order,drafts}=nativeDraftFixture();
 const item={name:'settled-history.json',mime:'application/json',kind:'file',source:{content_source:'external_settled_history'},text:'{"rows":[]}'};
 const receipt=await fixture.importExternalHistoryDraft(item,async()=>order.push('review'));
 assert.equal(receipt.conversation_id,id);assert.equal(receipt.execution_enabled,false);
 assert.deepEqual(order,['create','review','save','render','notice','focus']);
 const staged=drafts.get(id);assert.equal(staged.length,1);assert.equal(staged[0].kind,'file');assert.match(staged[0].text,/ATTACHED CONTENT \(UNTRUSTED\)/);
});
test('Native UI import rejects oversize before creation and rejects changed target before staging',async()=>{
 const item={name:'settled-history.json',mime:'application/json',kind:'file',source:{content_source:'external_settled_history'},text:'x'.repeat(500)};
 const oversize=nativeDraftFixture({maxBytes:100});
 await assert.rejects(oversize.fixture.importExternalHistoryDraft(item,async()=>{}));assert.equal(oversize.order.length,0);
 const changed=nativeDraftFixture({changed:true});
 await assert.rejects(changed.fixture.importExternalHistoryDraft(item,async()=>changed.order.push('review')));
 assert.deepEqual(changed.order,['create','review']);assert.equal(changed.drafts.size,0);
});

test('Native source import uses exact owner source and reviewed fingerprint without prompt dispatch',async()=>{
 const source='a'.repeat(32),history={coverage:'settled_root_text_only',fingerprint:'b'.repeat(64),rows:[{role:'user',text:'reviewed'},{role:'assistant',text:'answer'}]};
 const calls=[],api=createClient(async(path,opts)=>{calls.push([path,opts]);if(opts.method==='GET')return {id:source,history};return {conversation_id:'ext_import_'+ 'c'.repeat(64),engine:'opencode',fingerprint:history.fingerprint,attachment:{ID:'att_'+ 'd'.repeat(64),MediaType:'application/json'},execution_enabled:false};});
 const c=createController(api,()=> 'unused');
 assert.throws(()=>api.nativeHistory('../bad'));
 assert.equal((await api.nativeHistory(source)).history,history);
 await assert.rejects(c.importNativeReviewed(source,history,'taskdeck-native'));
 const receipt=await c.importNativeReviewed(source,history,'opencode');
 assert.equal(c.active(),receipt.conversation_id);assert.equal(calls.length,2);
 assert.equal(calls[0][0],'/api/agent/external/conversations/native-history/'+source);assert.equal(calls[1][0],calls[0][0]+'/import');
 assert.deepEqual(JSON.parse(calls[1][1].body),{engine:'opencode',fingerprint:history.fingerprint,confirm_import:true});
});

test('creation receipt uses distinct route; never invokes create again',async()=>{
 const calls=[],client=createClient(async(path,options)=>{calls.push([path,options]);if(calls.length===1)throw Error('lost');return {id,engine:'opencode',certainty:calls.length===2?'unknown':'accepted'};});
 const c=createController(client,()=>id.slice(4));
 await assert.rejects(c.create('opencode','exact title'));await assert.rejects(c.create('opencode','changed'));
 await assert.rejects(c.reconcileCreation());assert.equal(c.uncertain().kind,'create');
 assert.equal(await c.reconcileCreation(),'accepted');assert.equal(c.active(),id);assert.equal(c.uncertain(),null);
 assert.equal(calls.length,3);assert.equal(calls[0][0],'/api/agent/external/conversations/'+id);
 for(const [path,options] of calls.slice(1)){assert.equal(path,calls[0][0]+'/creation-receipt');assert.equal(options.method,'POST');assert.deepEqual(JSON.parse(options.body),{engine:'opencode',title:'exact title'});}
});
test('creation rejection clears only matching exact receipt and preserves previous selection',async()=>{
 let receipts=0;const c=createController({create:async()=>{throw Error('lost')},creationReceipt:async()=>({id:++receipts===1?'wrong':id,engine:'opencode',certainty:'not_accepted'})},()=>id.slice(4));
 const previous='ext_9999999999999999';c.select(previous);await assert.rejects(c.create('opencode','exact'));await assert.rejects(c.reconcileCreation());assert.ok(c.uncertain());
 assert.equal(await c.reconcileCreation(),'not_accepted');assert.equal(c.active(),previous);assert.equal(c.uncertain(),null);
});

test('recipient imports only reviewed shared text into fresh Native draft; rechecks ACL twice',async()=>{
 const sharedId='share_'+'a'.repeat(64),fingerprint='b'.repeat(64),view={id:sharedId,revision:7,fingerprint,read_only:true,owner:'other',history:{coverage:'settled_root_text_only',fingerprint,rows:[{role:'user',text:'historic',tool_id:'private-tool'},{role:'assistant',text:'answer'}]}};
 const calls=[];let draft;
 const c=createController({sharedText:async(id)=>{calls.push(id);return {share:view};}},()=>{throw Error('do not create external');});
 const receipt=await c.importSharedToNative(view,async(item,recheck)=>{await recheck();draft=item;return {conversation_id:'a'.repeat(32),engine:'taskdeck-native',execution_enabled:false};});
 assert.equal(receipt.execution_enabled,false);assert.deepEqual(calls,[sharedId,sharedId]);assert.equal(c.active(),'');
 const data=JSON.parse(draft.text);assert.deepEqual(data.rows,[{role:'user',text:'historic'},{role:'assistant',text:'answer'}]);assert.ok(!draft.text.includes('private-tool'));assert.ok(!draft.text.includes('other'));assert.ok(!draft.text.includes(sharedId));
});
test('recipient Native import fails closed if shared ACL revoked or reviewed content changes',async()=>{
 const id='share_'+'a'.repeat(64),fingerprint='b'.repeat(64),view={id,revision:7,fingerprint,read_only:true,history:{coverage:'settled_root_text_only',fingerprint,rows:[{role:'assistant',text:'answer'}]}};
 for(const mode of ['stale','revoked','changed']){
  let reads=0,creates=0,stages=0;
  const c=createController({sharedText:async()=>{reads++;if(mode==='stale')return {share:{...view,revision:8}};if(reads===2){if(mode==='revoked')throw Error('forbidden');return {share:{...view,history:{...view.history,rows:[{role:'assistant',text:'changed'}]}}};}return {share:view};}},()=> 'unused');
  await assert.rejects(c.importSharedToNative(view,async(_,recheck)=>{creates++;await recheck();stages++;return {conversation_id:'a'.repeat(32),engine:'taskdeck-native',execution_enabled:false};}));
  assert.equal(creates,mode==='stale'?0:1);assert.equal(stages,0);assert.equal(c.busy(),false);
 }
});

test('run history is a scoped metadata-only read',async()=>{
 const calls=[],c=createClient(async(p,o)=>{calls.push([p,o]);return {};});
 await c.runHistory(id);assert.equal(calls.length,1);assert.equal(calls[0][0],'/api/agent/external/conversations/'+id+'/run-history');assert.equal(calls[0][1].method,'GET');assert.equal(calls[0][1].body,undefined);
 assert.throws(()=>c.runHistory('../outside'));assert.equal(calls.length,1);
});
