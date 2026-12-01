// Exercise real source methods with a controllable async xterm write queue.
const test=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs');
const path=require('node:path');
const read=p=>fs.readFileSync(path.join(__dirname,p),'utf8');
const ui=read('internal/server/ui.go'),server=read('internal/server/server.go'),vendor=read('web/vendor/xterm.js');
const start=ui.indexOf('function writeOutput('),end=ui.indexOf('function showLeaseLost(',start);
const build=new Function('window','CustomEvent','WebSocket','browserLeaseLost',ui.slice(start,end)+';return {writeOutput,routeTerminalProtocolData}');
function fixture(){
 const writes=[],sent=[],events=[];
 const core={taskdeckDataIsUserInput:false};
 const view={term:{_core:{coreService:core},write(data,done){writes.push({data,done})}},canControl:true,tabReadOnly:false,ws:{readyState:1,send:data=>sent.push(data)}};
 const api=build({dispatchEvent:event=>events.push(event)},class{constructor(type,opts){this.type=type;this.detail=opts.detail}},{OPEN:1},false);
 return {view,core,writes,sent,events,...api};
}
test('historical query responses never reach live PTY or Broadcast; user input remains native',()=>{
 const h=fixture();
 h.writeOutput(h.view,'\x1b[6n\x1b[>c\x1b]11;?\x07',{replay:true});
 assert.equal(h.routeTerminalProtocolData(h.view,'\x1b[2;1R'),true);
 assert.equal(h.view.smartTerminalInputIntercepted,true);
 assert.deepEqual(h.sent,[]);
 h.core.taskdeckDataIsUserInput=true;
 assert.equal(h.routeTerminalProtocolData(h.view,'git pull'),false);
 h.core.taskdeckDataIsUserInput=false;
 h.writes[0].done();
 h.writeOutput(h.view,'\x1b[6n');
 assert.equal(h.routeTerminalProtocolData(h.view,'\x1b[2;1R'),true);
 assert.deepEqual(h.sent,['\x1b[2;1R']);
 h.view.tabReadOnly=true;
 h.routeTerminalProtocolData(h.view,'\x1b[>0;276;0c');
 assert.equal(h.sent.length,1);
});
test('replay remains guarded until every queued historical write finishes',()=>{
 const h=fixture();
 h.writeOutput(h.view,'old history',{replay:true});
 h.writeOutput(h.view,new Uint8Array([1,2]),{replay:true});
 h.writes[0].done();h.routeTerminalProtocolData(h.view,'reply');assert.deepEqual(h.sent,[]);
 h.writes[1].done();h.routeTerminalProtocolData(h.view,'reply');assert.deepEqual(h.sent,['reply']);
});
test('core event origin is synchronous and restored even after a listener throws',()=>{
 const i=vendor.indexOf('triggerDataEvent(e,t=!1){'),j=vendor.indexOf('triggerBinaryEvent(e){',i);
 const method=new Function('return ({'+vendor.slice(i,j)+'}).triggerDataEvent')();
 const origins=[];
 const core={_optionsService:{rawOptions:{}},_bufferService:{buffer:{}},_onUserInput:{fire(){}},_logService:{debug(){},trace(){}},
 _onData:{fire(){origins.push(core.taskdeckDataIsUserInput);if(origins.length===2)throw Error('listener');}}};
 method.call(core,'reply');try{method.call(core,'user',true)}catch{}
 assert.deepEqual(origins,[false,true]);assert.equal(core.taskdeckDataIsUserInput,undefined);
});
test('both websocket handlers use opt-in replay marker, core routes before Smart Terminal',()=>{
 assert.equal(server.split('writeTerminalWebSocketBacklog(ctx, conn, r, backlog)').length-1,2);
 assert.ok(server.includes('r.URL.Query().Get("terminal_replay") == "1"'));
 assert.ok(ui.includes("if(data==='taskdeck:terminal-backlog-v1'){nextIsReplay=true;return;}"));
 assert.ok(ui.indexOf('if(routeTerminalProtocolData(view,data))return;')<ui.indexOf('if(globalThis.TaskDeckSmartTerminal?.onInput'));
});
