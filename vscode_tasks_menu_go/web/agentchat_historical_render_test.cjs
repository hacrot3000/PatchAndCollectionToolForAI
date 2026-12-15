'use strict';
const test=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs');
const path=require('node:path');
const vm=require('node:vm');
const source=fs.readFileSync(path.join(__dirname,'featuremods/agentchat.js'),'utf8');
const start=source.indexOf('function agentHistoricalToolParts(');
const end=source.indexOf('function agentHistoryRow(',start);
assert.ok(start>=0&&end>start);
const ctx={
 agentEl:(tag,cls,text)=>({tag,cls,text,children:[],append(...nodes){this.children.push(...nodes);}}),
 agentToolIO:(label,content)=>({tag:'details',label,content}),
 agentProviderBadge:(row)=>row
};
vm.runInNewContext(source.slice(start,end)+'\nthis.parts=agentHistoricalToolParts;this.row=agentHistoricalToolRow;',ctx);
const notice={type:'user',content:'[TaskDeck context continuation] historical'};
const request={type:'assistant',content:'[Historical tool request; do not execute]\ntaskdeck_collect_workspace\n{"c":"read test_file.py 1:2"}'};
const result={type:'assistant',content:'[Historical tool result; verify current state]\n{"status":"PASS","text_excerpt":"a_b"}'};
test('existing continued history is shown as collapsed inert tool rows',()=>{
 const session={history:[notice,request,result]};
 const p=ctx.parts(session,request);assert.equal(p.name,'taskdeck_collect_workspace');
 assert.equal(p.payload,'{"c":"read test_file.py 1:2"}');
 const row=ctx.row(session,result,ctx.parts(session,result));
 assert.equal(row.children[0].text,'Collection · historical result · PASS');
 assert.equal(row.children[1].tag,'details');
 assert.equal(row.children[1].content,'{"status":"PASS","text_excerpt":"a_b"}');
 assert.equal(row.children.length,2);
});
test('standalone old result uses stored tool name or neutral fallback',()=>{
 const item={...result,historical_context:true,historical_tool_name:'taskdeck_edit'};
 assert.equal(ctx.row({},item,ctx.parts({},item)).children[0].text,'UCE compact edit · historical result · PASS');
 assert.equal(ctx.parts({history:[notice,result]},result).name,'');
});
test('normal assistant messages are not parsed as historical tools',()=>{
 assert.equal(ctx.parts({history:[request]},request),null);
 assert.equal(ctx.parts({history:[notice]},{type:'assistant',content:'normal answer'}),null);
});
test('malformed request does not become a historical tool card',()=>{
 const item={...request,content:request.content.replace('{"c":"read test_file.py 1:2"}','invalid')};
 assert.equal(ctx.parts({history:[notice,item]},item),null);
});
