// Regression: synthetic smart-terminal completions must use the same ordered
// Broadcast input queue as ordinary keypresses, without leaking agent input.
const test=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs');
const path=require('node:path');

const bcast=fs.readFileSync(path.join(__dirname,'web/featuremods/broadcast.js'),'utf8');
const core=fs.readFileSync(path.join(__dirname,'internal/server/ui.go'),'utf8');
const begin=bcast.indexOf('function queueBroadcast(view,data,confirmed=false){');
const end=bcast.indexOf('\nif(!app.sharedMode){',begin);
assert.ok(begin>=0&&end>begin,'Broadcast routing and terminal input hook must exist');
const functions=bcast.slice(begin,end);
function harness({mode='all',groupID='',confirm=true,splitIDs=[]}={}){
 const inputQueues=new Map(),inputHooks=new Map(),requests=[],warnings=[],handlers=[];
 const state={mode,assignments:{one:groupID},groups:[]};
 const app={
  sharedMode:false,views:new Map(),
  jsonFetch:async(url,options)=>{
   assert.equal(url,'/api/broadcast');
   requests.push(JSON.parse(options.body));
   return {delivered:2};
  }
 };
 const source={closed:false,meta:{id:'one',status:'running'},
  smartTerminalInputIntercepted:false,
  term:{onData(fn){handlers.push(fn);return {dispose(){}}}},
  tab:{classList:{remove(){},add(){}},style:{removeProperty(){},setProperty(){}},dataset:{}}
 };
 const splitBegin=bcast.indexOf('function splitBroadcastTargets(sourceID){');
 const splitEnd=bcast.indexOf('function broadcastTargetCount(view){',splitBegin);
 const splitAPI={groupMemberIDs:id=>splitIDs.includes(id)?splitIDs:[]};
 app.views.set('one',source);
 const create=new Function('app','state','inputQueues','inputHooks','confirmBroadcastInput',
  'broadcastTargetCount','applyTabStyle','warnInput','window','globalThis',
  bcast.slice(splitBegin,splitEnd)+functions+'\nreturn {queueBroadcast,forwardCompletion,installInputHook};');
 const actions=create(app,state,inputQueues,inputHooks,
  ()=>confirm,()=>2,()=>{},error=>warnings.push(error),{confirm:()=>confirm},{TaskMenuSplit:splitAPI});
 actions.installInputHook(source);
 return {actions,source,requests,warnings,handlers,state,app,splitAPI,
  async drain(){
   await inputQueues.get('one');
  },
  typed(data,intercepted=false){
   source.smartTerminalInputIntercepted=intercepted;
   for(const handle of handlers)handle(data);
  }
 };
}

test('Tab completion suffix is broadcast once, before the next Enter',async()=>{
 const h=harness();
 h.typed('l');h.typed('s');
 assert.equal(h.actions.forwardCompletion(h.source,' -la',{replacesLine:false}),true);
 h.typed('\r');
 await h.drain();
 assert.deepEqual(h.requests.map(x=>x.data),['l','s',' -la','\r']);
 assert.ok(h.requests.every(x=>x.source_id==='one'));
});
test('reserved local AI/DO input cannot broadcast to other terminals',async()=>{
 const h=harness();
 h.typed('\\',true);
 h.typed('ai',true);
 h.typed(' help\r',true);
 h.typed('\\do reload history\r',true);
 h.typed('ls\r',false);
 await h.drain();
 assert.deepEqual(h.requests.map(x=>x.data),['ls\r']);
 assert.match(core,/view\.smartTerminalInputIntercepted=false/);
 assert.match(core,/view\.smartTerminalInputIntercepted=true/);
});
test('rejected full-line replacement does not enqueue a remote request',async()=>{
 const h=harness({confirm:false});
 assert.equal(h.actions.forwardCompletion(h.source,'\x15git status',{replacesLine:true}),false);
 assert.equal(h.requests.length,0);
});
test('accepted replacement applies exactly one Ctrl-U replacement, not two',async()=>{
 const h=harness();
 assert.equal(h.actions.forwardCompletion(h.source,'\x15git status',{replacesLine:true}),true);
 await h.drain();
 assert.deepEqual(h.requests.map(x=>x.data),['\x15git status']);
});
test('Broadcast None does not create a remote event for autocomplete',async()=>{
 const h=harness({mode:'none'});
 assert.equal(h.actions.forwardCompletion(h.source,' -la'),true);
 h.typed('l');
 assert.deepEqual(h.requests,[]);
});
test('Broadcast Group without source assignment stays local',async()=>{
 const h=harness({mode:'group'});
 assert.equal(h.actions.forwardCompletion(h.source,' -la'),true);
 h.typed('s');
 assert.deepEqual(h.requests,[]);
});
test('stopped source cannot enqueue completion',async()=>{
 const h=harness();h.source.meta.status='exited';
 assert.equal(h.actions.forwardCompletion(h.source,' -la'),false);
 assert.deepEqual(h.requests,[]);
});


test('queued keys cannot move to a retargeted terminal',async()=>{
 const h=harness();
 h.typed('x');
 h.source.meta.id='replacement';
 await h.drain();
 assert.deepEqual(h.requests,[]);
});
test('queued keys cannot move to a changed group or mode',async()=>{
 const h=harness({mode:'group',groupID:'Local'});
 h.typed('x');
 h.state.assignments.one='LIVE';
 await h.drain();
 assert.deepEqual(h.requests,[]);
 h.typed('y');
 h.state.mode='all';
 await h.drain();
 assert.deepEqual(h.requests,[]);
});
test('read-only terminal cannot originate group input',async()=>{
 const h=harness({mode:'group',groupID:'LIVE'});
 h.source.tabReadOnly=true;
 h.typed('x');
 assert.equal(h.actions.forwardCompletion(h.source,' -la'),false);
 assert.deepEqual(h.requests,[]);
});
test('state polls and assignments are serialized and duplicate polls coalesce',async()=>{
 const begin=bcast.indexOf('function serializeStateOperation(operation){');
 const end=bcast.indexOf('function closeDialog(',begin);
 assert.ok(begin>=0&&end>begin);
 const make=new Function('app','applyState',`let stateOperations=Promise.resolve(),refreshPending=null,state={};\n`+
  bcast.slice(begin,end)+`\nreturn {refreshState,mutate};`);
 let finishPoll;
 const events=[];
 const ops=make({sharedMode:false,jsonFetch:async(url,options)=>{
  if(!options){events.push('GET');return new Promise(resolve=>{finishPoll=resolve;});}
  events.push('POST');return {assignments:{one:'Local'}};
 }},value=>events.push(value.assignments.one));
 const poll=ops.refreshState();
 const duplicate=ops.refreshState();
 const write=ops.mutate({action:'assign',session_id:'one',group_id:'Local'});
 await Promise.resolve();
 assert.deepEqual(events,['GET']);
 finishPoll({assignments:{one:'LIVE'}});
 await Promise.all([poll,duplicate,write]);
 assert.deepEqual(events,['GET','LIVE','POST','Local']);
});


test('split broadcast uses only running writable peers of the whole source tree',async()=>{
 const h=harness({mode:'split',splitIDs:['one','three','two','locked','stopped']});
 for(const id of ['two','three','locked','stopped','outside'])h.app.views.set(id,{meta:{id,status:id==='stopped'?'exited':'running'},tabReadOnly:id==='locked'});
 h.typed('l');h.actions.forwardCompletion(h.source,'s');h.typed('\r');
 await h.drain();
 assert.deepEqual(h.requests.map(x=>x.data),['l','s','\r']);
 assert.ok(h.requests.every(x=>x.expected_mode==='split'&&JSON.stringify(x.split_target_ids)==='["three","two"]'));
});
test('split mode with no split stays local, including autocomplete',async()=>{
 const h=harness({mode:'split'});
 assert.equal(h.actions.forwardCompletion(h.source,'ls'),true);
 h.typed('\r');await h.drain();
 assert.deepEqual(h.requests,[]);
});
test('queued split input is discarded when split membership changes',async()=>{
 const h=harness({mode:'split',splitIDs:['one','two']});
 for(const id of ['two','three'])h.app.views.set(id,{meta:{id,status:'running'}});
 h.typed('x');
 h.splitAPI.groupMemberIDs=()=>['one','three'];
 await h.drain();
 assert.deepEqual(h.requests,[]);
});


test('actual split tree membership traverses all nested leaves without including other roots',()=>{
 const split=fs.readFileSync(path.join(__dirname,'web/featuremods/split.js'),'utf8');
 const c=split.indexOf('function containsID('),ce=split.indexOf('\n}',c)+2;
 const a=split.indexOf('function leafIDs('),b=split.indexOf('function findParentSplit(',a);
 assert.ok(c>=0&&ce>c&&a>=0&&b>a);
 const leaf=id=>({type:'leaf',id});
 const pair=(first,second)=>({type:'split',first,second});
 const roots=[pair(leaf('one'),pair(leaf('two'),leaf('three'))),pair(leaf('four'),leaf('five'))];
 const views=new Map(['one','two','three','four','five','outside'].map(id=>[id,{meta:{id}}]));
 const members=new Function('roots','app','splitSupported',split.slice(c,ce)+'\n'+split.slice(a,b)+'\nreturn groupMemberIDs;')(roots,{views},true);
 assert.deepEqual(members('three'),['one','two','three']);
 assert.deepEqual(members('four'),['four','five']);
 assert.deepEqual(members('outside'),[]);
 views.get('two').closed=true;
 assert.deepEqual(members('one'),['one','three']);
 views.delete('three');
 assert.deepEqual(members('one'),[]);
});
