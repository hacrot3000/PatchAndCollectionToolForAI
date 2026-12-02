// Desktop notifications for observed Agent state transitions. No provider
// requests, native actions, secrets, or notification permission on load.
(function(root){
 'use strict';
 const categories=['question','approval','completed','attention','failed','stopped'];
 const defaults={enabled:false,backgroundOnly:true,question:true,approval:true,completed:true,attention:true,failed:true,stopped:false};
 const labels={question:'Agent needs your answer',approval:'Agent needs your approval',completed:'Agent turn finished',attention:'Agent needs attention',failed:'Agent failed',stopped:'Agent stopped'};
 const validScope=s=>typeof s==='string'&&/^[a-f0-9]{32}$/.test(s);
 function category(row){return row.state==='input'?(row.input_kind==='question'?'question':'approval'):categories.includes(row.state)?row.state:'';}
 function parseSnapshot(data){
  if(!validScope(data?.scope)||typeof data.observed_at!=='string'||!Number.isFinite(Date.parse(data.observed_at))||!Array.isArray(data.activity)||data.activity.length>1024)throw new Error('Invalid notification snapshot');
  const rows=Object.create(null);
  for(const r of data.activity){
   if(!r||typeof r.id!=='string'||!r.id||r.id.length>256||Object.hasOwn(rows,r.id)||!['idle','running','queued','waiting','input','attention','failed','stopped','completed'].includes(r.state))throw new Error('Invalid activity row');
   const key=typeof r.event_key==='string'&&/^[a-f0-9]{32}$/.test(r.event_key)?r.event_key:'';
   rows[r.id]={state:r.state,kind:category(r),key};
  }
  return {scope:data.scope,at:Date.parse(data.observed_at),rows};
 }
 // Snapshot ordering and the shared ledger prevent stale concurrent reads
 // from resetting a newer transition. This is sampled, not an event queue.
 function advance(previous,snapshot,baseline){
  if(previous&&snapshot.at<=previous.at)return null;
  const events=[];
  if(previous&&!baseline){
   for(const [id,row] of Object.entries(snapshot.rows)){
    const old=Object.hasOwn(previous.rows,id)?previous.rows[id]:null;
    if(!old||!row.kind)continue;
    if(old.state!==row.state||(row.state==='input'&&row.key&&old.key!==row.key))events.push({id,kind:row.kind});
   }
  }
  return {ledger:{at:snapshot.at,rows:snapshot.rows},events};
 }
 function create({storage,locks,permission,requestPermission,background,send,open,onChange=()=>{}}){
  let scope='',workspace='',generation=0,ready=false,first=true;
  const prefKey=s=>'taskdeck:agent-notification:preferences:v1:'+s;
  const ledgerKey=s=>'taskdeck:agent-notification:ledger:v1:'+s;
  function readPrefs(s=scope){
   if(!validScope(s))return {...defaults};
   try{const raw=JSON.parse(storage.getItem(prefKey(s))||'null');const result={...defaults};for(const k of Object.keys(result)){if(typeof raw?.[k]==='boolean')result[k]=raw[k];}return result;}catch{return {...defaults};}
  }
  function readLedger(s){
   try{const v=JSON.parse(storage.getItem(ledgerKey(s))||'null');if(v&&Number.isFinite(v.at)&&v.rows&&typeof v.rows==='object'&&Object.keys(v.rows).length<=1024)return v;}catch{}
   return null;
  }
  function reset(){scope='';workspace='';generation++;ready=false;first=true;onChange();}
  function unavailable(){ready=false;generation++;onChange();}
  async function observe(data,key){
   let snapshot;try{snapshot=parseSnapshot(data);}catch{return unavailable();}
   if(scope!==snapshot.scope||workspace!==key){reset();scope=snapshot.scope;workspace=key;}
   ready=true;onChange();
   if(!locks?.request)return; // no unsafe localStorage read/write race fallback
   const token=generation,s=scope,baseline=first;first=false;
   try{
    await locks.request(ledgerKey(s),{mode:'exclusive'},()=>{
     if(token!==generation||!ready||scope!==s)return;
     const result=advance(readLedger(s),snapshot,baseline);
     if(!result)return;
     // Commit before delivery: suppress duplicates rather than retry an
     // ambiguous OS delivery. If storage fails, fail closed.
     storage.setItem(ledgerKey(s),JSON.stringify(result.ledger));
     const prefs=readPrefs(s);
     if(!prefs.enabled||permission()!=='granted'||prefs.backgroundOnly&&!background())return;
     for(const event of result.events){
      if(!prefs[event.kind])continue;
      try{send('TaskDeck: '+labels[event.kind],{body:'Open TaskDeck to view the conversation.',tag:'taskdeck-agent-'+s+'-'+event.id},()=>{
       if(ready&&scope===s&&workspace===key)open(event.id,s,key);
      });}catch{}
     }
    });
   }catch{/* storage/lock unavailable: title remains independent */}
  }
  async function configure(value){
   if(!ready||!validScope(scope))throw new Error('Agent status unavailable; refresh TaskDeck.');
   if(!locks?.request)throw new Error('Cross-tab notification coordination is unavailable in this browser.');
   const s=scope,token=generation,prefs={...readPrefs(s)};
   for(const k of Object.keys(defaults))if(typeof value[k]==='boolean')prefs[k]=value[k];
   if(prefs.enabled&&permission()!=='granted'){
    const granted=await requestPermission();if(granted!=='granted')throw new Error('Desktop notification permission was not granted.');
   }
   if(token!==generation||scope!==s||!ready)throw new Error('Workspace or owner changed; reopen settings.');
   storage.setItem(prefKey(s),JSON.stringify(prefs));onChange();return prefs;
  }
  return {observe,reset,unavailable,configure,readPrefs,get ready(){return ready;},get scope(){return scope;},get workspace(){return workspace;}};
 }
 root.TaskMenuAgentNotificationCore={create,advance,parseSnapshot,defaults,labels};
 if(!root.document||!root.TaskMenuApp||!root.TaskMenuDesktopNotifications)return;
 const doc=root.document,app=root.TaskMenuApp,desktop=root.TaskMenuDesktopNotifications;
 let button=null,panel=null,controller,storage;
 try{storage=root.localStorage;}catch{return;}
 const supported=()=>desktop.supportState()!=='unsupported'&&Boolean(root.navigator?.locks?.request);
 function paint(){
  if(!button)return;
  const p=controller?.readPrefs()||defaults;
  button.disabled=!controller?.ready||!supported()||desktop.supportState()==='denied';
  button.textContent=!supported()?'Agent Notify: N/A':desktop.supportState()==='denied'?'Agent Notify: blocked':p.enabled&&desktop.supportState()==='granted'?'Agent Notify: On':'Agent Notify: Off';
  button.title='Configure desktop notifications for Agent status changes';
 }
 controller=create({storage,locks:root.navigator?.locks,permission:desktop.supportState,requestPermission:desktop.requestPermission,
  background:()=>doc.hidden||!doc.hasFocus?.(),
  send:(title,opts,click)=>{
   const n=new root.Notification(title,opts);n.onclick=()=>{n.close();click();};
  },
  open:async(id,scope,key)=>{
   try{
    // Reauthenticate the exact scope and conversation before opening.
    if(String(app.taskData?.workspace||'')!==key)return;
    const data=await app.jsonFetch('/api/agent/conversations?activity=1',{cache:'no-store'});
    if(data?.scope!==scope||!data.activity?.some(x=>x.id===id)||controller.scope!==scope||String(app.taskData?.workspace||'')!==key)return;
    root.window.focus();await root.TaskMenuAgentChat?.openNotificationConversation?.(id);
   }catch(e){app.showError?.(e);}
  },onChange:paint});
 function openSettings(){
  if(panel||!controller.ready)return;
  const overlay=doc.createElement('dialog');panel=overlay;
  const heading=doc.createElement('h3');heading.textContent='Agent desktop notifications';overlay.append(heading);
  const note=doc.createElement('p');note.textContent='Only while TaskDeck is open. Notifications never include question or conversation text.';overlay.append(note);
  const prefs=controller.readPrefs(),inputs={};
  for(const [k,label] of Object.entries({enabled:'Enable Agent notifications',question:'Needs your answer',approval:'Needs your approval',completed:'Turn finished (not verified task PASS)',attention:'Needs attention / blocked',failed:'Failed',stopped:'Stopped',backgroundOnly:'Only when TaskDeck is not focused'})){
   const row=doc.createElement('label');row.style.display='block';const input=doc.createElement('input');input.type='checkbox';input.checked=prefs[k];inputs[k]=input;row.append(input,doc.createTextNode(' '+label));overlay.append(row);
  }
  const error=doc.createElement('p');error.setAttribute('role','alert');
  const save=doc.createElement('button'),close=doc.createElement('button');save.textContent='Save';close.textContent='Cancel';
  close.onclick=()=>overlay.close();overlay.addEventListener('close',()=>{overlay.remove();panel=null;});
  const bound=controller.scope;
  save.onclick=async()=>{
   if(bound!==controller.scope){error.textContent='Workspace or owner changed. Reopen settings.';return;}
   save.disabled=true;
   try{await controller.configure(Object.fromEntries(Object.entries(inputs).map(([k,v])=>[k,v.checked])));overlay.close();}
   catch(e){error.textContent=String(e.message||e);save.disabled=false;}
  };
  overlay.append(error,save,close);doc.body.append(overlay);overlay.showModal();
 }
 function install(){
  if(button?.isConnected)return;
  const header=doc.querySelector('header');if(!header)return;
  button=doc.createElement('button');button.type='button';button.id='agent-notifications-toggle';button.onclick=openSettings;
  const existing=doc.querySelector('#notifications-toggle');
  if(existing)existing.after(button);else header.append(button);paint();
 }
 root.TaskMenuAgentNotifications=controller;
 root.window.addEventListener('taskmenu:tasks',install);
 root.window.addEventListener('storage',paint);
 root.window.addEventListener('focus',paint);
 install();
})(globalThis);
