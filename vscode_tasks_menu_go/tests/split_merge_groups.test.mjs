import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import vm from 'node:vm';

const source=readFileSync(new URL('../web/featuremods/split.js',import.meta.url),'utf8');
const section=(first,last)=>{
 const a=source.indexOf(first),b=source.indexOf(last,a+first.length);
 assert.ok(a>=0&&b>a,'missing split-tree declaration');
 return source.slice(a,b);
};
const pure=section('function clampRatio(','const splitTabPalette=');
const targetHelper=section('function mergeTargetsFor(','function chooseMergeTarget(');
function fixture(ids=['1','2','3','4','5']){
 const entries=ids.map(id=>[id,{meta:{id,label:id,status:'ready'}}]);
 const code=[
  'const splitSupported=true;let roots=[];',
  'const app={views:new Map('+JSON.stringify(entries)+'),active:"1"};',
  pure,
  'function viewsInTabOrder(){return [...app.views.values()];}',
  targetHelper,
  'globalThis.model={merge:(s,t,o="vertical")=>mergeSplitGroups(s,t,o),tree:()=>JSON.parse(JSON.stringify(roots)),leaves:()=>JSON.parse(JSON.stringify(roots.map(root=>leafIDs(root,[])))),groups:()=>JSON.parse(JSON.stringify(getGroups())),restore:groups=>{roots=[];return groups.map(applyOperation);},candidates:id=>JSON.parse(JSON.stringify(mergeTargetsFor(id).map(v=>v.meta.id)))};'
 ].join('\n');
 const context=vm.createContext({});
 vm.runInContext(code,context,{filename:'split-tree-logic.js'});
 return context.model;
}
function assertGroup(model,expected){
 const groups=model.leaves();
 assert.equal(groups.length,1,'must have one root');
 assert.deepEqual([...groups[0]].sort(),[...expected].sort());
 assert.equal(new Set(groups[0]).size,expected.length,'duplicate terminal leaf');
}
test('merge 3 into 1 after 1 was merged with 2 (reported failure)',()=>{
 const m=fixture();
 assert.equal(m.merge('1','2','vertical'),true);
 assert.equal(m.merge('3','1','horizontal'),true);
 assertGroup(m,['1','2','3']);
 const root=m.tree()[0];
 assert.equal(root.orientation,'horizontal');
 assert.equal(root.first.type,'split');
});
test('reverse merge direction preserves 1 and 2',()=>{
 const m=fixture();m.merge('1','2','vertical');m.merge('1','3','horizontal');
 assertGroup(m,['1','2','3']);
});
test('merging two groups retains both complete nested trees',()=>{
 const m=fixture();
 m.merge('1','2','vertical');m.merge('3','4','horizontal');m.merge('2','4','vertical');
 assertGroup(m,['1','2','3','4']);
 assert.equal(m.tree()[0].first.type,'split');
 assert.equal(m.tree()[0].second.type,'split');
});
test('same-group merge is a no-op; merge-target menus exclude current group',()=>{
 const m=fixture(['1','2','3']);
 m.merge('1','2');
 const before=m.tree();
 assert.equal(m.merge('2','1'),false);
 assert.deepEqual(m.tree(),before);
 assert.deepEqual([...m.candidates('1')],['3']);
 m.merge('3','1');
 assert.deepEqual([...m.candidates('1')],[]);
 assert.deepEqual([...m.candidates('2')],[]);
});
test('five terminals survive save and restore of nested layout',()=>{
 const m=fixture();
 m.merge('1','2','vertical');
 m.merge('3','1','horizontal');
 m.merge('4','2','vertical');
 m.merge('5','4','horizontal');
 assertGroup(m,['1','2','3','4','5']);
 const tree=m.tree(),saved=m.groups();
 assert.equal(saved.length,4);
 assert.ok(m.restore(saved).every(Boolean));
 assertGroup(m,['1','2','3','4','5']);
 assert.deepEqual(m.tree(),tree);
});
test('merge no longer detaches a target; Move remains leaf-specific',()=>{
 const body=section('function mergeWith(view,orientation){','function bindFocusTracking(view)');
 assert.match(body,/mergeSplitGroups\(view\.meta\.id,target\.meta\.id,orientation\)/);
 assert.doesNotMatch(body,/detachTerminal|splitLeaf/);
 assert.match(source,/const extracted=extractLeaf\(sourceRoot,sourceID\)/);
});

function splitLaunchFixture(meta,{denySSH=false,failSSH=false,closeSource=false}={}){
 const view={meta:{id:'source',...meta}};
 const unrelated={meta:{id:'unrelated',kind:'terminal',target_type:'ssh',target_profile_id:'other-server'}};
 const views=new Map([['source',view],['unrelated',unrelated]]);
 const calls=[],splits=[];
 const app={
  views,active:'unrelated',sharedMode:denySSH,hasPermission:()=>!denySSH,
  async jsonFetch(path,options){
   calls.push([path,JSON.parse(options.body)]);
   if(failSSH)throw new Error('profile unavailable');
   views.set('concurrent',{meta:{id:'concurrent'}});
   if(closeSource)views.delete('source');
   return {id:'new-ssh',kind:'terminal',target_type:'ssh',target_profile_id:meta.target_profile_id};
  },
  materializeSession(meta){const result={meta};views.set(meta.id,result);return result;},
  async startTerminal(){
   calls.push(['local']);
   views.set('concurrent',{meta:{id:'concurrent'}});
   const result={meta:{id:'new-local',kind:'terminal',target_type:'local'}};
   views.set(result.meta.id,result);return result;
  },
  activateView(){},
 };
 const ctx=vm.createContext({app,splitSupported:true,splitLeaf:(...args)=>splits.push(args),saveState(){},setTimeout(){},syncForActive(){}});
 vm.runInContext(section('async function openSplitSession(view)','function viewsInTabOrder()')+'\nglobalThis.launch=splitFrom;',ctx);
 return {run:(orientation)=>ctx.launch(view,orientation),calls,splits};
}
test('split SSH uses clicked profile, not active tab, for both orientations',async()=>{
 for(const orientation of ['vertical','horizontal']){
  const f=splitLaunchFixture({kind:'terminal',target_type:'ssh',target_profile_id:'server-A'});
  await f.run(orientation);
  assert.deepEqual(f.calls,[['/api/sessions',{kind:'terminal',ssh_profile_id:'server-A'}]]);
  assert.deepEqual(f.splits,[['source','new-ssh',orientation,0.5]]);
 }
});
test('split local terminal stays local and uses exact returned session ID',async()=>{
 const f=splitLaunchFixture({kind:'terminal',target_type:'local'});
 await f.run('horizontal');
 assert.deepEqual(f.calls,[['local']]);
 assert.deepEqual(f.splits,[['source','new-local','horizontal',0.5]]);
});
test('missing or unavailable SSH profile never silently falls back to local',async()=>{
 const missing=splitLaunchFixture({kind:'terminal',target_type:'ssh'});
 await assert.rejects(missing.run('vertical'),/profile is unavailable/);
 assert.deepEqual(missing.calls,[]);
 const denied=splitLaunchFixture({kind:'terminal',target_type:'ssh',target_profile_id:'server-A'},{denySSH:true});
 await assert.rejects(denied.run('vertical'),/permission/);
 assert.deepEqual(denied.calls,[]);
 const unavailable=splitLaunchFixture({kind:'terminal',target_type:'ssh',target_profile_id:'server-A'},{failSSH:true});
 await assert.rejects(unavailable.run('horizontal'),/profile unavailable/);
 assert.equal(unavailable.calls.length,1);
 assert.deepEqual(unavailable.splits,[]);
});
test('closing source during SSH creation leaves the new tab outside the split tree',async()=>{
 const f=splitLaunchFixture({kind:'terminal',target_type:'ssh',target_profile_id:'server-A'},{closeSource:true});
 await f.run('vertical');
 assert.deepEqual(f.splits,[]);
});
