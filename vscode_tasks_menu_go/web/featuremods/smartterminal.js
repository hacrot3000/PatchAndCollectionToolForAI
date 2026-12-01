// Non-executable terminal completion UI. Source data is treated as untrusted text.
(function(){
'use strict';
const app=globalThis.TaskMenuApp,engine=globalThis.TaskDeckCompletionEngine;
if(!app||!engine)throw Error('Smart terminal prerequisites unavailable');
const integration=globalThis.TaskDeckShellIntegration;
const installed=new WeakSet(),byView=new Map(),osCache=new Map();
const sessionProjectHistory=[]; // In-memory only; includes tabs closed during this browser session.
const css=document.createElement('style');
css.textContent=[
 '.smartterm-suggestions{position:fixed;z-index:14900;display:none;flex-direction:column;min-width:250px;max-width:min(650px,85vw);max-height:260px;overflow:auto;border:1px solid #57718c;border-radius:7px;background:#17212d;box-shadow:0 12px 28px #0009;font:12px/1.4 ui-monospace,monospace}',
 '.smartterm-suggestions.visible{display:flex}',
 '.smartterm-option{background:transparent;border:0;border-radius:0;text-align:left;color:#e1edfa;font:inherit;padding:5px 10px;display:flex;gap:9px;align-items:center;cursor:pointer;min-height:26px}',
 '.smartterm-option span{flex:1;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}',
 '.smartterm-option small{color:#9db4c9;font:10px ui-monospace,monospace;flex-shrink:0}',
 '.smartterm-option.smartterm-guide{flex-wrap:wrap;row-gap:1px;padding-top:7px;padding-bottom:7px}',
 '.smartterm-guide .smartterm-guide-syntax{flex:1 1 65%;min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;font-weight:600}',
 '.smartterm-guide .smartterm-guide-help{flex:0 0 100%;font:11px/1.45 system-ui,sans-serif;color:#b4c4d5;white-space:normal;overflow-wrap:anywhere}',
 '.smartterm-guide .smartterm-guide-help.risk-caution{color:#e9c68b}',
 '.smartterm-guide .smartterm-guide-help.risk-danger{color:#eda6a6}',
 '.smartterm-option.active,.smartterm-option:hover{background:#2e5679;color:#fff}',
 '.smartterm-ghost{position:fixed;z-index:14890;pointer-events:none;color:#97adc3;background:rgba(10,15,20,.55);white-space:pre;font:13px ui-monospace,monospace;display:none;max-width:40vw;overflow:hidden}',
 '.smartterm-ghost.inline-replace{background:#050607;max-width:none;overflow:visible;border-radius:1px}',
 '.smartterm-native-input{color:inherit;background:#17212d;border:1px solid #57718c;border-radius:8px;width:min(560px,90vw);padding:16px}',
 '.smartterm-native-input::backdrop{background:#0007}',
 '.smartterm-native-input textarea{display:block;width:100%;box-sizing:border-box;font:16px ui-monospace,monospace;resize:vertical;padding:8px;margin:8px 0;color:inherit;background:transparent}',
 '.smartterm-native-actions{display:flex;justify-content:flex-end;gap:8px;margin-top:12px}',
 'html[data-taskmenu-theme="light"] .smartterm-native-input{background:#f7fbff;color:#26384c}',
 '.smartterm-ghost .suggestion-muted,.smartterm-option .suggestion-muted{color:#9db4c9;opacity:.7}',
 '.smartterm-ghost .suggestion-typed{color:#e1edfa}',
 '.smartterm-option .suggestion-typed{color:inherit;font-weight:600}',
 'html[data-taskmenu-theme="light"] .smartterm-suggestions{background:#f7fbff;border-color:#7d9cb7;box-shadow:0 8px 25px #0003}',
 'html[data-taskmenu-theme="light"] .smartterm-option{color:#26384c}',
 'html[data-taskmenu-theme="light"] .smartterm-option small{color:#55708c}',
 'html[data-taskmenu-theme="light"] .smartterm-guide .smartterm-guide-help{color:#445b73}',
 'html[data-taskmenu-theme="light"] .smartterm-guide .smartterm-guide-help.risk-caution{color:#86570b}',
 'html[data-taskmenu-theme="light"] .smartterm-guide .smartterm-guide-help.risk-danger{color:#9e2929}',
 'html[data-taskmenu-theme="light"] .smartterm-option.active,html[data-taskmenu-theme="light"] .smartterm-option:hover{background:#bbddfa}',
 'html[data-taskmenu-theme="light"] .smartterm-ghost{color:#647c95;background:#ffffffbf}',
 'html[data-taskmenu-theme="light"] .smartterm-ghost.inline-replace{background:#050607}',
 'html[data-taskmenu-theme="light"] .smartterm-ghost .suggestion-typed{color:#e1edfa}',
 'html[data-taskmenu-theme="light"] .smartterm-ghost .suggestion-muted{color:#9db4c9}'
].join('\n');
document.head.append(css);
const menu=document.createElement('div');menu.className='smartterm-suggestions';menu.setAttribute('role','listbox');
const ghost=document.createElement('div');ghost.className='smartterm-ghost';
document.body.append(menu,ghost);
let activeID='';
function state(view){let s=byView.get(view.meta.id);if(!s){s={view,items:[],selected:-1,input:'',pending:false,historyNavigation:false};byView.set(view.meta.id,s);}return s;}
function isActive(view){let id=String(app.active||'');if(id.startsWith('external:'))id=id.slice(9);return view?.meta?.id===id;}
function writable(view){return view?.canControl&&!view.tabReadOnly&&!app.browserLeaseLost&&view.meta?.status==='running'&&
 view.ws?.readyState===WebSocket.OPEN&&!view.closed;}
function ready(view){
 const shell=integration?.getState(view?.meta?.id);
 return writable(view)&&(!view.meta?.kind||view.meta.kind==='terminal')&&view.term?.buffer?.active?.type!=='alternate'&&shell?.seenPrompt&&shell.commandRow!=null&&!shell.executing;
}
// Bash 4.x / remote login shells may omit OSC 133 prompt boundaries. Permit
// TaskDeck directives only at the *current editable Bash prompt*, never from
// arbitrary terminal output. A strict recognizable user@host prompt is needed
// when OSC integration cannot prove that we are at an idle command line.
function bashPromptLine(view){
 if(!writable(view))return null;
 // Never infer an interactive Bash prompt from task output, running scripts
 // or non-terminal sessions. In particular, AI and inventory scripts must
 // not be routed into an active TUI or patch process.
 const meta=view.meta||{};
 if(meta.kind&&meta.kind!=='terminal')return null;
 if(![0,-1].includes(meta.task_id==null?0:Number(meta.task_id)))return null;
 const buffer=view.term?.buffer?.active;
 if(!buffer||buffer.type==='alternate')return null;
 const row=Number(buffer.baseY||0)+Number(buffer.cursorY||0);
 const line=buffer.getLine?.(row);
 if(!line||line.isWrapped)return null;
 const x=Number(buffer.cursorX||0);
 if(!Number.isFinite(x)||x<1||x>(line.length??line.translateToString(false).length))return null;
 // Cursor coordinates are terminal cells, not UTF-16 string offsets.
 if(lineCells(line,x).trim())return null;
 const visible=lineCells(line,0,x);
 // Typical Bash prompts: user@host:/cwd$ ... or [user@host cwd]# ...
 const match=/^(?:[\w.-]+@[\w.-]+:[^\r\n]{0,400}|\[[\w.-]+@[\w.-]+ [^\r\n]{0,300}\])[#$] +([^\r\n\x00-\x1f\x7f]{0,1024})$/.exec(visible);
 return match?match[1]:null;
}
function readReservedLine(view){
 if(ready(view))return commandText(view);
 const shell=integration?.getState(view?.meta?.id);
 if(shell?.executing)return null;
 return bashPromptLine(view);
}
function lineCells(line,start,end){
 // The xterm BufferLine public API accepts start/end cell coordinates.
 // Keep simple string-only test/legacy adapters compatible.
 if(typeof line.getCell==='function')return line.translateToString(false,start,end);
 return line.translateToString(false).slice(start,end);
}
function commandText(view){
 if(!ready(view))return null;
 const shell=integration.getState(view.meta.id),buffer=view.term?.buffer?.active;
 if(!buffer)return null;
 const start=Number(shell.commandRow),col=Number(shell.commandCol||0);
 const cur=Number(buffer.baseY||0)+Number(buffer.cursorY||0);
 if(start<0||start>cur||cur-start>4)return null;
 let value='';
 for(let row=start;row<=cur;row++){
  const line=buffer.getLine(row);
  if(!line||(row>start&&!line.isWrapped))return null;
  value+=lineCells(line,row===start?col:0,row===cur?Number(buffer.cursorX||0):undefined);
 }
 if(value.length>1024||/[\r\n\x00-\x1f\x7f]/.test(value))return null;
 // Do not complete while the cursor sits inside a line instead of at its end.
 const line=buffer.getLine(cur),x=Number(buffer.cursorX||0);
 if(!line||lineCells(line,x).trim())return null;
 return value;
}
// Completion can use the same strictly identified Bash prompt as local Help
// when the terminal lacks OSC 133 shell-integration markers. Do not treat
// arbitrary program output, e.g. "telnet>", as an editable shell prompt.
function suggestionLine(view){
 if(ready(view))return commandText(view);
 const shell=integration?.getState(view?.meta?.id);
 return shell?.executing?null:bashPromptLine(view);
}
function suggestionReady(view){return suggestionLine(view)!==null;}
// Input is sent before its echo is rendered. Do not use the old screen as
// evidence that a newly typed character is absent from Readline.
function invalidateInputSuggestion(view){
 const s=state(view);
 s.items=[];s.selected=-1;s.input='';s.partial=null;
 invalidatePathLookup(view);
 if(activeID===view.meta.id)hide();
}
function inputBlocked(view){
 const s=state(view);
 return Boolean(s.composing||s.compositionSettling||s.echoPending||s.nativeInputDialog?.isConnected);
}
function trackInputEcho(view,data){
 const s=state(view),raw=String(data||'');
 if(!raw)return;
 const actual=suggestionLine(view),prior=s.echoPending||(s.partial?.pending?{expected:s.partial.expected,origin:s.partial.origin}:null);
 s.deferredTab=null;
 const printable=!/[\x00-\x1f\x7f]/.test(raw);
 if(!printable||s.composing||s.compositionSettling)s.deferredCandidate=null;
 else if(activeID===view.meta.id&&menu.classList.contains('visible')&&actual===s.input)
  s.deferredCandidate=s.items[s.selected<0?0:s.selected]?.command||null;
 else if(!prior)s.deferredCandidate=null;
 if(actual===null&&!prior)return;
 // Exact prediction is intentionally limited to end-of-line edits. Other
 // control sequences (cursor editing, history, paste etc.) have no reliable
 // local model; wait for rendered output and do not reuse an old candidate.
 const base=prior?prior.expected:actual;
 let expected=null;
 if(base!==null){
  if(!/[\x00-\x1f\x7f]/.test(raw))expected=base+raw;
  else if((raw==='\x7f'||raw==='\x08')&&/^[\x20-\x7e]*$/.test(base))expected=base.slice(0,-1);
 }
 if(raw==='\x15'){
  expected='';
 }
 s.echoPending={expected,origin:prior?prior.origin:actual,ambiguous:expected===null&&Boolean(prior),awaitPrompt:raw==='\r'||raw==='\n'||raw==='\x03'};
}
function renderedInput(view){
 const s=state(view),pending=s.echoPending;
 if(!pending)return;
 const actual=suggestionLine(view);
 // Unknown edits must not authorize a destructive fuzzy replacement on
 // stale output. Resume on a changed rendered line, or a confirmed prompt.
 // A plain remote Bash prompt may have no OSC 133 markers. After Enter or
 // Ctrl+C, an actually rendered empty prompt also ends the old input epoch.
 if(actual!==null&&((pending.awaitPrompt&&actual==='')||(pending.expected!==null?actual===pending.expected:!pending.ambiguous&&actual!==pending.origin))){
  s.echoPending=null;s.deferredCandidate=null;
 }
}
function resetInputEcho(view){
 const s=state(view);s.echoPending=null;s.partial=null;s.deferredCandidate=null;s.deferredTab=null;
}
function trace(view,stage,details){globalThis.TaskDeckCompletionTrace?.capture?.(view,stage,details);}
// Snapshot works even when autocomplete is being suppressed. It never sends
// input to the terminal or reads arbitrary PTY scrollback content.
function diagnose(view){
 if(!view?.term)return {reason:'terminal view or xterm missing'};
 const shell=integration?.getState?.(view.meta?.id)||null;
 const b=view.term.buffer?.active,cur=b?Number(b.baseY||0)+Number(b.cursorY||0):-1;
 const row=b?.getLine?.(cur),rendered=row?.translateToString?.(false)||'';
 const cursor=Number(b?.cursorX||0),line=suggestionLine(view);
 const fallback=bashPromptLine(view),aliases=state(view).aliases||null;
 const branches=line===null?null:engine.branchContext?.(line,aliases);
 const pathCtx=line===null?null:engine.pathContext?.(line,aliases);
 const s=state(view);
 return {
  session:{id:String(view.meta?.id||''),kind:view.meta?.kind||'',status:view.meta?.status||'',
   targetType:view.meta?.target_type||'',canControl:Boolean(view.canControl),
   readOnly:Boolean(view.tabReadOnly),socketState:view.ws?.readyState??null,closed:Boolean(view.closed)},
  shell:{seenPrompt:Boolean(shell?.seenPrompt),executing:Boolean(shell?.executing),
   promptRow:shell?.promptRow??null,commandRow:shell?.commandRow??null,commandCol:shell?.commandCol??null},
  buffer:{cursorX:cursor,cursorY:Number(b?.cursorY||0),baseY:Number(b?.baseY||0),
   rowIndex:cur,rowWrapped:Boolean(row?.isWrapped),rowLength:rendered.length,
   charsBeforeCursor:rendered.slice(0,Math.max(0,cursor)).length,
   charsAfterCursor:rendered.slice(Math.max(0,cursor)).trimEnd().length,
   // Only the shape of the rendered input is exposed, not arbitrary commands.
   hasShellPrompt:/[#$] /.test(rendered.slice(0,Math.max(0,cursor)))},
  analysis:{isActive:isActive(view),writable:writable(view),oscReady:ready(view),
   fallbackPromptMatched:fallback!==null,suggestionReady:line!==null,line:line??'',
   branchContext:branches?{kind:'branches',prefix:branches.prefix||''}:null,
   pathContext:pathCtx?{kind:'paths',dir:pathCtx.dir,prefix:pathCtx.prefix}:null,
   lookupAllowed:localPathLookupAllowed(view),lookupPending:Boolean(s.pathTimer),
   lookupKeyPresent:Boolean(s.pathLookupKey),responseReady:Boolean(s.pathResponse),
   responseEntries:Number(s.pathResponse?.entries?.length||0),
   resultCount:s.items?.length||0,popupVisible:menu.classList.contains('visible')}
 };
}
function cacheKey(view){const profile=String(view?.meta?.target_profile_id||'');return profile?'ssh:'+profile:'local';}
function localPathLookupAllowed(view){
 const meta=view?.meta||{};
 return suggestionReady(view)&&(!meta.kind||meta.kind==='terminal')&&
   (meta.task_id==null||Number(meta.task_id)===0)&&
   String(meta.target_type||'').toLowerCase()!=='ssh'&&!meta.target_profile_id;
}
function schedulePathLookup(view,typed,context){
 if(!localPathLookupAllowed(view)||!context){
  trace(view,'lookup-not-allowed',{reason:'prompt unverified, nonlocal session or not writable'});return;
 }
 const s=state(view),kind=context.kind||'paths',key=typed+'\x00'+kind+'\x00'+(context.dir||'')+'\x00'+context.prefix;
 if(s.pathLookupKey===key){
  trace(view,'lookup-cached-key',{kind,dir:context.dir||'',prefix:context.prefix||''});return;
 }
 if(s.pathTimer)clearTimeout(s.pathTimer);
 s.pathLookupKey=key;s.pathResponse=null;
 const sequence=(s.pathSequence||0)+1;s.pathSequence=sequence;
 trace(view,'lookup-scheduled',{sequence,kind,dir:context.dir||'',prefix:context.prefix||''});
 // This only makes a read-only, bounded HTTP request. Never inject commands.
 s.pathTimer=setTimeout(async()=>{
  s.pathTimer=null;
  if(view.closed||!isActive(view)||!suggestionReady(view)||s.pathSequence!==sequence||suggestionLine(view)!==typed){
   trace(view,'lookup-aborted-before-request',{sequence,reason:'inactive, prompt unverified or input changed'});
   if(s.pathSequence===sequence)invalidatePathLookup(view);
   return;
  }
  try{
   const params=new URLSearchParams({kind,dir:context.dir||'',prefix:context.prefix||''});
   trace(view,'lookup-request',{sequence,kind,dir:context.dir||'',prefix:context.prefix||''});
   const response=await app.jsonFetch('/api/sessions/'+encodeURIComponent(view.meta.id)+'/completion-paths?'+params);
   trace(view,'lookup-http-response',{sequence,kind,dir:context.dir||'',prefix:context.prefix||'',
    cwd:response?.cwd||'',entriesCount:Array.isArray(response?.entries)?response.entries.length:0,
    sample:(Array.isArray(response?.entries)?response.entries:[]).slice(0,8).map(item=>item?.name||''),
    branchesCount:Array.isArray(response?.branches)?response.branches.length:0,
    commandsCount:Array.isArray(response?.commands)?response.commands.length:0});
   if(view.closed||!isActive(view)||!suggestionReady(view)||s.pathSequence!==sequence||suggestionLine(view)!==typed){
    trace(view,'lookup-response-discarded',{sequence,reason:'view/prompt changed or request superseded'});return;
   }
   s.pathResponse={key,entries:Array.isArray(response?.entries)?response.entries:[],branches:Array.isArray(response?.branches)?response.branches:[],commands:Array.isArray(response?.commands)?response.commands:[]};
   schedule(view);
  }catch(error){
   trace(view,'lookup-error',{sequence,error:String(error?.message||error)});
   if(s.pathSequence===sequence)s.pathResponse={key,entries:[]};
  }
 },110);
}
function invalidatePathLookup(view){
 const s=state(view);
 if(s.pathTimer)clearTimeout(s.pathTimer);
 s.pathTimer=null;s.pathLookupKey='';s.pathResponse=null;s.pathSequence=(s.pathSequence||0)+1;
}
// When OSC is absent, never send alias -p to an unverified interactive app.
// Read-only startup declarations provide a bounded best-effort fallback.
function scheduleFallbackAliases(view){
 if(!localPathLookupAllowed(view))return;
 const s=state(view);
 if(s.aliasesLoaded||s.aliasesLoading||s.liveAliases)return;
 s.aliasesLoading=true;
 const id=String(view.meta.id),generation=s.aliasGeneration||0;
 void app.jsonFetch('/api/sessions/'+encodeURIComponent(id)+'/completion-paths?kind=aliases')
  .then(data=>{
   if(view.closed||(s.aliasGeneration||0)!==generation)return;
   s.aliasesLoaded=true;s.aliasesLoading=false;
   if(s.liveAliases)return;
   s.aliases=engine.parseAliases?.(Array.isArray(data?.aliases)?data.aliases:[])||Object.create(null);
   if(isActive(view))schedule(view);
  }).catch(()=>{
   if((s.aliasGeneration||0)===generation){s.aliasesLoaded=true;s.aliasesLoading=false;}
  });
}
function render(view){
 if(!isActive(view)||!suggestionReady(view)){
  trace(view,'render-skipped',{active:isActive(view),snapshot:globalThis.TaskDeckCompletionTrace?.enabled?diagnose(view):null});hide();return;
 }
 const s=state(view),text=suggestionLine(view);
 if(inputBlocked(view)){hide();return;}
 // After passing Up/Down to Bash Readline, do not immediately reopen the
 // autocomplete popup on the history command echoed by the shell.
 if(s.historyNavigation){hide();return;}
 if(!text.trim()||text.startsWith('\\')){
  trace(view,'render-no-completion',{line:text,reason:'blank or reserved command'});hide();return;
 }
 // Keep the candidate after a partial acceptance even if new ranking differs.
 // Wait for Bash's output echo before advancing again.
 if(s.partial){
  if(s.partial.pending){
   if(text===s.partial.expected)s.partial.pending=false;
   else if(text===s.partial.origin||s.partial.expected.startsWith(text)){
    ghost.style.display='none';
    return;
   }else s.partial=null;
  }
  if(s.partial&&!s.partial.command.startsWith(text))s.partial=null;
 }
 if(s.input!==text)s.selected=-1;
 s.input=text;
 const current=[...(integration?.getCommands(view.meta.id)||[])].reverse();
 const project=sessionProjectHistory.filter(x=>x.sessionID!==view.meta.id).map(x=>({command:x.command,finishedAt:x.finishedAt}));
 for(const other of app.views.values()){
  if(other===view||!other.meta?.id)continue;
  const entries=integration?.getCommands(other.meta.id)||[];
  project.push(...entries);
 }
 project.sort((a,b)=>Number(b.finishedAt||0)-Number(a.finishedAt||0));
 const os=osCache.get(cacheKey(view))||{};
 scheduleFallbackAliases(view);
 const aliases=s.aliases||null;
 const branchContext=engine.branchContext?.(text,aliases);
 const pathContext=!branchContext?engine.pathContext?.(text,aliases):null;
 const commandPrefix=!branchContext&&!pathContext?engine.commandPrefix?.(text):null;
 const completion=branchContext?{...branchContext,kind:'branches',dir:''}:
  pathContext?{...pathContext,kind:'paths'}:
  commandPrefix?{kind:'commands',dir:'',prefix:commandPrefix}:null;
 trace(view,'render-context',{line:text,completion:completion?{kind:completion.kind,dir:completion.dir||'',prefix:completion.prefix||''}:null,
  lookupAllowed:localPathLookupAllowed(view),shell:globalThis.TaskDeckCompletionTrace?.enabled?diagnose(view)?.shell:null});
 if(completion&&localPathLookupAllowed(view))schedulePathLookup(view,text,completion);
 else if(s.pathLookupKey)invalidatePathLookup(view);
 const branchLimit=branchContext?30:10;
 const others=engine.rank(text,{current,project,history:os.history||[],commands:os.commands||[]},10);
 const guides=globalThis.TaskDeckCommandGuides?.suggest?.(text,10)||[];
 const paths=completion&&localPathLookupAllowed(view)&&s.pathResponse?.key===s.pathLookupKey
  ?(branchContext?engine.rankBranches(text,s.pathResponse.branches,aliases,branchLimit-4):
    commandPrefix?engine.rankExecutables(text,s.pathResponse.commands,10):
    engine.rankPaths(text,s.pathResponse.entries,10,aliases)):[];
 const selectedCommand=s.selected>=0?s.items[s.selected]?.command:'';
 const options=branchContext?engine.rankBranchOptions?.(text,aliases)||[]:[];
 const seen=new Set();
 // Show the full ordinary-sized branch list (scrollable, capped at 30),
 // rather than hiding later refs such as "testing" behind the first 7 entries.
 // Other suggestion types keep the previous compact 10-row limit.
 const pinned=s.partial&&s.partial.command!==text&&s.partial.command.startsWith(text)
  ?[{command:s.partial.command,source:'continued',group:-6,score:100000}]:[];
 s.items=pinned.concat(guides,paths,options,others).filter(item=>{
  if(seen.has(item.command))return false;seen.add(item.command);return true;
 }).slice(0,branchContext?branchLimit:Math.max(10,Math.min(14,guides.length+4)));
 // A fast Tab can arrive before the final typed character is echoed. Replay
 // only the exact previously shown candidate after the expected line has
 // been rendered and that candidate still appears in the current ranking.
 if(s.deferredTab){
  const intent=s.deferredTab;s.deferredTab=null;
  const index=s.items.findIndex(item=>item.command===intent.command);
  if(Date.now()<=intent.expires&&intent.socket===view.ws&&intent.expected===text&&index>=0){s.selected=index;if(accept(view))return;}
 }
 trace(view,'guides-ranked',{count:guides.length});
 trace(view,'render-ranked',{line:text,total:s.items.length,paths:paths.length,history:others.length,
  responseEntries:s.pathResponse?.entries?.length||0,apiPending:Boolean(s.pathTimer),lookupKeyPresent:Boolean(s.pathLookupKey)});
 if(!s.items.length){trace(view,'render-empty',{line:text,reason:'no matches, no response, or suggestions filtered'});hide();return;}
 // Async path responses must not silently redirect a keyboard selection
 // to another suggestion when their ranking changes.
 if(pinned.length)s.selected=0;
 else if(selectedCommand)s.selected=s.items.findIndex(item=>item.command===selectedCommand);
 else if(s.selected>=s.items.length)s.selected=-1;
 activeID=view.meta.id;
 menu.replaceChildren();
 s.items.forEach((entry,i)=>{
  const button=document.createElement('button');button.type='button';button.className='smartterm-option'+(entry.source==='guide'?' smartterm-guide':'')+(i===s.selected?' active':'');
  button.setAttribute('role','option');button.setAttribute('aria-selected',String(i===s.selected));
  const label=document.createElement('span');
  const preview=entry.source==='guide'?null:engine.inlinePreview?.(text,entry);
  if(entry.source==='guide'){
   label.className='smartterm-guide-syntax';
   label.textContent=entry.syntax||entry.command;
  }else if(preview?.kind==='replace'){
   const normal=document.createElement('span');normal.textContent=text.slice(0,preview.start);
   const mutedBefore=document.createElement('span');mutedBefore.className='suggestion-muted';mutedBefore.textContent=preview.before;
   const typed=document.createElement('span');typed.className='suggestion-typed';typed.textContent=preview.matched;
   const mutedAfter=document.createElement('span');mutedAfter.className='suggestion-muted';mutedAfter.textContent=preview.after;
   label.append(normal,mutedBefore,typed,mutedAfter);
  }else label.textContent=entry.command;
  const source=document.createElement('small');source.textContent=entry.source==='guide'?'Git guide':entry.source;
  button.append(label,source);
  if(entry.source==='guide'){
   const hint=document.createElement('div');hint.className='smartterm-guide-help'+
    (entry.risk&&entry.risk!=='normal'?' risk-'+entry.risk:'');
   hint.textContent=(entry.risk==='danger'?'⚠ Rủi ro mất dữ liệu · ':entry.risk==='caution'?'Chú ý · ':'')+
    entry.label+' — '+entry.help;
   button.append(hint);
   button.title=(entry.syntax||entry.command)+' — '+entry.help+
    ' (Tab/Click chỉ điền lệnh, không chạy)';
   button.setAttribute('aria-label',button.title);
  }
  button.addEventListener('mousedown',event=>event.preventDefault());
  button.addEventListener('click',()=>{if(activeID!==view.meta.id||s.items[i]!==entry||inputBlocked(view))return;s.selected=i;accept(view);view.term?.focus();});
  menu.append(button);
 });
 const bounds=view.term.element?.querySelector('.xterm-screen')?.getBoundingClientRect();
 if(!bounds){trace(view,'popup-missing-screen',{reason:'xterm screen DOM not found'});hide();return;}
 const buffer=view.term.buffer.active,cursorX=Number(buffer.cursorX||0),cursorY=Number(buffer.cursorY||0);
 const dimensions=view.term._core?._renderService?.dimensions?.css?.cell;
 const width=Number(dimensions?.width)||Number(view.term.options.fontSize||13)*.64;
 const height=Number(dimensions?.height)||Number(view.term.options.fontSize||13)*1.3;
 const top=bounds.top+cursorY*height;
 // Measure the actual rendered list, not an arbitrary fixed 260px rectangle.
 // Reset the previous placement's height limit first: cursor movements can
 // turn a previously shortened menu into a fully sized one again.
 menu.style.maxHeight='260px';
 menu.classList.add('visible');
 const measured=menu.getBoundingClientRect();
 const popupHeight=Math.min(260,Math.max(Number(menu.scrollHeight)||0,Number(measured.height)||0,s.items.length*27+2));
 const placement=engine.popupPlacement?.(top,height,popupHeight,window.innerHeight);
 if(!placement){
  trace(view,'popup-no-room',{cursorTop:top,viewportHeight:window.innerHeight,popupHeight});
  hide();return;
 }
 menu.style.maxHeight=placement.maxHeight+'px';
 const margin=6,menuWidth=Math.min(Number(measured.width)||250,Math.max(0,window.innerWidth-2*margin));
 const left=Math.max(margin,Math.min(bounds.left+cursorX*width,window.innerWidth-menuWidth-margin));
 menu.style.left=left+'px';
 menu.style.top=placement.top+'px';
 // Guided recipes occupy two lines: keep the keyboard-selected row visible
 // even when the popup has to scroll in a short Firefox terminal viewport.
 if(s.selected>=0)menu.children[s.selected]?.scrollIntoView?.({block:'nearest'});
 trace(view,'popup-visible',{line:text,count:s.items.length,side:placement.side,
  cursorTop:top,popupTop:placement.top,popupMaxHeight:placement.maxHeight,
  sample:s.items.slice(0,5).map(item=>item.command)});
 const selected=s.items[s.selected<0?0:s.selected];
 const preview=engine.inlinePreview?.(text,selected);
 ghost.classList.remove('inline-replace');
 ghost.replaceChildren();
 ghost.style.fontSize=String(view.term.options.fontSize||13)+'px';
 ghost.style.lineHeight=height+'px';
 if(preview?.kind==='replace'){
  // This overlays only the visual filename/branch fragment. The actual Bash
  // input remains exactly what the user typed until accepting with Tab/click.
  const x=bounds.left+(cursorX-(text.length-preview.start))*width;
  const candidate=preview.before+preview.matched+preview.after;
  if(x>=bounds.left-1&&x+candidate.length*width<=Math.min(window.innerWidth-6,bounds.right||window.innerWidth)){
   for(const [content,cls] of [[preview.before,'suggestion-muted'],[preview.matched,'suggestion-typed'],[preview.after,'suggestion-muted']]){
    const node=document.createElement('span');node.className=cls;node.textContent=content;ghost.append(node);
   }
   ghost.classList.add('inline-replace');
   ghost.style.left=x+'px';
   ghost.style.top=top+'px';
   ghost.style.display='block';
  }else ghost.style.display='none';
 }else{
  const suffix=engine.suffix(text,selected);
  if(suffix&&!/[\r\n]/.test(suffix)){
   ghost.textContent=suffix;
   ghost.style.left=Math.min(window.innerWidth-25,bounds.left+cursorX*width)+'px';
   ghost.style.top=top+'px';
   ghost.style.display='block';
  }else ghost.style.display='none';
 }
}
function hide(){menu.classList.remove('visible');ghost.style.display='none';activeID='';}
function schedule(view){
 const s=state(view);if(s.pending)return;s.pending=true;
 trace(view,'render-scheduled',{active:isActive(view)});
 requestAnimationFrame(()=>{s.pending=false;if(!view.closed)render(view);});
}
function accept(view){
 const s=state(view);if(!isActive(view)||inputBlocked(view)||!suggestionReady(view)||!s.items.length)return false;
 const actual=suggestionLine(view),choice=s.items[s.selected<0?0:s.selected]?.command;
 if(!actual||actual!==s.input||!choice||/[\x00-\x1f\x7f]/.test(choice)||!writable(view)||s.partial?.pending)return false;
 const append=choice.startsWith(actual);
 // Only the explicitly selected completion is sent: ghost text and arrow
 // navigation never transmit anything to either PTY or Broadcast recipients.
 const input=append?choice.slice(actual.length):'\x15'+choice;
 if(input){
  // Term.onData only fires for real keypresses. Broadcast must explicitly
  // receive autocomplete's synthetic bytes through its input queue before
  // the next Enter from the keyboard (which is already broadcast normally).
  const broadcast=globalThis.TaskMenuBroadcast;
  if(broadcast?.forwardCompletion?.(view,input,{replacesLine:!append})===false)return false;
  view.ws.send(input);
  s.echoPending={expected:choice,origin:actual};
 }
 s.deferredTab=null;s.deferredCandidate=null;invalidateInputSuggestion(view);return true;
}
// Consume the next shell word and its trailing separators, not the whole command.
function nextWordEnd(command,offset){
 let pos=Math.max(0,Math.min(offset,command.length));
 while(pos<command.length&&/\s/.test(command[pos]))pos++;
 while(pos<command.length&&!/\s/.test(command[pos]))pos++;
 while(pos<command.length&&/\s/.test(command[pos]))pos++;
 return pos;
}
function acceptNextWord(view){
 const s=state(view);
 if(!isActive(view)||inputBlocked(view)||!suggestionReady(view)||!s.items.length||!writable(view))return false;
 if(s.partial?.pending){
  // Two quick keypresses can precede the first PTY echo. WebSocket sends are
  // ordered: extend the outstanding prefix instead of inserting it twice.
  const choice=s.partial.command,actual=s.partial.expected;
  if(!choice.startsWith(actual)||choice===actual)return false;
  const next=choice.slice(0,nextWordEnd(choice,actual.length));
  const input=next.slice(actual.length);
  if(!input)return false;
  const broadcast=globalThis.TaskMenuBroadcast;
  if(broadcast?.forwardCompletion?.(view,input,{replacesLine:false})===false)return false;
  view.ws.send(input);
  s.partial.expected=next;
  ghost.style.display='none';
  return true;
 }
 const actual=suggestionLine(view),choice=s.items[s.selected<0?0:s.selected]?.command;
 if(!actual||actual!==s.input||!choice||choice===actual||/[\x00-\x1f\x7f]/.test(choice))return false;
 const append=choice.startsWith(actual);
 let start=actual.length;
 if(!append){
  // Fuzzy completions replace only via the same Ctrl+U flow as full Tab.
  start=0;
  while(start<actual.length&&start<choice.length&&actual[start]===choice[start])start++;
 }
 const next=choice.slice(0,nextWordEnd(choice,start));
 if(!next||next===actual)return false;
 const input=append?next.slice(actual.length):'\x15'+next;
 const broadcast=globalThis.TaskMenuBroadcast;
 if(broadcast?.forwardCompletion?.(view,input,{replacesLine:!append})===false)return false;
 view.ws.send(input);
 s.partial=next===choice?null:{command:choice,origin:actual,expected:next,pending:true};
 ghost.style.display='none';
 if(!s.partial){s.echoPending={expected:next,origin:actual};invalidateInputSuggestion(view);}
 return true;
}
// xterm's custom-key-handler return=false only suppresses xterm itself;
// it does NOT prevent the browser's native Tab focus navigation.
function consumeKey(event){
 event.preventDefault();
 event.stopPropagation();
}
function navigation(view,event){
 if(event.type!=='keydown'||!isActive(view))return true;
 const s=state(view);
 if(event.isComposing||event.keyCode===229||event.key==='Process'||s.composing||s.compositionSettling)return true;
 if(event.key==='Tab'&&!event.shiftKey&&!event.altKey&&!event.ctrlKey&&!event.metaKey&&s.echoPending&&s.deferredCandidate&&s.echoPending.expected!==null&&writable(view)){
  consumeKey(event);
  s.deferredTab={command:s.deferredCandidate,expected:s.echoPending.expected,socket:view.ws,expires:Date.now()+3000};
  return false;
 }
 // xterm normally sends modified-arrow escape sequences for Ctrl+Up/Down.
 // Bash Readline history expects ordinary arrow bytes, so explicitly forward
 // those bytes to the original PTY even when no autocomplete menu is visible.
 if((event.key==='ArrowUp'||event.key==='ArrowDown')&&
    event.ctrlKey&&!event.shiftKey&&!event.altKey&&!event.metaKey){
  consumeKey(event);
  s.historyNavigation=true;s.selected=-1;hide();
  if(writable(view)){
   const input=event.key==='ArrowUp'?'\x1b[A':'\x1b[B';
   // Synthetic writes bypass xterm onData, so keep Broadcast in sync with
   // the same ordered queue used by accepted autocomplete commands.
   if(globalThis.TaskMenuBroadcast?.forwardCompletion?.(view,input,{replacesLine:false})!==false)view.ws.send(input);
  }
  view.term?.focus();
  return false;
 }
 if(activeID!==view.meta.id||!s.items.length||!menu.classList.contains('visible'))return true;
 // Swallow Tab whenever our popup owns it. Even when the shell prompt changes
 // between selection and keydown, never allow focus to jump to browser chrome.
 if(event.key==='Tab'&&!event.shiftKey&&!event.altKey&&!event.ctrlKey&&!event.metaKey){
  consumeKey(event);
  if(suggestionReady(view)){if(!accept(view))hide();}
  else hide();
  view.term?.focus();
  return false;
 }
 if(!suggestionReady(view)){hide();return true;}
 if(event.key==='ArrowRight'&&event.ctrlKey&&!event.shiftKey&&!event.altKey&&!event.metaKey){
  consumeKey(event);
  if(!acceptNextWord(view))hide();
  view.term?.focus();
  return false;
 }
 if((event.key==='ArrowDown'||event.key==='ArrowUp')&&
    !event.ctrlKey&&!event.altKey&&!event.metaKey&&!event.shiftKey){
  // At the first suggestion (or when nothing is selected), pass Up through
  // xterm untouched so Bash Readline receives its native history Up key.
  if(event.key==='ArrowUp'&&s.selected<=0){
   s.historyNavigation=true;s.selected=-1;hide();
   return true;
  }
  consumeKey(event);
  s.selected=event.key==='ArrowDown'?Math.min(s.items.length-1,s.selected+1):s.selected-1;
  render(view);
  view.term?.focus();
  return false;
 }
 if(event.key==='Escape'){consumeKey(event);hide();view.term?.focus();return false;}
 return true;
}
// Opt-in native text entry bypasses xterm's hidden textarea IME pipeline.
// No guessed characters, automatic execution, or direct WebSocket writes.
function openNativeInput(view){
 if(!isActive(view)||!writable(view)||typeof view.term?.input!=='function')return false;
 const s=state(view);
 if(s.nativeInputDialog?.isConnected)return true;
 s.deferredCandidate=null;s.deferredTab=null;invalidateInputSuggestion(view);
 const dialog=document.createElement('dialog');dialog.className='smartterm-native-input';
 dialog.setAttribute('aria-label','IME compatible terminal input');
 const title=document.createElement('strong');title.textContent='IME compatible input';
 const hint=document.createElement('p');hint.textContent='Type normally with your input method. Insert sends text at the terminal cursor; it does not press Enter. Use an empty shell line for a new command.';
 const area=document.createElement('textarea');area.rows=3;area.spellcheck=false;
 area.setAttribute('autocapitalize','off');area.setAttribute('autocomplete','off');area.setAttribute('aria-label','Terminal text');
 const status=document.createElement('small');status.setAttribute('role','status');
 const actions=document.createElement('div');actions.className='smartterm-native-actions';
 const insert=document.createElement('button');insert.type='button';insert.textContent='Insert text';
 const close=document.createElement('button');close.type='button';close.textContent='Cancel';
 let composing=false,settling=false,timer=null;
 const sync=()=>{insert.disabled=composing||settling||!area.value||/[\x00-\x1f\x7f]/.test(area.value);status.textContent=/[\x00-\x1f\x7f]/.test(area.value)?'Only single-line printable text can be inserted.':'';};
 area.addEventListener('compositionstart',()=>{clearTimeout(timer);composing=true;settling=false;sync();});
 area.addEventListener('compositionend',()=>{composing=false;settling=true;sync();timer=setTimeout(()=>{settling=false;sync();},50);});
 area.addEventListener('input',sync);
 close.onclick=()=>dialog.close();
 const socket=view.ws;
 insert.onclick=()=>{
  if(insert.disabled||composing||settling)return;
  if(!isActive(view)||!writable(view)||view.ws!==socket){status.textContent='Terminal is no longer active or connected.';return;}
  const value=area.value;
  if(!value||/[\x00-\x1f\x7f]/.test(value))return;
  // xterm public input(data,true) emits the normal onData event exactly
  // once, preserving permissions, reserved commands and Broadcast.
  view.term.input(value,true);
  dialog.close();
 };
 dialog.addEventListener('close',()=>{clearTimeout(timer);s.nativeInputDialog=null;dialog.remove();if(isActive(view)&&!view.closed)view.term.focus();});
 actions.append(insert,close);dialog.append(title,hint,area,status,actions);document.body.append(dialog);
 s.nativeInputDialog=dialog;sync();dialog.showModal();area.focus();
 return true;
}
function captureIMEEvent(view,target,event){
 const recorder=globalThis.TaskDeckCompletionTrace;
 if(!recorder?.enabled||recorder.target!==String(view.meta.id))return;
 const stateNow=state(view),key=String(event.key||''),data=typeof event.data==='string'?event.data:'';
 const knownTypes=['insertText','insertCompositionText','insertFromComposition','insertReplacementText','deleteContentBackward','deleteContentForward','insertFromPaste','insertLineBreak'];
 const kind=key===' '?'space':key==='Tab'?'tab':key==='Enter'?'enter':key==='Backspace'?'backspace':key==='Escape'?'escape':key==='Process'?'process':key.length===1?'printable':key?'other':'none';
 recorder.capture(view,'ime-dom',{
  seq:stateNow.imeTraceSeq=(stateNow.imeTraceSeq||0)+1,
  event:String(event.type||''),keyKind:kind,legacy229:event.keyCode===229,
  inputType:knownTypes.includes(event.inputType)?event.inputType:'other',
  dataLength:Array.from(data).length,spaceCount:(data.match(/ /g)||[]).length,
  textareaLength:String(target.value||'').length,
  composing:Boolean(event.isComposing),trackedComposition:Boolean(stateNow.composing),
  shift:Boolean(event.shiftKey),ctrl:Boolean(event.ctrlKey),alt:Boolean(event.altKey),meta:Boolean(event.metaKey),
  prevented:Boolean(event.defaultPrevented),
  xtermKeyDownSeen:Boolean(view.term?._core?._keyDownSeen),
  xtermKeyPressHandled:Boolean(view.term?._core?._keyPressHandled)
 });
}
function install(view){
 if(!view?.term||installed.has(view))return;installed.add(view);state(view);
 view.term.attachCustomKeyEventHandler(event=>navigation(view,event));
 const head=view.pane?.querySelector?.('.pane-head');
 if(head&&(!view.meta?.kind||view.meta.kind==='terminal')){
  const button=document.createElement('button');button.type='button';button.className='smartterm-ime-button';button.textContent='IME input';button.title='Native text entry for Vietnamese and other IMEs';
  button.onclick=()=>openNativeInput(view);head.append(button);
 }
 const target=view.term.textarea||view.term.element?.querySelector?.('.xterm-helper-textarea');
 if(target?.addEventListener){
  // Passive observation only. No preventDefault, no stopPropagation, no
  // key text, clipboard contents or textarea value in the diagnostic payload.
  for(const type of ['keydown','keypress','keyup','beforeinput','input','compositionstart','compositionupdate','compositionend'])
   target.addEventListener(type,event=>captureIMEEvent(view,target,event),true);
  const begin=()=>{const s=state(view);s.composing=true;s.compositionSettling=false;s.deferredCandidate=null;s.deferredTab=null;clearTimeout(s.compositionTimer);invalidateInputSuggestion(view);};
  const end=()=>{const s=state(view);s.composing=false;s.compositionSettling=true;clearTimeout(s.compositionTimer);
   // xterm commits composition asynchronously. Do not intercept its final key.
   s.compositionTimer=setTimeout(()=>{s.compositionSettling=false;schedule(view);},50);
  };
  target.addEventListener('compositionstart',begin,true);
  target.addEventListener('compositionend',end,true);
  target.addEventListener('blur',()=>{if(state(view).composing)end();},true);
 }
}
// Hook called synchronously BEFORE xterm onData forwards to the PTY.
function onInput(view,data){
 try{
  if(data&&activeID===view.meta.id)ghost.style.display='none';
  trace(view,'ondata',{chars:String(data||'').length,spaceCount:(String(data||'').match(/ /g)||[]).length,category:/[\r\n]/.test(String(data||''))?'enter':String(data||'').startsWith('\\x1b')?'control':'text'});
  if(!writable(view)){trace(view,'input-not-writable');return false;}
  const s=state(view);
  // Reserved input is classified against the pre-input prompt, before we
  // mark an echo outstanding. Locally consumed directives never await a
  // PTY echo for bytes that were not sent through the native input path.
  const consumed=globalThis.TaskDeckTerminalAgents?.onInput?.(view,data)===true;
  if(data){if(!consumed)trackInputEcho(view,data);invalidateInputSuggestion(view);}
  // Native Up/Down from xterm also enters history browsing. Printable input,
  // Enter and other controls resume normal smart suggestions.
  if(/^\x1b(?:\[[0-9;]*[AB]|O[AB])$/.test(String(data||''))){
   s.historyNavigation=true;s.selected=-1;hide();
  }else if(data)s.historyNavigation=false;
  if(String(data||'').includes('\r')||String(data||'').includes('\n')){s.selected=-1;hide();}
  else if(data==='\x03'||data==='\x1b'){s.selected=-1;hide();}
  return consumed;
 }catch(error){console.error('Smart terminal interceptor failed closed',error);return true;}
}
menu.addEventListener('wheel',event=>{
 const view=app.views.get(activeID);if(!view)return;
 const s=state(view);if(!s.items.length)return;
 event.preventDefault();
 s.selected=Math.min(s.items.length-1,Math.max(0,s.selected+(event.deltaY>0?1:-1)));
 render(view);
},{passive:false});
function installAll(){for(const view of app.views.values())install(view);}
installAll();
window.addEventListener('taskmenu:session',event=>install(event.detail?.view));
window.addEventListener('taskmenu:view-activated',event=>{
 for(const [id,s] of byView)if(id!==event.detail?.id){s.deferredTab=null;s.deferredCandidate=null;}
 const view=app.views.get(event.detail?.id);
 if(view){install(view);scheduleFallbackAliases(view);schedule(view);}else hide();
});
window.addEventListener('taskmenu:output',event=>{const view=event.detail?.view;if(view&&isActive(view))schedule(view);});
 // PTY input echo is written by xterm asynchronously; recompute after the
 // write callback, when the prompt and current command are actually visible.
 // Multiple output chunks are coalesced by schedule() into one frame.
window.addEventListener('taskmenu:terminal-rendered',event=>{
 const view=event.detail?.view;
 if(view){renderedInput(view);if(isActive(view))schedule(view);}
});
window.addEventListener('resize',()=>{const v=app.views.get(activeID);if(v)schedule(v);});
window.addEventListener('taskmenu:shell-integration',event=>{
 const detail=event.detail,view=detail?.view;
 if(view?.meta?.id&&['command-finished','prompt-start','prompt'].includes(detail?.type)){resetInputEcho(view);invalidatePathLookup(view);}
 if(detail?.type==='command-finished'&&view?.meta?.id&&detail.command?.command){
  sessionProjectHistory.push({sessionID:view.meta.id,command:String(detail.command.command),
   finishedAt:Number(detail.command.finishedAt||Date.now())});
  if(sessionProjectHistory.length>1000)sessionProjectHistory.splice(0,sessionProjectHistory.length-1000);
 }
 if(view&&isActive(view)){
  if(['prompt','command-started'].includes(detail?.type))scheduleFallbackAliases(view);
  schedule(view);
 }
});
globalThis.TaskDeckSmartTerminal={
 onInput,hide,diagnose,
 refresh(view){if(view)schedule(view);},
 setOSIndex(view,kind,commands){
  if(!view||!['commands','history','aliases'].includes(kind))return;
   if(kind==='aliases'){
    const s=state(view);
    s.liveAliases=Array.isArray(commands)&&commands.length>0;
    s.aliases=engine.parseAliases?.(commands)||Object.create(null);
    if(!s.liveAliases){
     s.aliasGeneration=(s.aliasGeneration||0)+1;
     s.aliasesLoading=false;s.aliasesLoaded=false;
    }
    if(isActive(view))schedule(view);
    return;
   }
  const key=cacheKey(view),entry=osCache.get(key)||{};
  entry[kind]=[...new Set((Array.isArray(commands)?commands:[]).filter(v=>typeof v==='string'&&v.length<1024))].slice(0,12000);
  osCache.set(key,entry);schedule(view);
 },
 getOSIndex(view){return {...(osCache.get(cacheKey(view))||{}),aliases:{...(state(view).aliases||{})}};},
 canIntercept(view){
  if(ready(view))return true;
  const shell=integration?.getState(view?.meta?.id);
  return !shell?.executing&&bashPromptLine(view)!==null;
 },getInputLine(view){const s=state(view);return s.composing||s.compositionSettling||s.echoPending?null:suggestionLine(view);},readReservedLine,openNativeInput
};
})();
