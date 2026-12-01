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
  _compositionHelper:{keydown:()=>true},coreService:{decPrivateModes:{},triggerDataEvent:value=>sent.push(value)},
  updateCursorStyle(){},_showCursor(){},cancel(){},focus(){},_isThirdLevelShift(){return false}};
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
