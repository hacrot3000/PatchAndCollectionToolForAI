'use strict';
const test=require('node:test');
const assert=require('node:assert/strict');
const vm=require('node:vm');
const fs=require('node:fs');
const path=require('node:path');
const source=fs.readFileSync(path.join(__dirname,'featuremods/agentchat.js'),'utf8');
const start=source.indexOf('function agentQueueScope(');
const end=source.indexOf('async function sendAgentMessage(',start);
assert.ok(start>=0&&end>start);
class Element{
 constructor(tag,cls='',text=''){this.tag=tag;this.className=cls;this.textContent=text;this.children=[];this.dataset={};this.classList={add:()=>{}};this.value='';}
 append(...nodes){this.children.push(...nodes);}
 replaceChildren(...nodes){this.children=nodes;}
 setAttribute(){}
}
function fixture(){
 const session={id:'conversation',owner:'local',project_id:'project',workspace:'/workspace',status:'completed',provider_id:'p',model_id:'m',provider_run:{phase:'completed'}};
 let view={revision:0,mode:'send',paused:false,entries:[]};
 const posts=[],direct=[],notices=[];
 const ctx={agentActive:session.id,agentCurrentSession:session,agentQueueSnapshot:null,agentSelectGeneration:1,
  agentQueueComposerWrites:new Set(),agentQueueDispatches:new Set(),agentQueueDraftRequests:new Map(),
  agentDrafts:new Map(),agentAttachmentDrafts:new Map(),agentRequestIDs:new Map(),agentSelectionWrites:new Map(),
  agentAttachments:[],agentMessageQueuePanel:new Element('div'),agentSendModeSelect:new Element('select'),send:new Element('button'),
  prompt:{value:''},providerSelect:{value:'p'},modelSelect:{value:'m'},effortSelect:{value:''},
  root:{classList:{contains:()=>false}},agentSessionBusy:()=>false,agentServerTurnBusy:s=>s.status==='requesting_ai',
  agentPendingQuestions:()=>false,agentUpdateSendAvailability:()=>{},scheduleAgentMonitor:()=>{},
  agentEl:(...a)=>new Element(...a),agentButton:(text,fn)=>{const b=new Element('button','',text);b.onclick=fn;return b;},
  setAgentStatusNotice:v=>notices.push(v),showAgentError:e=>{throw e;},
  agentPrepareComposerTextForSend:()=>{},normalizeStagedAttachments:a=>a.map(x=>({...x})),
  agentMessageWithPastedAttachments:v=>v.trim(),attachmentByteLength:v=>Buffer.byteLength(v),agentMessageTextLimit:16384,
  setAgentPromptValue:v=>{ctx.prompt.value=v;},renderAgentAttachments:()=>{},agentSaveComposerDraft:()=>{},
  agentTurnAdmissionBusy:()=>false,sendAgentMessage:async()=>direct.push(ctx.prompt.value),
  agentApp:{currentUser:{user_id:'local',project_id:'project'},jsonFetch:async(url,opts)=>{
   assert.equal(url,'/api/agent/sessions/conversation/message-queue');
   const a=JSON.parse(opts.body);posts.push(a);
   if(a.action==='mode')view.mode=a.mode;
   else if(a.action==='enqueue')view.entries.push({id:a.id,message:a.message,priority:a.priority,state:'queued',attachment_count:a.attachments.length,provider_id:a.provider_id,model_id:a.model_id});
   else if(a.action==='remove')view.entries=view.entries.filter(e=>e.id!==a.id);
   else if(a.action==='promote'){const e=view.entries.find(e=>e.id===a.id);e.priority=true;view.entries=[e,...view.entries.filter(x=>x.id!==a.id)];}
   else throw Error('unexpected '+a.action);
   view.revision++;return JSON.parse(JSON.stringify(view));
  }}
 };
 vm.runInNewContext(source.slice(start,end)+'\nthis.queue={agentSyncMessageQueue,agentSubmitComposerMode,agentChangeQueueMode,agentQueueCanDispatch,agentQueueFor};',ctx);
 ctx.queue.agentSyncMessageQueue(session,JSON.parse(JSON.stringify(view)));
 return {ctx,session,posts,direct,notices};
}
test('Send/Queue mode, compact rows, immediate priority and removal',async()=>{
 const {ctx,session,posts,direct}=fixture();
 assert.equal(ctx.send.textContent,'Send');assert.equal(ctx.agentMessageQueuePanel.hidden,true);
 ctx.prompt.value='idle';await ctx.queue.agentSubmitComposerMode();assert.deepEqual(direct,['idle']);
 await ctx.queue.agentChangeQueueMode('queue');assert.equal(ctx.send.textContent,'Queue');
 ctx.prompt.value='first';await ctx.queue.agentSubmitComposerMode();
 assert.equal(ctx.prompt.value,'');assert.equal(posts.at(-1).priority,false);
 session.status='requesting_ai';ctx.prompt.value='second';await ctx.queue.agentSubmitComposerMode();
 assert.equal(ctx.agentMessageQueuePanel.children.length,2);
 const second=ctx.agentMessageQueuePanel.children[1];
 assert.equal(second.children[0].textContent,'2.');
 assert.equal(second.children[1].textContent,'second');
 assert.equal(second.children[2].textContent,'Send now');
 assert.equal(second.children[3].textContent,'×');
 await second.children[2].onclick();
 assert.equal(posts.at(-1).action,'promote');assert.equal(ctx.agentMessageQueuePanel.children[0].children[1].textContent,'second');
 await ctx.agentMessageQueuePanel.children[1].children[3].onclick();
 assert.equal(posts.at(-1).action,'remove');assert.equal(ctx.agentMessageQueuePanel.children.length,1);
 await ctx.queue.agentChangeQueueMode('send');ctx.prompt.value='steer';
 ctx.agentAttachments=[{name:'log.txt',mime:'text/plain',text:'exact'}];
 await ctx.queue.agentSubmitComposerMode();
 assert.equal(posts.at(-1).priority,true);assert.equal(posts.at(-1).attachments[0].text,'exact');
 assert.equal(ctx.agentAttachments.length,0);assert.equal(direct.length,1);
 assert.equal(ctx.queue.agentQueueCanDispatch(session),false);
 session.status='completed';assert.equal(ctx.queue.agentQueueCanDispatch(session),true);
 ctx.agentApp.currentUser={user_id:'other',project_id:'project'};
 assert.equal(ctx.queue.agentQueueFor(session.id),null,'old owner queue must not be used after auth change');
});
