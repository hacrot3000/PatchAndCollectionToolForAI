// Workspace-wide read-only Agent activity. Independent of the dock, selected
// conversation and provider polling. Never starts an Agent or sends a result.
(function(root){
 'use strict';
 const states=['input','attention','running','queued','waiting','failed','stopped','completed','idle'];
 const symbols={input:'❗',attention:'⚠',running:'▶',queued:'◷',waiting:'Ⅱ',failed:'✕',stopped:'■',completed:'✓',idle:'○'};
 function summarize(items){
  const counts=Object.fromEntries(states.map(s=>[s,0])),seen=new Set();
  for(const row of items){
   if(!row||typeof row.id!=='string'||!row.id||seen.has(row.id)||!states.includes(row.state))throw new Error('Invalid agent activity snapshot');
   seen.add(row.id);counts[row.state]++;
  }
  return counts;
 }
 function prefix(counts,alternate=false){
  if(!counts)return '?';
  const active=['input','attention','running','queued','waiting'].filter(k=>counts[k]);
  const visible=active.length?active:['failed','stopped','completed'].filter(k=>counts[k]);
  if(!visible.length)return counts.idle?'○':'';
  return visible.map(k=>(k==='input'&&alternate?'🔔':symbols[k])+counts[k]).join(' ');
 }
 function create({app,doc,win,title,setTimer,clearTimer}){
  let timer=0,pulse=0,disposed=false,inFlight=false,again=false,counts=null,alternate=false,workspace='',generation=0;
  const canRead=()=>Boolean(app.taskData?.workspace)&&(!app.sharedMode||app.hasPermission?.('settings.read'));
  const reduced=()=>Boolean(win.matchMedia?.('(prefers-reduced-motion: reduce)')?.matches);
  const paint=()=>title.setAgentPrefix(counts===null?'?':prefix(counts,alternate));
  function stopPulse(){if(pulse)clearTimer(pulse);pulse=0;alternate=false;}
  function animate(){
   stopPulse();paint();
   if(!counts?.input||!doc.hidden||reduced()||disposed)return;
   const tick=()=>{pulse=0;if(disposed||!counts?.input||!doc.hidden||reduced()){alternate=false;paint();return;}alternate=!alternate;paint();pulse=setTimer(tick,1500);};
   pulse=setTimer(tick,1500);
  }
  function schedule(ms){if(timer)clearTimer(timer);timer=disposed?0:setTimer(()=>{timer=0;refresh();},ms);}
  async function refresh(){
   if(disposed)return;
   if(timer)clearTimer(timer);timer=0;
   if(!canRead()){generation++;workspace='';counts=null;stopPulse();title.setAgentPrefix('');root.TaskMenuAgentNotifications?.reset?.();return;}
   const key=String(app.taskData.workspace);
   if(workspace!==key){workspace=key;generation++;counts=null;stopPulse();paint();root.TaskMenuAgentNotifications?.reset?.();}
   if(inFlight){again=true;return;}
   const token=generation;inFlight=true;again=false;
   let delay=45000;
   try{
    const data=await app.jsonFetch('/api/agent/conversations?activity=1',{cache:'no-store'});
    if(disposed||token!==generation||!canRead()||String(app.taskData.workspace)!==key)return;
    if(!Array.isArray(data?.activity))throw new Error('Agent activity unavailable');
    const next=summarize(data.activity),changed=JSON.stringify(next)!==JSON.stringify(counts);
    counts=next;if(changed)animate();else paint();
    // Notification consumers share this validated snapshot; no second poll.
    root.TaskMenuAgentNotifications?.observe?.(data,key);
    if(next.running||next.queued||next.waiting||next.input||next.attention)delay=12000;
   }catch{
    if(!disposed&&token===generation){counts=null;animate();root.TaskMenuAgentNotifications?.unavailable?.();}
    delay=30000;
   }finally{
    inFlight=false;
    if(!disposed&&canRead()){if(again||token!==generation)schedule(0);else schedule(delay);}
   }
  }
  const visibility=()=>{if(disposed)return;if(counts!==null)animate();if(!doc.hidden)refresh();};
  const tasks=()=>refresh();
  const hint=()=>{if(!disposed&&canRead())schedule(250);};
  doc.addEventListener('visibilitychange',visibility);
  win.addEventListener('taskmenu:tasks',tasks);
  win.addEventListener('taskmenu:agent-activity',hint);
  return {refresh,dispose(){disposed=true;generation++;if(timer)clearTimer(timer);timer=0;stopPulse();doc.removeEventListener('visibilitychange',visibility);win.removeEventListener('taskmenu:tasks',tasks);win.removeEventListener('taskmenu:agent-activity',hint);title.setAgentPrefix('');}};
 }
 root.TaskMenuAgentTabStatus={summarize,prefix,create};
 if(root.TaskMenuApp&&root.TaskMenuPageTitle&&root.document&&root.window){
  const controller=create({app:root.TaskMenuApp,doc:root.document,win:root.window,title:root.TaskMenuPageTitle,setTimer:(fn,ms)=>root.setTimeout(fn,ms),clearTimer:id=>root.clearTimeout(id)});
  root.setTimeout(()=>controller.refresh(),0);
  // BFCache restore is covered by visibility/tasks events; no provider action.
 }
})(globalThis);
