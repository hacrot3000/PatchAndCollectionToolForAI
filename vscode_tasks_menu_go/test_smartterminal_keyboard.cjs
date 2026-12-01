// Regression: xterm's custom key handler alone does not suppress browser Tab focus.
const test=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs');
const path=require('node:path');
const vm=require('node:vm');

const read=name=>fs.readFileSync(path.join(__dirname,'web/featuremods',name),'utf8');

function harness({broadcast=null,forcedSuggestion=null,terminalLine='$ ls',oscMarkers=true,expectPopup=true,traceRecorder=null}={}){
 const listeners=new Map(), sent=[],focuses=[],elements=[],timers=new Map();let timerID=0;
 let keyHandler=null;
 const makeElement=tag=>{
  const handlers=new Map(),classes=new Set();
  const element={tag,style:{},children:[],attributes:{},className:'',textContent:'',value:'',isConnected:true,
   showModal(){this.open=true},close(){this.open=false;this.fire('close',{})},remove(){this.isConnected=false},focus(){},
   classList:{add:v=>classes.add(v),remove:v=>classes.delete(v),contains:v=>classes.has(v)},
   append(...nodes){this.children.push(...nodes)},
   replaceChildren(...nodes){this.children=[...nodes]},
   setAttribute(key,value){this.attributes[key]=value},
   addEventListener(name,handler){const list=handlers.get(name)||[];list.push(handler);handlers.set(name,list)},
   fire(name,event){for(const handler of handlers.get(name)||[])handler({...event,type:name})},
   getBoundingClientRect(){return {left:100,top:200,width:900,height:250}}
  };
  elements.push(element);
  return element;
 };
 const shell={seenPrompt:oscMarkers,commandRow:oscMarkers?0:null,commandCol:2,executing:false};
 const textarea=makeElement('textarea');
 const line={isWrapped:false,translateToString:()=>terminalLine};
 const buffer={baseY:0,cursorY:0,cursorX:terminalLine.length,length:1,getLine:()=>line};
 const term={
  options:{fontSize:13},buffer:{active:buffer},textarea,
  _core:{_renderService:{dimensions:{css:{cell:{width:8,height:16}}}}},
  element:{querySelector:()=>({getBoundingClientRect:()=>({left:100,top:200,width:900,height:250})})},
  attachCustomKeyEventHandler(fn){keyHandler=fn},
  focus(){focuses.push('terminal')}
 };
 const view={meta:{id:'tab1',status:'running'},term,
  canControl:true,tabReadOnly:false,closed:false,
  ws:{readyState:1,send(value){sent.push(value)}}};
 // The real app exposes this async completion lookup; keyboard tests do not
 // require backend aliases, but the startup fallback legitimately calls it.
 const app={active:'tab1',browserLeaseLost:false,views:new Map([['tab1',view]]),
  jsonFetch:async()=>({aliases:[],entries:[],branches:[],commands:[]})};
 const context={
  console,Map,Set,WeakSet,Date,WebSocket:{OPEN:1},
  TaskMenuApp:app,
  TaskMenuBroadcast:broadcast,TaskDeckCompletionTrace:traceRecorder,
  TaskDeckShellIntegration:{
   getState:()=>shell,
   getCommands:()=>[
    {command:'ls -la',finishedAt:100},
    {command:'ls -lh',finishedAt:200}
   ]
  },
  window:{innerWidth:1200,innerHeight:800,
   addEventListener(name,cb){listeners.set(name,cb)}},
  document:{
   createElement:makeElement,
   head:{append(){}},
   body:{append(){}}
  },
  requestAnimationFrame(fn){fn()},
  // Executable lookup is asynchronous; these keyboard-only cases do not run it.
  setTimeout(fn){timers.set(++timerID,fn);return timerID},clearTimeout(id){timers.delete(id)}
 };
 context.globalThis=context;
 vm.createContext(context);
 vm.runInContext(read('smartterminal_engine.js'),context);
 if(forcedSuggestion)context.TaskDeckCompletionEngine.rank=()=>[{command:forcedSuggestion,source:'terminal',group:0,score:6}];
 vm.runInContext(read('smartterminal.js'),context);
 listeners.get('taskmenu:view-activated')({detail:{id:'tab1'}});
 const menu=elements.find(el=>el.className==='smartterm-suggestions');
 assert.equal(menu?.classList.contains('visible'),expectPopup,'completion popup visibility');
 assert.equal(typeof keyHandler,'function');
 let browserFocus='terminal';
 function key(value,overrides={}){
  const event={
   type:'keydown',key:value,isComposing:false,
   shiftKey:false,ctrlKey:false,altKey:false,metaKey:false,
   defaultPrevented:false,stopped:false,
   preventDefault(){this.defaultPrevented=true},
   stopPropagation(){this.stopped=true},
   ...overrides
  };
  const result=keyHandler(event);
  // Model the native browser behavior if preventDefault was omitted.
  if(value==='Tab'&&!event.defaultPrevented)browserFocus='browser-back';
  return {event,result};
 }
 return {key,view,sent,focuses,menu,shell,textarea,
  openNativeInput(){assert.equal(context.TaskDeckSmartTerminal.openNativeInput(view),true);return elements.find(e=>e.tag==='dialog');},
  runTimers(){for(const [id,fn] of [...timers]){timers.delete(id);fn();}},
  setLine(value){terminalLine=value;buffer.cursorX=value.length;listeners.get('taskmenu:terminal-rendered')({detail:{view}});},
  input(data){context.TaskDeckSmartTerminal.onInput(view,data);},
  output(){listeners.get('taskmenu:output')({detail:{view}});},
  get browserFocus(){return browserFocus}};
}
test('ArrowDown twice chooses the second suggestion, Tab inserts it and keeps terminal focus',()=>{
 const h=harness();
 const first=h.key('ArrowDown');
 assert.equal(first.result,false);
 assert.equal(first.event.defaultPrevented,true);
 assert.equal(first.event.stopped,true);
 const second=h.key('ArrowDown');
 assert.equal(second.event.defaultPrevented,true);
 const tab=h.key('Tab');
 assert.equal(tab.result,false);
 assert.equal(tab.event.defaultPrevented,true);
 assert.equal(tab.event.stopped,true);
 assert.deepEqual(h.sent,[' -la']);
 assert.equal(h.browserFocus,'terminal');
 assert.ok(h.focuses.length>=1,'xterm must retain keyboard focus');
 assert.equal(h.menu.classList.contains('visible'),false);
});
test('Tab on stale prompt dismisses suggestion without leaking focus or sending shell input',()=>{
 const h=harness();
 h.key('ArrowDown');
 h.shell.executing=true;
 const tab=h.key('Tab');
 assert.equal(tab.result,false);
 assert.equal(tab.event.defaultPrevented,true);
 assert.equal(h.browserFocus,'terminal');
 assert.deepEqual(h.sent,[]);
 assert.equal(h.menu.classList.contains('visible'),false);
});
test('Escape cancels the menu without navigating browser or sending input',()=>{
 const h=harness();
 const escape=h.key('Escape');
 assert.equal(escape.result,false);
 assert.equal(escape.event.defaultPrevented,true);
 assert.equal(escape.event.stopped,true);
 assert.deepEqual(h.sent,[]);
 assert.equal(h.menu.classList.contains('visible'),false);
});
test('Tab outside an active suggestion menu is not intercepted',()=>{
 const h=harness();
 h.key('Escape');
 const tab=h.key('Tab');
 assert.equal(tab.result,true);
 assert.equal(tab.event.defaultPrevented,false);
 assert.deepEqual(h.sent,[]);
});

test('Broadcast completion sends only accepted suffix and preserves the local source',()=>{
 const routed=[];
 const h=harness({broadcast:{forwardCompletion(view,data,options){
  routed.push({source:view.meta.id,data,replacesLine:options.replacesLine});
  return true;
 }}});
 h.key('ArrowDown');h.key('Tab');
 assert.deepEqual(routed,[{source:'tab1',data:' -lh',replacesLine:false}]);
 assert.deepEqual(h.sent,[' -lh']);
 assert.equal(h.browserFocus,'terminal');
});
test('Broadcast confirmation rejection cancels the local completion too',()=>{
 const routed=[];
 const h=harness({broadcast:{forwardCompletion(view,data,options){routed.push(data);return false;}}});
 h.key('Tab');
 assert.deepEqual(routed,[' -lh']);
 assert.deepEqual(h.sent,[]);
 assert.equal(h.browserFocus,'terminal');
});
test('non-prefix suggestion routes one complete Ctrl-U replacement to Broadcast',()=>{
 const routed=[];
 const h=harness({forcedSuggestion:'echo ls -la',broadcast:{forwardCompletion(view,data,options){
  routed.push({data,replacesLine:options.replacesLine});return true;
 }}});
 h.key('Tab');
 assert.deepEqual(routed,[{data:'\\x15echo ls -la'.replace('\\x15','\x15'),replacesLine:true}]);
 assert.deepEqual(h.sent,['\x15echo ls -la']);
});

test('Up at the first suggestion passes through xterm to shell history',()=>{
 const h=harness();
 h.key('ArrowDown'); // first suggestion
 const up=h.key('ArrowUp');
 assert.equal(up.result,true,'native xterm must receive plain Up');
 assert.equal(up.event.defaultPrevented,false,'allow xterm to emit its regular history key');
 assert.equal(up.event.stopped,false);
 assert.deepEqual(h.sent,[],'custom handler must not duplicate native Up input');
 assert.equal(h.menu.classList.contains('visible'),false);
 // Native xterm's onData sees the history Up, then PTY echoes a history entry.
 h.input('\x1b[A');
 h.setLine('$ ls -lh');
 assert.equal(h.menu.classList.contains('visible'),false,'history command must not reopen popup');
 const nextUp=h.key('ArrowUp');
 assert.equal(nextUp.result,true,'repeated Up continues traversing native history');
 assert.equal(nextUp.event.defaultPrevented,false);
 const historyDown=h.key('ArrowDown');
 assert.equal(historyDown.result,true,'Down returns through xterm while browsing history');
 assert.equal(historyDown.event.defaultPrevented,false);
 h.input('\x15');h.setLine('$ ');
 h.input('ls');h.setLine('$ ls');
 assert.equal(h.menu.classList.contains('visible'),true,'typing resumes autocomplete');
});
test('Up with no suggestion selected is also native history, but Up within list navigates suggestions',()=>{
 const fresh=harness();
 const up=fresh.key('ArrowUp');
 assert.equal(up.result,true);
 assert.equal(up.event.defaultPrevented,false);
 assert.equal(fresh.menu.classList.contains('visible'),false);
 const h=harness();
 h.key('ArrowDown');h.key('ArrowDown');
 const move=h.key('ArrowUp');
 assert.equal(move.result,false);
 assert.equal(move.event.defaultPrevented,true);
 assert.equal(h.menu.classList.contains('visible'),true);
 assert.deepEqual(h.sent,[]);
 const top=h.key('ArrowUp');
 assert.equal(top.result,true,'second Up at top escapes to history');
});
test('Ctrl+Up and Ctrl+Down send unmodified history bytes with or without popup',()=>{
 const h=harness();
 h.key('ArrowDown');
 const up=h.key('ArrowUp',{ctrlKey:true});
 assert.equal(up.result,false);
 assert.equal(up.event.defaultPrevented,true);
 assert.equal(up.event.stopped,true);
 assert.deepEqual(h.sent,['\x1b[A']);
 assert.equal(h.menu.classList.contains('visible'),false);
 h.output();
 assert.equal(h.menu.classList.contains('visible'),false);
 const down=h.key('ArrowDown',{ctrlKey:true});
 assert.equal(down.result,false);
 assert.equal(down.event.defaultPrevented,true);
 assert.deepEqual(h.sent,['\x1b[A','\x1b[B']);
 assert.ok(h.focuses.length>=2,'keep keyboard focus in terminal');
 h.input(' ');h.setLine('$ ls ');
 assert.equal(h.menu.classList.contains('visible'),true,'typing restores completion after Ctrl+history');
});
test('Ctrl+history follows Broadcast queue and honors cancellation',()=>{
 const routed=[];
 const h=harness({broadcast:{forwardCompletion(view,data,options){
  routed.push({source:view.meta.id,data,replacesLine:options.replacesLine});
  return true;
 }}});
 h.key('ArrowUp',{ctrlKey:true});
 h.key('ArrowDown',{ctrlKey:true});
 assert.deepEqual(routed,[
  {source:'tab1',data:'\x1b[A',replacesLine:false},
  {source:'tab1',data:'\x1b[B',replacesLine:false}
 ]);
 assert.deepEqual(h.sent,['\x1b[A','\x1b[B']);
 const rejected=harness({broadcast:{forwardCompletion(){return false;}}});
 const key=rejected.key('ArrowUp',{ctrlKey:true});
 assert.equal(key.result,false);
 assert.equal(key.event.defaultPrevented,true);
 assert.deepEqual(rejected.sent,[],'no local send if broadcast queue rejects it');
});
test('Ctrl+history never writes to read-only or disconnected terminal',()=>{
 const h=harness();
 h.view.canControl=false;
 h.key('ArrowUp',{ctrlKey:true});
 assert.deepEqual(h.sent,[]);
 h.view.canControl=true;
 h.view.ws.readyState=3;
 h.key('ArrowDown',{ctrlKey:true});
 assert.deepEqual(h.sent,[]);
});

// PATH-backed Telnet lookup and Tab acceptance are covered in test_smartterminal_path_ui.cjs.
test('telnet interactive prompt is never mistaken for a Bash prompt or intercepted',()=>{
 const h=harness({
  oscMarkers:false,terminalLine:'telnet> qui',expectPopup:false
 });
 const tab=h.key('Tab');
 assert.equal(tab.result,true,'let Telnet handle its own Tab');
 assert.equal(tab.event.defaultPrevented,false);
 assert.deepEqual(h.sent,[]);
});
test('arbitrary user-like output without Bash prompt does not enable completion',()=>{
 const h=harness({oscMarkers:false,terminalLine:'Connected to 10.9.1.20.',expectPopup:false});
 assert.equal(h.key('Tab').result,true);
 assert.deepEqual(h.sent,[]);
});


test('stale echo cannot accept completion after another character was sent',()=>{
 const h=harness({terminalLine:'$ sup',forcedSuggestion:'supervisorctl status'});
 h.input('c');h.output();
 assert.equal(h.menu.classList.contains('visible'),false);
 const tab=h.key('Tab');assert.equal(tab.result,false);assert.deepEqual(h.sent,[]);
 h.setLine('$ supc');
 assert.deepEqual(h.sent,['\x15supervisorctl status']);
});

test('IME composition never lets Smart Terminal consume Space Tab Enter or arrows',()=>{
 const h=harness();
 h.textarea.fire('compositionstart',{});
 for(const key of [' ','Tab','Enter','ArrowDown']){
  const result=h.key(key);
  assert.equal(result.result,true);
  assert.equal(result.event.defaultPrevented,false);
 }
 h.output();assert.deepEqual(h.sent,[]);
 assert.equal(h.menu.classList.contains('visible'),false);
 assert.equal(h.key('Tab',{keyCode:229}).result,true);
});

test('deferred Tab is canceled by additional input and intermediate echo never inserts',()=>{
 const h=harness({terminalLine:'$ sup',forcedSuggestion:'supervisorctl status'});
 h.input('c');h.key('Tab');h.input('x');
 h.setLine('$ supc');assert.deepEqual(h.sent,[]);
 assert.equal(h.menu.classList.contains('visible'),false);
 h.setLine('$ supcx');assert.deepEqual(h.sent,[]);
});

test('completion insertion is not repeated before the synthetic echo arrives',()=>{
 const h=harness({terminalLine:'$ sup',forcedSuggestion:'supervisorctl status'});
 h.key('Tab');h.output();h.key('Tab');
 assert.deepEqual(h.sent,['ervisorctl status']);
 h.setLine('$ supervisorctl status');
 assert.equal(h.sent.length,1);
});

test('native IME text entry is explicit and uses one user-input delivery',()=>{
 const h=harness();
 const delivered=[];
 h.view.term.input=(data,user)=>delivered.push([data,user]);
 const dialog=h.openNativeInput();
 assert.ok(dialog);
 const area=dialog.children.find(e=>e.tag==='textarea');
 const actions=dialog.children.at(-1),insert=actions.children[0];
 area.value='git pull';area.fire('input',{});
 area.fire('compositionstart',{});
 assert.equal(insert.disabled,true);insert.onclick();assert.deepEqual(delivered,[]);
 area.fire('compositionend',{});h.runTimers();
 area.value='git pull';area.fire('input',{});
 insert.onclick();assert.deepEqual(delivered,[['git pull',true]]);
});

test('native IME insert rejects newlines and a reconnected target',()=>{
 const h=harness();
 const delivered=[];
 h.view.term.input=(data,user)=>delivered.push([data,user]);
 const dialog=h.openNativeInput(),area=dialog.children.find(e=>e.tag==='textarea'),insert=dialog.children.at(-1).children[0];
 area.value='git pull\n';area.fire('input',{});assert.equal(insert.disabled,true);
 insert.onclick();assert.deepEqual(delivered,[]);
 area.value='tiếng Việt';area.fire('input',{});
 h.view.ws={readyState:1,send(){}};
 insert.onclick();assert.deepEqual(delivered,[]);
});


test('remote Bash without OSC resumes completion after an empty prompt is rendered',()=>{
 const prompt='user@host:/tmp$ ';
 const h=harness({oscMarkers:false,terminalLine:prompt+'ls',forcedSuggestion:'ls -la'});
 h.input('x');h.input('\r');h.setLine(prompt);
 h.input('ls');h.setLine(prompt+'ls');
 assert.equal(h.menu.classList.contains('visible'),true);
 h.key('Tab');assert.deepEqual(h.sent,[' -la']);
});
test('Ctrl+C restores the fallback shell prompt after ambiguous queued input',()=>{
 const prompt='user@host:/tmp$ ';
 const h=harness({oscMarkers:false,terminalLine:prompt+'ls',forcedSuggestion:'ls -la'});
 h.input('x');h.input('\x03');h.setLine(prompt);
 h.input('ls');h.setLine(prompt+'ls');
 assert.equal(h.menu.classList.contains('visible'),true);
 h.key('Tab');assert.deepEqual(h.sent,[' -la']);
});

test('IME event diagnostics are opt-in, target scoped, and contain no typed text',()=>{
 const events=[],recorder={enabled:false,target:'tab1',capture(_view,stage,details){if(stage==='ime-dom')events.push(details)}};
 const h=harness({traceRecorder:recorder});
 h.textarea.value='private text';
 h.textarea.fire('input',{data:'private text',inputType:'insertText'});
 assert.equal(events.length,0);
 recorder.enabled=true;recorder.target='other';
 h.textarea.fire('input',{data:'private text',inputType:'insertText'});
 assert.equal(events.length,0);
 recorder.target='tab1';
 h.textarea.fire('input',{data:'private text',inputType:'insertText'});
 h.textarea.fire('keydown',{key:' ',keyCode:229});
 assert.equal(events.length,2);
 assert.equal(events[0].dataLength,12);assert.equal(events[0].spaceCount,1);
 assert.equal(events[1].keyKind,'space');assert.equal(events[1].legacy229,true);
 assert.ok(!JSON.stringify(events).includes('private text'));
});
