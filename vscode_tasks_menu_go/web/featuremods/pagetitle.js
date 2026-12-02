const app=globalThis.TaskMenuApp;
if(!app)throw new Error('TaskMenuApp unavailable for page title config');

const defaultTitle='TaskDeck';
const legacyTitle=['VS','Code','Tasks','Menu'].join(' ');
const legacyCompactTitle=['VSCode','Tasks','Menu'].join(' ');
const button=document.querySelector('#edit-title');
let baseTitle=String(document.title||defaultTitle),agentPrefix='';
function paintTitle(){const value=(agentPrefix?agentPrefix+' · ':'')+baseTitle;if(document.title!==value)document.title=value;}
function setBaseTitle(value){baseTitle=renderTitle(value);paintTitle();}
globalThis.TaskMenuPageTitle={setAgentPrefix(value){agentPrefix=String(value||'');paintTitle();},setBaseTitle,get baseTitle(){return baseTitle;}};

function titleSuffix(value){
  let title=String(value||'').trim();
  if(!title||title===defaultTitle||title===legacyTitle||title===legacyCompactTitle)return '';
  if(title.startsWith(defaultTitle+' - '))title=title.slice((defaultTitle+' - ').length).trim();
  return title;
}

function renderTitle(value){
  const suffix=titleSuffix(value);
  return suffix?defaultTitle+' - '+suffix:defaultTitle;
}

function legacyStorageKey(){
  const workspace=app.taskData?.workspace;
  return workspace?'vscode-tasks-menu:page-title:'+workspace:'';
}

function clearLegacyBrowserTitle(){
  const key=legacyStorageKey();if(!key)return;
  try{localStorage.removeItem(key);}catch{}
}

async function loadConfiguredTitle(){
  if(!app.taskData||(app.sharedMode&&!app.hasPermission?.('settings.read')))return;
  clearLegacyBrowserTitle();
  const data=await app.jsonFetch('/api/config/page-title');
  setBaseTitle(data?.title);
}

async function editConfiguredTitle(){
  if(app.sharedMode&&!app.hasPermission?.('settings.write'))throw new Error('Settings write permission is required');
  const current=titleSuffix(baseTitle);
  const value=window.prompt('Page title suffix (leave blank to use TaskDeck):',current);
  if(value===null)return;
  const data=await app.jsonFetch('/api/config/page-title',{
    method:'PUT',
    headers:{'Content-Type':'application/json'},
    body:JSON.stringify({title:titleSuffix(value)})
  });
  clearLegacyBrowserTitle();
  setBaseTitle(data?.title);
}

if(button){
  button.title="Edit the title and save it to the project's .vscode/vscode_tasks_menu.ini";
  button.disabled=Boolean(app.sharedMode&&!app.hasPermission?.('settings.write')&&!app.hasPermission?.('project.admin'));
  button.hidden=button.disabled;
  button.onclick=()=>editConfiguredTitle().catch(app.showError);
}
window.addEventListener('taskmenu:tasks',()=>{
  if(!app.sharedMode||app.hasPermission?.('settings.read'))loadConfiguredTitle().catch(app.showError);
});
setTimeout(()=>{if(!app.sharedMode||app.hasPermission?.('settings.read'))loadConfiguredTitle().catch(app.showError);},0);
