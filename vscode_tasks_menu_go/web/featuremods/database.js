const app=globalThis.TaskMenuApp;
if(!app)throw new Error('TaskMenuApp unavailable for Database workspace');

const dbViews=new Map();
let profilesByID=new Map();
const cmFactory=globalThis.cm6?.load?.()||null;
const QUERY_SCHEMA_CONCURRENCY=4;
const SQL_SCRIPT_EDIT_LIMIT=2<<20;
const QUERY_ARCHIVE_STORAGE_VERSION=1;
const QUERY_HISTORY_LIMIT=200;
const QUERY_SNIPPET_LIMIT=100;
const QUERY_ARCHIVE_TEXT_LIMIT=64<<10;


function databaseArchiveScope(view){
  const root=view?.workbenchRoot||view||{};
  const workspace=String(app.taskData?.workspace||'workspace').trim()||'workspace';
  const profileID=String(root.meta?.profile_id||root.profile?.id||'profile').trim()||'profile';
  return workspace+'\u0000'+profileID;
}

function queryArchiveStorageKey(view,kind){
  return 'taskdeck:db:'+kind+':v'+QUERY_ARCHIVE_STORAGE_VERSION+':'+databaseArchiveScope(view);
}

function boundedQueryArchiveText(value,limit=QUERY_ARCHIVE_TEXT_LIMIT){
  const text=String(value??'');
  return text.length>limit?text.slice(0,limit):text;
}

function readQueryArchive(view,kind,limit){
  try{
    const raw=JSON.parse(localStorage.getItem(queryArchiveStorageKey(view,kind))||'null');
    if(!raw||raw.version!==QUERY_ARCHIVE_STORAGE_VERSION||!Array.isArray(raw.items))return [];
    return raw.items.filter(item=>item&&typeof item==='object').slice(0,limit);
  }catch{return [];}
}

function writeQueryArchive(view,kind,items,limit){
  const key=queryArchiveStorageKey(view,kind);
  const clean=(Array.isArray(items)?items:[]).slice(0,limit);
  try{
    if(!clean.length){localStorage.removeItem(key);return;}
    localStorage.setItem(key,JSON.stringify({version:QUERY_ARCHIVE_STORAGE_VERSION,items:clean}));
  }catch(error){console.warn('Cannot persist database '+kind,error);}
}

function queryHistory(view){return readQueryArchive(view,'query-history',QUERY_HISTORY_LIMIT);}
function querySnippets(view){return readQueryArchive(view,'query-snippets',QUERY_SNIPPET_LIMIT);}

function newQueryArchiveID(prefix){
  return globalThis.crypto?.randomUUID?.()||(prefix+'-'+Date.now().toString(36)+'-'+Math.random().toString(36).slice(2,10));
}

function recordQueryHistory(view,{statement,durationMS=0,status='success',error=''}={}){
  statement=boundedQueryArchiveText(statement).trim();
  if(!statement)return;
  const root=view?.workbenchRoot||view||{};
  const entry={
    id:newQueryArchiveID('history'),
    ts:Date.now(),
    statement,
    catalog:String(view?.catalog?.value||root?.catalog?.value||''),
    adapter_kind:String(root?.meta?.adapter_kind||view?.meta?.adapter_kind||''),
    duration_ms:Math.max(0,Math.round(Number(durationMS)||0)),
    status:['success','failed','canceled'].includes(status)?status:'failed',
    error:boundedQueryArchiveText(error,2000)
  };
  const items=queryHistory(view);
  items.unshift(entry);
  writeQueryArchive(view,'query-history',items,QUERY_HISTORY_LIMIT);
  return entry;
}

function saveQuerySnippet(view,name,statement){
  name=String(name||'').trim();
  statement=boundedQueryArchiveText(statement).trim();
  if(!name)throw new Error('Snippet name is required');
  if(name.length>160)throw new Error('Snippet name exceeds 160 characters');
  if(!statement)throw new Error('Snippet query is empty');
  const items=querySnippets(view);
  const existing=items.find(item=>String(item?.name||'').toLocaleLowerCase()===name.toLocaleLowerCase());
  const now=Date.now();
  if(existing){
    existing.name=name;existing.statement=statement;existing.updated_at=now;
    existing.catalog=String(view?.catalog?.value||'');
    writeQueryArchive(view,'query-snippets',items,QUERY_SNIPPET_LIMIT);
    return existing;
  }
  const item={id:newQueryArchiveID('snippet'),name,statement,catalog:String(view?.catalog?.value||''),created_at:now,updated_at:now};
  items.unshift(item);writeQueryArchive(view,'query-snippets',items,QUERY_SNIPPET_LIMIT);return item;
}

function deleteQuerySnippet(view,id){
  const items=querySnippets(view).filter(item=>String(item?.id||'')!==String(id||''));
  writeQueryArchive(view,'query-snippets',items,QUERY_SNIPPET_LIMIT);
}

function clearQueryHistory(view){
  writeQueryArchive(view,'query-history',[],QUERY_HISTORY_LIMIT);
}


function queryArchiveWhen(ts){
  const date=new Date(Number(ts)||0);
  if(Number.isNaN(date.getTime()))return '';
  try{return new Intl.DateTimeFormat(undefined,{year:'numeric',month:'2-digit',day:'2-digit',hour:'2-digit',minute:'2-digit',second:'2-digit'}).format(date);}
  catch{return date.toLocaleString();}
}

async function copyDatabaseQueryText(text){
  text=String(text??'');
  if(navigator.clipboard?.writeText){await navigator.clipboard.writeText(text);return;}
  const area=document.createElement('textarea');area.value=text;area.style.position='fixed';area.style.left='-9999px';document.body.append(area);area.select();
  try{if(!document.execCommand('copy'))throw new Error('Copy failed');}finally{area.remove();}
}

function loadArchivedQuery(view,text,{newTab=false,label=''}={}){
  text=String(text||'');
  if(newTab){
    const ctx=globalThis.TaskMenuDatabaseWorkbench?.openQueryText?.(view,text,{label});
    if(ctx)return ctx;
  }
  const target=globalThis.TaskMenuDatabaseWorkbench?.queryTargetForOpen?.(view)||view;
  setQueryEditorText(target,text,{focus:true});
  return target;
}

function queryArchiveItemButton(label,action){
  const button=document.createElement('button');button.type='button';button.textContent=label;
  button.onclick=event=>{event.preventDefault();Promise.resolve(action()).catch(app.showError);};
  return button;
}

function renderQueryArchiveStatement(item){
  const pre=document.createElement('div');pre.className='db-query-library-statement';
  pre.textContent=String(item?.statement||'');return pre;
}

function openQueryLibrary(view){
  const dialog=createDBDialog('Query History & Saved Snippets');
  dialog.card.style.width='min(920px,96vw)';
  const root=document.createElement('div');root.className='db-query-library';

  const historySection=document.createElement('section');historySection.className='db-query-library-section';
  const historyHead=document.createElement('div');historyHead.className='db-query-library-section-head';
  const historyTitle=document.createElement('strong');historyTitle.textContent='Query History';
  const clear=document.createElement('button');clear.type='button';clear.textContent='Clear history';
  historyHead.append(historyTitle,clear);
  const historyList=document.createElement('div');historyList.className='db-query-library-list';
  historySection.append(historyHead,historyList);

  const snippetsSection=document.createElement('section');snippetsSection.className='db-query-library-section';
  const snippetsHead=document.createElement('div');snippetsHead.className='db-query-library-section-head';
  const snippetsTitle=document.createElement('strong');snippetsTitle.textContent='Saved Snippets';
  const saveCurrent=document.createElement('button');saveCurrent.type='button';saveCurrent.textContent='Save current query';
  snippetsHead.append(snippetsTitle,saveCurrent);
  const snippetsList=document.createElement('div');snippetsList.className='db-query-library-list';
  snippetsSection.append(snippetsHead,snippetsList);
  root.append(historySection,snippetsSection);dialog.body.append(root);

  const renderHistory=()=>{
    historyList.replaceChildren();
    const items=queryHistory(view);
    if(!items.length){
      const empty=document.createElement('div');empty.className='db-query-library-empty';empty.textContent='No query history yet.';historyList.append(empty);return;
    }
    for(const item of items){
      const card=document.createElement('div');card.className='db-query-library-item';
      const meta=document.createElement('div');meta.className='db-query-library-meta';
      const status=document.createElement('span');status.className='db-query-library-status';status.textContent=String(item.status||'');
      const when=document.createElement('span');when.textContent=queryArchiveWhen(item.ts);
      const duration=document.createElement('span');duration.textContent=Math.max(0,Number(item.duration_ms)||0)+' ms';
      const catalog=document.createElement('span');catalog.textContent=item.catalog?('DB: '+item.catalog):'';
      meta.append(status,when,duration);if(item.catalog)meta.append(catalog);
      const statement=renderQueryArchiveStatement(item);
      const actions=document.createElement('div');actions.className='db-query-library-actions';
      actions.append(
        queryArchiveItemButton('Open',()=>{loadArchivedQuery(view,item.statement);dialog.remove();}),
        queryArchiveItemButton('New Query',()=>{loadArchivedQuery(view,item.statement,{newTab:true,label:'History'});dialog.remove();}),
        queryArchiveItemButton('Copy',()=>copyDatabaseQueryText(item.statement))
      );
      if(item.error){
        const error=document.createElement('div');error.className='db-query-result-error';error.textContent=String(item.error);
        card.append(meta,statement,error,actions);
      }else card.append(meta,statement,actions);
      historyList.append(card);
    }
  };

  const saveSnippetFromCurrent=()=>{
    const statement=queryEditorExecutionText(view).trim();
    if(!statement)throw new Error('Enter or select a query before saving a snippet');
    const answer=prompt('Snippet name:','');
    if(answer===null)return false;
    saveQuerySnippet(view,answer,statement);renderSnippets();return true;
  };

  const renderSnippets=()=>{
    snippetsList.replaceChildren();
    const items=querySnippets(view);
    if(!items.length){
      const empty=document.createElement('div');empty.className='db-query-library-empty';empty.textContent='No saved snippets yet.';snippetsList.append(empty);return;
    }
    for(const item of items){
      const card=document.createElement('div');card.className='db-query-library-item';
      const meta=document.createElement('div');meta.className='db-query-library-meta';
      const name=document.createElement('span');name.className='db-query-library-name';name.textContent=String(item.name||'Snippet');
      const when=document.createElement('span');when.textContent='Updated '+queryArchiveWhen(item.updated_at||item.created_at);
      meta.append(name,when);
      const statement=renderQueryArchiveStatement(item);
      const actions=document.createElement('div');actions.className='db-query-library-actions';
      actions.append(
        queryArchiveItemButton('Open',()=>{loadArchivedQuery(view,item.statement);dialog.remove();}),
        queryArchiveItemButton('New Query',()=>{loadArchivedQuery(view,item.statement,{newTab:true,label:item.name||'Snippet'});dialog.remove();}),
        queryArchiveItemButton('Copy',()=>copyDatabaseQueryText(item.statement)),
        queryArchiveItemButton('Delete',()=>{
          if(!confirm('Delete saved snippet "'+String(item.name||'Snippet')+'"?'))return;
          deleteQuerySnippet(view,item.id);renderSnippets();
        })
      );
      card.append(meta,statement,actions);snippetsList.append(card);
    }
  };

  clear.onclick=()=>{
    if(!queryHistory(view).length)return;
    if(!confirm('Clear all query history for this database profile?'))return;
    clearQueryHistory(view);renderHistory();
  };
  saveCurrent.onclick=()=>{try{saveSnippetFromCurrent();}catch(error){app.showError(error);}};
  renderHistory();renderSnippets();
  const close=document.createElement('button');close.type='button';close.textContent='Close';close.onclick=dialog.remove;dialog.actions.append(close);
  return dialog;
}

function saveCurrentQuerySnippet(view){
  const statement=queryEditorExecutionText(view).trim();
  if(!statement)throw new Error('Enter or select a query before saving a snippet');
  const answer=prompt('Snippet name:','');
  if(answer===null)return null;
  return saveQuerySnippet(view,answer,statement);
}

function databaseSupports(view,name){
  return Boolean(globalThis.TaskMenuDatabaseWorkbench?.supports?.(view,name));
}

const style=document.createElement('style');
style.textContent=`
.db-tab{border-radius:6px 6px 0 0;border-bottom:0;margin-left:4px}
.db-tab.active{background:#343b48}
.db-tab .close{margin-left:8px}
.db-pane{position:absolute;inset:0;display:flex;flex-direction:column;background:#0d1015}
.db-pane.hidden{display:none}
.db-pane-head{height:42px;display:flex;align-items:center;gap:8px;padding:6px 10px;border-bottom:1px solid #30343b}
.db-pane-title{font-weight:600;flex:1;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.db-pane-meta{font-size:11px;opacity:.55;white-space:nowrap}
.db-pane-body{flex:1;min-height:0;display:grid;grid-template-columns:minmax(210px,280px) minmax(0,1fr)}
.db-browser{min-width:0;min-height:0;overflow:hidden;border-right:1px solid #30343b;display:flex;flex-direction:column}
.db-browser-head{display:flex;gap:5px;padding:7px;border-bottom:1px solid #30343b}
.db-browser-head select{min-width:0;flex:1}
.db-browser-objects{flex:1;min-height:0;overflow:auto;padding:5px}
.db-object{display:block;width:100%;text-align:left;padding:6px 7px;margin:1px 0;background:transparent;border-color:transparent}
.db-object:hover,.db-object.selected{background:#222934}
.db-object-kind{font-size:9px;opacity:.5;text-transform:uppercase;margin-right:5px}
.db-object-name{font-size:12px}
.db-object-detail{max-height:35%;overflow:auto;border-top:1px solid #30343b;padding:8px;font-size:11px;white-space:normal}
.db-object-detail-head{display:flex;align-items:center;gap:6px;margin-bottom:3px}
.db-object-detail-name{font-weight:700;font-size:12px;min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.db-object-detail-kind{font-size:9px;opacity:.55;text-transform:uppercase;flex:0 0 auto}
.db-object-detail-meta{font-size:10px;opacity:.6;margin-bottom:8px;overflow-wrap:anywhere}
.db-object-detail-section{margin-top:8px}
.db-object-detail-section-title{font-size:9px;font-weight:700;opacity:.55;text-transform:uppercase;letter-spacing:.04em;margin-bottom:3px}
.db-object-detail-line{padding:3px 0;border-top:1px solid rgba(128,128,128,.14);overflow-wrap:anywhere}
.db-object-detail-line:first-of-type{border-top:0}
.db-object-detail-primary{font-weight:700}
.db-object-detail-muted{opacity:.62}
.db-object-detail-sql{margin:3px 0 0;padding:6px;border:1px solid #30343b;border-radius:4px;white-space:pre-wrap;overflow-wrap:anywhere;font:10px ui-monospace,monospace}
.db-query{min-width:0;display:flex;flex-direction:column;background:#090c10}
.db-query-tools{display:flex;align-items:center;gap:6px;padding:7px;border-bottom:1px solid #30343b;background:#11151b}
.db-query-tools{flex-wrap:wrap}
.db-query-tools .db-run{background:#244c70;border-color:#3f79a8}
.db-transaction-state{font-size:9px;font-weight:800;letter-spacing:.04em;opacity:.55;border:1px solid #39414d;border-radius:999px;padding:3px 6px;white-space:nowrap}
.db-transaction-state.active{opacity:1;color:#f1c46e;border-color:#8a692d;background:#2a2110}
.db-auto-commit{display:inline-flex!important;align-items:center;gap:4px;white-space:nowrap}
.db-auto-commit[hidden]{display:none!important}
.db-auto-commit input{width:auto!important;margin:0;padding:0}
.db-query-tools label{font-size:10px;opacity:.65}
.db-query-tools input{width:72px;background:#0d1117;color:inherit;border:1px solid #3b414d;border-radius:5px;padding:6px}
.db-explain-wrap{padding:8px;overflow:auto}.db-explain-head{display:flex;gap:8px;align-items:center;margin-bottom:7px;font-size:10px;opacity:.7}.db-explain-tree,.db-explain-tree ul{list-style:none;margin:0;padding-left:16px}.db-explain-tree{padding-left:0}.db-explain-node{position:relative;margin:3px 0;padding:5px 7px;border:1px solid #303843;border-radius:6px;background:#10151c}.db-explain-node::before{content:'';position:absolute;left:-10px;top:13px;width:8px;border-top:1px solid #46505d}.db-explain-tree>li>.db-explain-node::before{display:none}.db-explain-label{font:11px ui-monospace,monospace;font-weight:700}.db-explain-meta{font:9px/1.35 ui-monospace,monospace;opacity:.65;margin-top:2px;white-space:pre-wrap;overflow-wrap:anywhere}.db-explain-raw{margin-top:8px}.db-explain-raw pre{max-height:220px;overflow:auto;white-space:pre-wrap;font:10px/1.4 ui-monospace,monospace;background:#0b0f14;border:1px solid #303843;border-radius:6px;padding:7px}html[data-taskmenu-theme="light"] .db-explain-node{background:#f8fafc;border-color:#d0d7de}html[data-taskmenu-theme="light"] .db-explain-raw pre{background:#f6f8fa;border-color:#d0d7de}
.db-query-library{display:flex;flex-direction:column;gap:12px}
.db-query-library-section{display:flex;flex-direction:column;gap:7px}
.db-query-library-section-head{display:flex;align-items:center;gap:8px}
.db-query-library-section-head strong{flex:1}
.db-query-library-list{display:flex;flex-direction:column;gap:6px}
.db-query-library-empty{padding:12px;border:1px dashed #39414d;border-radius:6px;font-size:11px;opacity:.6}
.db-query-library-item{border:1px solid #303843;border-radius:7px;padding:8px;background:#10151c}
.db-query-library-meta{display:flex;gap:8px;align-items:center;font-size:10px;opacity:.7;margin-bottom:5px}
.db-query-library-name{font-weight:700;opacity:1}
.db-query-library-status{font-weight:800;text-transform:uppercase}
.db-query-library-statement{font:11px/1.4 ui-monospace,monospace;white-space:pre-wrap;overflow-wrap:anywhere;max-height:120px;overflow:auto;background:#0b0f14;border-radius:5px;padding:6px}
.db-query-library-actions{display:flex;justify-content:flex-end;gap:6px;margin-top:7px}
.db-query-library-actions button{font-size:10px}
html[data-taskmenu-theme="light"] .db-query-library-item{background:#f8fafc;border-color:#cbd2da}
html[data-taskmenu-theme="light"] .db-query-library-statement{background:#eef2f6}
.db-script-dialog{position:fixed;inset:0;z-index:16000;display:flex;align-items:center;justify-content:center;background:rgba(0,0,0,.58);padding:18px}
.db-script-card{width:min(760px,96vw);max-height:90vh;display:flex;flex-direction:column;background:#171a20;border:1px solid #48515f;border-radius:10px;box-shadow:0 18px 55px rgba(0,0,0,.5);overflow:hidden}
.db-script-head{display:flex;align-items:center;gap:8px;padding:11px 13px;border-bottom:1px solid #30343b}.db-script-head strong{flex:1}
.db-script-body{padding:12px;min-height:0;overflow:auto}
.db-script-actions{display:flex;justify-content:flex-end;gap:8px;padding:10px 12px;border-top:1px solid #30343b}
.db-script-location{display:grid;grid-template-columns:1fr 1fr;gap:10px}.db-script-location button{padding:18px 12px;text-align:left}
.db-script-browser-path{font:11px ui-monospace,monospace;opacity:.7;margin-bottom:8px}
.db-script-browser-list{border:1px solid #30343b;border-radius:6px;min-height:260px;max-height:55vh;overflow:auto}
.db-script-browser-row{display:flex;width:100%;align-items:center;gap:8px;border:0;border-radius:0;background:transparent;text-align:left;padding:7px 9px}.db-script-browser-row:hover,.db-script-browser-row.selected{background:#27313d}
.db-script-browser-name{flex:1;min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}.db-script-browser-size{font-size:10px;opacity:.55}
.db-catalog-toolbar,.db-catalog-create,.db-catalog-row{display:flex;gap:8px;align-items:center}
.db-catalog-toolbar{margin-bottom:9px}.db-catalog-toolbar input{flex:1;min-width:0}
.db-catalog-create{padding:10px 0;margin-top:9px;border-top:1px solid #30343b}
.db-catalog-create input{flex:1;min-width:0}
.db-catalog-toolbar input,.db-catalog-create input{padding:7px;border:1px solid #48515f;border-radius:5px;background:#0d1117;color:inherit}
.db-catalog-list{border:1px solid #30343b;border-radius:6px;overflow:auto;max-height:48vh;min-height:140px}
.db-catalog-row{padding:7px 9px;border-bottom:1px solid #30343b}.db-catalog-row:last-child{border-bottom:0}
.db-catalog-name{flex:1;min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;font:12px ui-monospace,monospace}
.db-catalog-note{font-size:11px;opacity:.72;padding:5px 0}
.db-catalog-row button{flex:0 0 auto;font-size:11px}.db-catalog-row button.danger{color:#ffaaaa}
.db-catalog-status{font-size:11px;min-height:18px;padding:5px 0}.db-catalog-status.error{color:#ff9999}
.db-catalog-info{font-size:11px;padding:9px;margin:8px 0 0;border:1px solid #3f4d5c;border-radius:6px;background:#121821;display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:7px}
.db-catalog-info>div{min-width:0;overflow-wrap:anywhere}
.db-catalog-info strong{display:block;font-size:10px;opacity:.7;margin-bottom:2px}
.db-catalog-create select{max-width:200px;min-width:130px;background:#0d1117;color:inherit;padding:7px;border:1px solid #48515f;border-radius:5px}
.db-catalog-create[hidden],.db-catalog-info[hidden]{display:none!important}
html[data-taskmenu-theme="light"] .db-catalog-info{background:#f4f6f9;border-color:#cdd4df}
html[data-taskmenu-theme="light"] .db-catalog-create select{background:#fff;border-color:#b9c0c8}
html[data-taskmenu-theme="light"] .db-catalog-toolbar input,html[data-taskmenu-theme="light"] .db-catalog-create input{background:#fff;border-color:#b9c0c8}
html[data-taskmenu-theme="light"] .db-catalog-row{border-color:#dde2e8}
.db-import-warning{padding:9px 10px;border:1px solid #7b6332;background:#302814;border-radius:6px;margin-bottom:10px}
.db-import-grid{display:grid;grid-template-columns:130px 1fr;gap:7px 10px;font-size:12px}.db-import-grid select{min-width:0}
.db-query-filter-head{display:flex;align-items:center;gap:8px;margin-bottom:10px}.db-query-filter-head label{font-size:11px;font-weight:700;opacity:.7}.db-query-filter-head select{min-width:160px}
.db-query-filter-conditions{display:flex;flex-direction:column;gap:7px}.db-query-filter-condition{display:grid;grid-template-columns:minmax(120px,1fr) minmax(110px,1fr) minmax(140px,1.4fr) auto;gap:7px;align-items:center}.db-query-filter-condition input,.db-query-filter-condition select{min-width:0;width:100%;box-sizing:border-box}.db-query-filter-condition button{white-space:nowrap}.db-query-filter-add{margin-top:9px}
.db-query-order-list{display:flex;flex-direction:column;gap:7px}.db-query-order-row{display:grid;grid-template-columns:minmax(140px,1fr) minmax(130px,.7fr) auto;gap:7px;align-items:center}.db-query-order-row select{min-width:0;width:100%;box-sizing:border-box}.db-query-order-row button{white-space:nowrap}.db-query-order-add{margin-top:9px}
html[data-taskmenu-theme="light"] .db-script-card{background:#fff;border-color:#b9c0c8}
html[data-taskmenu-theme="light"] .db-script-browser-row:hover,html[data-taskmenu-theme="light"] .db-script-browser-row.selected{background:#e8eef5}
.db-query-editor{min-height:130px;height:32%;resize:vertical;background:#090c10;color:inherit;border:0;border-bottom:1px solid #30343b;padding:10px;font-family:ui-monospace,monospace;font-size:13px;line-height:1.45;outline:none}
.db-query .codemirror{height:32%;min-height:130px;resize:vertical;overflow:hidden;border-bottom:1px solid #30343b;background:#090c10}
.db-query .codemirror .cm-editor{height:100%;font-size:13px;background:#090c10}
.db-query .codemirror .cm-scroller{overflow:auto;font-family:ui-monospace,SFMono-Regular,Consolas,"Liberation Mono",monospace;background:#090c10}
.db-query .codemirror .cm-gutters{background:#090c10}
.db-result-wrap{--db-result-tabs-height:0px;--db-result-status-height:28px;flex:1;min-height:0;overflow:auto;position:relative;isolation:isolate;background:#090c10}
.db-result-wrap.has-result-tabs{--db-result-tabs-height:30px}
.db-query-result-tabs{display:flex;align-items:end;gap:2px;height:30px;box-sizing:border-box;padding:4px 6px 0;border-bottom:1px solid #30343b;background-color:#11151b;overflow-x:auto;position:sticky;top:0;z-index:10}
.db-query-result-tab{border-radius:5px 5px 0 0;border-bottom:0;padding:5px 8px;font-size:10px;opacity:.68;white-space:nowrap}
.db-query-result-tab.active{background:#202630;opacity:1}
.db-query-result-panels{min-height:0}
.db-query-result-panel.hidden{display:none}
.db-query-result-error{padding:12px;white-space:pre-wrap;font:11px ui-monospace,monospace;color:#ff9a9a}
html[data-taskmenu-theme="light"] .db-query-result-tabs{background:#f2f5f8;border-color:#b9c0c8}
html[data-taskmenu-theme="light"] .db-query-result-tab.active{background:#fff}
.db-result-status{position:sticky;top:var(--db-result-tabs-height);z-index:9;height:var(--db-result-status-height);min-height:var(--db-result-status-height);box-sizing:border-box;display:flex;align-items:center;padding:5px 8px;background-color:#11151b;border-bottom:1px solid #30343b;font-size:11px;opacity:1}
.db-result-table{border-collapse:separate;border-spacing:0;min-width:100%;font-family:ui-monospace,monospace;font-size:11px}
.db-result-table th,.db-result-table td{border-right:1px solid #272d36;border-bottom:1px solid #272d36;padding:5px 7px;text-align:left;vertical-align:top;white-space:pre-wrap;max-width:520px}
.db-result-table th{position:sticky;top:calc(var(--db-result-tabs-height) + var(--db-result-status-height));background-color:#171c23;background-clip:padding-box;z-index:8;box-shadow:0 1px 0 #30343b}
.db-null{opacity:.45;font-style:italic}
.db-long-text-cell{white-space:nowrap!important}
.db-long-text-preview{display:flex;align-items:center;gap:5px;min-width:0;max-width:520px}
.db-long-text-preview-text{display:block;min-width:0;flex:1;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.db-long-text-open{flex:0 0 auto;padding:0 6px;min-width:26px;height:22px;line-height:18px}

.db-blob-button{font:inherit;cursor:pointer;color:#a9d5ff;border:1px solid #46647d;border-radius:4px;background:#1e3346;padding:2px 8px}
.db-blob-button:hover,.db-blob-button:focus-visible{background:#2b4e6a;outline:1px solid #73b8e7}
.db-blob-static{font:inherit;user-select:text;cursor:default}
.db-blob-null{opacity:.65;font-style:italic}
.db-blob-empty .db-blob-static{opacity:.8}
.task-connection-dialog-card.db-blob-dialog-card{width:min(980px,calc(100vw - 24px));max-width:calc(100vw - 24px);box-sizing:border-box;max-height:92vh;display:flex;flex-direction:column;min-width:0;overflow:hidden}
.db-blob-summary{opacity:.75;font-size:12px;padding:4px 0 9px}
.db-blob-header,.db-blob-row{display:grid;grid-template-columns:9ch 52ch 16ch;column-gap:18px;align-items:start;width:100%;max-width:100%;box-sizing:border-box}
.db-blob-header{font:600 12px ui-monospace,monospace;padding:7px 9px;background:#232e39;border-bottom:1px solid #49515c;overflow:hidden;flex:0 0 auto}
.db-blob-body{font:12px/1.65 ui-monospace,monospace;overflow-y:auto;overflow-x:hidden;min-height:95px;max-height:60vh;padding:8px 9px;white-space:pre;user-select:text;min-width:0;box-sizing:border-box}
.db-blob-row{min-width:0}
.db-blob-address{opacity:.58}
.db-blob-hex,.db-blob-ascii{white-space:pre}
.db-blob-footer{display:flex;gap:8px;align-items:center;flex-wrap:wrap}
.db-blob-page{font:11px ui-monospace,monospace;opacity:.75;margin-right:auto;overflow-wrap:anywhere}
@media(max-width:700px){
  .task-connection-dialog-card.db-blob-dialog-card{width:calc(100vw - 12px);max-width:calc(100vw - 12px)}
  .db-blob-header,.db-blob-body{font-size:10px}
  .db-blob-header,.db-blob-row{grid-template-columns:9ch 26ch 8ch;column-gap:8px}
  .db-blob-header{padding:5px 4px}
  .db-blob-body{padding:6px 4px}
}
@media(max-width:360px){
  .db-blob-header,.db-blob-body{font-size:9px}
  .db-blob-header,.db-blob-row{column-gap:5px}
}

.db-value-dialog-card{width:min(900px,96vw)}
.db-value-dialog-area{width:100%;min-height:360px;max-height:70vh;resize:vertical;font-family:ui-monospace,monospace;font-size:12px}
.db-result-edit-tools{position:relative;z-index:1;display:flex;align-items:center;gap:6px;min-height:31px;box-sizing:border-box;padding:5px 8px;border-bottom:1px solid #30343b;background-color:#11151b}
.db-result-edit-tools button{font-size:11px}
.db-result-edit-tools .db-result-apply{background:#244c70;border-color:#3f79a8}
.db-result-edit-info{font-size:10px;opacity:.65;flex:1;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.db-result-table td.db-query-editable{cursor:text;outline:none}
.db-result-table.db-column-resized td:not(.db-row-number),.db-data-grid.db-column-resized td:not(.db-row-number),.db-result-table.db-column-resized th:not(.db-row-number),.db-data-grid.db-column-resized th:not(.db-row-number){max-width:none;overflow-wrap:anywhere}
.db-result-table.db-column-resized .db-long-text-preview,.db-data-grid.db-column-resized .db-grid-value-preview{max-width:100%}
.db-resizable-column{position:sticky}
.db-column-resize-handle{position:absolute;top:0;right:0;bottom:0;width:10px;z-index:2;cursor:col-resize;touch-action:none;user-select:none}
.db-column-resize-handle::after{content:'';position:absolute;top:3px;bottom:3px;left:4px;border-left:2px solid transparent;pointer-events:none}
.db-column-resize-handle:hover::after,.db-column-resize-handle:focus-visible::after,.db-column-resize-handle.dragging::after{border-color:#62a8de}
.db-column-resize-handle:focus-visible{outline:1px solid #62a8de;outline-offset:-2px}
body.db-column-resize-active,body.db-column-resize-active *{cursor:col-resize!important;user-select:none!important}

.db-result-table td.db-query-editable:focus{box-shadow:inset 0 0 0 1px #3f79a8;background:#121a23}
.db-result-table td.db-query-popup-editable{cursor:default}
.db-result-table td.db-query-dirty{background:#332d18}
.db-result-table th.db-row-number,.db-result-table td.db-row-number{position:sticky;left:0;width:42px;min-width:42px;text-align:right;background-color:#11151b}
.db-result-table td.db-row-number{z-index:6;color:rgba(255,255,255,.55)}
.db-result-table th.db-row-number{z-index:11;cursor:pointer;user-select:none;color:rgba(255,255,255,.55);background-color:#171c23}
.db-result-table td.db-row-number{cursor:default;user-select:none}
.db-result-table tr.db-selected td{background:#19334d}
.db-result-table tr.db-selected td.db-query-dirty{background:#3c3920}
.db-result-table tr.db-query-new-row td{background:#14261d}
html[data-taskmenu-theme="light"] .db-pane{background:#fff}
html[data-taskmenu-theme="light"] .db-query,html[data-taskmenu-theme="light"] .db-query-editor,html[data-taskmenu-theme="light"] .db-query .codemirror,html[data-taskmenu-theme="light"] .db-query .codemirror .cm-editor,html[data-taskmenu-theme="light"] .db-query .codemirror .cm-scroller,html[data-taskmenu-theme="light"] .db-query .codemirror .cm-gutters{background:#f7f9fb}
html[data-taskmenu-theme="light"] .db-query-tools,html[data-taskmenu-theme="light"] .db-result-status,html[data-taskmenu-theme="light"] .db-result-edit-tools{background:#f2f5f8}
html[data-taskmenu-theme="light"] .db-result-wrap{background:#fff}
html[data-taskmenu-theme="light"] .db-result-table th,html[data-taskmenu-theme="light"] .db-result-table th.db-row-number{background:#e9eef3}
html[data-taskmenu-theme="light"] .db-result-table td.db-row-number{background:#f2f5f8;color:rgba(0,0,0,.55)}
`;
document.head.append(style);

function profileFor(id){
  return profilesByID.get(String(id||''))||null;
}

function formatDBFileSize(value){
  const size=Math.max(0,Number(value)||0);
  if(size<1024)return size+' B';
  if(size<1024*1024)return (size/1024).toFixed(size<10*1024?1:0)+' KiB';
  if(size<1024*1024*1024)return (size/(1024*1024)).toFixed(size<10*1024*1024?1:0)+' MiB';
  return (size/(1024*1024*1024)).toFixed(1)+' GiB';
}

function sqlScriptNameAllowed(name){
  return /\.(sql|txt)$/i.test(String(name||'').trim());
}

function joinProjectPath(parent,name){
  const base=String(parent||'').replace(/^\/+|\/+$/g,'');
  return base?base+'/'+name:name;
}

function parentProjectPath(path){
  const parts=String(path||'').split('/').filter(Boolean);
  parts.pop();
  return parts.join('/');
}

function createDBDialog(titleText,onDismiss=()=>{}){
  const overlay=document.createElement('div');overlay.className='db-script-dialog';
  const card=document.createElement('div');card.className='db-script-card';
  const head=document.createElement('div');head.className='db-script-head';
  const title=document.createElement('strong');title.textContent=titleText;
  const close=document.createElement('button');close.type='button';close.textContent='×';
  const body=document.createElement('div');body.className='db-script-body';
  const actions=document.createElement('div');actions.className='db-script-actions';
  head.append(title,close);card.append(head,body,actions);overlay.append(card);document.body.append(overlay);
  const remove=()=>overlay.remove();
  const dismiss=()=>{remove();onDismiss();};close.onclick=dismiss;
  overlay.onpointerdown=event=>{if(event.target===overlay)dismiss();};
  overlay.addEventListener('keydown',event=>{if(event.key==='Escape'){event.preventDefault();dismiss();}});
  return {overlay,card,body,actions,remove};
}

function chooseScriptLocation(titleText,{allowViewText=false,clientDescription='This browser / local computer'}={}){
  return new Promise(resolve=>{
    const dialog=createDBDialog(titleText,()=>resolve(null));
    const grid=document.createElement('div');grid.className='db-script-location';
    const locationButton=(label,description)=>{
      const button=document.createElement('button');button.type='button';
      const strong=document.createElement('strong');strong.textContent=label;
      const small=document.createElement('small');small.textContent=description;
      button.append(strong,document.createElement('br'),small);return button;
    };
    const host=locationButton('Host','Workspace on the TaskDeck server');
    const client=locationButton('Client',clientDescription);
    host.onclick=()=>{dialog.remove();resolve('host');};
    client.onclick=()=>{dialog.remove();resolve('client');};
    dialog.body.append(grid);grid.append(host,client);
    if(allowViewText){
      const view=locationButton('View text','Open the export as text without saving a file');
      view.onclick=()=>{dialog.remove();resolve('view-text');};
      grid.style.gridTemplateColumns='repeat(auto-fit,minmax(min(180px,100%),1fr))';
      grid.append(view);
    }
    const cancel=document.createElement('button');cancel.type='button';cancel.textContent='Cancel';cancel.onclick=()=>{dialog.remove();resolve(null);};
    dialog.actions.append(cancel);
  });
}

function chooseHostSQLScript(){return chooseHostProjectFile({title:'Open SQL script from host',accept:sqlScriptNameAllowed});}

function chooseHostProjectFile({title='Open file from host',accept=()=>true}={}){
  return new Promise(resolve=>{
    const dialog=createDBDialog(title,()=>resolve(null));
    const pathLine=document.createElement('div');pathLine.className='db-script-browser-path';
    const list=document.createElement('div');list.className='db-script-browser-list';
    dialog.body.append(pathLine,list);
    let current='',selected=null;
    const open=document.createElement('button');open.type='button';open.textContent='Open';open.disabled=true;
    const cancel=document.createElement('button');cancel.type='button';cancel.textContent='Cancel';
    cancel.onclick=()=>{dialog.remove();resolve(null);};
    open.onclick=()=>{if(selected){dialog.remove();resolve(selected);}};
    dialog.actions.append(cancel,open);
    const load=async pathValue=>{
      current=pathValue||'';selected=null;open.disabled=true;pathLine.textContent=current||'. (workspace root)';
      list.replaceChildren();
      if(current){
        const up=document.createElement('button');up.type='button';up.className='db-script-browser-row';
        up.textContent='↰  ..';up.onclick=()=>load(parentProjectPath(current)).catch(app.showError);list.append(up);
      }
      const items=await app.jsonFetch('/api/project/tree?path='+encodeURIComponent(current));
      for(const item of Array.isArray(items)?items:[]){
        if(item?.type!=='dir'&&(item?.type!=='file'||!accept(item.name)))continue;
        const full=joinProjectPath(current,item.name);
        const row=document.createElement('button');row.type='button';row.className='db-script-browser-row';
        const name=document.createElement('span');name.className='db-script-browser-name';name.textContent=(item.type==='dir'?'📁 ':'')+item.name;
        const size=document.createElement('span');size.className='db-script-browser-size';size.textContent=item.type==='file'?formatDBFileSize(item.size):'';
        row.append(name,size);
        if(item.type==='dir')row.onclick=()=>load(full).catch(app.showError);
        else{
          row.onclick=()=>{selected={kind:'host',path:full,name:item.name,size:Number(item.size)||0};for(const el of list.querySelectorAll('.selected'))el.classList.remove('selected');row.classList.add('selected');open.disabled=false;};
          row.ondblclick=()=>{dialog.remove();resolve({kind:'host',path:full,name:item.name,size:Number(item.size)||0});};
        }
        list.append(row);
      }
    };
    load('').catch(error=>{dialog.remove();app.showError(error);resolve(null);});
  });
}

async function chooseClientSQLScript(){
  if(typeof globalThis.showOpenFilePicker==='function'){
    try{
      const handles=await globalThis.showOpenFilePicker({
        multiple:false,
        types:[{description:'SQL script',accept:{'text/plain':['.sql','.txt']}}]
      });
      const handle=handles?.[0];if(!handle)return null;
      const file=await handle.getFile();
      return {kind:'client',file,handle,name:file.name,size:file.size};
    }catch(error){
      if(error?.name==='AbortError')return null;
      throw error;
    }
  }
  return new Promise(resolve=>{
    const input=document.createElement('input');input.type='file';input.accept='.sql,.txt,text/plain';input.hidden=true;document.body.append(input);
    input.onchange=()=>{const file=input.files?.[0]||null;input.remove();resolve(file?{kind:'client',file,handle:null,name:file.name,size:file.size}:null);};
    input.addEventListener('cancel',()=>{input.remove();resolve(null);},{once:true});
    input.click();
  });
}

async function importSQLSource(view,source){
  const dialog=createDBDialog('Import SQL script');
  const warning=document.createElement('div');warning.className='db-import-warning';
  warning.textContent=source.size>SQL_SCRIPT_EDIT_LIMIT
    ?'This file is too large to open safely in the query editor. TaskDeck refused to load it and switched to streamed SQL import.'
    :'Import executes the SQL script against the selected database. Review the source before continuing.';
  const grid=document.createElement('div');grid.className='db-import-grid';
  const add=(label,value)=>{const key=document.createElement('div');key.textContent=label;const val=document.createElement('div');if(value instanceof Node)val.append(value);else val.textContent=String(value);grid.append(key,val);};
  add('Source',source.kind==='host'?'Host workspace':'Client computer');
  add('File',source.name||source.path||'SQL script');
  add('Size',formatDBFileSize(source.size));
  const catalog=document.createElement('select');
  for(const option of view.catalog.options){const item=document.createElement('option');item.value=option.value;item.textContent=option.textContent;catalog.append(item);}
  catalog.value=view.catalog.value||catalog.value;add('Database',catalog);
  const status=document.createElement('div');status.style.marginTop='10px';status.style.fontSize='11px';status.style.opacity='.75';
  dialog.body.append(warning,grid,status);
  const cancel=document.createElement('button');cancel.type='button';cancel.textContent='Cancel';cancel.onclick=dialog.remove;
  const run=document.createElement('button');run.type='button';run.className='task-connection-primary';run.textContent='Import';
  run.onclick=async()=>{
    if(!confirm('Import this SQL script into '+(catalog.value||'the selected database')+'?'))return;
    run.disabled=true;cancel.disabled=true;status.textContent='Importing…';
    const operation=globalThis.TaskMenuOperationCenter?.begin?.({
      title:'Database import · '+String(source.name||source.path||'SQL script'),
      detail:String(catalog.value||view.meta?.profile_id||''),
      profile_id:String(view.meta?.profile_id||''),
      open:()=>globalThis.TaskMenuDatabase?.openProfile?.(String(view.meta?.profile_id||''))
    });
    try{
      const url='/api/db/sessions/'+encodeURIComponent(view.meta.id)+'/import';
      let response;
      if(source.kind==='client'){
        const form=new FormData();form.append('catalog',catalog.value||'');form.append('file',source.file,source.name);
        response=await app.fetchWithLease(url,{method:'POST',body:form,cache:'no-store'});
      }else{
        response=await app.fetchWithLease(url,{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({host_path:source.path,catalog:catalog.value||''}),cache:'no-store'});
      }
      if(!response.ok)throw new Error((await response.text()).trim()||response.statusText);
      const payload=await response.json();const result=payload?.result||{};
      const message=(result.message||'SQL import completed')+(Number.isFinite(result.imported_bytes)?' · '+formatDBFileSize(result.imported_bytes):'');
      status.textContent=message;operation?.complete?.({detail:message});
      run.textContent='Done';cancel.textContent='Close';cancel.disabled=false;run.disabled=true;
      view.querySchemaCache?.clear?.();loadObjects(view).catch(app.showError);
    }catch(error){operation?.fail?.(error,{retry:()=>run.click()});status.textContent='Import failed';run.disabled=false;cancel.disabled=false;app.showError(error);}
  };
  dialog.actions.append(cancel,run);
}

function queryScriptTooltip(source){
  if(!source)return '';
  if(source.kind==='host')return String(source.path||source.name||'');
  if(source.kind==='client')return 'Client file: '+String(source.name||'');
  return String(source.name||'');
}

function notifyQueryStateChanged(view){
  globalThis.TaskMenuDatabaseWorkbench?.queryStateChanged?.(view);
}

function setQueryScriptIdentity(view,source){
  view.scriptSource=source||null;
  if(source?.name)view.scriptName=source.name;
  if(source?.name)globalThis.TaskMenuDatabaseWorkbench?.updateQueryTabIdentity?.(view,{
    label:source.name,
    tooltip:queryScriptTooltip(source)
  });
  notifyQueryStateChanged(view);
}

async function saveSQLScriptToExistingSource(view){
  const source=view.scriptSource;
  if(source?.kind==='host'&&source.path){
    const dir=parentProjectPath(source.path)||'.';
    const name=source.name||String(source.path).split('/').pop()||'query.sql';
    const result=await uploadSQLTextToHost(name,queryEditorText(view),dir,true);
    if(result){setQueryScriptIdentity(view,{...source,name,path:source.path});return true;}
    return false;
  }
  if(source?.kind==='client'&&source.handle?.createWritable){
    const writable=await source.handle.createWritable();
    await writable.write(queryEditorText(view));await writable.close();
    setQueryScriptIdentity(view,{...source,name:source.handle.name||source.name});
    return true;
  }
  return false;
}

async function openSQLScript(view){
  const location=await chooseScriptLocation('Open SQL script');
  if(!location)return;
  const source=location==='host'?await chooseHostSQLScript():await chooseClientSQLScript();
  if(!source)return;
  if(!sqlScriptNameAllowed(source.name||source.path))throw new Error('Choose a .sql or .txt file');
  if(source.size>SQL_SCRIPT_EDIT_LIMIT){await importSQLSource(view,source);return;}
  let text;
  if(source.kind==='client'){
    text=await source.file.text();
  }else{
    const data=await app.jsonFetch('/api/project/file?path='+encodeURIComponent(source.path));
    if(Number(data?.size)>SQL_SCRIPT_EDIT_LIMIT){source.size=Number(data.size)||source.size;await importSQLSource(view,source);return;}
    text=String(data?.content??'');
  }
  if(text.includes('\x00'))throw new Error('SQL script contains NUL bytes and cannot be opened');
  const target=globalThis.TaskMenuDatabaseWorkbench?.queryTargetForOpen?.(view)||view;
  setQueryEditorText(target,text);
  setQueryScriptIdentity(target,{
    kind:source.kind,
    name:source.name||'query.sql',
    ...(source.kind==='host'?{path:source.path}:{handle:source.handle||null})
  });
}


async function uploadTextToHost(name,text,dir,mime='text/plain;charset=utf-8',overwrite=false){
  const form=new FormData();
  form.append('dir',dir||'.');
  form.append('file',new Blob([text],{type:mime}),name);
  const response=await app.fetchWithLease('/api/files/upload'+(overwrite?'?overwrite=1':''),{method:'POST',body:form,cache:'no-store'});
  if(response.status===409&&!overwrite){
    const message=(await response.text()).trim();
    if(confirm((message||name+' already exists')+'\n\nOverwrite it?'))return uploadTextToHost(name,text,dir,mime,true);
    return null;
  }
  if(!response.ok)throw new Error((await response.text()).trim()||response.statusText);
  return response.json();
}

function uploadSQLTextToHost(name,text,dir,overwrite=false){
  return uploadTextToHost(name,text,dir,'text/sql;charset=utf-8',overwrite);
}

async function saveSQLScriptToHost(view){
  const browser=globalThis.TaskMenuDirectoryBrowser;
  if(typeof browser?.chooseFile!=='function')throw new Error('Host file browser is unavailable');
  let suggestedName=String(view.scriptName||'query.sql').trim()||'query.sql';
  if(!sqlScriptNameAllowed(suggestedName))suggestedName+='.sql';
  const target=await browser.chooseFile({
    title:'Save SQL script on host',
    label:'Destination directory relative to the workspace:',
    fileLabel:'SQL script file name:',
    fileName:suggestedName,
    confirm:'Save SQL',
    initial:'.'
  });
  if(target===null)return;
  let name=String(target.name||'').trim();
  if(!sqlScriptNameAllowed(name))name+='.sql';
  const dir=String(target.dir||'.').trim()||'.';
  const result=await uploadSQLTextToHost(name,queryEditorText(view),dir);
  if(result){
    const relativeDir=dir==='.'?'':dir;
    setQueryScriptIdentity(view,{kind:'host',name,path:joinProjectPath(relativeDir,name)});
  }
}

async function saveTextToClient(name,text,{description='Text file',mime='text/plain;charset=utf-8',extensions=['.txt']}={}){
  if(typeof globalThis.showSaveFilePicker==='function'){
    try{
      const acceptMime=mime.split(';')[0]||'text/plain';
      const handle=await globalThis.showSaveFilePicker({
        suggestedName:name,
        types:[{description,accept:{[acceptMime]:extensions}}]
      });
      const writable=await handle.createWritable();
      await writable.write(text);await writable.close();
      return handle.name||name;
    }catch(error){
      if(error?.name==='AbortError')return null;
      throw error;
    }
  }
  const blob=new Blob([text],{type:mime});
  const url=URL.createObjectURL(blob);
  try{
    const link=document.createElement('a');link.href=url;link.download=name;link.rel='noopener';document.body.append(link);link.click();link.remove();
  }finally{setTimeout(()=>URL.revokeObjectURL(url),0);}
  return name;
}

async function saveSQLScriptToClient(view){
  let name=String(view.scriptName||'query.sql').trim()||'query.sql';
  if(!sqlScriptNameAllowed(name))name+='.sql';
  if(typeof globalThis.showSaveFilePicker==='function'){
    try{
      const handle=await globalThis.showSaveFilePicker({
        suggestedName:name,
        types:[{description:'SQL script',accept:{'text/plain':['.sql','.txt']}}]
      });
      const writable=await handle.createWritable();
      await writable.write(queryEditorText(view));await writable.close();
      setQueryScriptIdentity(view,{kind:'client',name:handle.name||name,handle});
      return;
    }catch(error){
      if(error?.name==='AbortError')return;
      throw error;
    }
  }
  const saved=await saveTextToClient(name,queryEditorText(view),{
    description:'SQL script',
    mime:'text/sql;charset=utf-8',
    extensions:['.sql','.txt']
  });
  if(saved){
    view.scriptName=saved;
    view.scriptSource=null;
    globalThis.TaskMenuDatabaseWorkbench?.updateQueryTabIdentity?.(view,{label:saved,tooltip:'Client file: '+saved});
  }
}

async function saveTextWithLocation(titleText,suggestedName,text,{description='Text file',mime='text/plain;charset=utf-8',extensions=['.txt'],hostFileLabel='File name:',location=undefined}={}){
  if(location===undefined)location=await chooseScriptLocation(titleText);
  if(!location)return null;
  if(location==='host'){
    const browser=globalThis.TaskMenuDirectoryBrowser;
    if(typeof browser?.chooseFile!=='function')throw new Error('Host file browser is unavailable');
    const target=await browser.chooseFile({
      title:titleText+' on host',
      label:'Destination directory relative to the workspace:',
      fileLabel:hostFileLabel,
      fileName:suggestedName,
      confirm:'Save here',
      initial:'.'
    });
    if(target===null)return null;
    const name=String(target.name||suggestedName).trim()||suggestedName;
    await uploadTextToHost(name,text,String(target.dir||'.').trim()||'.',mime);
    return {location:'host',name};
  }
  const name=await saveTextToClient(suggestedName,text,{description,mime,extensions});
  return name?{location:'client',name}:null;
}

async function saveSQLScript(view){
  if(await saveSQLScriptToExistingSource(view))return;
  const location=await chooseScriptLocation('Save SQL script');
  if(location==='host')return saveSQLScriptToHost(view);
  if(location==='client')return saveSQLScriptToClient(view);
}

function relationalQueryEditor(view){
  return view?.meta?.adapter_kind==='mysql'||view?.meta?.adapter_kind==='sqlite';
}

function queryEditorText(view){
  return view?.queryCM?.state?.doc?.toString?.()??view?.editor?.value??'';
}

function queryEditorCanReplace(view){
  const current=queryEditorText(view).trim();
  const defaultText=defaultDatabaseQueryText(view?.meta?.adapter_kind).trim();
  return current===''||current===defaultText;
}

function appendQueryEditorText(view,text,{focus=true}={}){
  const addition=String(text??'').trim();
  if(!addition)return;
  if(queryEditorCanReplace(view)){setQueryEditorText(view,addition,{focus});return;}
  const current=queryEditorText(view);
  const separator=current.endsWith('\n')?'\n':'\n\n';
  setQueryEditorText(view,current+separator+addition,{focus});
}

function queryEditorExecutionText(view){
  const full=queryEditorText(view);
  if(view?.queryCM?.state){
    const range=view.queryCM.state.selection?.main;
    if(range){
      const from=Math.max(0,Math.min(range.from??range.anchor??0,full.length));
      const to=Math.max(from,Math.min(range.to??range.head??from,full.length));
      if(to>from&&!(from===0&&to===full.length))return full.slice(from,to);
    }
    return full;
  }
  const editor=view?.editor;
  if(editor&&Number.isInteger(editor.selectionStart)&&Number.isInteger(editor.selectionEnd)){
    const from=Math.max(0,Math.min(editor.selectionStart,full.length));
    const to=Math.max(from,Math.min(editor.selectionEnd,full.length));
    if(to>from&&!(from===0&&to===full.length))return full.slice(from,to);
  }
  return full;
}

function focusQueryEditor(view){
  if(view?.queryCM){view.queryCM.focus();return;}
  view?.editor?.focus?.();
}

function setQueryEditorText(view,text,{focus=true}={}){
  const value=String(text??'');
  if(view?.queryCM){
    const length=view.queryCM.state.doc.length;
    view.queryCM.dispatch({changes:{from:0,to:length,insert:value},selection:{anchor:value.length}});
  }
  if(view?.editor)view.editor.value=value;
  notifyQueryStateChanged(view);
  if(focus)focusQueryEditor(view);
}

function queryCompletionSchema(view){
  const catalog=String(view?.catalog?.value||'').trim();
  const objects=(view?.objectData||[]).filter(object=>object?.kind==='table'||object?.kind==='view');
  const tables=objects.map(object=>String(object?.name||'').trim()).filter(Boolean);
  const tableSchema={};
  for(const name of tables)tableSchema[name]=view.querySchemaCache?.get(catalog+'\u0000'+name)||[];
  const tableByLower=new Map(tables.map(name=>[name.toLowerCase(),name]));
  const referenced=queryReferencedObjectNames(queryEditorText(view))
    .map(name=>tableByLower.get(name.toLowerCase()))
    .filter(Boolean);
  const uniqueReferenced=[...new Set(referenced)];
  const defaultTable=uniqueReferenced.length===1?uniqueReferenced[0]:'';
  return catalog
    ?{schema:{[catalog]:tableSchema},tables,schemas:[catalog],defaultSchema:catalog,...(defaultTable?{defaultTable}:{})}
    :{schema:tableSchema,tables,...(defaultTable?{defaultTable}:{})};
}

function queryEditorExtensions(view){
  if(!relationalQueryEditor(view)||!globalThis.cm6?.sqlCompletion)return [];
  const dialect=view.meta.adapter_kind==='mysql'?'mysql':'sqlite';
  const schema=queryCompletionSchema(view);
  const extensions=[globalThis.cm6.sqlCompletion({dialect,...schema,upperCaseKeywords:true})];
  if(globalThis.cm6?.EditorView?.updateListener){
    extensions.push(globalThis.cm6.EditorView.updateListener.of(update=>{
      if(update.docChanged){
        const text=update.state.doc.toString();
        if(view.editor)view.editor.value=text;
        scheduleQuerySchemaReferences(view,text);
        notifyQueryStateChanged(view);
      }
    }));
  }
  return extensions;
}

function reconfigureQueryEditor(view){
  if(!view?.queryCM||!cmFactory)return;
  const text=queryEditorText(view);
  const cursor=Math.min(view.queryCM.state.selection?.main?.head??text.length,text.length);
  const state=cmFactory.newState(text,{
    dark:document.documentElement.dataset.taskmenuTheme!=='light',
    lineWrapping:false,
    extraExtensions:queryEditorExtensions(view)
  });
  view.queryCM.setState(state);
  view.queryCM.dispatch({selection:{anchor:cursor}});
}

function initQueryEditor(view){
  if(!relationalQueryEditor(view)||!cmFactory||!globalThis.cm6?.sqlCompletion)return;
  if(!(view.querySchemaCache instanceof Map))view.querySchemaCache=new Map();
  const initial=view.editor.value;
  view.queryCM=cmFactory.textarea(view.editor,{
    dark:document.documentElement.dataset.taskmenuTheme!=='light',
    lineWrapping:false,
    extraExtensions:queryEditorExtensions(view)
  });
  view.queryCM.contentDOM.addEventListener('keydown',event=>{
    if((event.ctrlKey||event.metaKey)&&event.key==='Enter'){
      event.preventDefault();executeQuery(view).catch(app.showError);
    }
  });
  view.editor.value=initial;
}

function queryReferencedObjectNames(statement){
  const names=[];const seen=new Set();
  const identifier='(?:`[^`]+`|"[^"]+"|[A-Za-z_][A-Za-z0-9_$]*)';
  const pattern=new RegExp('\\b(?:from|join|update|into)\\s+('+identifier+'(?:\\s*\\.\\s*'+identifier+')?)','ig');
  let match;
  while((match=pattern.exec(String(statement||'')))){
    const parts=match[1].split('.').map(part=>part.trim().replace(/^`|`$/g,'').replace(/^"|"$/g,''));
    const name=parts[parts.length-1];
    const key=name.toLowerCase();
    if(name&&!seen.has(key)){seen.add(key);names.push(name);}
  }
  return names;
}

function scheduleQuerySchemaReferences(view,text=queryEditorText(view)){
  if(!relationalQueryEditor(view))return;
  clearTimeout(view.querySchemaTimer);
  view.querySchemaTimer=setTimeout(()=>loadQuerySchemaReferences(view,text).catch(error=>console.warn('Query autocomplete column metadata load failed',error)),180);
}

async function loadQuerySchemaReferences(view,text){
  if(!relationalQueryEditor(view))return;
  if(!(view.querySchemaCache instanceof Map))view.querySchemaCache=new Map();
  const catalog=String(view.catalog.value||'').trim();
  const objectByName=new Map((view.objectData||[])
    .filter(object=>object?.kind==='table'||object?.kind==='view')
    .map(object=>[String(object?.name||'').toLowerCase(),object]));
  const pending=queryReferencedObjectNames(text)
    .map(name=>objectByName.get(name.toLowerCase()))
    .filter(Boolean)
    .filter(object=>!view.querySchemaCache.has(catalog+'\u0000'+object.name));
  if(!pending.length)return;
  const generation=view.querySchemaGeneration||0;let next=0;let changed=false;
  const worker=async()=>{
    while(next<pending.length){
      const object=pending[next++];
      if(view.querySchemaGeneration!==generation||String(view.catalog.value||'').trim()!==catalog)return;
      const key=catalog+'\u0000'+object.name;
      try{
        const payload={name:object.name,kind:object.kind||'table'};if(catalog)payload.catalog=catalog;
        const detail=await sessionRequest(view.meta.id,'describe_object',payload);
        const columns=Array.isArray(detail?.columns)?detail.columns.map(column=>String(column?.name||'').trim()).filter(Boolean):[];
        view.querySchemaCache.set(key,columns);changed=true;
      }catch(error){
        console.warn('Query autocomplete metadata unavailable for '+object.name,error);
        view.querySchemaCache.set(key,[]);
      }
    }
  };
  await Promise.all(Array.from({length:Math.min(QUERY_SCHEMA_CONCURRENCY,Math.max(1,pending.length))},()=>worker()));
  if(changed&&view.querySchemaGeneration===generation)reconfigureQueryEditor(view);
}

function databaseQueryViews(view){
  const root=view.workbenchRoot||view;
  const pages=root.workbench?.pages;
  if(!(pages instanceof Map))return [root];
  const queries=[];
  for(const page of pages.values()){
    if(page?.mode==='query'&&page.ctx&&!queries.includes(page.ctx))queries.push(page.ctx);
  }
  return queries;
}

async function warmQuerySchema(view){
  for(const queryView of databaseQueryViews(view)){
    if(!relationalQueryEditor(queryView))continue;
    queryView.querySchemaGeneration=(queryView.querySchemaGeneration||0)+1;
    reconfigureQueryEditor(queryView);
    scheduleQuerySchemaReferences(queryView);
  }
}

async function refreshProfiles(){
  if(app.sharedMode&&!app.hasPermission?.('db.read')){profilesByID=new Map();return profilesByID;}
  const data=await app.jsonFetch('/api/db/profiles');
  profilesByID=new Map((Array.isArray(data?.profiles)?data.profiles:[]).map(profile=>[profile.id,profile]));
  return profilesByID;
}

async function sessionRequest(id,operation,payload,options={}){
  const body={operation};
  if(payload!==undefined)body.payload=payload;
  const requestOptions={
    method:'POST',
    headers:{'Content-Type':'application/json'},
    body:JSON.stringify(body)
  };
  if(options?.signal)requestOptions.signal=options.signal;
  const response=await app.jsonFetch('/api/db/sessions/'+encodeURIComponent(id)+'/request',requestOptions);
  return response?.result;
}

function applyDatabaseQueryReadOnly(queryView){
  if(!queryView)return false;
  const root=queryView.workbenchRoot||queryView;
  const readonly=Boolean(root.databaseTabReadOnly||queryView.workbenchTabReadOnly);
  queryView.tabReadOnly=readonly;
  const content=queryView.queryCM?.contentDOM;
  if(content){
    content.setAttribute('contenteditable',readonly?'false':'true');
    content.setAttribute('aria-readonly',readonly?'true':'false');
  }
  return readonly;
}

function setDatabaseTabReadOnly(viewOrID,enabled){
  const view=typeof viewOrID==='string'?dbViews.get(viewOrID):viewOrID;
  if(!view)return false;
  view.databaseTabReadOnly=Boolean(enabled);
  view.tab.classList.toggle('taskdeck-tab-readonly',view.databaseTabReadOnly);
  if(view.databaseTabReadOnly)view.pane.dataset.taskdeckReadonly='1';else delete view.pane.dataset.taskdeckReadonly;
  view.pane.setAttribute('aria-readonly',view.databaseTabReadOnly?'true':'false');
  for(const queryView of databaseQueryViews(view))applyDatabaseQueryReadOnly(queryView);
  return view.databaseTabReadOnly;
}

function setQueryWorkbenchReadOnly(queryView,enabled){
  if(!queryView)return false;
  queryView.workbenchTabReadOnly=Boolean(enabled);
  return applyDatabaseQueryReadOnly(queryView);
}

function activateDatabaseView(id,{force=false}={}){
  const view=dbViews.get(id);
  if(!view)return false;
  if(app.activateExternalView('database:'+id,{force})===false)return false;
  for(const [otherID,other] of dbViews){
    const active=otherID===id;
    other.tab.classList.toggle('active',active);
    other.pane.classList.toggle('hidden',!active);
  }
  return true;
}

function teardownDatabaseView(id){
  const view=dbViews.get(id);
  if(!view)return;
  view.tab.remove();
  view.pane.remove();
  dbViews.delete(id);
}

async function closeDatabaseView(id){
  const view=dbViews.get(id);
  if(!view)return;
  try{await app.jsonFetch('/api/db/sessions/'+encodeURIComponent(id),{method:'DELETE'});}
  catch(error){if(!String(error?.message||'').includes('404'))console.warn('Database session close failed',error);}
  teardownDatabaseView(id);
}

async function reconnectDatabaseView(viewOrID){
  const view=typeof viewOrID==='string'?dbViews.get(viewOrID):viewOrID;
  if(!view)throw new Error('Database session is unavailable');
  const profileID=String(view.meta?.profile_id||view.profile?.id||'').trim();
  if(!profileID)throw new Error('Database profile is unavailable');
  const pending=Boolean(globalThis.TaskMenuDatabaseWorkbench?.hasPendingGridChanges?.(view))
    ||databaseQueryViews(view).some(queryView=>queryResultHasPendingChanges(queryView));
  if(pending&&!window.confirm('Reconnect will discard local Data Grid / query-result edits that have not been applied. Continue?'))return null;
  if(Boolean(view.transactionActive||view.meta?.transaction_active)
    &&!window.confirm('Reconnect will close the active database transaction (uncommitted changes will roll back). Continue?'))return null;
  await closeDatabaseView(String(view.meta.id));
  return openProfile(profileID);
}

const LONG_TEXT_PREVIEW_LIMIT=160;

function isLongTextValue(value){
  if(typeof value!=='string')return false;
  return value.length>LONG_TEXT_PREVIEW_LIMIT||value.includes('\n')||value.includes('\r');
}

function isLongTextColumnType(columnType=''){
  const type=String(columnType||'').trim().toLowerCase();
  return type==='document'||type==='json'||type.includes('json')||type.includes('text')||type.includes('clob');
}

function shouldUseQueryValuePopup(value,columnType=''){
  return isLongTextColumnType(columnType)||isLongTextValue(value);
}

async function copySelectedTextArea(area){
  area.focus();area.select();
  try{area.setSelectionRange(0,area.value.length);}catch{}
  if(navigator.clipboard?.writeText){
    try{await navigator.clipboard.writeText(area.value);return;}catch{/* Fall back to the selected textarea. */}
  }
  if(!document.execCommand('copy'))throw new Error('Clipboard copy failed');
}

function parseQueryEditedValue(text,original,columnType=''){
  const type=String(columnType||'').toLowerCase();
  if(type==='document'||type==='json'||type.includes('json'))return JSON.stringify(JSON.parse(text));
  if(original&&typeof original==='object')return JSON.parse(text);
  return String(text);
}

function sameQueryValue(a,b){
  return JSON.stringify(a)===JSON.stringify(b);
}

function queryCellValue(view,result,rowIndex,columnIndex){
  const changes=view.queryDirtyRows?.get(rowIndex);
  const column=result?.edit?.columns?.[columnIndex]||result?.columns?.[columnIndex];
  if(changes?.has(column?.name))return changes.get(column.name);
  return result?.rows?.[rowIndex]?.[columnIndex];
}

function setQueryDirtyCell(view,result,rowIndex,columnIndex,value){
  const column=result?.edit?.columns?.[columnIndex]||result?.columns?.[columnIndex];
  if(!column)return;
  const original=result?.rows?.[rowIndex]?.[columnIndex];
  let changes=view.queryDirtyRows?.get(rowIndex);
  if(sameQueryValue(value,original)){
    if(changes){changes.delete(column.name);if(changes.size===0)view.queryDirtyRows.delete(rowIndex);}
  }else{
    if(!(view.queryDirtyRows instanceof Map))view.queryDirtyRows=new Map();
    if(!changes){changes=new Map();view.queryDirtyRows.set(rowIndex,changes);}
    changes.set(column.name,value);
  }
}

function queryPendingCount(view){
  let count=0;
  for(const changes of view.queryDirtyRows?.values?.()||[])count+=changes.size;
  count+=(view.queryNewRows?.length||0);
  return count;
}

function setQueryNewCell(view,result,newIndex,columnIndex,value){
  if(!Array.isArray(view.queryNewRows)||!view.queryNewRows[newIndex])return;
  const column=result?.edit?.columns?.[columnIndex]||result?.columns?.[columnIndex];
  if(!column?.name)return;
  view.queryNewRows[newIndex][column.name]=value;
}

function addQueryRow(view,result){
  if(!result?.edit?.editable)throw new Error(result?.edit?.editability_reason||'This query result is read-only');
  if(!Array.isArray(view.queryNewRows))view.queryNewRows=[];
  view.queryNewRows.push({});
  renderResult(view,result,view.queryElapsed,{preserveDirty:true});
  requestAnimationFrame(()=>{
    const row=view.result.querySelector('tr.db-query-new-row:last-child');
    const editable=row?.querySelector('[contenteditable="true"]');
    if(editable){editable.focus();return;}
    row?.querySelector('.db-long-text-open')?.focus();
  });
}

function queryCompareValues(a,b){
  if(a===b)return 0;
  if(a===null||a===undefined)return 1;
  if(b===null||b===undefined)return -1;
  if(typeof a==='number'){
    const numeric=typeof b==='number'?b:Number(String(b).trim());
    if(Number.isFinite(numeric))return a-numeric;
  }
  if(typeof b==='number'){
    const numeric=Number(String(a).trim());
    if(Number.isFinite(numeric))return numeric-b;
  }
  if(typeof a==='boolean'&&typeof b==='boolean')return Number(a)-Number(b);
  return String(a).localeCompare(String(b),undefined,{numeric:true,sensitivity:'base'});
}

function queryFilterMatches(value,filter){
  if(!filter)return true;
  const operator=filter.operator||'contains';
  if(operator==='is_null')return value===null||value===undefined;
  if(operator==='not_null')return value!==null&&value!==undefined;
  const left=value===null||value===undefined?'':String(value);
  const right=String(filter.value??'');
  switch(operator){
  case 'eq':return left===right;
  case 'ne':return left!==right;
  case 'starts_with':return left.toLowerCase().startsWith(right.toLowerCase());
  case 'ends_with':return left.toLowerCase().endsWith(right.toLowerCase());
  case 'gt':return queryCompareValues(value,filter.value)>0;
  case 'gte':return queryCompareValues(value,filter.value)>=0;
  case 'lt':return queryCompareValues(value,filter.value)<0;
  case 'lte':return queryCompareValues(value,filter.value)<=0;
  case 'contains':
  default:return left.toLowerCase().includes(right.toLowerCase());
  }
}

function normalizeQueryFilter(filter){
  if(!filter)return null;
  const raw=Array.isArray(filter.conditions)?filter.conditions:(filter.column?[filter]:[]);
  const conditions=raw.filter(condition=>condition&&String(condition.column||'').trim());
  if(!conditions.length)return null;
  return {logic:filter.logic==='or'?'or':'and',conditions};
}

function queryFilterMatchesRow(view,result,rowIndex,filter){
  const normalized=normalizeQueryFilter(filter);
  if(!normalized)return true;
  const columns=Array.isArray(result?.columns)?result.columns:[];
  const matches=normalized.conditions.map(condition=>{
    const columnIndex=columns.findIndex(column=>String(column?.name||'')===condition.column);
    if(columnIndex<0)return false;
    return queryFilterMatches(queryCellValue(view,result,rowIndex,columnIndex),condition);
  });
  return normalized.logic==='or'?matches.some(Boolean):matches.every(Boolean);
}

function normalizeQueryOrder(order,columnCount=Number.MAX_SAFE_INTEGER){
  const raw=Array.isArray(order)?order:(order&&Number.isInteger(order.columnIndex)?[order]:[]);
  return raw
    .map(item=>({columnIndex:Number(item?.columnIndex),direction:item?.direction==='desc'?'desc':'asc'}))
    .filter(item=>Number.isInteger(item.columnIndex)&&item.columnIndex>=0&&item.columnIndex<columnCount);
}

function queryDisplayRowIndexes(view,result=view.queryResult){
  const rows=Array.isArray(result?.rows)?result.rows:[];
  const columns=Array.isArray(result?.columns)?result.columns:[];
  let indexes=rows.map((_,index)=>index);
  const filter=normalizeQueryFilter(view.queryFilter);
  if(filter)indexes=indexes.filter(rowIndex=>queryFilterMatchesRow(view,result,rowIndex,filter));
  const orders=normalizeQueryOrder(view.queryOrder,columns.length);
  if(orders.length){
    indexes=indexes.map((rowIndex,position)=>({rowIndex,position})).sort((a,b)=>{
      for(const order of orders){
        const compared=queryCompareValues(queryCellValue(view,result,a.rowIndex,order.columnIndex),queryCellValue(view,result,b.rowIndex,order.columnIndex));
        if(compared!==0)return compared*(order.direction==='desc'?-1:1);
      }
      return a.position-b.position;
    }).map(item=>item.rowIndex);
  }
  return indexes;
}

function querySelectedRowIndexes(view,result=view.queryResult){
  const rows=Array.isArray(result?.rows)?result.rows:[];
  const selected=view.querySelectedRows||new Set();
  const display=queryDisplayRowIndexes(view,result);
  const ordered=display.filter(index=>selected.has(index));
  for(const index of Array.from(selected).sort((a,b)=>a-b)){
    if(index>=0&&index<rows.length&&!ordered.includes(index))ordered.push(index);
  }
  return ordered;
}

function syncQuerySelection(view,result=view.queryResult){
  const visible=queryDisplayRowIndexes(view,result);
  const selected=view.querySelectedRows instanceof Set?view.querySelectedRows:new Set();
  view.querySelectedRows=selected;
  for(const tr of view.result.querySelectorAll('tbody tr[data-row-index]')){
    tr.classList.toggle('db-selected',selected.has(Number(tr.dataset.rowIndex)));
  }
  const selectAll=view.result.querySelector('th.db-row-number[data-select-all]');
  if(selectAll){
    const visibleSelected=visible.filter(index=>selected.has(index)).length;
    selectAll.textContent=visible.length>0&&visibleSelected===visible.length?'☑':(visibleSelected>0?'◩':'☐');
    selectAll.title=visible.length>0&&visibleSelected===visible.length?'Clear row selection':'Select all visible rows';
  }
  const status=view.result.querySelector('.db-result-status');
  if(status){
    const base=status.dataset.base||status.textContent||'';
    const selectedCount=querySelectedRowIndexes(view,result).length;
    status.textContent=base+(selectedCount?' · '+selectedCount+' selected':'');
  }
}

function selectQueryRow(view,result,rowIndex,event={}){
  const rows=Array.isArray(result?.rows)?result.rows:[];
  if(rowIndex<0||rowIndex>=rows.length)return;
  if(!(view.querySelectedRows instanceof Set))view.querySelectedRows=new Set();
  const additive=Boolean(event.ctrlKey||event.metaKey);
  if(event.shiftKey&&Number.isInteger(view.querySelectionAnchor)){
    const visible=queryDisplayRowIndexes(view,result);
    const anchorPos=visible.indexOf(view.querySelectionAnchor);const rowPos=visible.indexOf(rowIndex);
    if(anchorPos>=0&&rowPos>=0){
      const start=Math.min(anchorPos,rowPos);const end=Math.max(anchorPos,rowPos);
      if(!additive)view.querySelectedRows.clear();
      for(let index=start;index<=end;index++)view.querySelectedRows.add(visible[index]);
    }
  }else if(additive){
    if(view.querySelectedRows.has(rowIndex))view.querySelectedRows.delete(rowIndex);else view.querySelectedRows.add(rowIndex);
    view.querySelectionAnchor=rowIndex;
  }else{
    view.querySelectedRows.clear();view.querySelectedRows.add(rowIndex);view.querySelectionAnchor=rowIndex;
  }
  syncQuerySelection(view,result);
}

function toggleSelectAllQueryRows(view,result){
  const visible=queryDisplayRowIndexes(view,result);
  if(!(view.querySelectedRows instanceof Set))view.querySelectedRows=new Set();
  const allSelected=visible.length>0&&visible.every(index=>view.querySelectedRows.has(index));
  view.querySelectedRows.clear();
  if(!allSelected)for(const index of visible)view.querySelectedRows.add(index);
  view.querySelectionAnchor=visible.length?visible[0]:null;
  syncQuerySelection(view,result);
}

function openQueryFilterDialog(view,result){
  const columns=Array.isArray(result?.columns)?result.columns:[];
  if(!columns.length)return;
  const dialog=createDBDialog('Filter current query result');
  const current=normalizeQueryFilter(view.queryFilter);

  const head=document.createElement('div');head.className='db-query-filter-head';
  const logicLabel=document.createElement('label');logicLabel.textContent='Combine conditions';
  const logic=document.createElement('select');
  for(const [value,label] of [['and','Match all (AND)'],['or','Match any (OR)']]){
    const option=document.createElement('option');option.value=value;option.textContent=label;logic.append(option);
  }
  logic.value=current?.logic||'and';head.append(logicLabel,logic);

  const conditions=document.createElement('div');conditions.className='db-query-filter-conditions';
  const rows=[];
  const operators=[['contains','Contains'],['eq','Equals'],['ne','Not equal'],['starts_with','Starts with'],['ends_with','Ends with'],['gt','>'],['gte','>='],['lt','<'],['lte','<='],['is_null','Is NULL'],['not_null','Is not NULL']];

  const syncRemoveButtons=()=>{for(const row of rows)row.remove.disabled=rows.length<=1;};
  const addCondition=(condition={})=>{
    const wrap=document.createElement('div');wrap.className='db-query-filter-condition';
    const column=document.createElement('select');
    for(const item of columns){const option=document.createElement('option');option.value=item?.name||'';option.textContent=item?.name||'';column.append(option);}
    const operator=document.createElement('select');
    for(const [value,label] of operators){const option=document.createElement('option');option.value=value;option.textContent=label;operator.append(option);}
    const value=document.createElement('input');value.type='text';
    const remove=document.createElement('button');remove.type='button';remove.textContent='Remove';
    if(condition.column)column.value=condition.column;
    if(condition.operator)operator.value=condition.operator;
    value.value=String(condition.value??'');
    const syncValue=()=>{value.disabled=operator.value==='is_null'||operator.value==='not_null';};operator.onchange=syncValue;syncValue();
    const row={wrap,column,operator,value,remove};
    remove.onclick=()=>{const index=rows.indexOf(row);if(index>=0)rows.splice(index,1);wrap.remove();syncRemoveButtons();};
    rows.push(row);wrap.append(column,operator,value,remove);conditions.append(wrap);syncRemoveButtons();
  };

  for(const condition of current?.conditions||[{}])addCondition(condition);
  const add=document.createElement('button');add.type='button';add.className='db-query-filter-add';add.textContent='Add condition';add.onclick=()=>addCondition({});
  dialog.body.append(head,conditions,add);

  const clear=document.createElement('button');clear.type='button';clear.textContent='Clear filter';clear.onclick=()=>{view.queryFilter=null;view.querySelectedRows?.clear?.();dialog.remove();renderResult(view,result,view.queryElapsed,{preserveDirty:true});};
  const cancel=document.createElement('button');cancel.type='button';cancel.textContent='Cancel';cancel.onclick=dialog.remove;
  const apply=document.createElement('button');apply.type='button';apply.className='task-connection-primary';apply.textContent='Apply';
  apply.onclick=()=>{
    const filterConditions=rows.map(row=>({column:row.column.value,operator:row.operator.value,value:row.value.value}));
    view.queryFilter={logic:logic.value==='or'?'or':'and',conditions:filterConditions};
    view.querySelectedRows?.clear?.();dialog.remove();renderResult(view,result,view.queryElapsed,{preserveDirty:true});
  };
  dialog.actions.append(clear,cancel,apply);
}

function openQueryOrderDialog(view,result){
  const columns=Array.isArray(result?.columns)?result.columns:[];
  if(!columns.length)return;
  const dialog=createDBDialog('Order current query result');
  const list=document.createElement('div');list.className='db-query-order-list';
  const rows=[];
  const current=normalizeQueryOrder(view.queryOrder,columns.length);

  const syncRemoveButtons=()=>{for(const row of rows)row.remove.disabled=rows.length<=1;};
  const addOrder=(order={})=>{
    const wrap=document.createElement('div');wrap.className='db-query-order-row';
    const column=document.createElement('select');
    columns.forEach((item,index)=>{const option=document.createElement('option');option.value=String(index);option.textContent=item?.name||'';column.append(option);});
    const direction=document.createElement('select');
    for(const [value,label] of [['asc','Ascending'],['desc','Descending']]){const option=document.createElement('option');option.value=value;option.textContent=label;direction.append(option);}
    const remove=document.createElement('button');remove.type='button';remove.textContent='Remove';
    if(Number.isInteger(order.columnIndex)&&order.columnIndex>=0&&order.columnIndex<columns.length)column.value=String(order.columnIndex);
    direction.value=order.direction==='desc'?'desc':'asc';
    const row={wrap,column,direction,remove};
    remove.onclick=()=>{const index=rows.indexOf(row);if(index>=0)rows.splice(index,1);wrap.remove();syncRemoveButtons();};
    rows.push(row);wrap.append(column,direction,remove);list.append(wrap);syncRemoveButtons();
  };

  for(const order of current.length?current:[{}])addOrder(order);
  const add=document.createElement('button');add.type='button';add.className='db-query-order-add';add.textContent='Add order column';add.onclick=()=>addOrder({});
  dialog.body.append(list,add);

  const clear=document.createElement('button');clear.type='button';clear.textContent='Clear order';clear.onclick=()=>{view.queryOrder=null;dialog.remove();renderResult(view,result,view.queryElapsed,{preserveDirty:true});};
  const cancel=document.createElement('button');cancel.type='button';cancel.textContent='Cancel';cancel.onclick=dialog.remove;
  const apply=document.createElement('button');apply.type='button';apply.className='task-connection-primary';apply.textContent='Apply';
  apply.onclick=()=>{
    const orders=rows.map(row=>({columnIndex:Number(row.column.value),direction:row.direction.value==='desc'?'desc':'asc'}));
    view.queryOrder=orders.length?orders:null;
    dialog.remove();renderResult(view,result,view.queryElapsed,{preserveDirty:true});
  };
  dialog.actions.append(clear,cancel,apply);
}

function toggleQueryHeaderOrder(view,result,columnIndex){
  const columns=Array.isArray(result?.columns)?result.columns:[];
  const orders=normalizeQueryOrder(view.queryOrder,columns.length);
  const current=orders.length===1&&orders[0].columnIndex===columnIndex?orders[0]:null;
  if(!current)view.queryOrder=[{columnIndex,direction:'asc'}];
  else if(current.direction==='asc')view.queryOrder=[{columnIndex,direction:'desc'}];
  else view.queryOrder=null;
  renderResult(view,result,view.queryElapsed,{preserveDirty:true});
}

function queryClipboardData(view,result,{selectedOnly=false}={}){
  const columns=Array.isArray(result?.columns)?result.columns.map(column=>String(column?.name||'')):[];
  const rows=Array.isArray(result?.rows)?result.rows:[];
  const indexes=selectedOnly?querySelectedRowIndexes(view,result):queryDisplayRowIndexes(view,result);
  const outputRows=indexes.map(rowIndex=>columns.map((_,columnIndex)=>queryCellValue(view,result,rowIndex,columnIndex)));
  if(!selectedOnly){
    for(const values of view.queryNewRows||[]){
      outputRows.push(columns.map(name=>Object.prototype.hasOwnProperty.call(values,name)?values[name]:null));
    }
  }
  return {columns,rows:outputRows};
}

async function copyQueryData(view,result,format,includeHeaders,scope){
  const helper=globalThis.TaskMenuDatabaseWorkbench;
  if(typeof helper?.serializeClipboardData!=='function'||typeof helper?.copyText!=='function')throw new Error('Database copy helpers are unavailable');
  const data=queryClipboardData(view,result,{selectedOnly:scope==='selected'});
  await helper.copyText(helper.serializeClipboardData(format,data.columns,data.rows,includeHeaders));
}

function queryCopyScopeMenuItems(view,result,format,includeHeaders){
  const selected=querySelectedRowIndexes(view,result).length;
  const selectedLabel=selected===1?'Selected row (1)':(selected>1?'Selected rows ('+selected+')':'Selected rows');
  return [
    {label:selectedLabel,disabled:selected===0,action:()=>copyQueryData(view,result,format,includeHeaders,'selected')},
    {label:'Current result',action:()=>copyQueryData(view,result,format,includeHeaders,'current')}
  ];
}

function queryCopyMenuItems(view,result){
  return [
    {label:'Copy TXT (without column header)',submenu:queryCopyScopeMenuItems(view,result,'txt',false)},
    {label:'Copy TXT (with column header)',submenu:queryCopyScopeMenuItems(view,result,'txt',true)},
    {label:'Copy CSV (without column header)',submenu:queryCopyScopeMenuItems(view,result,'csv',false)},
    {label:'Copy CSV (with column header)',submenu:queryCopyScopeMenuItems(view,result,'csv',true)},
    {label:'Copy as JSON',submenu:queryCopyScopeMenuItems(view,result,'json',true)}
  ];
}

function queryExportExtension(format){
  return format==='csv'?'.csv':(format==='json'?'.json':'.txt');
}

function queryExportMime(format){
  return format==='csv'?'text/csv;charset=utf-8':(format==='json'?'application/json;charset=utf-8':'text/plain;charset=utf-8');
}


function queryExportContexts(view){
  const owner=view.resultOwner||view;
  const contexts=Array.isArray(owner.queryResultContexts)?owner.queryResultContexts:[];
  return contexts.filter(ctx=>ctx.queryResult&&Array.isArray(ctx.queryResult.columns));
}

function queryExportContent(view,result,format,headers,includeSQL,{selectedOnly=false}={}){
  const helper=globalThis.TaskMenuDatabaseWorkbench;
  const data=queryClipboardData(view,result,{selectedOnly});
  const serialized=helper.serializeClipboardData(format,data.columns,data.rows,headers);
  const statement=String(view.resultStatement||'').trim();
  if(!includeSQL||!statement)return serialized;
  if(format==='json')return JSON.stringify({sql:statement,result:JSON.parse(serialized)},null,2);
  const commented=statement.replace(/\r\n?/g,'\n').split('\n').map(line=>'-- '+line).join('\n');
  return '-- SQL statement:\n'+commented+'\n\n'+serialized;
}

// ZIP STORE format; keeps each result in its own file without adding a zip library.
function queryExportZip(files){
  if(files.length>65535)throw new Error('Too many result files for ZIP export');
  const encoder=new TextEncoder(),parts=[],entries=[];
  let offset=0;
  const crc32=bytes=>{
    let crc=0xffffffff;
    for(const value of bytes){
      crc^=value;
      for(let i=0;i<8;i++)crc=(crc>>>1)^((crc&1)?0xedb88320:0);
    }
    return (crc^0xffffffff)>>>0;
  };
  for(const file of files){
    const name=encoder.encode(file.name),data=encoder.encode(file.content);
    if(name.length>65535||data.length>0xffffffff)throw new Error('Result file exceeds ZIP limits');
    const crc=crc32(data),header=new Uint8Array(30+name.length),h=new DataView(header.buffer);
    h.setUint32(0,0x04034b50,true);h.setUint16(4,20,true);h.setUint16(6,0x0800,true);
    h.setUint16(8,0,true);h.setUint16(10,0,true);h.setUint16(12,0x0021,true);
    h.setUint32(14,crc,true);h.setUint32(18,data.length,true);h.setUint32(22,data.length,true);
    h.setUint16(26,name.length,true);h.setUint16(28,0,true);header.set(name,30);
    entries.push({name,crc,size:data.length,offset});
    parts.push(header,data);offset+=header.length+data.length;
    if(offset>0xffffffff)throw new Error('Combined results exceed ZIP limits');
  }
  const directoryStart=offset;
  for(const entry of entries){
    const header=new Uint8Array(46+entry.name.length),h=new DataView(header.buffer);
    h.setUint32(0,0x02014b50,true);h.setUint16(4,20,true);h.setUint16(6,20,true);
    h.setUint16(8,0x0800,true);h.setUint16(10,0,true);h.setUint16(12,0,true);
    h.setUint16(14,0x0021,true);h.setUint32(16,entry.crc,true);
    h.setUint32(20,entry.size,true);h.setUint32(24,entry.size,true);
    h.setUint16(28,entry.name.length,true);h.setUint32(42,entry.offset,true);
    header.set(entry.name,46);parts.push(header);offset+=header.length;
    if(offset>0xffffffff)throw new Error('Combined results exceed ZIP limits');
  }
  const end=new Uint8Array(22),h=new DataView(end.buffer);
  h.setUint32(0,0x06054b50,true);h.setUint16(8,entries.length,true);
  h.setUint16(10,entries.length,true);h.setUint32(12,offset-directoryStart,true);
  h.setUint32(16,directoryStart,true);
  parts.push(end);
  return new Blob(parts,{type:'application/zip'});
}


function queryExportFiles(owner,contexts,format,headers,includeSQL){
  const results=contexts.map(ctx=>{
    const index=owner.queryResultContexts.indexOf(ctx);
    if(index<0)throw new Error('Result tab is no longer available');
    const number=String(index+1).padStart(2,'0');
    return {
      number,
      name:'result-'+number+queryExportExtension(format),
      content:queryExportContent(ctx,ctx.queryResult,format,headers,includeSQL)
    };
  });
  if(!results.length)throw new Error('No completed result tabs to export');
  return results;
}

function queryExportPreviewText(files,format){
  if(files.length===1)return files[0].content;
  if(format==='json')return JSON.stringify(files.map(file=>({file:file.name,result:JSON.parse(file.content)})),null,2);
  return files.map(file=>'===== '+file.name+' =====\n'+file.content).join('\n\n');
}

function queryExportArchives(owner,contexts,format,headers,includeSQL,packaging='combined'){
  const results=queryExportFiles(owner,contexts,format,headers,includeSQL);
  if(packaging==='per-result'){
    return results.map(item=>({
      name:'result-'+item.number+'.zip',
      content:queryExportZip([{name:item.name,content:item.content}])
    }));
  }
  return [{name:'query-results.zip',content:queryExportZip(results)}];
}

// Multiple ZIP files must not go through the single-file Save File picker.
// The host chooser selects the destination directory once; on the client,
// directory access is used when available, otherwise separate browser
// downloads are triggered and may require permission for multiple downloads.
async function saveQueryResultArchives(files,location=undefined){
  if(!files.length)throw new Error('No ZIP files to save');
  if(files.length===1){
    const file=files[0];
    return saveTextWithLocation('Export query results',file.name,file.content,{
      description:'Database query ZIP export',mime:'application/zip',
      extensions:['.zip'],hostFileLabel:'ZIP file name:',location
    });
  }
  if(location===undefined)location=await chooseScriptLocation('Export separate result ZIP files');
  if(!location)return null;
  if(location==='host'){
    const browser=globalThis.TaskMenuDirectoryBrowser;
    if(typeof browser?.chooseFile!=='function')throw new Error('Host file browser is unavailable');
    const target=await browser.chooseFile({
      title:'Choose destination folder and ZIP name prefix',
      label:'Destination directory relative to the workspace:',
      fileLabel:'ZIP filename prefix (e.g. query-results.zip):',
      fileName:'query-results.zip',
      confirm:'Export ZIP files here',
      initial:'.'
    });
    if(target===null)return null;
    const dir=String(target.dir||'.').trim()||'.';
    const prefix=String(target.name||'query-results.zip').trim()
      .replace(/\.zip$/i,'').replace(/[^A-Za-z0-9._-]+/g,'_').replace(/^\.+/,'').slice(0,120)||'query-results';
    let saved=0,skipped=0;
    for(const file of files){
      const match=/^result-(\d+)\.zip$/.exec(file.name);
      if(!match)throw new Error('Unexpected ZIP result filename');
      const name=prefix+'-'+match[1]+'.zip';
      const uploaded=await uploadTextToHost(name,file.content,dir,'application/zip');
      if(uploaded)saved++;else skipped++;
    }
    return {location:'host',name:saved+' ZIP file(s) saved'+(skipped?', '+skipped+' skipped':''),saved,total:files.length,skipped};
  }
  if(typeof globalThis.showDirectoryPicker==='function'){
    try{
      const dir=await globalThis.showDirectoryPicker({mode:'readwrite'});
      for(const file of files){
        const handle=await dir.getFileHandle(file.name,{create:true});
        const writable=await handle.createWritable();
        try{await writable.write(file.content);}finally{await writable.close();}
      }
      return {location:'client',name:files.length+' ZIP files saved',saved:files.length,total:files.length};
    }catch(error){
      if(error?.name==='AbortError')return null;
      // Some browsers expose this API but deny it in embedded/HTTP contexts.
      if(!['SecurityError','NotAllowedError','NotSupportedError'].includes(error?.name))throw error;
      console.warn('Client directory picker unavailable; using browser ZIP downloads',error);
    }
  }
  for(const file of files){
    const url=URL.createObjectURL(file.content);
    try{
      const link=document.createElement('a');
      link.href=url;link.download=file.name;link.rel='noopener';
      document.body.append(link);link.click();link.remove();
    }finally{
      setTimeout(()=>URL.revokeObjectURL(url),30000);
    }
  }
  return {location:'client',name:files.length+' ZIP downloads started (browser permission may be required)',saved:files.length,total:files.length,downloadsStarted:true};
}

async function exportQueryData(view,result,{defaultScope='selected'}={}){
  const helper=globalThis.TaskMenuDatabaseWorkbench;
  if(typeof helper?.serializeClipboardData!=='function')throw new Error('Database export serializer is unavailable');
  if(!result)throw new Error('This result has not completed yet');
  const owner=view.resultOwner||view;
  const allContexts=queryExportContexts(owner);
  const dialog=createDBDialog('Export query result');
  const grid=document.createElement('div');grid.className='db-import-grid';
  const format=document.createElement('select');
  for(const value of ['csv','txt','json']){const option=document.createElement('option');option.value=value;option.textContent=value.toUpperCase();format.append(option);}
  const scope=document.createElement('select');
  const selectedCount=querySelectedRowIndexes(view,result).length;
  for(const [value,label,disabled] of [
    ['current','Current result',false],
    ['selected','Selected rows ('+selectedCount+')',selectedCount===0],
    ['all-results','All successful result tabs ('+allContexts.length+')',owner.queryResultContexts.length<2||allContexts.length===0]
  ]){
    const option=document.createElement('option');option.value=value;option.textContent=label;option.disabled=disabled;scope.append(option);
  }
  scope.value=defaultScope==='all-results'&&owner.queryResultContexts.length>1?'all-results'
    :defaultScope==='selected'&&selectedCount?'selected':'current';
  const headers=document.createElement('input');headers.type='checkbox';headers.checked=true;
  const includeSQL=document.createElement('input');includeSQL.type='checkbox';includeSQL.checked=false;
  const packaging=document.createElement('select');
  for(const [value,label] of [
    ['combined','One ZIP containing all result files'],
    ['per-result','Separate ZIP for each result tab']
  ]){const option=document.createElement('option');option.value=value;option.textContent=label;packaging.append(option);}
  const append=(label,input)=>{const key=document.createElement('div');key.textContent=label;const value=document.createElement('div');value.append(input);grid.append(key,value);return [key,value];};
  append('Format',format);append('Scope',scope);append('Column header / JSON keys',headers);
  append('Include SQL statement',includeSQL);
  const packagingFields=append('ZIP packaging',packaging);
  const note=document.createElement('small');
  const syncPackaging=()=>{
    const exportAll=scope.value==='all-results';
    for(const field of packagingFields)field.hidden=!exportAll;
    packaging.disabled=!exportAll;
    note.textContent=exportAll
      ?(packaging.value==='combined'
        ?'One ZIP contains one data file for every successful result tab.'
        :'A separate ZIP is created for each successful result tab. Host: choose a folder once. Browser: multiple downloads may need permission.')
      :'Export the chosen result using its current rows.';
    note.textContent+=' Export uses loaded rows (including current filters/order and the Max rows limit), without rerunning SQL.';
    if(exportAll&&owner.queryResultContexts.length>allContexts.length)note.textContent+=' Failed or unfinished result tabs are excluded.';
    note.textContent+=' With SQL included, CSV/TXT files begin with SQL comment lines. View text shows the chosen content without ZIP packaging.';
  };
  scope.onchange=syncPackaging;packaging.onchange=syncPackaging;syncPackaging();
  dialog.body.append(grid,note);
  const cancel=document.createElement('button');cancel.type='button';cancel.textContent='Cancel';cancel.onclick=dialog.remove;
  const save=document.createElement('button');save.type='button';save.className='task-connection-primary';save.textContent='Choose save location…';
  save.onclick=async()=>{
    const exportAll=scope.value==='all-results';
    save.disabled=true;cancel.disabled=true;
    const operation=globalThis.TaskMenuOperationCenter?.begin?.({
      title:'Database export · query result',
      detail:String(view.meta?.profile_id||view.catalog?.value||''),
      profile_id:String(view.meta?.profile_id||''),
      open:()=>globalThis.TaskMenuDatabase?.openProfile?.(String(view.meta?.profile_id||''))
    });
    try{
      dialog.remove();
      const location=await chooseScriptLocation('Export query result',{allowViewText:true});
      if(!location){operation?.cancel?.();return;}
      const ext=queryExportExtension(format.value);
      const content=!exportAll
        ?queryExportContent(view,result,format.value,headers.checked,includeSQL.checked,{selectedOnly:scope.value==='selected'})
        :null;
      if(location==='view-text'){
        const text=exportAll
          ?queryExportPreviewText(queryExportFiles(owner,allContexts,format.value,headers.checked,includeSQL.checked),format.value)
          :content;
        openQueryValueViewer('Export query result · '+format.value.toUpperCase(),text);
        operation?.complete?.({detail:'Opened text preview'});
        return;
      }
      const archives=exportAll
        ?queryExportArchives(owner,allContexts,format.value,headers.checked,includeSQL.checked,packaging.value)
        :null;
      const saved=exportAll
        ?await saveQueryResultArchives(archives,location)
        :await saveTextWithLocation('Export query result','query-result'+ext,content,{
          description:'Database query export',mime:queryExportMime(format.value),
          extensions:[ext],hostFileLabel:'Export file name:',location
        });
      if(saved)operation?.complete?.({detail:saved.name});
      else operation?.cancel?.();
    }catch(error){
      operation?.fail?.(error,{retry:()=>exportQueryData(view,result,{defaultScope:scope.value})});
      app.showError(error);
    }finally{
      if(save.isConnected){save.disabled=false;cancel.disabled=false;}
    }
  };
  dialog.actions.append(cancel,save);
}

function queryGridActionMenuItems(view,result){
  const helper=globalThis.TaskMenuDatabaseWorkbench;
  if(typeof helper?.gridActionMenuItems!=='function')throw new Error('Shared database grid action menu is unavailable');
  return helper.gridActionMenuItems({
    exportData:()=>exportQueryData(view,result),
    refresh:()=>refreshQueryResult(view),
    filter:()=>openQueryFilterDialog(view,result),
    addRow:()=>addQueryRow(view,result),
    addDisabled:!result?.edit?.editable,
    order:()=>openQueryOrderDialog(view,result)
  });
}

function showQueryContextMenu(view,result,rowIndex,columnIndex,x,y){
  const helper=globalThis.TaskMenuDatabaseWorkbench;
  if(typeof helper?.showContextMenu!=='function')throw new Error('Database context menu is unavailable');
  if(!view.querySelectedRows?.has(rowIndex))selectQueryRow(view,result,rowIndex,{});
  const column=result?.columns?.[columnIndex]||{};
  const value=queryCellValue(view,result,rowIndex,columnIndex);
  helper.showContextMenu(helper.gridContextMenuItems(
    [
      {label:'Copy Value',action:()=>helper.copyText(value===null||value===undefined?'':(typeof value==='object'?JSON.stringify(value):String(value)))},
      {label:'Copy Column Name',action:()=>helper.copyText(column?.name||'')},
      ...queryCopyMenuItems(view,result)
    ],
    queryGridActionMenuItems(view,result)
  ),x,y);
}

function openQueryValueViewer(titleText,value,{editable=false,columnType='',nullable=true,onSave=null}={}){
  const dialog=document.createElement('div');dialog.className='task-connection-dialog';
  const card=document.createElement('div');card.className='task-connection-dialog-card db-value-dialog-card';
  const title=document.createElement('h3');title.textContent=titleText||'Value';
  const area=document.createElement('textarea');area.className='db-value-dialog-area';area.readOnly=!editable;area.value=value===null||value===undefined?'':(typeof value==='object'?JSON.stringify(value,null,2):String(value));
  const actions=document.createElement('div');actions.className='task-connection-dialog-actions';
  const copy=document.createElement('button');copy.type='button';copy.textContent='Copy all';
  copy.onclick=async()=>{try{await copySelectedTextArea(area);const old=copy.textContent;copy.textContent='✓ Copied';setTimeout(()=>{if(copy.isConnected)copy.textContent=old;},1000);}catch(error){app.showError(error);}};
  const close=document.createElement('button');close.type='button';close.textContent=editable?'Cancel':'Close';close.onclick=()=>dialog.remove();
  actions.append(copy);
  if(editable){
    const setNull=document.createElement('button');setNull.type='button';setNull.textContent='Set NULL';setNull.disabled=!nullable;setNull.onclick=()=>{onSave?.(null);dialog.remove();};
    const save=document.createElement('button');save.type='button';save.className='task-connection-primary';save.textContent='Use Value';save.onclick=()=>{
      try{onSave?.(parseQueryEditedValue(area.value,value,columnType));dialog.remove();}catch(error){app.showError(error);}
    };
    actions.append(setNull,save);
  }
  actions.append(close);card.append(title,area,actions);dialog.append(card);document.body.append(dialog);
  dialog.addEventListener('pointerdown',event=>{if(event.target===dialog)dialog.remove();});
  dialog.addEventListener('keydown',event=>{if(event.key==='Escape'){event.preventDefault();dialog.remove();}});
  requestAnimationFrame(()=>{if(area.isConnected){area.focus();area.setSelectionRange(editable?area.value.length:0,editable?area.value.length:0);}});
}


function isDatabaseBlobType(type=''){
  return /^(?:(?:tiny|medium|long)?blob|varbinary|binary)(?:\s*\(|\b)/i.test(String(type||'').trim());
}
function databaseBlobBytes(value){
  if(typeof value!=='string'||!/^0x(?:[0-9a-f]{2})*$/i.test(value))return null;
  const hex=value.slice(2),bytes=new Uint8Array(hex.length/2);
  for(let i=0;i<bytes.length;i++)bytes[i]=parseInt(hex.slice(i*2,i*2+2),16);
  return bytes;
}
function openDatabaseBlobViewer(name,value){
  const bytes=databaseBlobBytes(value);
  const overlay=document.createElement('div');overlay.className='task-connection-dialog db-blob-overlay';
  overlay.setAttribute('role','dialog');overlay.setAttribute('aria-modal','true');
  overlay.setAttribute('aria-label','BLOB '+String(name||'value'));
  const card=document.createElement('div');card.className='task-connection-dialog-card db-blob-dialog-card';
  const title=document.createElement('h3');title.textContent='BLOB · '+String(name||'value');
  const summary=document.createElement('div');summary.className='db-blob-summary';
  const header=document.createElement('div');header.className='db-blob-header';
  for(const label of ['Offset','Hex (16 bytes / row)','ASCII']){
    const span=document.createElement('span');span.textContent=label;header.append(span);
  }
  const body=document.createElement('div');body.className='db-blob-body';body.tabIndex=0;
  const footer=document.createElement('div');footer.className='task-connection-dialog-actions db-blob-footer';
  const prev=document.createElement('button');prev.type='button';prev.textContent='Previous';
  const next=document.createElement('button');next.type='button';next.textContent='Next';
  const page=document.createElement('span');page.className='db-blob-page';
  const close=document.createElement('button');close.type='button';close.textContent='Close';
  const pageSize=4096;let offset=0;
  // Keep offset / hex / ASCII alongside each other without horizontal
  // scrolling on phones. Desktop retains 16 bytes per physical row.
  const bytesPerRow=()=>window.innerWidth<=700?8:16;
  const redraw=()=>{
    body.replaceChildren();
    if(!bytes){
      summary.textContent='Exact binary bytes unavailable';
      const warning=document.createElement('p');
      warning.textContent='This database client did not return lossless hex bytes for the BLOB. Escaped XML text cannot be decoded safely into the original bytes.';
      body.append(warning);prev.disabled=true;next.disabled=true;page.textContent='Unavailable';return;
    }
    summary.textContent=bytes.length.toLocaleString()+' bytes · read-only';
    prev.disabled=offset===0;next.disabled=offset+pageSize>=bytes.length;
    const end=Math.min(bytes.length,offset+pageSize);
    page.textContent=bytes.length?('0x'+offset.toString(16).toUpperCase()+' – 0x'+(end-1).toString(16).toUpperCase()):'Empty BLOB (0 bytes)';
    const width=bytesPerRow();
    header.children[1].textContent='Hex ('+width+' bytes / row)';
    for(let pos=offset;pos<end;pos+=width){
      const row=document.createElement('div');row.className='db-blob-row';
      const addr=document.createElement('span');addr.className='db-blob-address';addr.textContent=pos.toString(16).toUpperCase().padStart(8,'0');
      const hex=document.createElement('span');hex.className='db-blob-hex';
      const ascii=document.createElement('span');ascii.className='db-blob-ascii';
      const hx=[],ac=[];
      for(let i=pos;i<pos+width;i++){
        if(i<end){const n=bytes[i];hx.push(n.toString(16).toUpperCase().padStart(2,'0'));ac.push(n>=32&&n<=126?String.fromCharCode(n):'.');}
        else{hx.push('  ');ac.push(' ');}
      }
      hex.textContent=width===16?hx.slice(0,8).join(' ')+'  '+hx.slice(8).join(' '):hx.join(' ');
      ascii.textContent=ac.join('');
      row.append(addr,hex,ascii);body.append(row);
    }
  };
  prev.onclick=()=>{offset=Math.max(0,offset-pageSize);redraw();body.scrollTop=0;};
  next.onclick=()=>{if(!bytes)return;offset+=pageSize;redraw();body.scrollTop=0;};
  const dismiss=()=>overlay.remove();
  close.onclick=dismiss;footer.append(prev,page,next,close);
  card.append(title,summary,header,body,footer);overlay.append(card);document.body.append(overlay);
  overlay.addEventListener('pointerdown',event=>{if(event.target===overlay)dismiss();});
  overlay.addEventListener('keydown',event=>{if(event.key==='Escape'){event.preventDefault();dismiss();}});
  redraw();close.focus();
}
function databaseBlobCellIsEmpty(value,type){
  if(!isDatabaseBlobType(type))return false;
  // Empty BLOBs appear as 0x with MySQL hex transport and may appear as
  // an empty string with other database clients.
  return value==='0x'||value==='0X'||value==='';
}
function renderDatabaseBlobCell(td,name,value,type){
  if(!isDatabaseBlobType(type))return false;
  td.classList.add('db-blob-cell');
  if(value===null||value===undefined||databaseBlobCellIsEmpty(value,type)){
    const empty=value===null||value===undefined;
    const label=document.createElement('span');label.className='db-blob-static';
    label.textContent=empty?'null':'[EMPTY]';
    td.classList.add(empty?'db-blob-null':'db-blob-empty');
    td.append(label);
    // Intentionally no event handler, button, double-click viewer or editable cell.
    return true;
  }
  const button=document.createElement('button');button.type='button';button.className='db-blob-button';
  button.textContent='[BLOB]';button.title='View binary value as Hex / ASCII';
  button.onclick=event=>{event.preventDefault();event.stopPropagation();openDatabaseBlobViewer(name,value);};
  td.append(button);return true;
}

function renderQueryValuePreview(td,value,onOpen){
  td.classList.add('db-long-text-cell');
  const preview=document.createElement('div');preview.className='db-long-text-preview';
  const text=document.createElement('span');text.className='db-long-text-preview-text';text.textContent=(value===null||value===undefined?'NULL':(typeof value==='object'?JSON.stringify(value):String(value))).replace(/[\r\n]+/g,' ');
  const open=document.createElement('button');open.type='button';open.className='db-long-text-open';open.textContent='…';open.title='Open full value';
  open.onclick=event=>{event.preventDefault();event.stopPropagation();onOpen?.();};
  preview.append(text,open);td.append(preview);
}

function resultCell(view,result,rowIndex,columnIndex){
  const value=queryCellValue(view,result,rowIndex,columnIndex);
  const column=result?.columns?.[columnIndex]||{};
  const editColumn=result?.edit?.columns?.[columnIndex]||column;
  const editable=Boolean(result?.edit?.editable)&&editColumn?.editable!==false&&Boolean(result?.edit?.row_identities?.[rowIndex]);
  const popupOnly=shouldUseQueryValuePopup(value,editColumn?.type||column?.type||'');
  const td=document.createElement('td');td.dataset.rowIndex=String(rowIndex);td.dataset.columnIndex=String(columnIndex);
  if(view.queryDirtyRows?.get(rowIndex)?.has(editColumn?.name||column?.name))td.classList.add('db-query-dirty');
  const openViewer=()=>openQueryValueViewer(editColumn?.name||column?.name||'Value',value,{
    editable,
    columnType:editColumn?.type||column?.type||'',
    nullable:editColumn?.nullable!==false,
    onSave:next=>{setQueryDirtyCell(view,result,rowIndex,columnIndex,next);renderResult(view,result,view.queryElapsed,{preserveDirty:true});}
  });
  if(renderDatabaseBlobCell(td,editColumn?.name||column?.name||'Value',value,editColumn?.type||column?.type||''))return td;
  if(popupOnly){
    if(editable)td.classList.add('db-query-editable','db-query-popup-editable');
    renderQueryValuePreview(td,value,openViewer);
    td.ondblclick=event=>{event.preventDefault();openViewer();};
    return td;
  }
  if(value===null||value===undefined){td.textContent='NULL';td.classList.add('db-null');}
  else if(typeof value==='object')td.textContent=JSON.stringify(value);
  else td.textContent=String(value);
  if(editable){
    td.contentEditable='true';td.spellcheck=false;td.classList.add('db-query-editable');
    td.addEventListener('focus',()=>{if(td.classList.contains('db-null')){td.textContent='';td.classList.remove('db-null');}});
    td.addEventListener('keydown',event=>{
      if(event.key==='Escape'){event.preventDefault();renderResult(view,result,view.queryElapsed,{preserveDirty:true});return;}
      if(event.key==='Enter'&&!event.shiftKey){event.preventDefault();td.blur();}
    });
    td.addEventListener('blur',()=>{
      try{
        const next=parseQueryEditedValue(td.textContent,value,editColumn?.type||column?.type||'');
        setQueryDirtyCell(view,result,rowIndex,columnIndex,next);
        renderResult(view,result,view.queryElapsed,{preserveDirty:true});
      }catch(error){app.showError(error);renderResult(view,result,view.queryElapsed,{preserveDirty:true});}
    });
  }
  return td;
}

async function applyQueryChanges(view,result){
  const edit=result?.edit;
  if(!edit?.editable)throw new Error(edit?.editability_reason||'This query result is read-only');
  const mutations=[];
  for(const [rowIndex,changes] of view.queryDirtyRows||[]){
    if(!changes?.size)continue;
    const identity=edit.row_identities?.[rowIndex];
    if(!identity)throw new Error('Editable query row identity is unavailable');
    mutations.push({action:'update',identity,values:Object.fromEntries(changes)});
  }
  for(const values of view.queryNewRows||[]){
    if(!values||Object.keys(values).length===0)throw new Error('Enter at least one value for every new row before applying changes');
    mutations.push({action:'insert',values:{...values}});
  }
  if(!mutations.length)return;
  const response=await sessionRequest(view.meta.id,'mutate_rows',{
    catalog:edit.catalog||view.catalog.value||'',
    schema:edit.schema||'',
    kind:edit.kind||'table',
    name:edit.name,
    mutations
  });
  const items=Array.isArray(response?.results)?response.results:null;
  if(!items||items.length!==mutations.length){
    view.queryDirtyRows?.clear?.();
    view.queryNewRows=[];
    await refreshQueryResult(view);
    throw new Error('Database adapter returned an incomplete query mutation result; query was reloaded');
  }
  const errors=items.filter(item=>item?.error);
  view.queryDirtyRows?.clear?.();
  view.queryNewRows=[];
  await refreshQueryResult(view);
  if(errors.length)throw new Error(errors.map(item=>(item.action||'update')+': '+(item.error?.message||item.error?.code||'failed')).join('\n'));
}


const DB_GRID_COLUMN_MIN_WIDTH=72;
const DB_GRID_COLUMN_MAX_WIDTH=1600;
const DB_GRID_WIDTH_STORAGE_VERSION=1;

function dbColumnWidthStorageKey(view,mode,columns,{object=null,statement=''}={}){
  const root=view?.workbenchRoot||view||{};
  const pieces=[
    String(app.taskData?.workspace||'workspace'),
    String(root.meta?.profile_id||root.profile?.id||'profile'),
    String(mode),
    ...(mode==='table'
      ?[String(object?.catalog||root.catalog?.value||''),String(object?.kind||''),String(object?.name||'')]
      :[String(view.catalog?.value||root.catalog?.value||''),String(statement||'')]),
    ...columns.map((column,index)=>String(index)+':'+String(column?.name||'')+':'+String(column?.type||''))
  ];
  // Persist a short fingerprint, not SQL text or connection credentials.
  const value=pieces.join('\\u0000');
  let h1=2166136261,h2=0x9e3779b9;
  for(let i=0;i<value.length;i++){
    const code=value.charCodeAt(i);
    h1=Math.imul(h1^code,16777619);
    h2=Math.imul(h2^code,2246822519);
  }
  return 'taskdeck:db:grid-column-width:v'+DB_GRID_WIDTH_STORAGE_VERSION+':'+
    (h1>>>0).toString(36)+':'+(h2>>>0).toString(36);
}

function dbStoredColumnWidths(key,count){
  try{
    const data=JSON.parse(localStorage.getItem(key)||'null');
    if(!Array.isArray(data)||data.length!==count)return null;
    if(!data.every(n=>Number.isInteger(n)&&n>=DB_GRID_COLUMN_MIN_WIDTH&&n<=DB_GRID_COLUMN_MAX_WIDTH))return null;
    return data;
  }catch{return null;}
}

function installDBGridColumnResizers(table,columns,{view,mode='query',object=null,statement=''}={}){
  if(!table||!Array.isArray(columns)||!columns.length)return;
  const header=table.tHead?.rows?.[0];
  if(!header||header.cells.length!==columns.length+1)return;
  const columnCount=columns.length;
  const key=dbColumnWidthStorageKey(view,mode,columns,{object,statement});
  const saved=dbStoredColumnWidths(key,columnCount);
  const scroll=table.parentElement;
  const cells=Array.from(header.cells).slice(1);
  const defaults=cells.map((th,index)=>{
    const rendered=Math.round(th.getBoundingClientRect().width)||0;
    const estimate=Math.max(120,Math.min(220,Math.ceil(String(columns[index]?.name||'').length*7+38)));
    return Math.max(DB_GRID_COLUMN_MIN_WIDTH,Math.min(DB_GRID_COLUMN_MAX_WIDTH,rendered||estimate));
  });
  // Fill a wide viewport initially without relying on automatic table layout.
  if(scroll?.clientWidth){
    const sum=defaults.reduce((acc,width)=>acc+width,0)+44;
    const spare=Math.max(0,scroll.clientWidth-sum);
    if(spare){
      const perColumn=Math.floor(spare/columnCount);
      const remainder=spare%columnCount;
      defaults.forEach((width,i)=>{defaults[i]=Math.min(DB_GRID_COLUMN_MAX_WIDTH,width+perColumn+(i<remainder?1:0));});
    }
  }
  const widths=saved?saved.slice():defaults.slice();
  const colgroup=document.createElement('colgroup');
  const numberCol=document.createElement('col');numberCol.style.width='44px';colgroup.append(numberCol);
  const cols=widths.map(width=>{
    const col=document.createElement('col');col.style.width=width+'px';colgroup.append(col);return col;
  });
  table.insertBefore(colgroup,table.firstChild);
  table.classList.add('db-column-resized');
  table.style.tableLayout='fixed';
  table.style.minWidth='0';
  const applyWidths=()=>{
    cols.forEach((col,i)=>{col.style.width=widths[i]+'px';});
    table.style.width=(44+widths.reduce((sum,width)=>sum+width,0))+'px';
  };
  applyWidths();
  cells.forEach((th,index)=>{
    th.classList.add('db-resizable-column');
    const handle=document.createElement('span');
    handle.className='db-column-resize-handle';
    handle.tabIndex=0;handle.setAttribute('role','separator');
    handle.setAttribute('aria-orientation','vertical');
    handle.setAttribute('aria-label','Resize column '+String(columns[index]?.name||index+1));
    handle.title='Drag to resize · Double-click to reset · Arrow keys to resize';
    handle.setAttribute('aria-valuemin',String(DB_GRID_COLUMN_MIN_WIDTH));
    handle.setAttribute('aria-valuemax',String(DB_GRID_COLUMN_MAX_WIDTH));
    const updateWidthLabel=()=>{
      handle.setAttribute('aria-valuenow',String(widths[index]));
      handle.title='Width '+widths[index]+'px · Drag or use ←/→ · Double-click to reset';
    };
    updateWidthLabel();th.append(handle);
    let activePointer=null,startX=0,startWidth=0,changed=false;
    const resizeTo=value=>{
      const next=Math.max(DB_GRID_COLUMN_MIN_WIDTH,Math.min(DB_GRID_COLUMN_MAX_WIDTH,Math.round(value)));
      if(widths[index]===next)return;
      widths[index]=next;changed=true;applyWidths();updateWidthLabel();
    };
    const save=()=>{
      try{localStorage.setItem(key,JSON.stringify(widths));}catch(error){console.warn('Cannot save database column widths',error);}
    };
    const finish=event=>{
      if(activePointer===null||(event?.pointerId!==undefined&&event.pointerId!==activePointer))return;
      const pointer=activePointer;activePointer=null;
      try{handle.releasePointerCapture(pointer);}catch{}
      handle.classList.remove('dragging');
      document.body.classList.remove('db-column-resize-active');
      if(changed)save();
    };
    handle.addEventListener('pointerdown',event=>{
      if(event.button!==0||activePointer!==null)return;
      event.preventDefault();event.stopPropagation();
      activePointer=event.pointerId;startX=event.clientX;startWidth=widths[index];changed=false;
      handle.classList.add('dragging');document.body.classList.add('db-column-resize-active');
      try{handle.setPointerCapture(activePointer);}catch{}
    });
    handle.addEventListener('pointermove',event=>{
      if(activePointer===null||event.pointerId!==activePointer)return;
      event.preventDefault();
      resizeTo(startWidth+(event.clientX-startX));
    });
    handle.addEventListener('pointerup',event=>{event.preventDefault();event.stopPropagation();finish(event);});
    handle.addEventListener('pointercancel',finish);
    handle.addEventListener('lostpointercapture',finish);
    handle.addEventListener('click',event=>{event.preventDefault();event.stopPropagation();});
    handle.addEventListener('dblclick',event=>{
      event.preventDefault();event.stopPropagation();
      widths[index]=defaults[index];
      applyWidths();updateWidthLabel();save();
    });
    handle.addEventListener('keydown',event=>{
      if(event.key!=='ArrowLeft'&&event.key!=='ArrowRight')return;
      event.preventDefault();event.stopPropagation();
      changed=false;resizeTo(widths[index]+(event.key==='ArrowRight'?10:-10));if(changed)save();
    });
  });
}

function renderResult(view,result,elapsed,{preserveDirty=false}={}){
  view.result.replaceChildren();
  view.result.classList.toggle('has-edit-tools',Boolean(result?.edit));
  view.queryResult=result;
  view.queryElapsed=elapsed;
  if(!preserveDirty||!(view.queryDirtyRows instanceof Map))view.queryDirtyRows=new Map();
  if(!preserveDirty||!Array.isArray(view.queryNewRows))view.queryNewRows=[];
  if(!preserveDirty||!(view.querySelectedRows instanceof Set)){view.querySelectedRows=new Set();view.querySelectionAnchor=null;}
  const status=document.createElement('div');status.className='db-result-status';
  const columns=Array.isArray(result?.columns)?result.columns:[];
  const rows=Array.isArray(result?.rows)?result.rows:[];
  const displayIndexes=queryDisplayRowIndexes(view,result);
  const parts=[rows.length+' row'+(rows.length===1?'':'s')];
  if(displayIndexes.length!==rows.length)parts.push('shown '+displayIndexes.length);
  if(result?.truncated)parts.push('truncated');
  if(Number.isFinite(result?.affected_rows))parts.push('affected '+result.affected_rows);
  if(Number.isFinite(elapsed))parts.push(elapsed+' ms');
  if(result?.edit?.editable)parts.push('editable');
  else if(result?.edit?.editability_reason)parts.push('read-only');
  status.dataset.base=parts.join(' · ');
  status.textContent=status.dataset.base;
  if(result?.edit?.editability_reason)status.title=result.edit.editability_reason;
  view.result.append(status);
  if(result?.edit){
    const tools=document.createElement('div');tools.className='db-result-edit-tools';
    const info=document.createElement('div');info.className='db-result-edit-info';
    const pending=queryPendingCount(view);
    info.textContent=result.edit.editable
      ?((result.edit.catalog?result.edit.catalog+'.':'')+result.edit.name+(pending?' · '+pending+' pending':''))
      :(result.edit.editability_reason||'Query result is read-only');
    tools.append(info);
    if(result.edit.editable){
      const add=document.createElement('button');add.type='button';add.textContent='Add row';add.onclick=()=>addQueryRow(view,result);
      const revert=document.createElement('button');revert.type='button';revert.textContent='Revert';revert.disabled=pending===0;
      revert.onclick=()=>{view.queryDirtyRows.clear();view.queryNewRows=[];renderResult(view,result,elapsed,{preserveDirty:true});};
      const apply=document.createElement('button');apply.type='button';apply.className='db-result-apply';apply.textContent='Apply changes';apply.disabled=pending===0;
      apply.onclick=async()=>{
        apply.disabled=true;
        try{await applyQueryChanges(view,result);}
        catch(error){app.showError(error);if(apply.isConnected&&queryPendingCount(view)>0)apply.disabled=false;}
      };
      tools.append(add,revert,apply);
    }
    view.result.append(tools);
  }
  if(!columns.length){
    const empty=document.createElement('div');empty.className='task-connection-empty';empty.textContent='Statement completed with no tabular result';view.result.append(empty);return;
  }
  const table=document.createElement('table');table.className='db-result-table';
  const thead=document.createElement('thead');const header=document.createElement('tr');
  const selectAll=document.createElement('th');selectAll.className='db-row-number';selectAll.dataset.selectAll='1';selectAll.textContent='☐';selectAll.title='Select all rows in current result';
  selectAll.onclick=event=>{event.preventDefault();toggleSelectAllQueryRows(view,result);};
  selectAll.oncontextmenu=event=>{
    event.preventDefault();event.stopPropagation();
    const helper=globalThis.TaskMenuDatabaseWorkbench;
    if(typeof helper?.showContextMenu!=='function')return;
    const selected=querySelectedRowIndexes(view,result).length;
    helper.showContextMenu(helper.gridContextMenuItems(
      [{label:selected?'Clear row selection':'Select all visible rows',action:()=>toggleSelectAllQueryRows(view,result)}],
      queryCopyMenuItems(view,result),
      queryGridActionMenuItems(view,result)
    ),event.clientX,event.clientY);
  };
  header.append(selectAll);
  const activeOrders=normalizeQueryOrder(view.queryOrder,columns.length);
  columns.forEach((column,columnIndex)=>{
    const th=document.createElement('th');th.textContent=column?.name||'';if(column?.type)th.title=column.type;
    const orderIndex=activeOrders.findIndex(order=>order.columnIndex===columnIndex);
    if(orderIndex>=0){
      const order=activeOrders[orderIndex];
      th.textContent+=' '+(order.direction==='desc'?'▼':'▲')+(activeOrders.length>1?String(orderIndex+1):'');
    }
    th.style.cursor='pointer';th.onclick=()=>toggleQueryHeaderOrder(view,result,columnIndex);header.append(th);
  });
  thead.append(header);table.append(thead);
  const tbody=document.createElement('tbody');
  displayIndexes.forEach(rowIndex=>{const row=rows[rowIndex];
    const tr=document.createElement('tr');tr.dataset.rowIndex=String(rowIndex);
    if(view.querySelectedRows?.has(rowIndex))tr.classList.add('db-selected');
    const rowNo=document.createElement('td');rowNo.className='db-row-number';rowNo.textContent=String(rowIndex+1);rowNo.title='Click to select row · Ctrl/Cmd-click multi-select · Shift-click range';
    rowNo.onclick=event=>{event.preventDefault();selectQueryRow(view,result,rowIndex,event);};
    rowNo.oncontextmenu=event=>{
      event.preventDefault();event.stopPropagation();
      if(!view.querySelectedRows?.has(rowIndex))selectQueryRow(view,result,rowIndex,{});
      const helper=globalThis.TaskMenuDatabaseWorkbench;
      if(typeof helper?.showContextMenu!=='function')return;
      helper.showContextMenu(helper.gridContextMenuItems(
        queryCopyMenuItems(view,result),
        queryGridActionMenuItems(view,result)
      ),event.clientX,event.clientY);
    };
    tr.append(rowNo);
    (Array.isArray(row)?row:[]).forEach((_,columnIndex)=>{
      const td=resultCell(view,result,rowIndex,columnIndex);
      td.oncontextmenu=event=>{event.preventDefault();event.stopPropagation();showQueryContextMenu(view,result,rowIndex,columnIndex,event.clientX,event.clientY);};
      tr.append(td);
    });
    tbody.append(tr);
  });
  (view.queryNewRows||[]).forEach((values,newIndex)=>{
    const tr=document.createElement('tr');tr.className='db-query-new-row';
    const rowNo=document.createElement('td');rowNo.className='db-row-number';rowNo.textContent='+';
    rowNo.title='New row';tr.append(rowNo);
    columns.forEach((column,columnIndex)=>{
      const editColumn=result?.edit?.columns?.[columnIndex]||column;
      const td=document.createElement('td');td.classList.add('db-query-editable');
      const has=Object.prototype.hasOwnProperty.call(values,editColumn?.name||column?.name);
      const value=has?values[editColumn?.name||column?.name]:null;
      const popupOnly=shouldUseQueryValuePopup(value,editColumn?.type||column?.type||'');
      const openViewer=()=>openQueryValueViewer(editColumn?.name||column?.name||'Value',value,{
        editable:true,
        columnType:editColumn?.type||column?.type||'',
        nullable:editColumn?.nullable!==false,
        onSave:next=>{setQueryNewCell(view,result,newIndex,columnIndex,next);renderResult(view,result,view.queryElapsed,{preserveDirty:true});}
      });
      if(popupOnly){
        td.classList.add('db-query-popup-editable');renderQueryValuePreview(td,value,openViewer);
        td.ondblclick=event=>{event.preventDefault();openViewer();};
      }else{
        td.textContent=has?(value===null?'NULL':String(value)):'';
        if(has&&value===null)td.classList.add('db-null');
        td.contentEditable='true';td.spellcheck=false;
        td.addEventListener('focus',()=>{if(td.classList.contains('db-null')){td.textContent='';td.classList.remove('db-null');}});
        td.addEventListener('keydown',event=>{if(event.key==='Escape'){event.preventDefault();renderResult(view,result,view.queryElapsed,{preserveDirty:true});return;}if(event.key==='Enter'&&!event.shiftKey){event.preventDefault();td.blur();}});
        td.addEventListener('blur',()=>{
          try{
            const text=td.textContent;
            if(text==='')delete values[editColumn?.name||column?.name];
            else setQueryNewCell(view,result,newIndex,columnIndex,parseQueryEditedValue(text,'',editColumn?.type||column?.type||''));
            renderResult(view,result,view.queryElapsed,{preserveDirty:true});
          }catch(error){app.showError(error);renderResult(view,result,view.queryElapsed,{preserveDirty:true});}
        });
      }
      td.oncontextmenu=event=>{
        event.preventDefault();event.stopPropagation();
        const helper=globalThis.TaskMenuDatabaseWorkbench;
        if(typeof helper?.showContextMenu!=='function')return;
        helper.showContextMenu(helper.gridContextMenuItems(
          queryGridActionMenuItems(view,result),
          [
            {label:'Open Value in Editor',action:openViewer},
            {label:'Remove New Row',danger:true,action:()=>{view.queryNewRows.splice(newIndex,1);renderResult(view,result,view.queryElapsed,{preserveDirty:true});}}
          ]
        ),event.clientX,event.clientY);
      };
      tr.append(td);
    });
    tbody.append(tr);
  });
  table.append(tbody);view.result.append(table);
  installDBGridColumnResizers(table,columns,{
    view,mode:'query',statement:String(view.resultStatement||view.lastExecutedStatement||'')
  });
  syncQuerySelection(view,result);
}

function splitSQLStatements(script,kind='mysql'){
  const sqlite=String(kind).toLowerCase()==='sqlite';
  const text=String(script||'');
  const statements=[];let start=0;let quote='';let lineComment=false;let blockComment=false;let segmentHasCode=false;
  const push=end=>{
    const statement=text.slice(start,end).trim();
    if(statement&&segmentHasCode)statements.push(statement);
    start=end+1;segmentHasCode=false;
  };
  for(let i=0;i<text.length;i++){
    const ch=text[i],next=text[i+1]||'';
    if(lineComment){
      if(ch==='\n'||ch==='\r')lineComment=false;
      continue;
    }
    if(blockComment){
      if(ch==='*'&&next==='/'){blockComment=false;i++;}
      continue;
    }
    if(quote){
      if(!sqlite&&quote!=='\x60'&&ch==='\\'){i++;continue;}
      if(ch===quote){
        if(quote!==']'&&text[i+1]===quote){i++;continue;}
        quote='';
      }
      continue;
    }
    if(ch==='\''||ch==='"'||ch==='\x60'){quote=ch;segmentHasCode=true;continue;}
    if(sqlite&&ch==='['){quote=']';segmentHasCode=true;continue;}
    if(!sqlite&&ch==='#'){lineComment=true;continue;}
    if(ch==='-'&&next==='-'&&(sqlite||i+2>=text.length||/\s/.test(text[i+2]))){lineComment=true;i++;continue;}
    if(ch==='/'&&next==='*'){if(!sqlite&&(text[i+2]==='!'||/^m!/i.test(text.slice(i+2,i+4))))segmentHasCode=true;blockComment=true;i++;continue;}
    if(ch===';'){push(i);continue;}
    if(!/\s/.test(ch))segmentHasCode=true;
  }
  const tail=text.slice(start).trim();if(tail&&segmentHasCode)statements.push(tail);
  return statements;
}

function queryResultHasPendingChanges(view){
  if(queryPendingCount(view)>0)return true;
  return Array.isArray(view.queryResultContexts)&&view.queryResultContexts.some(ctx=>queryPendingCount(ctx)>0);
}

function activateQueryResult(owner,index){
  for(let i=0;i<(owner.queryResultContexts||[]).length;i++){
    const ctx=owner.queryResultContexts[i];
    ctx.resultTab?.classList.toggle('active',i===index);
    ctx.result?.classList.toggle('hidden',i!==index);
  }
  owner.activeQueryResult=index;
}

function createQueryResultContext(owner,statement,index){
  if(!owner.queryResultTabs){
    owner.result.replaceChildren();
    owner.result.classList.add('has-result-tabs');
    owner.queryResultTabs=document.createElement('div');owner.queryResultTabs.className='db-query-result-tabs';
    owner.queryResultPanels=document.createElement('div');owner.queryResultPanels.className='db-query-result-panels';
    owner.result.append(owner.queryResultTabs,owner.queryResultPanels);
    owner.queryResultContexts=[];
  }
  const tab=document.createElement('button');tab.type='button';tab.className='db-query-result-tab';tab.textContent='Result '+(index+1);
  tab.title=String(statement||'').replace(/\s+/g,' ').slice(0,240);
  const panel=document.createElement('div');panel.className='db-query-result-panel hidden';
  const ctx=Object.create(owner);
  Object.assign(ctx,{
    result:panel,
    resultTab:tab,
    queryResult:null,
    resultStatement:statement,
    resultOwner:owner,
    queryFilter:null,
    queryOrder:null,
    queryDirtyRows:new Map(),
    queryNewRows:[],
    querySelectedRows:new Set(),
    querySelectionAnchor:null,
    lastExecutedStatement:statement
  });
  owner.queryResultContexts.push(ctx);owner.queryResultTabs.append(tab);owner.queryResultPanels.append(panel);
  tab.onclick=()=>activateQueryResult(owner,index);
  tab.oncontextmenu=event=>{
    event.preventDefault();event.stopPropagation();
    activateQueryResult(owner,index);
    const helper=globalThis.TaskMenuDatabaseWorkbench;
    if(typeof helper?.showContextMenu!=='function')return;
    const ready=Boolean(ctx.queryResult);
    helper.showContextMenu(helper.gridContextMenuItems(
      ready?queryCopyMenuItems(ctx,ctx.queryResult):[],
      [
        {label:'Export this result…',disabled:!ready,action:()=>exportQueryData(ctx,ctx.queryResult,{defaultScope:'current'})},
        {label:'Export all results…',disabled:!ready||owner.queryResultContexts.length<2,action:()=>exportQueryData(ctx,ctx.queryResult,{defaultScope:'all-results'})}
      ]
    ),event.clientX,event.clientY);
  };
  if(index===0)activateQueryResult(owner,0);
  return ctx;
}

function renderQueryResultError(view,error,elapsed){
  view.queryResult=null;
  view.result.replaceChildren();
  const status=document.createElement('div');status.className='db-result-status';
  status.textContent='ERROR'+(Number.isFinite(elapsed)?' · '+elapsed+' ms':'');
  const message=document.createElement('div');message.className='db-query-result-error';message.textContent=String(error?.message||error||'Query failed');
  view.result.append(status,message);
}
function renderQueryCanceled(view,elapsed){
  view.queryResult=null;
  view.result.replaceChildren();
  const status=document.createElement('div');status.className='db-result-status';
  status.textContent='CANCELED'+(Number.isFinite(elapsed)?' · '+elapsed+' ms':'');
  view.result.append(status);
}

function explainStatementFor(view,statement,analyze){
  statement=String(statement||'').trim();
  if(!statement)throw new Error('Enter or select one statement to explain');
  const statements=splitSQLStatements(statement,view.meta?.adapter_kind);
  if(statements.length!==1)throw new Error('Explain works on exactly one SQL statement at a time');
  statement=statements[0];
  const kind=String(view.meta?.adapter_kind||'').toLowerCase();
  if(kind==='sqlite'){
    if(analyze)throw new Error('SQLite exposes EXPLAIN QUERY PLAN; EXPLAIN ANALYZE is not supported by this adapter');
    return 'EXPLAIN QUERY PLAN '+statement;
  }
  if(kind==='mysql'){
    if(analyze&&!/^(select|with)\b/i.test(statement))throw new Error('Explain Analyze is limited to SELECT/WITH statements because it executes the query');
    return (analyze?'EXPLAIN ANALYZE ':'EXPLAIN ')+statement;
  }
  throw new Error('Explain is available for MySQL/MariaDB and SQLite only');
}

function resultColumnNames(result){
  return (Array.isArray(result?.columns)?result.columns:[]).map(column=>String(column?.name||''));
}
function resultRowsAsObjects(result){
  const names=resultColumnNames(result);
  return (Array.isArray(result?.rows)?result.rows:[]).map(row=>{
    if(row&&typeof row==='object'&&!Array.isArray(row))return row;
    const values=Array.isArray(row)?row:[];
    return Object.fromEntries(names.map((name,index)=>[name,values[index]]));
  });
}
function explainNode(label,meta='',children=[]){
  return {label:String(label||'Plan step'),meta:String(meta||''),children:Array.isArray(children)?children:[]};
}
function sqliteExplainTree(result){
  const rows=resultRowsAsObjects(result);
  const nodes=new Map(),roots=[];
  for(const row of rows){
    const id=Number(row.id??row.selectid??row.select_id);
    const parent=Number(row.parent??row.order??-1);
    const label=String(row.detail??row['QUERY PLAN']??JSON.stringify(row));
    const node={id:Number.isFinite(id)?id:nodes.size+1,parent:Number.isFinite(parent)?parent:-1,...explainNode(label,'id '+(Number.isFinite(id)?id:'?'))};
    nodes.set(node.id,node);
  }
  for(const node of nodes.values()){
    if(node.parent>=0&&node.parent!==node.id&&nodes.has(node.parent))nodes.get(node.parent).children.push(node);
    else roots.push(node);
  }
  return roots.length?roots:[explainNode('SQLite query plan','No plan rows')];
}
function mysqlExplainTree(result){
  const rows=resultRowsAsObjects(result);
  if(resultColumnNames(result).length===1&&rows.length){
    const key=resultColumnNames(result)[0];
    const lines=rows.map(row=>String(row[key]??'')).filter(Boolean);
    const roots=[],stack=[];
    for(const raw of lines){
      const indent=(raw.match(/^\s*/)?.[0].length||0)+((raw.match(/^\s*->/)?.[0].length||0)>0?2:0);
      const label=raw.replace(/^\s*->\s*/,'').trim()||raw.trim();
      const node=explainNode(label,'');
      while(stack.length&&stack[stack.length-1].indent>=indent)stack.pop();
      if(stack.length)stack[stack.length-1].node.children.push(node);else roots.push(node);
      stack.push({indent,node});
    }
    return roots.length?roots:[explainNode('MySQL EXPLAIN ANALYZE','No plan rows')];
  }
  const groups=new Map(),order=[];
  for(const row of rows){
    const id=String(row.id??'?'),selectType=String(row.select_type??'SELECT');
    const groupKey=id+'\u0000'+selectType;
    if(!groups.has(groupKey)){
      const group=explainNode('SELECT '+id+' · '+selectType,'');
      groups.set(groupKey,group);order.push(group);
    }
    const table=String(row.table??'(no table)');
    const access=String(row.type??'');
    const label=table+(access?' · '+access:'');
    const meta=[
      row.key&&('key='+row.key),row.possible_keys&&('possible='+row.possible_keys),
      row.rows!=null&&('rows='+row.rows),row.filtered!=null&&('filtered='+row.filtered),
      row.Extra&&('extra='+row.Extra)
    ].filter(Boolean).join(' · ');
    groups.get(groupKey).children.push(explainNode(label,meta));
  }
  return order.length?order:[explainNode('MySQL query plan','No plan rows')];
}
function renderExplainTreeList(nodes){
  const ul=document.createElement('ul');ul.className='db-explain-tree';
  for(const node of nodes){
    const li=document.createElement('li');
    const card=document.createElement('div');card.className='db-explain-node';
    const label=document.createElement('div');label.className='db-explain-label';label.textContent=node.label;
    card.append(label);
    if(node.meta){const meta=document.createElement('div');meta.className='db-explain-meta';meta.textContent=node.meta;card.append(meta);}
    li.append(card);
    if(node.children?.length)li.append(renderExplainTreeList(node.children));
    ul.append(li);
  }
  return ul;
}
function renderExplainResult(view,result,elapsed,{analyze=false}={}){
  view.result.replaceChildren();view.result.classList.remove('has-result-tabs','has-edit-tools');
  const wrap=document.createElement('div');wrap.className='db-explain-wrap';
  const head=document.createElement('div');head.className='db-explain-head';
  const adapter=String(view.meta?.adapter_kind||'').toLowerCase();
  head.textContent=(analyze?'EXPLAIN ANALYZE':'EXPLAIN')+' · '+adapter+(Number.isFinite(elapsed)?' · '+elapsed+' ms':'');
  const tree=adapter==='sqlite'?sqliteExplainTree(result):mysqlExplainTree(result);
  wrap.append(head,renderExplainTreeList(tree));
  const raw=document.createElement('details');raw.className='db-explain-raw';
  const summary=document.createElement('summary');summary.textContent='Raw plan result';
  const pre=document.createElement('pre');pre.textContent=JSON.stringify({columns:result?.columns||[],rows:result?.rows||[]},null,2);
  raw.append(summary,pre);wrap.append(raw);view.result.append(wrap);
}

async function explainQuery(view,analyze=false){
  const owner=view.resultOwner||view;
  if(owner.queryAbortController)throw new Error('A database query is already running');
  const statement=explainStatementFor(owner,queryEditorExecutionText(owner),analyze);
  const maxRows=Math.max(1,Math.min(1000,Number(owner.maxRows.value)||100));
  const payload={statement,max_rows:maxRows};if(owner.catalog.value)payload.catalog=owner.catalog.value;
  const controller=new AbortController();owner.queryAbortController=controller;
  const cancelable=databaseSupports(owner,'cancel');
  owner.run.disabled=!cancelable;owner.run.textContent=cancelable?'Cancel':'Running…';
  owner.explain.disabled=true;owner.explainAnalyze.disabled=true;
  const started=performance.now();
  try{
    const result=await sessionRequest(owner.meta.id,'execute',payload,{signal:controller.signal});
    owner.resultStatement=statement;
    renderExplainResult(owner,result,Math.round(performance.now()-started),{analyze});
  }catch(error){
    if(analyze&&owner.meta.adapter_kind==='mysql'&&/syntax|not supported|unsupported|1064/i.test(String(error?.message||error))){
      owner.explainAnalyze.hidden=true;
      owner.explainAnalyze.title='EXPLAIN ANALYZE is not supported by this MySQL/MariaDB server';
      throw new Error('EXPLAIN ANALYZE is not supported by this MySQL/MariaDB server');
    }
    if(controller.signal.aborted){renderQueryCanceled(owner,Math.round(performance.now()-started));return;}
    throw error;
  }finally{
    if(owner.queryAbortController===controller)owner.queryAbortController=null;
    owner.run.disabled=false;owner.run.textContent='Run';owner.explain.disabled=false;owner.explainAnalyze.disabled=false;
  }
}

async function refreshQueryResult(view){
  if(view.batchResult)throw new Error('SQL block results depend on their original session. Run the block explicitly to refresh.');
  if(!view.resultStatement)return executeQuery(view);
  if(queryPendingCount(view)>0&&!confirm('Discard unsaved query result changes and refresh this result?'))return;
  const maxRows=Math.max(1,Math.min(1000,Number(view.maxRows.value)||100));
  const payload={statement:view.resultStatement,max_rows:maxRows};
  if(view.catalog.value)payload.catalog=view.catalog.value;
  const started=performance.now();
  const result=await sessionRequest(view.meta.id,'execute',payload);
  renderResult(view,result,Math.round(performance.now()-started));
}

async function executeQuery(view,{discardPending=false}={}){
  const owner=view.resultOwner||view;
  if(owner.queryAbortController){
    owner.queryAbortController.abort();
    return;
  }
  if(!discardPending&&queryResultHasPendingChanges(owner)&&!confirm('Discard unsaved query result changes and run again?'))return;
  const script=queryEditorExecutionText(owner).trim();
  if(!script)throw new Error('Enter a database statement or select SQL to run');
  const statements=relationalQueryEditor(owner)?splitSQLStatements(script,owner.meta?.adapter_kind):[script];
  if(!statements.length)throw new Error('Enter a database statement first');
  if(owner.lastExecutedStatement&&owner.lastExecutedStatement!==script){owner.queryFilter=null;owner.queryOrder=null;owner.querySelectedRows?.clear?.();}
  owner.lastExecutedStatement=script;
  owner.queryDirtyRows=new Map();owner.queryNewRows=[];owner.querySelectedRows=new Set();owner.querySelectionAnchor=null;
  owner.queryFilter=null;owner.queryOrder=null;
  const maxRows=Math.max(1,Math.min(1000,Number(owner.maxRows.value)||100));
  const controller=new AbortController();owner.queryAbortController=controller;
  const cancelable=databaseSupports(owner,'cancel');
  owner.run.disabled=!cancelable;owner.run.textContent=cancelable?'Cancel':(statements.length>1?'Running 1/'+statements.length+'…':'Running…');
  owner.explain.disabled=true;owner.explainAnalyze.disabled=true;
  owner.queryResultTabs=null;owner.queryResultPanels=null;owner.queryResultContexts=[];owner.queryResult=null;owner.batchResult=false;owner.resultStatement='';
  const historyStarted=performance.now();
  let historyStatus='success',historyError='';
  try{
    if(statements.length===1){
      owner.result.classList.remove('has-result-tabs');
      owner.result.replaceChildren();
      const started=performance.now();
      const payload={statement:statements[0],max_rows:maxRows};
      if(owner.catalog.value)payload.catalog=owner.catalog.value;
      const result=await sessionRequest(owner.meta.id,'execute',payload,{signal:controller.signal});
      owner.resultStatement=statements[0];
      renderResult(owner,result,Math.round(performance.now()-started));
      return;
    }
    owner.result.classList.add('has-result-tabs');
    owner.result.replaceChildren();
    owner.batchResult=true;
    if(!databaseSupports(owner,'execute_batch'))throw new Error('This adapter does not support same-session SQL blocks; update TaskDeck.');
    const payload={statements,max_rows:maxRows};
    if(owner.catalog.value)payload.catalog=owner.catalog.value;
    const batch=await sessionRequest(owner.meta.id,'execute_batch',payload,{signal:controller.signal});
    if(!batch||!Array.isArray(batch.results))throw new Error('Invalid SQL block response');
    const elapsed=Math.round(performance.now()-historyStarted);
    const summary=createQueryResultContext(owner,script,0);
    summary.batchResult=true;summary.resultTab.textContent='SQL block';
    if(batch.error){
      const message=(batch.error_index?'Statement '+batch.error_index+': ':'')+batch.error;
      historyStatus='failed';historyError=message;
      renderQueryResultError(summary,message+' — earlier committed statements may remain applied.',elapsed);
    }else{
      const status=document.createElement('div');status.className='db-result-status';
      status.textContent='SQL block completed · '+statements.length+' statements · '+elapsed+' ms';
      summary.result.append(status);
      const note=document.createElement('div');note.className='db-result-status';
      note.textContent='Statements executed in one database session. Result sets are shown in separate tabs. Transactions left open at session close are not committed.';
      summary.result.append(note);
    }
    for(const item of batch.results){
      const index=owner.queryResultContexts.length;
      const ctx=createQueryResultContext(owner,item.statement||'',index);
      ctx.batchResult=true;
      if(item.index)ctx.resultTab.textContent='Statement '+item.index;
      renderResult(ctx,item.result,elapsed);
    }
    activateQueryResult(owner,batch.error?0:(batch.results.length?1:0));
    if(batch.error)throw new Error(historyError);

  }catch(error){
    if(controller.signal.aborted){
      historyStatus='canceled';historyError='Query canceled';
      if(statements.length===1||!owner.queryResultContexts.length)renderQueryCanceled(owner,null);
      return;
    }
    historyStatus='failed';historyError=String(error?.message||error);
    if(statements.length===1||!owner.queryResultContexts.length)renderQueryResultError(owner,error,Math.round(performance.now()-historyStarted));
    throw error;
  }finally{
    if(owner.queryAbortController===controller)owner.queryAbortController=null;
    owner.run.disabled=false;owner.run.textContent='Run';owner.explain.disabled=false;owner.explainAnalyze.disabled=false;
    try{
      recordQueryHistory(owner,{
        statement:script,
        durationMS:performance.now()-historyStarted,
        status:historyStatus,
        error:historyError
      });
    }catch(error){console.warn('Cannot record database query history',error);}
  }
}

function objectDetailScalar(value){
  if(value===null||value===undefined)return 'NULL';
  if(typeof value==='boolean')return value?'YES':'NO';
  if(typeof value==='string'||typeof value==='number'||typeof value==='bigint')return String(value);
  return '';
}

function objectDetailSection(container,titleText){
  const section=document.createElement('div');section.className='db-object-detail-section';
  const title=document.createElement('div');title.className='db-object-detail-section-title';title.textContent=titleText;
  section.append(title);container.append(section);return section;
}

function objectDetailLine(section,text,{primary=false,muted=false}={}){
  const line=document.createElement('div');line.className='db-object-detail-line'+(primary?' db-object-detail-primary':'')+(muted?' db-object-detail-muted':'');
  line.textContent=text;section.append(line);return line;
}

function objectDetailGeneric(section,key,value,depth=0){
  if(value===null||value===undefined||['string','number','boolean','bigint'].includes(typeof value)){
    objectDetailLine(section,key+': '+objectDetailScalar(value));return;
  }
  if(Array.isArray(value)){
    if(!value.length){objectDetailLine(section,key+': none',{muted:true});return;}
    if(value.every(item=>item===null||['string','number','boolean','bigint'].includes(typeof item))){
      objectDetailLine(section,key+': '+value.map(objectDetailScalar).join(', '));return;
    }
    objectDetailLine(section,key+':');
    value.slice(0,100).forEach((item,index)=>{
      if(item&&typeof item==='object'&&!Array.isArray(item)){
        const parts=Object.entries(item).filter(([,entry])=>entry===null||['string','number','boolean','bigint'].includes(typeof entry)).map(([name,entry])=>name+'='+objectDetailScalar(entry));
        objectDetailLine(section,'  '+(index+1)+'. '+(parts.join(' · ')||'item'));
      }else objectDetailLine(section,'  '+(index+1)+'. '+objectDetailScalar(item));
    });
    return;
  }
  if(typeof value==='object'){
    objectDetailLine(section,key+':');
    if(depth>=1){objectDetailLine(section,'  '+Object.keys(value).join(', '),{muted:true});return;}
    for(const [childKey,childValue] of Object.entries(value))objectDetailGeneric(section,'  '+childKey,childValue,depth+1);
  }
}

function renderObjectDetail(view,object,detail){
  view.detail.replaceChildren();
  const kindText=String(detail?.kind||object?.kind||'object');
  const nameText=String(detail?.name||object?.name||'');
  const head=document.createElement('div');head.className='db-object-detail-head';
  const kind=document.createElement('span');kind.className='db-object-detail-kind';kind.textContent=kindText;
  const name=document.createElement('span');name.className='db-object-detail-name';name.textContent=nameText;name.title=nameText;
  head.append(kind,name);view.detail.append(head);

  const location=[detail?.catalog||object?.catalog||view.catalog?.value||'',detail?.schema||object?.schema||''].filter(Boolean).join(' / ');
  if(location){
    const meta=document.createElement('div');meta.className='db-object-detail-meta';meta.textContent='Database: '+location;view.detail.append(meta);
  }

  const columns=Array.isArray(detail?.columns)?detail.columns:[];
  const indexes=Array.isArray(detail?.indexes)?detail.indexes:(Array.isArray(detail?.detail?.indexes)?detail.detail.indexes:[]);
  const keyFlags=new Map();
  for(const index of indexes){
    const columnName=String(index?.column_name??index?.key??'').trim();if(!columnName)continue;
    const flags=keyFlags.get(columnName.toLowerCase())||new Set();
    if(String(index?.name||'').toUpperCase()==='PRIMARY')flags.add('PK');
    else if(index?.unique===true)flags.add('UNIQUE');
    keyFlags.set(columnName.toLowerCase(),flags);
  }

  if(columns.length){
    const section=objectDetailSection(view.detail,'Columns ('+columns.length+')');
    for(const column of columns){
      const columnName=String(column?.name||'');
      const parts=[columnName];
      if(column?.type)parts.push(String(column.type));
      const flags=keyFlags.get(columnName.toLowerCase())||new Set();
      if(column?.primary_key)flags.add('PK');
      for(const flag of flags)parts.push(flag);
      const nullable=typeof column?.nullable==='boolean'?column.nullable:(typeof column?.not_null==='boolean'?!column.not_null:null);
      if(nullable!==null)parts.push(nullable?'NULL':'NOT NULL');
      if(Object.prototype.hasOwnProperty.call(column||{},'default'))parts.push('DEFAULT '+objectDetailScalar(column.default));
      if(column?.extra)parts.push(String(column.extra));
      objectDetailLine(section,parts.join(' · '),{primary:flags.has('PK')});
    }
  }

  if(indexes.length){
    const section=objectDetailSection(view.detail,'Indexes / Keys ('+indexes.length+')');
    for(const index of indexes){
      const parts=[String(index?.name||'index')];
      const column=index?.column_name??index?.key;if(column)parts.push(String(column));
      if(index?.unique===true)parts.push('UNIQUE');
      if(index?.type||index?.index_type||index?.origin)parts.push(String(index.type||index.index_type||index.origin));
      if(index?.sequence!==undefined||index?.seq!==undefined)parts.push('#'+String(index.sequence??index.seq));
      objectDetailLine(section,parts.join(' · '),{primary:String(index?.name||'').toUpperCase()==='PRIMARY'});
    }
  }

  if(detail?.sql){
    const section=objectDetailSection(view.detail,'Definition');
    const pre=document.createElement('pre');pre.className='db-object-detail-sql';pre.textContent=String(detail.sql);section.append(pre);
  }

  const handled=new Set(['kind','name','catalog','schema','columns','indexes','sql','truncated','detail']);
  const extras=Object.entries(detail||{}).filter(([key,value])=>!handled.has(key)&&value!==undefined);
  if(detail?.detail&&typeof detail.detail==='object'&&!Array.isArray(detail.detail)){
    for(const [key,value] of Object.entries(detail.detail)){
      if(key==='indexes')continue;
      extras.push([key,value]);
    }
  }
  if(extras.length){
    const section=objectDetailSection(view.detail,'Additional info');
    for(const [key,value] of extras)objectDetailGeneric(section,key,value);
  }
  if(detail?.truncated){
    const section=objectDetailSection(view.detail,'Notice');objectDetailLine(section,'Metadata was truncated by the database adapter.',{muted:true});
  }
  if(!columns.length&&!indexes.length&&!detail?.sql&&!extras.length){
    const section=objectDetailSection(view.detail,'Details');objectDetailLine(section,'No additional structure information is available.',{muted:true});
  }

  for(const button of view.objects.querySelectorAll('.db-object'))button.classList.toggle('selected',button.dataset.name===object.name);
}

async function describeObject(view,object){
  const payload={name:object.name,kind:object.kind};
  if(view.catalog.value)payload.catalog=view.catalog.value;
  const detail=await sessionRequest(view.meta.id,'describe_object',payload);
  if(relationalQueryEditor(view)&&Array.isArray(detail?.columns)){
    const catalog=String(view.catalog.value||'').trim();
    const key=catalog+'\u0000'+String(object?.name||'');
    view.querySchemaCache?.set?.(key,detail.columns.map(column=>String(column?.name||'').trim()).filter(Boolean));
    reconfigureQueryEditor(view);
  }
  renderObjectDetail(view,object,detail);
}

function renderObjects(view,result){
  view.objects.replaceChildren();
  const objects=Array.isArray(result)?result:(Array.isArray(result?.objects)?result.objects:[]);
  view.objectData=objects;
  if(!objects.length){
    const empty=document.createElement('div');empty.className='task-connection-empty';
    empty.textContent=view.meta.adapter_kind==='redis'?'No keys':(view.meta.adapter_kind==='mongo'?'No collections':'No tables or views');
    view.objects.append(empty);return;
  }
  for(const object of objects){
    const button=document.createElement('button');button.type='button';button.className='db-object';button.dataset.name=object?.name||'';button.dataset.kind=object?.kind||'';button.dataset.catalog=object?.catalog||view.catalog.value||'';
    const kind=document.createElement('span');kind.className='db-object-kind';kind.textContent=object?.kind||'object';
    const name=document.createElement('span');name.className='db-object-name';name.textContent=object?.name||'';
    button.append(kind,name);button.onclick=()=>describeObject(view,object).catch(app.showError);view.objects.append(button);
    globalThis.TaskMenuDatabaseWorkbench?.bindObject?.(view,object,button);
  }
}

async function loadObjects(view){
  if(!view.catalog.value){view.objects.replaceChildren();return;}
  view.refresh.disabled=true;
  try{
    const result=await sessionRequest(view.meta.id,'list_objects',{catalog:view.catalog.value});
    renderObjects(view,result);
    view.detail.textContent='';
    warmQuerySchema(view).catch(error=>console.warn('Query autocomplete schema load failed',error));
  }finally{view.refresh.disabled=false;}
}

async function loadCatalogs(view){
  const result=await sessionRequest(view.meta.id,'list_catalogs');
  const catalogs=Array.isArray(result)?result:(Array.isArray(result?.catalogs)?result.catalogs:[]);
  const previous=view.catalog.value;
  view.catalog.replaceChildren();
  for(const catalog of catalogs){
    const name=String(catalog?.name||catalog?.catalog||'').trim();if(!name)continue;
    const option=document.createElement('option');option.value=name;option.textContent=name;view.catalog.append(option);
  }
  const profile=profileFor(view.meta.profile_id);
  const preferred=previous||profile?.database;
  if(preferred&&[...view.catalog.options].some(option=>option.value===preferred))view.catalog.value=preferred;
  if(view.catalog.options.length)await loadObjects(view);
  else renderObjects(view,[]);
}


async function openCatalogManager(view){
  const root=databaseTransactionRoot(view);
  if(!root?.meta?.id||!root.catalog)throw new Error('Open a database connection first');
  const profile=profileFor(root.meta.profile_id)||root.profile||{};
  const mysql=root.meta.adapter_kind==='mysql';
  const writable=mysql&&!profile.read_only;
  const configured=String(profile.database||'').trim();
  const protectedNames=new Set(['information_schema','mysql','performance_schema','sys']);
  const dialog=createDBDialog('Databases · '+(profile.name||'Connection'));
  dialog.card.style.width='min(760px,96vw)';
  const toolbar=document.createElement('div');toolbar.className='db-catalog-toolbar';
  const search=document.createElement('input');search.type='search';search.placeholder='Search databases…';search.setAttribute('aria-label','Search databases');
  const count=document.createElement('span');count.className='db-catalog-note';
  const refresh=document.createElement('button');refresh.type='button';refresh.textContent='↻ Refresh';
  toolbar.append(search,count,refresh);
  const list=document.createElement('div');list.className='db-catalog-list';
  const note=document.createElement('div');note.className='db-catalog-note';
  note.textContent=!mysql?'Database creation/deletion is currently supported for MySQL / MariaDB connections only.'
    :profile.read_only?'This connection is read-only. Creating and deleting databases is disabled.'
    :'Creating/deleting a database requires matching MySQL server privileges. The configured default database cannot be deleted from this connection.';
  const status=document.createElement('div');status.className='db-catalog-status';status.setAttribute('role','status');
  const info=document.createElement('div');info.className='db-catalog-info';info.hidden=true;
  const form=document.createElement('form');form.className='db-catalog-create';
  const input=document.createElement('input');input.type='text';input.placeholder='New database name';input.maxLength=256;input.setAttribute('aria-label','New database name');
  const collation=document.createElement('select');collation.title='Database collation (server default or explicit utf8mb4)';
  collation.setAttribute('aria-label','Database collation');
  for(const [value,label] of [
    ['','Server default'],['utf8mb4_unicode_ci','utf8mb4 · Unicode CI'],
    ['utf8mb4_general_ci','utf8mb4 · General CI'],['utf8mb4_bin','utf8mb4 · Binary']
  ]){const option=document.createElement('option');option.value=value;option.textContent=label;collation.append(option);}
  const create=document.createElement('button');create.type='submit';create.className='task-connection-primary';create.textContent='+ Create Database';
  form.hidden=!writable;form.append(input,collation,create);
  dialog.body.append(toolbar,note,list,info,form,status);
  const close=document.createElement('button');close.type='button';close.textContent='Close';close.onclick=dialog.remove;dialog.actions.append(close);
  let names=[];let busy=false;
  let inspectedName='';
  const formatBytes=bytes=>{
    const value=Number(bytes);
    if(!Number.isFinite(value)||value<0)return 'Unavailable';
    if(value<1024)return value+' B';
    const units=['KiB','MiB','GiB','TiB'];let n=value,index=-1;
    do{n/=1024;index++;}while(n>=1024&&index<units.length-1);
    return n.toFixed(n>=10?1:2)+' '+units[index];
  };
  const renderInfo=(name,data)=>{
    info.replaceChildren();
    for(const [title,value] of [
      ['Database',name],['Character set',data.charset||'—'],['Collation',data.collation||'—'],
      ['Tables',String(data.table_count??'—')],['Views',String(data.view_count??'—')],
      ['Estimated data + indexes',formatBytes(data.approx_size_bytes)]
    ]){
      const item=document.createElement('div');const label=document.createElement('strong');label.textContent=title;
      const text=document.createElement('span');text.textContent=String(value);item.append(label,text);info.append(item);
    }
    info.hidden=false;
    inspectedName=name;
  };
  const inspect=async name=>{
    const result=await sessionRequest(root.meta.id,'object_action',{kind:'database',name,action:'inspect'});
    if(!result?.database_info)throw new Error('Database inspector returned no metadata');
    renderInfo(name,result.database_info);
    return result.database_info;
  };
  const showStatus=(text,error=false)=>{status.textContent=String(text||'');status.classList.toggle('error',error);};
  const setBusy=value=>{busy=Boolean(value);refresh.disabled=busy;input.disabled=busy;collation.disabled=busy;create.disabled=busy;render();};
  const render=()=>{
    list.replaceChildren();
    const filter=search.value.trim().toLocaleLowerCase();
    const shown=names.filter(name=>name.toLocaleLowerCase().includes(filter));
    count.textContent=shown.length+'/'+names.length;
    for(const name of shown){
      const row=document.createElement('div');row.className='db-catalog-row';
      const label=document.createElement('span');label.className='db-catalog-name';label.textContent=name;label.title=name;
      const open=document.createElement('button');open.type='button';open.textContent=name===root.catalog.value?'Selected':'Open';
      open.disabled=busy||name===root.catalog.value;
      open.onclick=()=>{root.catalog.value=name;root.catalog.dispatchEvent(new Event('change'));render();};
      row.append(label,open);
      if(mysql){
        const details=document.createElement('button');details.type='button';details.textContent='Info';
        details.disabled=busy;
        details.title='Show charset, collation, table/view counts and estimated size';
        details.onclick=async()=>{
          setBusy(true);showStatus('Inspecting '+name+'…');
          try{await inspect(name);showStatus('');}catch(error){info.hidden=true;showStatus(error?.message||String(error),true);}
          finally{setBusy(false);}
        };
        row.append(details);
        if(globalThis.TaskMenuDatabaseWorkbench?.newTableSQLTemplate){
          const newTable=document.createElement('button');newTable.type='button';newTable.textContent='+ Table SQL';
          newTable.disabled=busy;
          newTable.title='Generate a CREATE TABLE statement in a Query tab; nothing executes automatically';
          newTable.onclick=()=>Promise.resolve(globalThis.TaskMenuDatabaseWorkbench.newTableSQLTemplate(root,name)).catch(app.showError);
          row.append(newTable);
        }
      }
      if(mysql){
        const drop=document.createElement('button');drop.type='button';drop.textContent='Delete';drop.className='danger';
        const isSystem=protectedNames.has(name.toLocaleLowerCase());
        const isDefault=Boolean(configured)&&name.toLocaleLowerCase()===configured.toLocaleLowerCase();
        drop.disabled=busy||!writable||isSystem||isDefault;
        if(isSystem)drop.title='System database is protected';
        else if(isDefault)drop.title='Connect with a different default database before deleting this database';
        else if(!writable)drop.title='Connection is read-only';
        drop.onclick=async()=>{
          const dirtyCount=globalThis.TaskMenuDatabaseWorkbench?.pendingCatalogGridChanges?.(root,name)||0;
          if(dirtyCount){
            showStatus('Cannot drop "'+name+'": '+dirtyCount+' tab(s) have unsaved grid changes. Apply or revert them first.',true);
            return;
          }
          setBusy(true);showStatus('Checking '+name+'…');
          let warning='All tables, views and data will be permanently removed.';
          try{
            const data=await inspect(name);
            warning+='\n'+data.table_count+' tables, '+data.view_count+' views, approx. '+formatBytes(data.approx_size_bytes)+'.';
          }catch(error){warning+='\nDatabase statistics unavailable ('+(error?.message||String(error))+').';}
          setBusy(false);
          const typed=prompt('Permanently DROP DATABASE "'+name+'"?\n'+warning+'\n\nType the exact database name to confirm:','');
          if(typed!==name)return;
          setBusy(true);showStatus('Deleting '+name+'…');
          try{
            await sessionRequest(root.meta.id,'object_action',{kind:'database',name,action:'drop'});
            globalThis.TaskMenuDatabaseWorkbench?.onCatalogDropped?.(root,name);
            if(inspectedName===name){info.hidden=true;inspectedName='';}
            await reload();
            showStatus('Deleted database '+name);
          }catch(error){showStatus(error?.message||String(error),true);}
          finally{setBusy(false);}
        };
        row.append(drop);
      }
      list.append(row);
    }
    if(!shown.length){
      const empty=document.createElement('div');empty.className='db-catalog-note';empty.style.padding='14px';
      empty.textContent=names.length?'No matching databases':'No databases available to this connection';
      list.append(empty);
    }
  };
  const reload=async()=>{
    const result=await sessionRequest(root.meta.id,'list_catalogs');
    const items=Array.isArray(result)?result:(Array.isArray(result?.catalogs)?result.catalogs:[]);
    names=[...new Set(items.map(item=>String(item?.name||item?.catalog||'').trim()).filter(Boolean))].sort((a,b)=>a.localeCompare(b));
    const selected=root.catalog.value;
    root.catalog.replaceChildren();
    for(const name of names){const option=document.createElement('option');option.value=name;option.textContent=name;root.catalog.append(option);}
    const next=names.includes(selected)?selected:(names.includes(configured)?configured:(names[0]||''));
    root.catalog.value=next;
    if(next!==selected)root.catalog.dispatchEvent(new Event('change'));
    if(!next){root.objects.replaceChildren();root.objectData=[];root.detail.textContent='No database selected';}
    if(inspectedName&&!names.includes(inspectedName)){info.hidden=true;inspectedName='';}
    render();
  };
  refresh.onclick=async()=>{setBusy(true);showStatus('');try{await reload();}catch(error){showStatus(error?.message||String(error),true);}finally{setBusy(false);}};
  search.oninput=render;
  form.onsubmit=async event=>{
    event.preventDefault();
    if(!writable||busy)return;
    const name=input.value.trim();
    if(!name||[...name].length>64||/[\x00-\x1f\x7f]/.test(name)){showStatus('Database name must contain 1–64 characters without control characters.',true);return;}
    setBusy(true);showStatus('Creating '+name+'…');
    try{
      await sessionRequest(root.meta.id,'object_action',{kind:'database',name,action:'create',...(collation.value?{collation:collation.value}:{})});
      input.value='';
      await reload();
      if(names.includes(name)){root.catalog.value=name;root.catalog.dispatchEvent(new Event('change'));}
      showStatus('Created database '+name);
    }catch(error){showStatus(error?.message||String(error),true);}
    finally{setBusy(false);}
  };
  setBusy(true);
  try{await reload();}catch(error){showStatus(error?.message||String(error),true);}
  finally{setBusy(false);}
  search.focus();
  return dialog;
}

function databaseTransactionRoot(view){
  return view?.workbenchRoot||view;
}

function syncQueryTransactionControls(view){
  if(!view)return;
  const root=databaseTransactionRoot(view);
  const supported=databaseSupports(view,'transactions');
  const active=Boolean(root?.transactionActive||root?.meta?.transaction_active);
  if(view.beginTransaction){view.beginTransaction.hidden=!supported||active;view.beginTransaction.disabled=!supported||active;}
  if(view.commitTransaction){view.commitTransaction.hidden=!supported||!active;view.commitTransaction.disabled=!supported||!active;}
  if(view.rollbackTransaction){view.rollbackTransaction.hidden=!supported||!active;view.rollbackTransaction.disabled=!supported||!active;}
  if(view.autoCommitWrap)view.autoCommitWrap.hidden=!supported;
  if(view.autoCommitToggle){view.autoCommitToggle.disabled=!supported||active;view.autoCommitToggle.checked=!active;}
  if(view.transactionState){
    view.transactionState.hidden=!supported;
    view.transactionState.textContent=active?'TX ACTIVE · pending commit/rollback':'AUTO COMMIT';
    view.transactionState.classList.toggle('active',active);
  }
}

function syncAllQueryTransactionControls(root){
  root=databaseTransactionRoot(root);
  for(const queryView of databaseQueryViews(root))syncQueryTransactionControls(queryView);
}

function transactionWorkspaceHasPendingChanges(root){
  root=databaseTransactionRoot(root);
  for(const queryView of databaseQueryViews(root)){
    if(queryResultHasPendingChanges(queryView))return true;
  }
  return Boolean(globalThis.TaskMenuDatabaseWorkbench?.hasPendingGridChanges?.(root));
}

async function refreshTransactionWorkspace(root){
  root=databaseTransactionRoot(root);
  await globalThis.TaskMenuDatabaseWorkbench?.refreshAfterTransaction?.(root);
  for(const queryView of databaseQueryViews(root)){
    const statement=String(queryView.resultStatement||queryView.lastExecutedStatement||'').trim();
    if(!statement||!/^(?:select|with)\b/i.test(statement))continue;
    try{await refreshQueryResult(queryView);}catch(error){console.warn('Transaction query-result refresh failed',error);}
  }
}

async function transactionAction(view,operation){
  const root=databaseTransactionRoot(view);
  if(!databaseSupports(view,'transactions'))throw new Error('This database adapter does not support explicit transactions');
  if(root.queryAbortController)throw new Error('Cancel or finish the running query before changing transaction state');
  const active=Boolean(root.transactionActive||root.meta?.transaction_active);
  if(operation==='begin'&&active)return;
  if((operation==='commit'||operation==='rollback')&&!active)return;
  if((operation==='commit'||operation==='rollback')&&transactionWorkspaceHasPendingChanges(root)){
    throw new Error('Apply or Revert pending Data Grid / query-result edits before '+operation);
  }
  const result=await sessionRequest(root.meta.id,operation);
  root.transactionActive=Boolean(result?.active);
  if(root.meta)root.meta.transaction_active=root.transactionActive;
  if(operation!=='begin'){
    for(const queryView of databaseQueryViews(root)){
      queryView.queryDirtyRows=new Map();queryView.queryNewRows=[];queryView.querySelectedRows?.clear?.();
    }
    await refreshTransactionWorkspace(root);
  }
  syncAllQueryTransactionControls(root);
  return result;
}

async function setAutoCommit(view,enabled){
  const root=databaseTransactionRoot(view);
  if(!databaseSupports(view,'transactions'))throw new Error('This database adapter does not support explicit transactions');
  const active=Boolean(root.transactionActive||root.meta?.transaction_active);
  if(!enabled){
    if(!active)await transactionAction(view,'begin');
    return false;
  }
  if(active){
    syncAllQueryTransactionControls(root);
    throw new Error('Commit or Rollback the active transaction before enabling Auto-commit');
  }
  syncAllQueryTransactionControls(root);
  return true;
}

function defaultDatabaseQueryText(adapterKind){
  return adapterKind==='redis'
    ?'PING'
    :(adapterKind==='mongo'
      ?'{\n  "op": "find",\n  "collection": "users",\n  "filter": {},\n  "limit": 100\n}'
      :'SELECT 1');
}

function setupQueryPanel(view,{initialText='',scriptName='query.sql',maxRowsValue='100'}={}){
  const query=document.createElement('div');query.className='db-query';
  const tools=document.createElement('div');tools.className='db-query-tools';
  const run=document.createElement('button');run.type='button';run.className='db-run';run.textContent='Run';
  const beginTransaction=document.createElement('button');beginTransaction.type='button';beginTransaction.textContent='Begin';beginTransaction.hidden=true;
  const commitTransaction=document.createElement('button');commitTransaction.type='button';commitTransaction.textContent='Commit';commitTransaction.hidden=true;
  const rollbackTransaction=document.createElement('button');rollbackTransaction.type='button';rollbackTransaction.textContent='Rollback';rollbackTransaction.hidden=true;
  const autoCommitWrap=document.createElement('label');autoCommitWrap.className='db-auto-commit';autoCommitWrap.hidden=true;
  const autoCommitToggle=document.createElement('input');autoCommitToggle.type='checkbox';autoCommitToggle.checked=true;
  const autoCommitText=document.createElement('span');autoCommitText.textContent='Auto-commit';
  autoCommitWrap.append(autoCommitToggle,autoCommitText);
  const transactionState=document.createElement('span');transactionState.className='db-transaction-state';transactionState.hidden=true;
  const relational=view.meta.adapter_kind==='mysql'||view.meta.adapter_kind==='sqlite';
  const explain=document.createElement('button');explain.type='button';explain.textContent=view.meta.adapter_kind==='sqlite'?'Explain Plan':'Explain';explain.hidden=!relational;
  const explainAnalyze=document.createElement('button');explainAnalyze.type='button';explainAnalyze.textContent='Explain Analyze';explainAnalyze.hidden=view.meta.adapter_kind!=='mysql';
  const openSQL=document.createElement('button');openSQL.type='button';openSQL.textContent='Open SQL';openSQL.hidden=!relational;
  const saveSQL=document.createElement('button');saveSQL.type='button';saveSQL.textContent='Save SQL';saveSQL.hidden=openSQL.hidden;
  const history=document.createElement('button');history.type='button';history.textContent='History';history.title='Query history and saved snippets';
  const saveSnippet=document.createElement('button');saveSnippet.type='button';saveSnippet.textContent='Save Snippet';saveSnippet.title='Save current query or selection as a reusable snippet';
  const rowsLabel=document.createElement('label');rowsLabel.textContent='Max rows';
  const maxRows=document.createElement('input');maxRows.type='number';maxRows.min='1';maxRows.max='1000';maxRows.value=String(maxRowsValue||'100');
  tools.append(run,explain,explainAnalyze,beginTransaction,commitTransaction,rollbackTransaction,autoCommitWrap,transactionState,openSQL,saveSQL,history,saveSnippet,rowsLabel,maxRows);
  const editor=document.createElement('textarea');editor.className='db-query-editor';editor.spellcheck=false;editor.value=String(initialText||'');
  const result=document.createElement('div');result.className='db-result-wrap';
  query.append(tools,editor,result);

  Object.assign(view,{
    queryPanel:query,editor,run,explain,explainAnalyze,beginTransaction,commitTransaction,rollbackTransaction,autoCommitWrap,autoCommitToggle,transactionState,openSQL,saveSQL,history,saveSnippet,maxRows,result,
    scriptName:scriptName||'query.sql',scriptSource:null,
    queryFilter:null,queryOrder:null,lastExecutedStatement:'',queryNewRows:[],
    queryDirtyRows:new Map(),querySelectedRows:new Set(),querySelectionAnchor:null,
    queryResultTabs:null,queryResultPanels:null,queryResultContexts:[],activeQueryResult:0,resultStatement:'',
    querySchemaTimer:null
  });
  if(!(view.querySchemaCache instanceof Map))view.querySchemaCache=new Map();
  initQueryEditor(view);
  run.onclick=()=>{
    if(view.queryAbortController){
      view.queryAbortController.abort();
      return;
    }
    executeQuery(view).catch(app.showError);
  };
  explain.onclick=()=>explainQuery(view,false).catch(app.showError);
  explainAnalyze.onclick=()=>explainQuery(view,true).catch(app.showError);
  beginTransaction.onclick=()=>transactionAction(view,'begin').catch(app.showError);
  commitTransaction.onclick=()=>transactionAction(view,'commit').catch(app.showError);
  rollbackTransaction.onclick=()=>transactionAction(view,'rollback').catch(app.showError);
  autoCommitToggle.onchange=()=>{
    const enabled=autoCommitToggle.checked;
    setAutoCommit(view,enabled).catch(error=>{syncAllQueryTransactionControls(databaseTransactionRoot(view));app.showError(error);});
  };
  openSQL.onclick=()=>openSQLScript(view).catch(app.showError);
  saveSQL.onclick=()=>saveSQLScript(view).catch(app.showError);
  history.onclick=()=>openQueryLibrary(view);
  saveSnippet.onclick=()=>{try{saveCurrentQuerySnippet(view);}catch(error){app.showError(error);}};
  if(!view.queryCM){
    editor.addEventListener('keydown',event=>{
      if((event.ctrlKey||event.metaKey)&&event.key==='Enter'){event.preventDefault();executeQuery(view).catch(app.showError);}
    });
    editor.addEventListener('input',()=>notifyQueryStateChanged(view));
  }
  maxRows.addEventListener('input',()=>notifyQueryStateChanged(view));
  queueMicrotask(()=>syncQueryTransactionControls(view));
  return query;
}

function createAdditionalQueryView(root,{initialText=null,scriptName='query.sql',maxRowsValue=''}={}){
  const child=Object.create(root);
  child.workbenchRoot=root;
  const text=initialText===null?defaultDatabaseQueryText(root.meta.adapter_kind):String(initialText);
  setupQueryPanel(child,{initialText:text,scriptName,maxRowsValue:maxRowsValue||root.maxRows?.value||'100'});
  return child;
}

function queryViewHasPendingChanges(view){
  return queryResultHasPendingChanges(view);
}

function attachDatabaseView(meta,activate){
  if(dbViews.has(meta.id)){
    if(activate)activateDatabaseView(meta.id,{force:true});
    return dbViews.get(meta.id);
  }
  const tabs=document.querySelector('#tabs');const panes=document.querySelector('#panes');
  if(!tabs||!panes)throw new Error('Workspace tabs are unavailable');
  const profile=profileFor(meta.profile_id);

  const tab=document.createElement('button');tab.type='button';tab.className='db-tab';tab.dataset.id=meta.id;
  const label=document.createElement('span');label.textContent='DB · '+(profile?.name||meta.adapter_kind||'Database');
  const close=document.createElement('span');close.className='close';close.textContent='×';close.onclick=event=>{event.stopPropagation();closeDatabaseView(meta.id).catch(app.showError);};
  tab.append(label,close);tab.onclick=()=>activateDatabaseView(meta.id,{force:true});tabs.append(tab);

  const pane=document.createElement('div');pane.className='db-pane hidden';pane.dataset.id=meta.id;
  const head=document.createElement('div');head.className='db-pane-head';
  const title=document.createElement('div');title.className='db-pane-title';title.textContent=profile?.name||'Database';
  const metaText=document.createElement('div');metaText.className='db-pane-meta';metaText.textContent=(meta.adapter_kind||'database')+' · '+(profile?.read_only?'read-only':'read/write');
  const reload=document.createElement('button');reload.type='button';reload.textContent='Refresh schema';
  const manage=document.createElement('button');manage.type='button';manage.textContent='Databases';manage.title='List, create, and delete databases';
  manage.onclick=()=>openCatalogManager(view).catch(app.showError);
  const schemaDiff=document.createElement('button');schemaDiff.type='button';schemaDiff.textContent='Schema Diff';schemaDiff.title='Compare this database schema with another open database session';
  schemaDiff.onclick=()=>Promise.resolve(globalThis.TaskMenuDatabaseSchemaDiff?.open?.(view)).catch(app.showError);
  const disconnect=document.createElement('button');disconnect.type='button';disconnect.textContent='Disconnect';disconnect.onclick=()=>closeDatabaseView(meta.id).catch(app.showError);
  head.append(title,metaText,reload,manage,schemaDiff,disconnect);

  const body=document.createElement('div');body.className='db-pane-body';
  const browser=document.createElement('div');browser.className='db-browser';
  const browserHead=document.createElement('div');browserHead.className='db-browser-head';
  const catalog=document.createElement('select');catalog.title='Database / catalog';
  const refresh=document.createElement('button');refresh.type='button';refresh.textContent='↻';refresh.title='Refresh objects';
  browserHead.append(catalog,refresh);
  const objects=document.createElement('div');objects.className='db-browser-objects';
  const detail=document.createElement('div');detail.className='db-object-detail';
  browser.append(browserHead,objects,detail);

  const view={meta,profile,tab,pane,catalog,refresh,objects,detail,objectData:[],querySchemaCache:new Map(),databaseTabReadOnly:false,workbenchTabReadOnly:false,tabReadOnly:false,transactionActive:Boolean(meta.transaction_active)};
  const query=setupQueryPanel(view,{initialText:defaultDatabaseQueryText(meta.adapter_kind),scriptName:'query.sql'});
  body.append(browser,query);pane.append(head,body);panes.append(pane);

  dbViews.set(meta.id,view);
  globalThis.TaskMenuDatabaseWorkbench?.enhanceView?.(view);
  const resetQuerySchema=()=>{
    view.querySchemaCache?.clear?.();
    for(const queryView of databaseQueryViews(view)){
      queryView.querySchemaGeneration=(queryView.querySchemaGeneration||0)+1;
      clearTimeout(queryView.querySchemaTimer);
    }
  };
  reload.onclick=()=>{resetQuerySchema();loadCatalogs(view).catch(app.showError);};
  refresh.onclick=()=>{resetQuerySchema();loadObjects(view).catch(app.showError);};
  catalog.onchange=()=>{resetQuerySchema();loadObjects(view).catch(app.showError);};
  loadCatalogs(view).catch(error=>{view.detail.textContent=String(error?.message||error);});
  if(activate)activateDatabaseView(meta.id,{force:true});
  return view;
}

async function openProfile(profileOrID){
  const id=typeof profileOrID==='string'?profileOrID:profileOrID?.id;
  if(!id)throw new Error('Database profile is required');
  const meta=await app.jsonFetch('/api/db/sessions',{
    method:'POST',
    headers:{'Content-Type':'application/json'},
    body:JSON.stringify({profile_id:id})
  });
  await refreshProfiles();
  return attachDatabaseView(meta,true);
}

async function testProfile(profileOrID){
  const id=typeof profileOrID==='string'?profileOrID:profileOrID?.id;
  if(!id)throw new Error('Database profile is required');
  const meta=await app.jsonFetch('/api/db/sessions',{
    method:'POST',
    headers:{'Content-Type':'application/json'},
    body:JSON.stringify({profile_id:id})
  });
  try{
    await sessionRequest(meta.id,'ping');
    return {ok:true};
  }finally{
    try{await app.jsonFetch('/api/db/sessions/'+encodeURIComponent(meta.id),{method:'DELETE'});}catch{}
  }
}

async function testDraft(profileID,profile){
  if(!profile||typeof profile!=='object')throw new Error('Database profile draft is required');
  const body={profile};
  if(profileID)body.profile_id=profileID;
  return app.jsonFetch('/api/db/test',{
    method:'POST',
    headers:{'Content-Type':'application/json'},
    body:JSON.stringify(body)
  });
}

async function restoreDatabaseSessions(){
  if(app.sharedMode&&!app.hasPermission?.('db.read'))return;
  await refreshProfiles();
  const data=await app.jsonFetch('/api/db/sessions');
  for(const meta of Array.isArray(data?.sessions)?data.sessions:[])attachDatabaseView(meta,false);
}

window.addEventListener('taskmenu:view-activated',event=>{
  const detail=event.detail||{};
  const external=detail.kind==='external'&&String(detail.id||'').startsWith('database:');
  const activeID=external?String(detail.id).slice('database:'.length):'';
  for(const [id,view] of dbViews){
    const active=id===activeID;
    view.tab.classList.toggle('active',active);
    view.pane.classList.toggle('hidden',!active);
  }
});

globalThis.TaskMenuDatabase={
  chooseFileLocation:chooseScriptLocation,
  chooseHostProjectFile,
  snapshotState(){
    const rows=[];
    for(const view of dbViews.values()){
      const profileID=String(view.meta?.profile_id||view.profile?.id||'').trim();
      if(!profileID)continue;
      const state=globalThis.TaskMenuDatabaseWorkbench?.snapshotQueries?.(view)||{activeQueryKey:'',queries:[]};
      rows.push({profile_id:profileID,active_query_key:String(state.activeQueryKey||''),queries:Array.isArray(state.queries)?state.queries:[]});
    }
    return rows;
  },
  async restoreState(items){
    for(const item of Array.isArray(items)?items:[]){
      const profileID=String(item?.profile_id||'').trim();if(!profileID)continue;
      let view=[...dbViews.values()].find(candidate=>String(candidate.meta?.profile_id||candidate.profile?.id||'')===profileID);
      if(!view){
        try{view=await openProfile(profileID);}catch(error){console.warn('Snapshot database restore skipped '+profileID,error);continue;}
      }
      globalThis.TaskMenuDatabaseWorkbench?.restoreQueries?.(view,{activeQueryKey:item?.active_query_key,queries:item?.queries});
    }
    return true;
  },
  openProfile,
  reconnect:reconnectDatabaseView,
  testProfile,
  testDraft,
  refreshProfiles,
  request:sessionRequest,
  installGridColumnResizers:installDBGridColumnResizers,
  renderBlobCell:renderDatabaseBlobCell,
  openBlobViewer:openDatabaseBlobViewer,
  isBlobType:isDatabaseBlobType,
  openCatalogManager,
  getProfile:profileFor,
  get profiles(){return [...profilesByID.values()];},
  getQueryText:queryEditorText,
  getQueryExecutionText:queryEditorExecutionText,
  queryCanReplace:queryEditorCanReplace,
  setQueryText:setQueryEditorText,
  appendQueryText:appendQueryEditorText,
  focusQuery:focusQueryEditor,
  createQueryView:createAdditionalQueryView,
  queryHasPendingChanges:queryViewHasPendingChanges,
  setTabReadOnly:setDatabaseTabReadOnly,
  setQueryTabReadOnly:setQueryWorkbenchReadOnly,
  refreshQueryControls:syncAllQueryTransactionControls,
  isTabReadOnly:viewOrID=>{
    const view=typeof viewOrID==='string'?dbViews.get(viewOrID):viewOrID;
    return Boolean(view?.databaseTabReadOnly);
  },
  saveTextWithLocation,
  restoreSessions:restoreDatabaseSessions,
  get ready(){return databaseSessionsReady;},
  get views(){return dbViews;}
};

const databaseSessionsReady=new Promise(resolve=>{
  const run=()=>restoreDatabaseSessions().catch(error=>console.warn('Database session restore failed',error)).finally(resolve);
  if(app.taskData?.workspace)run();
  else window.addEventListener('taskmenu:tasks',run,{once:true});
});
