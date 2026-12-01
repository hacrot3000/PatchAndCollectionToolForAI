// Test the actual vendored method bodies without a browser or package downloads.
const test=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs');
const path=require('node:path');
const source=fs.readFileSync(path.join(__dirname,'web/vendor/xterm.js'),'utf8');
function methods(){
 const start=source.indexOf('_keyDown(e){');
 const end=source.indexOf('resize(e,t){',start);
 assert.ok(start>=0&&end>start,'vendored method layout changed; re-review backport');
 return new Function('D','E','return ({'+source.slice(start,end).replace(/}\s*(?=_isThirdLevelShift\(|_keyUp\(|_keyPress\(|_inputEvent\()/g,'},')+'})')(
  {evaluateKeyboardEvent:()=>({})},{C0:{ETX:'\x03',CR:'\r'}});
}
function terminal(){
 const sent=[];
 const term={...methods(),browser:{isMac:true},options:{macOptionIsMeta:false},optionsService:{rawOptions:{screenReaderMode:false}},
  _compositionHelper:{keydown:()=>true,cancelPendingTextareaChanges(){}},coreService:{decPrivateModes:{},triggerDataEvent:value=>sent.push(value)},
  updateCursorStyle(){},_showCursor(){},cancel(){},focus(){},_onKey:{fire(){}},_isThirdLevelShift(){return false}};
 return {term,sent};
}
test('upstream #6200: modifier-only keydown cannot drop an early IME commit',()=>{
 for(const keyCode of [16,17,18]){
  const {term,sent}=terminal();
  term._keyDown({keyCode,key:'Shift'});
  term._inputEvent({data:' ',inputType:'insertText',composed:true});
  assert.deepEqual(sent,[' ']);
 }
});
test('ordinary nonmodifier keydown retains upstream deduplication gate',()=>{
 const {term,sent}=terminal();
 term._keyDown({keyCode:65,key:'a'});
 term._inputEvent({data:'a',inputType:'insertText',composed:true});
 assert.deepEqual(sent,[]);
 term._keyUp({keyCode:65});
 term._inputEvent({data:'b',inputType:'insertText',composed:true});
 assert.deepEqual(sent,['b']);
});

function directCommitHarness(mac=true){
 const tasks=[],sent=[];
 const start=source.indexOf('let l=class{get isComposing()');
 const end=source.indexOf(';t.CompositionHelper=l',start);
 assert.ok(start>=0&&end>start,'CompositionHelper vendor layout changed');
 const Helper=new Function('setTimeout','a','return '+source.slice(start,end).replace(/^let l=/,''))
  (fn=>tasks.push(fn),{C0:{DEL:'\x7f'}});
 const textarea={value:''};
 const coreService={decPrivateModes:{},triggerDataEvent:value=>sent.push(value)};
 const helper=new Helper(textarea,{classList:{add(){},remove(){}}},{},{},coreService,{});
 const term={...methods(),browser:{isMac:mac},options:{macOptionIsMeta:false},optionsService:{rawOptions:{screenReaderMode:false}},
  _compositionHelper:helper,coreService,updateCursorStyle(){},_showCursor(){},cancel(){},focus(){},_isThirdLevelShift(){return false}};
 return {term,helper,textarea,sent,
  input(data){textarea.value+=data;term._inputEvent({data,inputType:'insertText',composed:true});},
  down(key){term._keyDown({key,keyCode:229});},
  up(key){term._keyUp({key,keyCode:key.toUpperCase().charCodeAt(0)});},
  flush(){while(tasks.length)tasks.shift()();}
 };
}
test('macOS direct IME rollover: input before keydown, no duplicate or lost spaces',()=>{
 for(const shape of ['tight','keyup-first','timer-first','slow']){
  const h=directCommitHarness();
  for(const ch of 'git pull'){
   h.input(ch);h.down(ch);
   if(shape==='keyup-first'||shape==='slow')h.up(ch);
   if(shape==='timer-first'||shape==='slow')h.flush();
  }
  h.flush();
  assert.deepEqual(h.sent.join(''),'git pull',shape);
 }
});
test('macOS direct IME keydown before input cancels only already delivered fallback',()=>{
 const h=directCommitHarness();
 h.down('a');h.input('a');h.flush();
 assert.deepEqual(h.sent,['a']);
 // No input event: retain the legacy textarea fallback.
 h.down('b');h.textarea.value+='b';h.flush();
 assert.deepEqual(h.sent,['a','b']);
});
test('macOS active composition preserves original gate and deferred composition handling',()=>{
 const h=directCommitHarness();
 h.helper.compositionstart();
 h.down('a');h.input('a');h.flush();
 assert.deepEqual(h.sent,[]);
 h.helper.compositionend();h.flush();
 assert.deepEqual(h.sent,['a']);
});
test('non-Mac 229 path retains legacy gate and fallback',()=>{
 const h=directCommitHarness(false);
 h.down('a');h.input('a');h.flush();
 assert.deepEqual(h.sent,['a']);
});

test('macOS space delivered only by insertText after keydown is not lost',()=>{
 const {term,sent}=terminal();
 term._keyDown({key:' ',keyCode:32});
 term._inputEvent({data:' ',inputType:'insertText',composed:true});
 assert.deepEqual(sent,[' ']);
});
test('macOS ordinary space keypress plus input is still exactly once',()=>{
 const {term,sent}=terminal();
 term._keyDown({key:' ',keyCode:32});
 term._keyPress({key:' ',keyCode:32,charCode:32});
 term._inputEvent({data:' ',inputType:'insertText',composed:true});
 assert.deepEqual(sent,[' ']);
});
test('macOS modified space retains native keydown gate',()=>{
 for(const modifier of ['ctrlKey','altKey','metaKey','shiftKey']){
  const {term,sent}=terminal();
  term._keyDown({key:' ',keyCode:32,[modifier]:true});
  term._inputEvent({data:' ',inputType:'insertText',composed:true});
  assert.deepEqual(sent,[]);
 }
});

test('macOS native space commit ignores previous printable keydown and stale keypress flag',()=>{
 const {term,sent}=terminal();
 term._keyDown({key:'t',keyCode:84});
 term._keyPress({key:'t',keyCode:84,charCode:116});
 // Some IMEs send input before the space's own keydown/keyup.
 term._inputEvent({data:' ',inputType:'insertText',composed:true,isComposing:false});
 assert.deepEqual(sent,['t',' ']);
 term._keyDown({key:' ',keyCode:32});
 term._keyPress({key:' ',keyCode:32,charCode:32});
 assert.deepEqual(sent,['t',' '],'keypress must not duplicate the native space');
 term._keyUp({key:' ',keyCode:32});
});
test('macOS repeated native Space commits are not deduped by character value',()=>{
 const {term,sent}=terminal();
 for(let i=0;i<2;i++){
  term._keyDown({key:' ',keyCode:32});
  term._keyPress({key:' ',keyCode:32,charCode:32});
  term._inputEvent({data:' ',inputType:'insertText',composed:true});
 }
 assert.deepEqual(sent,[' ',' ']);
});
test('macOS 229 Space direct input is committed once even after an earlier keypress',()=>{
 const h=directCommitHarness();
 h.term._keyPressHandled=true;h.term._keyDownSeen=true;
 h.input(' ');h.down(' ');h.flush();
 assert.deepEqual(h.sent,[' ']);
});

test('macOS screen reader retains original space keypress delivery',()=>{
 const {term,sent}=terminal();
 term.optionsService.rawOptions.screenReaderMode=true;
 term._keyDown({key:' ',keyCode:32});
 term._keyPress({key:' ',keyCode:32,charCode:32});
 term._inputEvent({data:' ',inputType:'insertText',composed:true});
 assert.deepEqual(sent,[' ']);
});
