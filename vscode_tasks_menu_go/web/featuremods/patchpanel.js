const app=globalThis.TaskMenuApp;

function installPatchPanel(){
  if(!app||!app.taskData?.workspace)return false;
  if(globalThis.TaskMenuPatchPanel)return true;

  const tabsHost=document.querySelector('#tabs');
  const panesHost=document.querySelector('#panes');
  if(!tabsHost||!panesHost)return false;

  const style=document.createElement('style');
  style.textContent=`
  .task-patch-panel{display:none;position:absolute;inset:0;z-index:20;width:auto;background:#11151b;border:0;box-shadow:none;flex-direction:column}
  .task-patch-tab[hidden]{display:none}
  .task-patch-panel.visible{display:flex}
  .task-patch-panel-head{height:46px;display:flex;align-items:center;gap:8px;padding:7px 14px;border-bottom:1px solid #30343b}
  .task-patch-panel-title{font-size:13px;font-weight:700;letter-spacing:.04em;flex:1}
  .task-patch-panel-close{padding:5px 9px;font-size:12px}
  .task-patch-panel-body{padding:16px 18px 24px;overflow:auto;width:100%;max-width:1600px;margin:0 auto}
  .task-patch-panel-note{font-size:12px;line-height:1.45;opacity:.72;margin:0 0 10px}
  .task-patch-summary{margin:0 0 10px;padding:8px;border:1px solid #30343b;border-radius:6px;background:#0d1015;font-size:11px}
  .task-patch-summary-head{display:flex;align-items:center;gap:6px;margin-bottom:6px}
  .task-patch-summary-title{font-weight:700;flex:1}
  .task-patch-summary-status{opacity:.7}
  .task-patch-summary-refresh{font-size:10px;padding:3px 7px}
  .task-patch-summary-tabs{display:grid;grid-template-columns:1fr 1fr;gap:5px;margin:0 0 7px}
  .task-patch-summary-tab{padding:5px 7px;font-size:11px;text-align:center}
  .task-patch-summary-search{display:flex;gap:5px;margin:0 0 7px}
  .task-patch-summary-search input{min-width:0;flex:1;padding:5px 7px;font-size:11px}
  .task-patch-summary-search button{padding:5px 7px;font-size:10px}
  .task-patch-summary-tab.active{background:#283342;border-color:#526278;color:#fff}
  .task-patch-summary-tab.has-failures{border-color:#8a414b;color:#ffadb6}
  .task-patch-summary-tab.has-failures:not(.active){background:#29161a}
  .task-patch-summary-tab.has-failures.active{background:#4a2027;border-color:#b45a66;color:#fff}
  .task-patch-summary-counts{display:flex;flex-wrap:wrap;gap:5px;margin:0 0 6px}
  .task-patch-summary-count{padding:2px 5px;border:1px solid #343a44;border-radius:999px}
  .task-patch-summary-list{display:grid;grid-template-columns:repeat(auto-fit,minmax(280px,1fr));gap:6px}
  .task-patch-summary-item{padding:5px 6px;border-radius:4px;background:#171c23;overflow:hidden}
  .task-patch-summary-item.failed{border:1px solid #8a414b;background:#32191f;box-shadow:0 0 0 1px rgba(180,90,102,.08) inset}
  .task-patch-summary-name{display:block;white-space:nowrap;overflow:hidden;text-overflow:ellipsis;font-weight:600}
  .task-patch-summary-item.failed .task-patch-summary-name{color:#ffd7dc;font-weight:700}
  .task-patch-summary-detail{display:block;opacity:.62;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
  .task-patch-summary-item.failed .task-patch-summary-detail{color:#ffadb6;opacity:1}
  .task-patch-summary-failure{display:block;margin-top:3px;opacity:.82;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
  .task-patch-summary-item.failed .task-patch-summary-failure{color:#ffc2c9;opacity:1}
  .task-patch-summary-item-actions{display:flex;gap:4px;margin-top:5px;flex-wrap:wrap}
  .task-patch-invalid-list{display:grid;gap:7px;margin-top:8px}
  .task-patch-invalid-list[hidden]{display:none}
  .task-patch-invalid-card{border:1px solid #a56b3e;border-radius:5px;background:#25201b;padding:8px;overflow-wrap:anywhere}
  .task-patch-invalid-card strong{display:block;color:#ffdaab}
  .task-patch-invalid-card .reason{margin:5px 0;white-space:pre-wrap}
  .task-patch-invalid-card .actions{display:flex;gap:5px;flex-wrap:wrap;margin:5px 0}
  .task-patch-invalid-card .actions button{font-size:11px;padding:4px 7px}
  .task-patch-invalid-card details{margin-top:5px}
  .task-patch-invalid-card pre{max-height:250px;overflow:auto;white-space:pre-wrap;overflow-wrap:anywhere;font:11px/1.4 ui-monospace,monospace}
  .task-patch-summary-item-actions button{font-size:10px;padding:3px 6px}
  .task-patch-queue-delete{border-color:#81424a;background:#3b2025;color:#ffd9dd}
  .task-patch-queue-delete:hover{background:#4a272d}
  .task-patch-summary-empty{padding:7px 6px;opacity:.62;text-align:center}
  .task-patch-summary-warning{margin-top:5px;opacity:.72}
  .task-patch-summary-warning-title{font-weight:600;margin-bottom:2px}
  .task-patch-summary-warning-line{display:flex;align-items:flex-start;gap:6px;margin-top:4px;overflow-wrap:anywhere}
  .task-patch-summary-warning-text{min-width:0;flex:1}
  .task-patch-summary-warning-delete{flex:0 0 auto;font-size:10px;padding:2px 6px;border-color:#81424a;background:#3b2025;color:#ffd9dd}
  .task-patch-summary.prompt-active .task-patch-summary-tabs,
  .task-patch-summary.prompt-active .task-patch-summary-search,
  .task-patch-summary.prompt-active .task-patch-summary-list{display:none}
  .task-patch-summary.prompt-active .task-patch-summary-counts{margin-bottom:0}
  .task-patch-action-result{margin:0 0 10px;padding:8px;border:1px solid #3f4b5d;border-radius:6px;background:#0d1015;font-size:11px}
  .task-patch-action-result[hidden]{display:none}
  .task-patch-action-result-head{display:flex;align-items:center;gap:6px;margin-bottom:5px}
  .task-patch-action-result-title{font-weight:700;min-width:0;flex:1;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
  .task-patch-action-result-close{font-size:10px;padding:2px 6px}
  .task-patch-action-result-meta{opacity:.72;margin-bottom:5px}
  .task-patch-action-result-output{margin:0;max-height:300px;overflow:auto;white-space:pre-wrap;word-break:break-word;background:#151b23;border:1px solid #303946;border-radius:4px;padding:6px;font:10px/1.45 ui-monospace,SFMono-Regular,Consolas,"Liberation Mono",monospace}
  .task-patch-prompt{margin:0 0 10px;padding:8px;border:1px solid #4b596d;border-radius:6px;background:#121923;font-size:11px}
  .task-patch-prompt[hidden]{display:none}
  .task-patch-prompt-title{font-weight:700;margin-bottom:3px}
  .task-patch-prompt-note{opacity:.7;margin-bottom:7px}
  .task-patch-prompt-tools{display:flex;gap:5px;margin-bottom:7px}
  .task-patch-prompt-tools button{font-size:10px;padding:3px 6px}
  .task-patch-prompt-items{display:grid;grid-template-columns:repeat(auto-fit,minmax(320px,1fr));gap:6px;max-height:46vh;overflow:auto}
  .task-patch-prompt-item{display:flex;align-items:flex-start;gap:7px;padding:5px 6px;border-radius:4px;background:#171f2a}
  .task-patch-prompt-item.failed{border:1px solid #8a414b;background:#32191f;box-shadow:0 0 0 1px rgba(180,90,102,.08) inset}
  .task-patch-prompt-item.failed .task-patch-prompt-name{color:#ffd7dc;font-weight:700}
  .task-patch-prompt-item.failed .task-patch-prompt-detail{color:#ffadb6;opacity:1}
  .task-patch-prompt-item.skipped{border:1px solid #7b6736;background:#2a2415}
  .task-patch-prompt-item.skipped .task-patch-prompt-name{color:#ffe4a0;font-weight:700}
  .task-patch-prompt-item.skipped .task-patch-prompt-detail{color:#e6c46e;opacity:1}
  .task-patch-prompt-item input{margin-top:2px}
  .task-patch-prompt-copy{min-width:0;flex:1;cursor:pointer}
  .task-patch-prompt-priority{display:flex;align-items:center;gap:4px;font-size:10px;white-space:nowrap}
  .task-patch-prompt-priority select{min-width:44px;padding:2px 3px;font-size:10px}
  .task-patch-prompt-name{display:block;font-weight:600;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
  .task-patch-prompt-detail{display:block;opacity:.62;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
  .task-patch-prompt-buttons{display:flex;gap:6px;margin-top:8px}
  .task-patch-prompt-delete{margin-left:auto;border-color:#81424a;background:#3b2025;color:#ffd9dd;white-space:nowrap}
  .task-patch-prompt-delete:hover{background:#4a272d}
  .task-patch-prompt-buttons button{flex:1}
  .task-patch-resume{margin:0 0 10px;padding:8px;border:1px solid #4b596d;border-radius:6px;background:#121923;font-size:11px}
  .task-patch-resume[hidden]{display:none}
  .task-patch-resume-head{display:flex;align-items:center;gap:6px;margin-bottom:6px}
  .task-patch-resume-title{font-weight:700;flex:1}
  .task-patch-resume-status{opacity:.7}
  .task-patch-resume-counts{display:flex;flex-wrap:wrap;gap:5px;margin-bottom:7px}
  .task-patch-resume-count{padding:2px 5px;border:1px solid #3b4655;border-radius:999px}
  .task-patch-resume-items{display:grid;gap:4px;max-height:220px;overflow:auto;margin-bottom:7px}
  .task-patch-resume-item{display:flex;align-items:flex-start;gap:7px;padding:5px 6px;border-radius:4px;background:#171f2a}
  .task-patch-resume-item input{margin-top:2px}
  .task-patch-resume-item-copy{min-width:0;flex:1}
  .task-patch-resume-item-name{display:block;font-weight:600;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
  .task-patch-resume-item-detail{display:block;opacity:.66;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
  .task-patch-resume-options{display:grid;gap:5px}
  .task-patch-resume-option{display:flex;flex-direction:column;align-items:flex-start;gap:2px;padding:7px 8px;text-align:left}
  .task-patch-resume-option strong{font-size:11px}
  .task-patch-resume-option span{font-size:10px;opacity:.7}
  .task-patch-resume-option[disabled]{opacity:.45}
  .task-patch-resume-note{margin-top:6px;opacity:.72}
  .task-patch-history{margin:0 0 10px;padding:8px;border:1px solid #4b596d;border-radius:6px;background:#121923;font-size:11px}
  .task-patch-history[hidden]{display:none}
  .task-patch-history-head{display:flex;align-items:center;gap:5px;margin-bottom:7px}
  .task-patch-history-title{font-weight:700;flex:1}
  .task-patch-history-status{opacity:.7}
  .task-patch-history-head button{font-size:10px;padding:3px 6px}
  .task-patch-history-tools{display:flex;align-items:center;gap:6px;margin:0 0 8px}
  .task-patch-history-search{display:flex;align-items:center;gap:4px;min-width:0;flex:1}
  .task-patch-history-search input{min-width:0;flex:1;padding:5px 7px;font-size:11px}
  .task-patch-history-search button,.task-patch-history-cleanup-toggle{font-size:10px;padding:4px 7px}
  .task-patch-history-cleanup{display:grid;gap:7px;margin:0 0 8px;padding:7px;border:1px solid #554c3d;border-radius:5px;background:#17140f}
  .task-patch-history-cleanup[hidden]{display:none}
  .task-patch-history-cleanup-controls{display:flex;align-items:center;gap:6px;flex-wrap:wrap}
  .task-patch-history-cleanup-controls label{opacity:.75}
  .task-patch-history-cleanup-controls select{padding:4px 6px;font-size:11px}
  .task-patch-history-cleanup-controls button{font-size:10px;padding:3px 6px;border-color:#806a43}
  .task-patch-history-cleanup-summary{min-width:0;opacity:.78;overflow-wrap:anywhere}
  .task-patch-history-cleanup-candidates{display:grid;gap:4px;max-height:220px;overflow:auto}
  .task-patch-history-cleanup-candidate{padding:5px 6px;border-radius:4px;background:#211d16}
  .task-patch-history-cleanup-candidate-name{display:block;font-weight:600;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
  .task-patch-history-cleanup-candidate-meta{display:block;font-size:10px;opacity:.7}
  .task-patch-history-cleanup-delete{justify-self:start;border-color:#81424a!important;background:#3b2025;color:#ffd9dd}
  .task-patch-history-runs{display:grid;gap:4px;max-height:260px;overflow:auto;margin-bottom:8px}
  .task-patch-history-run-row{display:grid;grid-template-columns:minmax(0,1fr) auto;gap:5px;align-items:stretch}
  .task-patch-history-run{display:flex;min-width:0;flex-direction:column;align-items:flex-start;gap:2px;padding:6px 7px;text-align:left;background:#171f2a}
  .task-patch-history-run.active{border-color:#71839b;background:#202a37}
  .task-patch-history-run-name{font-weight:600;max-width:100%;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
  .task-patch-history-run-meta{font-size:10px;opacity:.68}
  .task-patch-history-run-actions{display:flex;gap:4px;align-items:center;flex-wrap:wrap;justify-content:flex-end}
  .task-patch-history-run-actions button{font-size:9px;padding:3px 5px}
  .task-patch-history-delete{border-color:#81424a;background:#3b2025;color:#ffd9dd}
  .task-patch-history-delete:hover{background:#4a272d}
  .task-patch-history-management{margin:0 0 8px;padding:6px;border:1px solid #3f4b5d;border-radius:5px;background:#0d1015}
  .task-patch-history-management[hidden]{display:none}
  .task-patch-history-management-message{font-weight:600;overflow-wrap:anywhere}
  .task-patch-history-management-files{display:grid;gap:5px;margin-top:5px}
  .task-patch-history-detail{border-top:1px solid #303946;padding-top:7px}
  .task-patch-history-detail[hidden]{display:none}
  .task-patch-history-detail-title{font-weight:700;margin-bottom:3px;overflow-wrap:anywhere}
  .task-patch-history-detail-meta{opacity:.7;margin-bottom:6px}
  .task-patch-history-files,.task-patch-history-items{display:grid;gap:5px}
  .task-patch-history-files{margin-bottom:7px}
  .task-patch-history-file,.task-patch-history-item{padding:6px;border-radius:4px;background:#171c23}
  .task-patch-history-file-head{display:flex;align-items:center;gap:5px}
  .task-patch-history-file-label{font-weight:600;min-width:0;flex:1;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
  .task-patch-history-upload{font-size:9px;padding:1px 4px;border:1px solid #7b6840;border-radius:999px}
  .task-patch-history-path{display:block;margin-top:2px;opacity:.64;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
  .task-patch-history-variants{margin-top:5px}
  .task-patch-history-variant{display:grid;grid-template-columns:auto minmax(0,1fr) auto;gap:6px;align-items:center;padding-top:4px;border-top:1px solid #29303a}
  .task-patch-history-format{font-weight:700;min-width:54px}
  .task-patch-history-file-actions{display:flex;gap:5px;flex-wrap:wrap;justify-content:flex-end}
  .task-patch-history-file-actions a,.task-patch-history-file-actions button{font-size:10px;padding:3px 6px}
  .task-patch-history-item-head{display:flex;gap:5px;align-items:flex-start}
  .task-patch-history-item-name{font-weight:600;min-width:0;flex:1;overflow-wrap:anywhere}
  .task-patch-history-item-status{font-weight:700;white-space:nowrap}
  .task-patch-history-item-detail{margin-top:2px;opacity:.7;overflow-wrap:anywhere}
  .task-patch-history-item-actions{display:flex;gap:5px;margin-top:5px}
  .task-patch-history-item-actions button{font-size:10px;padding:3px 6px}
  .task-patch-command-list{display:grid;gap:5px;margin:8px 0 6px;min-width:0}
  .task-patch-command-heading{font-size:11px;font-weight:700;opacity:.9}
  .task-patch-command-row{padding:7px 8px;border:1px solid #394557;border-radius:5px;background:#111820;min-width:0;margin-left:12px;border-left:3px solid #43556b}
  .task-patch-command-row.running{border-left-color:#e0b464}
  .task-patch-command-row.passed{border-left-color:#508aaf}
  .task-patch-command-row.failed{border-left-color:#be6570}
  .task-patch-command-row.queued{opacity:.72}
  .task-patch-command-top{display:flex;align-items:center;gap:8px;min-width:0;flex-wrap:wrap}
  .task-patch-command-top .task-patch-command-meta{flex:1;min-width:160px}
  .task-patch-command-status{white-space:nowrap;font-size:10px;font-weight:700;font-variant-numeric:tabular-nums}
  .task-patch-command-status.running{color:#f0c77b}
  .task-patch-command-status.failed{color:#f7a6af}
  .task-patch-command-argv{margin-top:4px}
  .task-patch-command-meta{overflow-wrap:anywhere;font-size:11px;font-weight:600}
  .task-patch-command-argv{font:10px/1.4 monospace;opacity:.75;white-space:pre-wrap;overflow-wrap:anywhere}
  .task-patch-command-actions{display:flex;gap:5px;flex-wrap:wrap;margin-top:5px}
  .task-patch-command-actions button{font-size:10px;padding:3px 6px}
  .task-patch-command-output{max-height:260px;overflow:auto;white-space:pre-wrap;word-break:break-word;margin:6px 0 0;padding:7px;border:1px solid #3b4552;background:#080d14;font:11px/1.5 monospace}
  .task-patch-command-output[hidden]{display:none}
  .task-patch-history-support{border-color:#4d6785}
  .task-patch-history-warning{margin-top:6px;opacity:.72;overflow-wrap:anywhere}
  .task-patch-plan{margin:0 0 10px;padding:8px;border:1px solid #4b596d;border-radius:6px;background:#121923;font-size:11px}
  .task-patch-plan[hidden]{display:none}
  .task-patch-plan-head{display:flex;align-items:center;gap:5px;margin-bottom:7px}
  .task-patch-plan-title{font-weight:700;flex:1}
  .task-patch-plan-status{opacity:.72}
  .task-patch-plan-head button{font-size:10px;padding:3px 6px}
  .task-patch-plan-overview{display:flex;flex-wrap:wrap;gap:5px;margin-bottom:7px}
  .task-patch-plan-chip{padding:2px 5px;border:1px solid #3b4655;border-radius:999px}
  .task-patch-plan-section{margin-top:8px}
  .task-patch-plan-section-title{font-weight:700;margin-bottom:4px}
  .task-patch-plan-list{display:grid;gap:4px}
  .task-patch-plan-row{padding:6px;border-radius:4px;background:#171f2a}
  .task-patch-plan-row-head{display:flex;align-items:flex-start;gap:5px}
  .task-patch-plan-row-name{font-weight:600;min-width:0;flex:1;overflow-wrap:anywhere}
  .task-patch-plan-row-status{font-weight:700;white-space:nowrap}
  .task-patch-plan-row-detail{margin-top:2px;opacity:.7;overflow-wrap:anywhere}
  .task-patch-plan-note{margin-top:6px;opacity:.72;overflow-wrap:anywhere}
  .task-patch-health{margin:0 0 10px;padding:8px;border:1px solid #4b596d;border-radius:6px;background:#121923;font-size:11px}
  .task-patch-health[hidden]{display:none}
  .task-patch-health-head{display:flex;align-items:center;gap:5px;margin-bottom:7px}
  .task-patch-health-title{font-weight:700;flex:1}
  .task-patch-health-status{opacity:.72}
  .task-patch-health-head button{font-size:10px;padding:3px 6px}
  .task-patch-health-overview{display:flex;flex-wrap:wrap;gap:5px;margin-bottom:7px}
  .task-patch-health-chip{padding:2px 5px;border:1px solid #3b4655;border-radius:999px}
  .task-patch-health-checks{display:grid;gap:4px}
  .task-patch-health-row{padding:6px;border-radius:4px;background:#171f2a}
  .task-patch-health-row-head{display:flex;align-items:flex-start;gap:5px}
  .task-patch-health-row-name{font-weight:600;min-width:0;flex:1;overflow-wrap:anywhere}
  .task-patch-health-row-status{font-weight:700;white-space:nowrap}
  .task-patch-health-row-detail{margin-top:2px;opacity:.7;overflow-wrap:anywhere}
  .task-patch-health-messages{margin-top:7px;opacity:.78;overflow-wrap:anywhere}
  .task-patch-ai-pack{margin:0 0 10px;padding:9px;border:1px solid #4b596d;border-radius:6px;background:#121923;font-size:11px}
  .task-patch-ai-pack[hidden]{display:none}
  .task-patch-ai-pack-head{display:flex;align-items:center;gap:6px}
  .task-patch-ai-pack-title{font-weight:700;flex:1}
  .task-patch-ai-pack-status{opacity:.75}
  .task-patch-ai-pack-actions{display:flex;gap:6px;flex-wrap:wrap;margin-top:8px}
  .task-patch-ai-pack-actions button,.task-patch-ai-pack-actions a{font-size:10px;padding:4px 7px}
  .task-patch-ai-pack-meta{margin-top:6px;opacity:.72;overflow-wrap:anywhere}
  .task-patch-ai-pack-rules{margin-top:9px;display:flex;flex-direction:column;gap:5px}
  .task-patch-ai-pack-rules label{font-weight:600}
  .task-patch-ai-pack-rules textarea{width:100%;min-height:90px;max-height:260px;resize:vertical;box-sizing:border-box;padding:7px;background:#0d1015;border:1px solid #4b596d;border-radius:4px;color:inherit;font:12px/1.45 ui-monospace,SFMono-Regular,Consolas,monospace}
  .task-patch-ai-pack-rules-tools{display:flex;align-items:center;gap:8px}
  .task-patch-ai-pack-rules-tools button{font-size:11px;padding:5px 8px}
  .task-patch-ai-pack-rules-tools span{opacity:.72}
  .task-patch-ai-pack-prompt{margin-top:8px}
  .task-patch-ai-pack-prompt summary{cursor:pointer;font-weight:600}
  .task-patch-ai-pack-prompt pre{margin:6px 0 0;max-height:260px;overflow:auto;white-space:pre-wrap;word-break:break-word;background:#0d1015;border:1px solid #30343b;border-radius:4px;padding:7px;font:10px/1.45 ui-monospace,SFMono-Regular,Consolas,"Liberation Mono",monospace}
  .task-patch-panel.plan .task-patch-ai-pack,
  .task-patch-panel.health .task-patch-ai-pack,
  .task-patch-panel.history .task-patch-ai-pack,
  .task-patch-panel.running .task-patch-ai-pack{display:none!important}
  .task-patch-panel.plan .task-patch-health{display:none!important}
  .task-patch-panel.plan .task-patch-panel-note,
  .task-patch-panel.plan .task-patch-summary,
  .task-patch-panel.plan .task-patch-action-result,
  .task-patch-panel.plan .task-patch-prompt,
  .task-patch-panel.plan .task-patch-resume,
  .task-patch-panel.plan .task-patch-history,
  .task-patch-panel.plan .task-patch-running-head,
  .task-patch-panel.plan .task-patch-run,
  .task-patch-panel.plan .task-patch-artifacts,
  .task-patch-panel.plan .task-patch-actions{display:none!important}
  .task-patch-panel.health .task-patch-panel-note,
  .task-patch-panel.health .task-patch-summary,
  .task-patch-panel.health .task-patch-action-result,
  .task-patch-panel.health .task-patch-prompt,
  .task-patch-panel.health .task-patch-resume,
  .task-patch-panel.health .task-patch-history,
  .task-patch-panel.health .task-patch-plan,
  .task-patch-panel.health .task-patch-running-head,
  .task-patch-panel.health .task-patch-run,
  .task-patch-panel.health .task-patch-artifacts,
  .task-patch-panel.health .task-patch-actions{display:none!important}
  .task-patch-panel.history .task-patch-health{display:none!important}
  .task-patch-panel.history .task-patch-panel-note,
  .task-patch-panel.history .task-patch-summary,
  .task-patch-panel.history .task-patch-action-result,
  .task-patch-panel.history .task-patch-prompt,
  .task-patch-panel.history .task-patch-resume,
  .task-patch-panel.history .task-patch-running-head,
  .task-patch-panel.history .task-patch-run,
  .task-patch-panel.history .task-patch-artifacts,
  .task-patch-panel.history .task-patch-actions{display:none!important}
  .task-patch-running-head{display:none;margin:0 0 8px;padding:10px;border:1px solid #647996;border-radius:6px;background:#121923;font-size:11px;box-shadow:0 0 0 1px rgba(120,151,191,.08) inset}
  .task-patch-panel.running .task-patch-running-head{display:block}
  .task-patch-running-head.finished{border-color:#5e8668;background:#132219}
  .task-patch-running-head.collect-success{border-color:#8b7338;background:#292313}
  .task-patch-running-head.failed{border-color:#9a4652;background:#2b171c}
  .task-patch-running-title{font-weight:700;font-size:12px;overflow-wrap:anywhere}
  .task-patch-running-meta{margin-top:3px;opacity:.72}
  .task-patch-running-meta.stale{color:#e4be63;opacity:1}
  .task-patch-running-actions{display:flex;gap:6px;margin-top:8px}
  .task-patch-running-actions button{flex:1}
  .task-patch-panel.running .task-patch-panel-note,
  .task-patch-panel.running .task-patch-summary,
  .task-patch-panel.running .task-patch-action-result,
  .task-patch-panel.running .task-patch-prompt,
  .task-patch-panel.running .task-patch-resume,
  .task-patch-panel.running .task-patch-actions{display:none!important}
  .task-patch-parallel{margin:0 0 10px;padding:8px;border:1px solid #30343b;border-radius:6px;background:#0d1015;font-size:11px}
  .task-patch-parallel[hidden]{display:none}
  .task-patch-parallel-title{font-weight:700;margin-bottom:6px}
  .task-patch-parallel-list{display:grid;gap:7px}
  .task-patch-parallel-run{padding:7px;border-radius:5px;background:#171c23}
  .task-patch-parallel-run-head{display:flex;align-items:flex-start;gap:7px}
  .task-patch-parallel-run-name{min-width:0;flex:1;font-weight:600;overflow-wrap:anywhere}
  .task-patch-parallel-run-status{font-weight:700;white-space:nowrap}
  .task-patch-parallel-run.ai-agent{border-left:3px solid #b49af4;background:#25213a}
  .task-patch-parallel-run-origin{font-size:10px;font-weight:700;color:#c4b5fd;white-space:nowrap}
  .task-patch-parallel-run.ai-agent .task-patch-parallel-run-status{color:#c4b5fd}
  .task-patch-parallel-run[data-outcome="pass"] .task-patch-parallel-run-status{color:#70d6a1}
  .task-patch-parallel-run[data-outcome="fail"] .task-patch-parallel-run-status{color:#ff9a96}
  .task-patch-parallel-run[data-outcome="unknown"] .task-patch-parallel-run-status{color:#e4be63}
  html[data-taskmenu-theme="light"] .task-patch-parallel-run.ai-agent{background:#f1ecff;border-color:#7955bd}
  html[data-taskmenu-theme="light"] .task-patch-parallel-run.ai-agent .task-patch-parallel-run-status,html[data-taskmenu-theme="light"] .task-patch-parallel-run-origin{color:#6741a8}
  html[data-taskmenu-theme="light"] .task-patch-parallel-run[data-outcome="pass"] .task-patch-parallel-run-status{color:#17653c}
  html[data-taskmenu-theme="light"] .task-patch-parallel-run[data-outcome="fail"] .task-patch-parallel-run-status{color:#a62929}
  html[data-taskmenu-theme="light"] .task-patch-parallel-run[data-outcome="unknown"] .task-patch-parallel-run-status{color:#805b09}
  .task-patch-parallel-run-meta{margin-top:3px;opacity:.72;overflow-wrap:anywhere}
  .task-patch-parallel-run-meta.stale{color:#e4be63;opacity:1}
  .task-patch-parallel-run-actions{display:flex;gap:5px;margin-top:5px}
  .task-patch-parallel-run-actions button{font-size:10px;padding:3px 6px}
  .task-patch-parallel-artifacts{display:grid;gap:5px;margin-top:6px}
  .task-patch-run{margin:0 0 10px;padding:8px;border:1px solid #30343b;border-radius:6px;background:#0d1015;font-size:11px}
  .task-patch-run[hidden]{display:none}
  .task-patch-run-title{font-weight:700;margin-bottom:6px}
  .task-patch-run-items{display:grid;gap:4px}
  .task-patch-run-item{display:grid;grid-template-columns:minmax(0,1fr) auto;gap:6px;padding:5px 6px;border-radius:4px;background:#171c23;border:1px solid transparent}
  .task-patch-run-item > .task-patch-command-list{grid-column:1/-1;min-width:0;width:100%;box-sizing:border-box}
  .task-patch-run-item.running{border-color:#546f95;background:#182536}
  .task-patch-run-item.passed{border-color:#4f7d5c;background:#17281c}
  .task-patch-run-item.passed.collect-success{border-color:#8b7338;background:#292313}
  .task-patch-run-item.failed{border-color:#8a414b;background:#2d171c}
  .task-patch-run-item.warning{border-color:#8b7338;background:#292313}
  .task-patch-run-name{white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
  .task-patch-run-status{font-weight:700}
  .task-patch-run-item.running .task-patch-run-status{color:#9fc8ff}
  .task-patch-run-item.passed .task-patch-run-status{color:#9fe2ae}
  .task-patch-run-item.passed.collect-success .task-patch-run-status{color:#f0cc76}
  .task-patch-run-item.failed .task-patch-run-status{color:#ff9da8}
  .task-patch-run-item.warning .task-patch-run-status{color:#f0cc76}
  .task-patch-run-failure{grid-column:1/-1;display:grid;gap:5px;padding-top:5px;border-top:1px solid #613139}
  .task-patch-run-failure-reason{font-weight:600;color:#ffd5da;overflow-wrap:anywhere}
  .task-patch-run-failure-discovery{font:11px/1.4 ui-monospace,SFMono-Regular,Consolas,monospace;color:#c4cbd6;overflow-wrap:anywhere;white-space:pre-wrap}
  .task-patch-run-failure-fix{color:#d1e9b2;background:#243321;border-left:3px solid #88b869;padding:5px 7px;border-radius:3px;overflow-wrap:anywhere;white-space:pre-wrap}
  .task-patch-run-failure-actions{display:flex;gap:5px;align-items:center;flex-wrap:wrap}
  .task-patch-run-failure-actions button{font-size:10px;padding:3px 6px}
  .task-patch-run-failure-console{grid-column:1/-1}
  .task-patch-run-failure-console summary{cursor:pointer;opacity:.78}
  .task-patch-run-failure-console pre{margin:5px 0 0;max-height:220px;overflow:auto;white-space:pre-wrap;word-break:break-word;background:#120c0e;border:1px solid #4d2b31;border-radius:4px;padding:6px;font:10px/1.45 ui-monospace,SFMono-Regular,Consolas,"Liberation Mono",monospace}
  .task-patch-progress{margin:0 0 6px;padding:6px;border-radius:4px;background:#171c23}
  .task-patch-progress[hidden]{display:none}
  .task-patch-progress-head{font-weight:700}
  .task-patch-progress-detail{display:block;margin-top:2px;opacity:.7;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
  .task-patch-artifacts{margin:0 0 10px;padding:8px;border:1px solid #30343b;border-radius:6px;background:#0d1015;font-size:11px}
  .task-patch-artifacts[hidden]{display:none}
  .task-patch-artifacts-title{font-weight:700;margin-bottom:6px}
  .task-patch-artifact-list{display:grid;gap:5px}
  .task-patch-artifact{padding:6px;border-radius:4px;background:#171c23}
  .task-patch-artifact-head{display:flex;align-items:center;gap:5px}
  .task-patch-artifact-label{font-weight:600;min-width:0;flex:1}
  .task-patch-artifact-primary{font-size:9px;padding:1px 4px;border:1px solid #6d7c91;border-radius:999px}
  .task-patch-artifact-path{display:block;margin-top:3px;opacity:.7;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
  .task-patch-artifact-variants{margin-top:5px}
  .task-patch-artifact-variant{display:grid;grid-template-columns:auto minmax(0,1fr) auto;gap:6px;align-items:center;padding-top:4px;border-top:1px solid #29303a}
  .task-patch-artifact-format{font-weight:700;min-width:54px}
  .task-patch-artifact-variant-path{min-width:0;opacity:.7;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
  .task-patch-artifact-actions{display:flex;gap:5px;flex-wrap:wrap;justify-content:flex-end}
  .task-patch-artifact-actions a,.task-patch-artifact-actions button{font-size:10px;padding:3px 6px}
  .patch-changes{margin:0 0 10px;padding:9px;border:1px solid #456079;border-radius:6px;background:#111b25;font-size:11px}
  .patch-changes[hidden]{display:none}.patch-changes-list{max-height:46vh;overflow:auto;display:grid;gap:5px}
  .patch-changes-row{border:1px solid #344356;border-radius:5px;padding:6px;background:#182331}
  .patch-changes-name{font:600 11px ui-monospace,monospace;overflow-wrap:anywhere}
  .patch-changes-status{margin-left:9px;opacity:.7}.patch-changes-actions{display:flex;flex-wrap:wrap;gap:5px;margin-top:5px}
  .patch-changes-actions button,.patch-changes-actions a{font-size:10px;padding:3px 6px}
  .patch-changes-note{font-size:10px;opacity:.7;margin:5px 0 8px}
  html[data-taskmenu-theme="light"] .patch-changes{background:#f6f9ff;border-color:#b9cee0}
  html[data-taskmenu-theme="light"] .patch-changes-row{background:white;border-color:#d4e0ef}
  .task-patch-actions{display:grid;grid-template-columns:repeat(auto-fit,minmax(190px,1fr));gap:10px}
  .task-patch-action{display:flex;flex-direction:column;align-items:flex-start;gap:3px;width:100%;min-height:70px;padding:11px 12px;text-align:left}
  .task-patch-action strong{font-size:12px}
  .task-patch-action span{font-size:11px;opacity:.65}
  html[data-taskmenu-theme="light"] .task-patch-panel{background:#fff;border-color:#b9c0c8;box-shadow:10px 0 28px rgba(0,0,0,.12)}
  html[data-taskmenu-theme="light"] .task-patch-panel-head{border-color:#d0d7de}
  html[data-taskmenu-theme="light"] .task-patch-summary{background:#f6f8fa;border-color:#d0d7de}
  html[data-taskmenu-theme="light"] .task-patch-summary-item{background:#fff}
  html[data-taskmenu-theme="light"] .task-patch-summary-item.failed{background:#fff1f2;border-color:#c47780}
  html[data-taskmenu-theme="light"] .task-patch-summary-item.failed .task-patch-summary-name{color:#7b2029}
  html[data-taskmenu-theme="light"] .task-patch-summary-item.failed .task-patch-summary-detail,
  html[data-taskmenu-theme="light"] .task-patch-summary-item.failed .task-patch-summary-failure{color:#9d2632}
  html[data-taskmenu-theme="light"] .task-patch-queue-delete{background:#fff0f1;border-color:#c47780;color:#7b2029}
  html[data-taskmenu-theme="light"] .task-patch-queue-delete:hover{background:#ffe5e7}
  html[data-taskmenu-theme="light"] .task-patch-summary-count{border-color:#d0d7de}
  html[data-taskmenu-theme="light"] .task-patch-summary-tab.active{background:#e7eef7;border-color:#9aa9bc;color:#1f2328}
  html[data-taskmenu-theme="light"] .task-patch-summary-tab.has-failures{border-color:#c47780;color:#9d2632}
  html[data-taskmenu-theme="light"] .task-patch-summary-tab.has-failures:not(.active){background:#fff1f2}
  html[data-taskmenu-theme="light"] .task-patch-summary-tab.has-failures.active{background:#ffe1e4;border-color:#b85b66;color:#7b2029}
  html[data-taskmenu-theme="light"] .task-patch-action-result{background:#f6f8fa;border-color:#b9c0c8}
  html[data-taskmenu-theme="light"] .task-patch-action-result-output{background:#fff;border-color:#d0d7de}
  html[data-taskmenu-theme="light"] .task-patch-running-head{background:#f6f8fa;border-color:#9aa9bc}
  html[data-taskmenu-theme="light"] .task-patch-running-head.finished{border-color:#6f9a78;background:#edf8f0}
  html[data-taskmenu-theme="light"] .task-patch-running-head.collect-success{border-color:#c8aa58;background:#fff9e8}
  html[data-taskmenu-theme="light"] .task-patch-running-head.failed{border-color:#c47780;background:#fff1f2}
  html[data-taskmenu-theme="light"] .task-patch-prompt{background:#f6f8fa;border-color:#b9c0c8}
  html[data-taskmenu-theme="light"] .task-patch-prompt-item{background:#fff}
  html[data-taskmenu-theme="light"] .task-patch-prompt-item.failed{background:#fff1f2;border-color:#c47780}
  html[data-taskmenu-theme="light"] .task-patch-prompt-item.failed .task-patch-prompt-name{color:#7b2029}
  html[data-taskmenu-theme="light"] .task-patch-prompt-item.failed .task-patch-prompt-detail{color:#9d2632}
  html[data-taskmenu-theme="light"] .task-patch-prompt-item.skipped{background:#fff9e8;border-color:#c8aa58}
  html[data-taskmenu-theme="light"] .task-patch-prompt-item.skipped .task-patch-prompt-name{color:#72580b}
  html[data-taskmenu-theme="light"] .task-patch-prompt-item.skipped .task-patch-prompt-detail{color:#8b6d13}
  html[data-taskmenu-theme="light"] .task-patch-resume{background:#f6f8fa;border-color:#b9c0c8}
  html[data-taskmenu-theme="light"] .task-patch-resume-item{background:#fff}
  html[data-taskmenu-theme="light"] .task-patch-resume-count{border-color:#d0d7de}
  html[data-taskmenu-theme="light"] .task-patch-plan{background:#f6f8fa;border-color:#b9c0c8}
  html[data-taskmenu-theme="light"] .task-patch-plan-row{background:#fff}
  html[data-taskmenu-theme="light"] .task-patch-plan-chip{border-color:#d0d7de}
  html[data-taskmenu-theme="light"] .task-patch-health{background:#f6f8fa;border-color:#b9c0c8}
  html[data-taskmenu-theme="light"] .task-patch-health-row{background:#fff}
  html[data-taskmenu-theme="light"] .task-patch-health-chip{border-color:#d0d7de}
  html[data-taskmenu-theme="light"] .task-patch-history{background:#f6f8fa;border-color:#b9c0c8}
  html[data-taskmenu-theme="light"] .task-patch-history-run,
  html[data-taskmenu-theme="light"] .task-patch-history-file,
  html[data-taskmenu-theme="light"] .task-patch-history-item{background:#fff}
  html[data-taskmenu-theme="light"] .task-patch-history-run.active{background:#e7eef7;border-color:#9aa9bc}
  html[data-taskmenu-theme="light"] .task-patch-history-delete{background:#fff0f1;border-color:#c47780;color:#7b2029}
  html[data-taskmenu-theme="light"] .task-patch-history-delete:hover{background:#ffe5e7}
  html[data-taskmenu-theme="light"] .task-patch-history-management{background:#fff;border-color:#d0d7de}
  html[data-taskmenu-theme="light"] .task-patch-history-cleanup{background:#fffaf0;border-color:#d8c69c}
  html[data-taskmenu-theme="light"] .task-patch-history-detail{border-color:#d0d7de}
  html[data-taskmenu-theme="light"] .task-patch-parallel{background:#f6f8fa;border-color:#d0d7de}
  html[data-taskmenu-theme="light"] .task-patch-parallel-run{background:#fff}
  html[data-taskmenu-theme="light"] .task-patch-run{background:#f6f8fa;border-color:#d0d7de}
  html[data-taskmenu-theme="light"] .task-patch-run-item{background:#fff}
  html[data-taskmenu-theme="light"] .task-patch-run-item.running{background:#eef5ff;border-color:#8caed8}
  html[data-taskmenu-theme="light"] .task-patch-run-item.passed{background:#eef9f0;border-color:#83ad8c}
  html[data-taskmenu-theme="light"] .task-patch-run-item.passed.collect-success{background:#fff9e8;border-color:#c8aa58}
  html[data-taskmenu-theme="light"] .task-patch-run-item.passed.collect-success .task-patch-run-status{color:#8b6d13}
  html[data-taskmenu-theme="light"] .task-patch-run-item.failed{background:#fff1f2;border-color:#c47780}
  html[data-taskmenu-theme="light"] .task-patch-run-item.warning{background:#fff9e8;border-color:#c8aa58}
  html[data-taskmenu-theme="light"] .task-patch-run-item.failed .task-patch-run-status{color:#9d2632}
  html[data-taskmenu-theme="light"] .task-patch-run-failure{border-color:#e0a8ae}
  html[data-taskmenu-theme="light"] .task-patch-run-failure-reason{color:#7b2029}
  html[data-taskmenu-theme="light"] .task-patch-run-failure-discovery{color:#445065}
  html[data-taskmenu-theme="light"] .task-patch-run-failure-fix{background:#eef6e6;color:#335728;border-left-color:#669d4f}
  html[data-taskmenu-theme="light"] .task-patch-run-failure-console pre{background:#fff;border-color:#e0a8ae}
  html[data-taskmenu-theme="light"] .task-patch-progress{background:#fff}
  html[data-taskmenu-theme="light"] .task-patch-artifacts{background:#f6f8fa;border-color:#d0d7de}
  html[data-taskmenu-theme="light"] .task-patch-artifact{background:#fff}
  `;
  document.head.append(style);

  const panel=document.createElement('aside');
  panel.className='task-patch-panel';
  panel.setAttribute('aria-label','Patch Tool');

  const head=document.createElement('div');head.className='task-patch-panel-head';
  const title=document.createElement('div');title.className='task-patch-panel-title';title.textContent='PATCH TOOL';
  const closeButton=document.createElement('button');closeButton.type='button';closeButton.className='task-patch-panel-close';closeButton.textContent='×';closeButton.title='Close Patch Tool';
  head.append(title,closeButton);

  const body=document.createElement('div');body.className='task-patch-panel-body';
  const note=document.createElement('p');note.className='task-patch-panel-note';
  note.textContent='Built-in Python Patch Tool. Queue inspection actions are native; execution still uses the authoritative Python engine with terminal fallback preserved.';
  const summary=document.createElement('div');summary.className='task-patch-summary';
  const summaryHead=document.createElement('div');summaryHead.className='task-patch-summary-head';
  const summaryTitle=document.createElement('div');summaryTitle.className='task-patch-summary-title';summaryTitle.textContent='Queue snapshot';
  const summaryStatus=document.createElement('div');summaryStatus.className='task-patch-summary-status';summaryStatus.textContent='Not loaded';
  const summaryRefresh=document.createElement('button');summaryRefresh.type='button';summaryRefresh.className='task-patch-summary-refresh';summaryRefresh.textContent='Refresh Queue';summaryRefresh.title='Reload PATCH/COLLECT queue, including when it is empty';
  const summaryTabs=document.createElement('div');summaryTabs.className='task-patch-summary-tabs';
  const queueTab=document.createElement('button');queueTab.type='button';queueTab.className='task-patch-summary-tab active';queueTab.textContent='Queue';
  const failedTab=document.createElement('button');failedTab.type='button';failedTab.className='task-patch-summary-tab';failedTab.textContent='Failed';
  summaryTabs.append(queueTab,failedTab);
  const summarySearch=document.createElement('div');summarySearch.className='task-patch-summary-search';
  const summarySearchInput=document.createElement('input');summarySearchInput.type='search';summarySearchInput.placeholder='Search name / id / summary / target';summarySearchInput.autocomplete='off';summarySearchInput.spellcheck=false;summarySearchInput.setAttribute('aria-label','Filter Patch queue');
  const summarySearchClear=document.createElement('button');summarySearchClear.type='button';summarySearchClear.textContent='Clear';summarySearchClear.title='Clear queue search';
  summarySearch.append(summarySearchInput,summarySearchClear);
  const summaryCounts=document.createElement('div');summaryCounts.className='task-patch-summary-counts';
  const summaryList=document.createElement('div');summaryList.className='task-patch-summary-list';
  const summaryWarnings=document.createElement('div');summaryWarnings.className='task-patch-summary-warning';
  summaryHead.append(summaryTitle,summaryStatus,summaryRefresh);
  const invalidQueueList=document.createElement('div');invalidQueueList.className='task-patch-invalid-list';invalidQueueList.hidden=true;
  summary.append(summaryHead,summaryTabs,summarySearch,summaryCounts,summaryList,summaryWarnings,invalidQueueList);

  const actionResultBox=document.createElement('div');actionResultBox.className='task-patch-action-result';actionResultBox.hidden=true;
  const actionResultHead=document.createElement('div');actionResultHead.className='task-patch-action-result-head';
  const actionResultTitle=document.createElement('div');actionResultTitle.className='task-patch-action-result-title';
  const actionResultClose=document.createElement('button');actionResultClose.type='button';actionResultClose.className='task-patch-action-result-close';actionResultClose.textContent='×';actionResultClose.title='Close action result';
  actionResultHead.append(actionResultTitle,actionResultClose);
  const actionResultMeta=document.createElement('div');actionResultMeta.className='task-patch-action-result-meta';
  const actionResultOutput=document.createElement('pre');actionResultOutput.className='task-patch-action-result-output';
  actionResultBox.append(actionResultHead,actionResultMeta,actionResultOutput);
  const promptBox=document.createElement('div');promptBox.className='task-patch-prompt';promptBox.hidden=true;
  const promptTitle=document.createElement('div');promptTitle.className='task-patch-prompt-title';
  const promptNote=document.createElement('div');promptNote.className='task-patch-prompt-note';
  const promptTools=document.createElement('div');promptTools.className='task-patch-prompt-tools';
  const promptItems=document.createElement('div');promptItems.className='task-patch-prompt-items';
  const promptButtons=document.createElement('div');promptButtons.className='task-patch-prompt-buttons';
  promptBox.append(promptTitle,promptNote,promptTools,promptItems,promptButtons);

  const resumeBox=document.createElement('div');resumeBox.className='task-patch-resume';resumeBox.hidden=true;
  const resumeHead=document.createElement('div');resumeHead.className='task-patch-resume-head';
  const resumeTitle=document.createElement('div');resumeTitle.className='task-patch-resume-title';resumeTitle.textContent='Smart Resume';
  const resumeStatus=document.createElement('div');resumeStatus.className='task-patch-resume-status';
  resumeHead.append(resumeTitle,resumeStatus);
  const resumeCounts=document.createElement('div');resumeCounts.className='task-patch-resume-counts';
  const resumeItems=document.createElement('div');resumeItems.className='task-patch-resume-items';
  const resumeOptions=document.createElement('div');resumeOptions.className='task-patch-resume-options';
  const resumeNote=document.createElement('div');resumeNote.className='task-patch-resume-note';
  resumeBox.append(resumeHead,resumeCounts,resumeItems,resumeOptions,resumeNote);

  const historyBox=document.createElement('div');historyBox.className='task-patch-history';historyBox.hidden=true;
  const historyHead=document.createElement('div');historyHead.className='task-patch-history-head';
  const historyTitle=document.createElement('div');historyTitle.className='task-patch-history-title';historyTitle.textContent='History';
  const historyStatus=document.createElement('div');historyStatus.className='task-patch-history-status';
  const historyTerminal=document.createElement('button');historyTerminal.type='button';historyTerminal.textContent='Terminal';historyTerminal.title='Open terminal evidence/fallback';
  const historyBack=document.createElement('button');historyBack.type='button';historyBack.textContent='Back';
  historyHead.append(historyTitle,historyStatus,historyTerminal,historyBack);
  const historyTools=document.createElement('div');historyTools.className='task-patch-history-tools';
  const historySearch=document.createElement('div');historySearch.className='task-patch-history-search';
  const historySearchInput=document.createElement('input');historySearchInput.type='search';historySearchInput.placeholder='Filter PATCH/COLLECT by file name…';historySearchInput.autocomplete='off';
  const historySearchClear=document.createElement('button');historySearchClear.type='button';historySearchClear.textContent='×';historySearchClear.title='Clear History search';historySearchClear.disabled=true;
  historySearch.append(historySearchInput,historySearchClear);
  const historyCleanupToggle=document.createElement('button');historyCleanupToggle.type='button';historyCleanupToggle.className='task-patch-history-cleanup-toggle';historyCleanupToggle.textContent='Cleanup…';
  historyTools.append(historySearch,historyCleanupToggle);
  const historyCleanup=document.createElement('div');historyCleanup.className='task-patch-history-cleanup';historyCleanup.hidden=true;
  const historyCleanupControls=document.createElement('div');historyCleanupControls.className='task-patch-history-cleanup-controls';
  const historyCleanupLabel=document.createElement('label');historyCleanupLabel.textContent='Older than';
  const historyCleanupDays=document.createElement('select');historyCleanupDays.setAttribute('aria-label','History cleanup age');
  const historyCleanupPreviewButton=document.createElement('button');historyCleanupPreviewButton.type='button';historyCleanupPreviewButton.textContent='Preview';
  const historyCleanupClose=document.createElement('button');historyCleanupClose.type='button';historyCleanupClose.textContent='Close';
  historyCleanupControls.append(historyCleanupLabel,historyCleanupDays,historyCleanupPreviewButton,historyCleanupClose);
  const historyCleanupSummary=document.createElement('div');historyCleanupSummary.className='task-patch-history-cleanup-summary';
  const historyCleanupCandidates=document.createElement('div');historyCleanupCandidates.className='task-patch-history-cleanup-candidates';
  const historyCleanupDelete=document.createElement('button');historyCleanupDelete.type='button';historyCleanupDelete.className='task-patch-history-cleanup-delete';historyCleanupDelete.hidden=true;
  historyCleanup.append(historyCleanupControls,historyCleanupSummary,historyCleanupCandidates,historyCleanupDelete);
  const historyRuns=document.createElement('div');historyRuns.className='task-patch-history-runs';
  const historyManagement=document.createElement('div');historyManagement.className='task-patch-history-management';historyManagement.hidden=true;
  const historyManagementMessage=document.createElement('div');historyManagementMessage.className='task-patch-history-management-message';
  const historyManagementFiles=document.createElement('div');historyManagementFiles.className='task-patch-history-management-files';
  historyManagement.append(historyManagementMessage,historyManagementFiles);
  const historyDetail=document.createElement('div');historyDetail.className='task-patch-history-detail';historyDetail.hidden=true;
  const historyDetailTitle=document.createElement('div');historyDetailTitle.className='task-patch-history-detail-title';
  const historyDetailMeta=document.createElement('div');historyDetailMeta.className='task-patch-history-detail-meta';
  const historyFiles=document.createElement('div');historyFiles.className='task-patch-history-files';
  const historyItems=document.createElement('div');historyItems.className='task-patch-history-items';
  const historyWarnings=document.createElement('div');historyWarnings.className='task-patch-history-warning';
  historyDetail.append(historyDetailTitle,historyDetailMeta,historyFiles,historyItems,historyWarnings);
  historyBox.append(historyHead,historyTools,historyCleanup,historyRuns,historyManagement,historyDetail);

  const planBox=document.createElement('div');planBox.className='task-patch-plan';planBox.hidden=true;
  const planHead=document.createElement('div');planHead.className='task-patch-plan-head';
  const planTitle=document.createElement('div');planTitle.className='task-patch-plan-title';planTitle.textContent='Plan';
  const planStatus=document.createElement('div');planStatus.className='task-patch-plan-status';
  const planTerminal=document.createElement('button');planTerminal.type='button';planTerminal.textContent='Terminal';planTerminal.title='Open terminal evidence/fallback';
  const planBack=document.createElement('button');planBack.type='button';planBack.textContent='Back';
  planHead.append(planTitle,planStatus,planTerminal,planBack);
  const planOverview=document.createElement('div');planOverview.className='task-patch-plan-overview';
  const planPrevious=document.createElement('div');planPrevious.className='task-patch-plan-note';
  const planItemsSection=document.createElement('div');planItemsSection.className='task-patch-plan-section';
  const planItemsTitle=document.createElement('div');planItemsTitle.className='task-patch-plan-section-title';planItemsTitle.textContent='Ordered items';
  const planItems=document.createElement('div');planItems.className='task-patch-plan-list';planItemsSection.append(planItemsTitle,planItems);
  const planConflictsSection=document.createElement('div');planConflictsSection.className='task-patch-plan-section';
  const planConflictsTitle=document.createElement('div');planConflictsTitle.className='task-patch-plan-section-title';planConflictsTitle.textContent='Static conflicts';
  const planConflicts=document.createElement('div');planConflicts.className='task-patch-plan-list';planConflictsSection.append(planConflictsTitle,planConflicts);
  const planResourcesSection=document.createElement('div');planResourcesSection.className='task-patch-plan-section';
  const planResourcesTitle=document.createElement('div');planResourcesTitle.className='task-patch-plan-section-title';planResourcesTitle.textContent='Resources';
  const planResources=document.createElement('div');planResources.className='task-patch-plan-list';planResourcesSection.append(planResourcesTitle,planResources);
  const planPreviewsSection=document.createElement('div');planPreviewsSection.className='task-patch-plan-section';
  const planPreviewsTitle=document.createElement('div');planPreviewsTitle.className='task-patch-plan-section-title';planPreviewsTitle.textContent='Previews';
  const planPreviews=document.createElement('div');planPreviews.className='task-patch-plan-list';planPreviewsSection.append(planPreviewsTitle,planPreviews);
  const planWarnings=document.createElement('div');planWarnings.className='task-patch-plan-note';
  planBox.append(planHead,planOverview,planPrevious,planItemsSection,planConflictsSection,planResourcesSection,planPreviewsSection,planWarnings);

  const healthBox=document.createElement('div');healthBox.className='task-patch-health';healthBox.hidden=true;
  const healthHead=document.createElement('div');healthHead.className='task-patch-health-head';
  const healthTitle=document.createElement('div');healthTitle.className='task-patch-health-title';healthTitle.textContent='Tool Health';
  const healthStatus=document.createElement('div');healthStatus.className='task-patch-health-status';
  const healthTerminal=document.createElement('button');healthTerminal.type='button';healthTerminal.textContent='Terminal';healthTerminal.title='Open terminal evidence/fallback';
  const healthBack=document.createElement('button');healthBack.type='button';healthBack.textContent='Back';
  healthHead.append(healthTitle,healthStatus,healthTerminal,healthBack);
  const healthOverview=document.createElement('div');healthOverview.className='task-patch-health-overview';
  const healthChecks=document.createElement('div');healthChecks.className='task-patch-health-checks';
  const healthMessages=document.createElement('div');healthMessages.className='task-patch-health-messages';
  healthBox.append(healthHead,healthOverview,healthChecks,healthMessages);

  const aiPackBox=document.createElement('div');aiPackBox.className='task-patch-ai-pack';aiPackBox.hidden=true;
  const aiPackHead=document.createElement('div');aiPackHead.className='task-patch-ai-pack-head';
  const aiPackTitle=document.createElement('div');aiPackTitle.className='task-patch-ai-pack-title';aiPackTitle.textContent='AI Pack';
  const aiPackStatus=document.createElement('div');aiPackStatus.className='task-patch-ai-pack-status';
  const aiPackClose=document.createElement('button');aiPackClose.type='button';aiPackClose.textContent='Close';
  aiPackHead.append(aiPackTitle,aiPackStatus,aiPackClose);
  const aiPackMeta=document.createElement('div');aiPackMeta.className='task-patch-ai-pack-meta';
  const aiPackActions=document.createElement('div');aiPackActions.className='task-patch-ai-pack-actions';
  const aiPackRefresh=document.createElement('button');aiPackRefresh.type='button';aiPackRefresh.textContent='Prepare / Refresh';
  const aiPackCopyPrompt=document.createElement('button');aiPackCopyPrompt.type='button';aiPackCopyPrompt.textContent='Copy Prompt';aiPackCopyPrompt.disabled=true;
  const aiPackDownload=document.createElement('a');aiPackDownload.textContent='Download ZIP';aiPackDownload.hidden=true;aiPackDownload.download='';
  const aiPackDownloadText=document.createElement('a');aiPackDownloadText.textContent='Download complete TXT';aiPackDownloadText.hidden=true;aiPackDownloadText.download='';
  const aiPackCopyText=document.createElement('button');aiPackCopyText.type='button';aiPackCopyText.textContent='Copy full TXT';aiPackCopyText.disabled=true;
  const aiPackCopyPath=document.createElement('button');aiPackCopyPath.type='button';aiPackCopyPath.textContent='Copy ZIP path';aiPackCopyPath.title='Copy absolute ZIP path on the TaskDeck host';aiPackCopyPath.disabled=true;
  aiPackActions.append(aiPackRefresh,aiPackCopyPrompt,aiPackDownload,aiPackDownloadText,aiPackCopyText,aiPackCopyPath);
  const aiPackRulesBox=document.createElement('div');aiPackRulesBox.className='task-patch-ai-pack-rules';
  const aiPackRulesLabel=document.createElement('label');aiPackRulesLabel.textContent='Project-specific AI rules';
  const aiPackRulesText=document.createElement('textarea');aiPackRulesText.rows=5;
  aiPackRulesText.placeholder='Example: This project must remain compatible with PHP 5.5. Do not use PHP 7/8 syntax or APIs. Use existing coding conventions.';
  aiPackRulesText.setAttribute('aria-label','Rules riêng của project trong AI Pack');
  const aiPackRulesTools=document.createElement('div');aiPackRulesTools.className='task-patch-ai-pack-rules-tools';
  const aiPackRulesSave=document.createElement('button');aiPackRulesSave.type='button';aiPackRulesSave.textContent='Save project rules';aiPackRulesSave.disabled=true;
  const aiPackRulesStatus=document.createElement('span');aiPackRulesStatus.textContent='Saved per workspace; Copy Prompt includes these rules.';
  aiPackRulesTools.append(aiPackRulesSave,aiPackRulesStatus);
  aiPackRulesBox.append(aiPackRulesLabel,aiPackRulesText,aiPackRulesTools);
  const aiPackPrompt=document.createElement('details');aiPackPrompt.className='task-patch-ai-pack-prompt';
  const aiPackPromptSummary=document.createElement('summary');aiPackPromptSummary.textContent='Standard prompt · Vietnamese';
  const aiPackPromptText=document.createElement('pre');
  aiPackPrompt.append(aiPackPromptSummary,aiPackPromptText);
  aiPackBox.append(aiPackHead,aiPackMeta,aiPackActions,aiPackRulesBox,aiPackPrompt);

  const runningHead=document.createElement('div');runningHead.className='task-patch-running-head';
  const runningTitle=document.createElement('div');runningTitle.className='task-patch-running-title';runningTitle.textContent='Running';
  const runningMeta=document.createElement('div');runningMeta.className='task-patch-running-meta';runningMeta.textContent='Waiting for Python execution state…';
  const runningActions=document.createElement('div');runningActions.className='task-patch-running-actions';
  const copyFailureLog=document.createElement('button');copyFailureLog.type='button';copyFailureLog.textContent='📋 Copy error log';copyFailureLog.title='Copy full Patch failure evidence for AI diagnosis';copyFailureLog.hidden=true;
  const terminalEvidence=document.createElement('button');terminalEvidence.type='button';terminalEvidence.textContent='Open terminal evidence';
  const runningBack=document.createElement('button');runningBack.type='button';runningBack.textContent='Back to Queue';runningBack.hidden=true;
  runningActions.append(copyFailureLog,terminalEvidence,runningBack);
  runningHead.append(runningTitle,runningMeta,runningActions);

  const parallelCollectBox=document.createElement('div');parallelCollectBox.className='task-patch-parallel';parallelCollectBox.hidden=true;
  const parallelCollectTitle=document.createElement('div');parallelCollectTitle.className='task-patch-parallel-title';parallelCollectTitle.textContent='Other active runs';
  const parallelCollectList=document.createElement('div');parallelCollectList.className='task-patch-parallel-list';
  parallelCollectBox.append(parallelCollectTitle,parallelCollectList);

  const runBox=document.createElement('div');runBox.className='task-patch-run';runBox.hidden=true;
  const runTitle=document.createElement('div');runTitle.className='task-patch-run-title';runTitle.textContent='Current run status';
  const progressNode=document.createElement('div');progressNode.className='task-patch-progress';progressNode.hidden=true;
  const progressHead=document.createElement('div');progressHead.className='task-patch-progress-head';
  const progressDetail=document.createElement('span');progressDetail.className='task-patch-progress-detail';
  progressNode.append(progressHead,progressDetail);
  const runItems=document.createElement('div');runItems.className='task-patch-run-items';
  runBox.append(runTitle,progressNode,runItems);

  const changesBox=document.createElement('section');changesBox.className='patch-changes';changesBox.hidden=true;
  const changesTitle=document.createElement('strong');changesTitle.textContent='Files affected by PATCH';
  const changesNote=document.createElement('p');changesNote.className='patch-changes-note';
  const changesList=document.createElement('div');changesList.className='patch-changes-list';
  changesBox.append(changesTitle,changesNote,changesList);
  const artifactBox=document.createElement('div');artifactBox.className='task-patch-artifacts';artifactBox.hidden=true;
  const artifactTitle=document.createElement('div');artifactTitle.className='task-patch-artifacts-title';artifactTitle.textContent='Current run artifacts';
  const artifactList=document.createElement('div');artifactList.className='task-patch-artifact-list';
  artifactBox.append(artifactTitle,artifactList);

  const actions=document.createElement('div');actions.className='task-patch-actions';
  body.append(note,summary,actionResultBox,promptBox,resumeBox,historyBox,planBox,healthBox,runningHead,runBox,changesBox,artifactBox,parallelCollectBox,actions);
  body.insertBefore(aiPackBox,runningHead);
  panel.append(head,body);
  panesHost.append(panel);

  const patchTab=document.createElement('button');patchTab.type='button';patchTab.className='tab task-patch-tab';patchTab.dataset.id='patch';patchTab.hidden=true;
  const patchTabLabel=document.createElement('span');patchTabLabel.textContent='Patch Tool';
  const patchTabClose=document.createElement('span');patchTabClose.className='close';patchTabClose.textContent='×';patchTabClose.title='Close Patch Tool';
  patchTab.append(patchTabLabel,patchTabClose);tabsHost.append(patchTab);

  function patchUIMode(){return globalThis.TaskMenuPatchUISettings?.mode==='terminal'?'terminal':'native';}

  const actionDefs=[
    ['queue','Queue','Open the normal PATCH/COLLECT queue'],
    ['upload','Upload','Upload PATCH/COLLECT package(s) from this browser'],
    ['paste','Paste text','Paste Python PATCH or JSON/Python COLLECT (no ZIP required)'],
    ['resume','Resume','Continue an interrupted or failed run'],
    ['history','History','Open Patch Tool reports/history'],
    ['plan','Plan','Inspect the execution plan without replacing the Python engine'],
    ['health','Health','Audit the active bundled Patch Tool runtime'],
    ['ai-pack','AI Pack','Package current docs + standard prompt for a new AI chat'],
    ...(!app.sharedMode?[['nim-gateway','Nim Gateway','Install or register the existing Nim gateway and copy the AI prompt']]:[]),
  ];
  const buttons=[];
  const patchUploadInput=document.createElement('input');
  patchUploadInput.type='file';
  patchUploadInput.accept='.zip,.tar,.tgz,.tar.gz,.py,.txt,.json,application/zip,application/x-tar,application/gzip,text/x-python,text/plain,application/json';
  patchUploadInput.multiple=true;
  patchUploadInput.hidden=true;
  actions.append(patchUploadInput);
  const pasteDialog=document.createElement('dialog');pasteDialog.className='task-patch-paste-dialog';
  pasteDialog.style.cssText='width:min(760px,94vw);max-height:90vh;overflow:auto;padding:18px;background:#17202b;color:#f5f6f8;border:1px solid #66758d;border-radius:9px;box-shadow:0 16px 50px #0009';
  const pasteTitle=document.createElement('h3');pasteTitle.textContent='Paste PATCH / COLLECTION text';
  const pasteKindStatus=document.createElement('p');pasteKindStatus.setAttribute('role','status');pasteKindStatus.style.margin='8px 0';
  const pasteNameLabel=document.createElement('label');pasteNameLabel.textContent='Short package name';
  const pasteName=document.createElement('input');pasteName.type='text';pasteName.placeholder='e.g. fix-connection';pasteName.maxLength=48;
  const pasteHelp=document.createElement('p');pasteHelp.style.opacity='.8';
  const pasteSource=document.createElement('textarea');pasteSource.rows=18;pasteSource.spellcheck=false;
  pasteSource.setAttribute('aria-label','Paste clear-text PATCH/COLLECT source');
  pasteSource.style.cssText='width:100%;box-sizing:border-box;min-height:260px;resize:vertical;white-space:pre;font:12px/1.5 monospace';
  const pasteDiagnostic=document.createElement('section');pasteDiagnostic.hidden=true;
  pasteDiagnostic.style.cssText='border:1px solid #bd845e;border-radius:6px;padding:10px;margin:8px 0';
  const pasteDiagnosticTitle=document.createElement('strong');
  const pasteDiagnosticReport=document.createElement('textarea');
  pasteDiagnosticReport.readOnly=true;pasteDiagnosticReport.rows=8;pasteDiagnosticReport.spellcheck=false;
  pasteDiagnosticReport.setAttribute('aria-label','Paste error report and repair instructions for AI');
  pasteDiagnosticReport.style.cssText='display:block;width:100%;box-sizing:border-box;resize:vertical;margin:8px 0;font:12px/1.5 monospace';
  const pasteCopyError=document.createElement('button');pasteCopyError.type='button';pasteCopyError.textContent='Copy error for AI';
  const pasteCopyStatus=document.createElement('span');pasteCopyStatus.setAttribute('role','status');pasteCopyStatus.style.marginLeft='8px';
  const pasteCopyHelp=document.createElement('small');
  pasteCopyHelp.style.cssText='display:block;margin-top:6px;opacity:.8';
  pasteCopyHelp.textContent='The report may contain a short source excerpt or server error. Review it before sharing with an external AI.';
  pasteDiagnostic.append(pasteDiagnosticTitle,pasteDiagnosticReport,pasteCopyError,pasteCopyStatus,pasteCopyHelp);
  const pasteButtons=document.createElement('div');pasteButtons.style.cssText='display:flex;gap:8px;justify-content:flex-end;margin-top:9px';
  const pasteCancel=document.createElement('button');pasteCancel.type='button';pasteCancel.textContent='Cancel';
  const pasteSubmit=document.createElement('button');pasteSubmit.type='button';pasteSubmit.textContent='Add to Queue';pasteSubmit.disabled=true;
  pasteButtons.append(pasteCancel,pasteSubmit);
  for(const element of [pasteNameLabel,pasteName])element.style.display='block';
  pasteName.style.marginBottom='8px';
  pasteDialog.append(pasteTitle,pasteNameLabel,pasteName,pasteHelp,pasteSource,pasteKindStatus,pasteDiagnostic,pasteButtons);
  document.body.append(pasteDialog);
  // Detection is a local preview only. The server independently detects
  // and validates the actual payload before publishing a queue package.
  function pasteIssue(code,message,fix,detail='',blocking=true){
    return {code,message,fix,detail,blocking};
  }
  function describePasteJSONError(raw,text,offset,error){
    const reason=String(error?.message||error);
    const pos=reason.match(/\bposition\s+(\d+)/i);
    const coords=reason.match(/\bline\s+(\d+)[,\s]+column\s+(\d+)/i);
    let index=null;
    if(pos)index=Number(pos[1]);
    else if(coords){
      const lines=text.split('\n');
      const line=Number(coords[1]),column=Number(coords[2]);
      if(line>=1&&line<=lines.length&&column>=1&&column<=lines[line-1].length+1)
        index=lines.slice(0,line-1).reduce((n,l)=>n+l.length+1,0)+column-1;
    }else if(/unexpected end|end of (?:JSON|data|input)/i.test(reason))index=text.length;
    let detail='Parser: '+reason.slice(0,1500);
    if(index!==null&&index>=0&&index<=text.length){
      const at=offset+index;
      const prefix=raw.slice(0,at);
      const line=prefix.split('\n').length;
      const lineStart=prefix.lastIndexOf('\n')+1;
      let lineEnd=raw.indexOf('\n',at);
      if(lineEnd<0)lineEnd=raw.length;
      const excerptStart=Math.max(lineStart,at-80),excerptEnd=Math.min(lineEnd,at+80);
      const left=excerptStart>lineStart?'…':'';
      const right=excerptEnd<lineEnd?'…':'';
      const excerpt=raw.slice(excerptStart,excerptEnd).replace(/\t/g,' ').replace(/[\x00-\x1f]/g,' ');
      detail+='\nLocation in pasted text: line '+line+', column '+(at-lineStart+1)+' (character offset '+at+', zero-based).';
      detail+='\nNear error:\n'+left+excerpt+right+'\n'+' '.repeat(left.length+at-excerptStart)+'^';
    }
    return pasteIssue('PASTE_INVALID_JSON','Invalid JSON syntax.',
      'Return exactly one complete JSON object. Escape quotes inside string values as \\" and regex backslashes as \\\\ (for example, "\\\\bword\\\\b"). Remove stray line-ending backslashes and trailing commas. Do not Markdown-escape glob asterisks inside JSON strings. Close all strings, arrays and objects. Validate with a strict JSON parser before returning.',detail);
  }
  function detectPasteInputKind(input){
    const raw=String(input||'');
    let text=raw.replace(/^\uFEFF/,'').trim();
    let offset=raw.indexOf(text);
    const fence=String.fromCharCode(96).repeat(3);
    if(!text)return {kind:''};
    if(text.startsWith(fence)){
      const newline=text.indexOf('\n');
      if(newline>=0&&text.endsWith(fence)){
        const body=text.slice(newline+1,-3);
        const inner=body.trim();
        if(!inner.includes(fence)){
          offset+=newline+1+body.indexOf(inner);
          text=inner;
        }
      }else{
        return {kind:'',issue:pasteIssue('PASTE_INCOMPLETE_FENCE','Incomplete Markdown code fence.',
          'Paste only the complete payload, without Markdown fences or surrounding prose, or close the single code block.')};
      }
    }
    if(text.startsWith('{')||text.startsWith('[')){
      let obj;
      try{obj=JSON.parse(text);}catch(error){return {kind:'',issue:describePasteJSONError(raw,text,offset,error)};}
      if(!obj||typeof obj!=='object'||Array.isArray(obj))return {kind:'',issue:pasteIssue('PASTE_JSON_ROOT','JSON root must be an object, not an array.',
        'Return a single project-bound JSON object using the correct payload structure from the current AI Pack ZIP.')};
      const kinds={files:'patch-ops',actions:'collect',c:'collect-ucc',post_patch:'patch-manifest',e:'unsupported-uce'};
      const matches=Object.keys(kinds).filter(key=>Object.prototype.hasOwnProperty.call(obj,key));
      if(matches.length>1)return {kind:'',issue:pasteIssue('PASTE_AMBIGUOUS_FORMAT','Multiple payload formats found: '+matches.join(', ')+'.',
        'Return one supported payload format per submission; use the current AI Pack ZIP to choose the correct structure.')};
      if(matches[0]==='e')return {kind:'unsupported-uce',issue:pasteIssue('PASTE_RAW_UCE','Raw UCE requires verified conversation references.',
        'Use project-bound Compact OPS from the current AI Pack ZIP instead, or use UCE in its verified Agent Chat conversation.')};
      if(obj.type==='taskdeck_command_request'||Object.prototype.hasOwnProperty.call(obj,'blocks'))return {kind:'unsupported-cer',issue:pasteIssue('PASTE_REVIEWED_COMMAND','Reviewed shell scripts require Agent Chat review.',
        'Use Agent Chat for reviewed shell scripts. Eligible commands can use project-bound UCC or a command-only manifest; do not bypass the review requirement.')};
      if(!matches.length)return {kind:'',issue:pasteIssue('PASTE_UNKNOWN_JSON_FORMAT','Valid JSON, but no recognized payload field.',
        'Use the current AI Pack ZIP. Expected a supported top-level field: files (Compact OPS), actions (COLLECT), c (UCC), or post_patch (command-only manifest). Preserve the active project identity.')};
      const kind=kinds[matches[0]];
      // These are required by the server for manual COLLECT/UCC. Diagnose
      // only guaranteed validation failures here; do not duplicate action
      // schemas, path policy, command approvals, or identity matching.
      if(kind==='collect'||kind==='collect-ucc'){
        const project=obj.project;
        const missing=['key','id'].filter(field=>!project||typeof project!=='object'||typeof project[field]!=='string'||!project[field]).map(field=>'project.'+field);
        if(missing.length)return {kind,issue:pasteIssue('PASTE_PROJECT_FIELDS','Missing or invalid project identity field(s).',
          'Copy the exact non-empty string values for project.key and project.id from the current workspace AI Pack ZIP. Do not guess the values.',
          'Required fields: '+missing.join(', ')+'.')};
      }
      if(kind==='collect'&&(!Array.isArray(obj.actions)||!obj.actions.length))
        return {kind,issue:pasteIssue('PASTE_COLLECT_ACTIONS','COLLECT requires a non-empty actions array.',
          'Set the top-level actions field to a non-empty JSON array of supported action objects, using the current AI Pack ZIP. Preserve all requested actions.',
          'Field: actions. Expected: non-empty array. Actual: '+(obj.actions===null?'null':Array.isArray(obj.actions)?'empty array':typeof obj.actions)+'.')};
      if(kind==='collect-ucc'&&(typeof obj.c!=='string'||!obj.c.trim()))
        return {kind,issue:pasteIssue('PASTE_UCC_PROGRAM','UCC requires a non-empty c string.',
          'Place the complete UCC program in the top-level c string. Encode newlines and quotes as valid JSON escapes; follow the current AI Pack grammar.',
          'Field: c. Expected: non-empty string.')};
      // JSON accepts \b as a backspace, not a regex word boundary. Warn
      // without altering valid JSON or changing server admission rules.
      if(kind==='collect'&&Array.isArray(obj.actions)){
        const affected=[];
        obj.actions.forEach((action,i)=>{
          if(action?.regex===true&&typeof action.query==='string'&&action.query.includes('\b')&&affected.length<5)affected.push('actions['+i+'].query');
        });
        if(affected.length)return {kind,issue:pasteIssue('PASTE_REGEX_BACKSPACE','Possible regex escaping error.',
          'If these queries intend a word boundary, write "\\\\b" in JSON, not "\\b". Preserve intentional backspace characters. Check all regex backslashes before submitting.',
          'Decoded backspace found in '+affected.join(', ')+'.',false)};
      }
      return {kind};
    }
    if(/^\s*COLLECT_REQUEST_JSON\s*=/m.test(text))return {kind:'collect'};
    if(/^\s*#\s*TASKDECK_PROJECT_KEY:\s*\S+\s*$/m.test(text)&&/^\s*#\s*TASKDECK_PROJECT_ID:\s*\S+\s*$/m.test(text))return {kind:'patch-python'};
    return {kind:'',issue:pasteIssue('PASTE_UNRECOGNIZED_FORMAT','Unrecognized or incomplete input format.',
      'Return only the complete payload, without introductory prose. Use project-bound UCC, Compact OPS, COLLECT, a command-only manifest or manual Python with both TASKDECK_PROJECT_KEY and TASKDECK_PROJECT_ID headers, following the current AI Pack ZIP.')};
  }
  function describePasteServerFailure(status,reason){
    const rawDetail=String(reason||'No error details returned.');
    const detail=rawDetail.slice(0,5000)+(rawDetail.length>5000?'\n[Server response truncated]':'');
    const message=!status?'Unable to confirm the paste request.':status>=500?'TaskDeck server error (HTTP '+status+'); queue outcome may be uncertain.':'TaskDeck rejected the paste (HTTP '+status+').';
    let fix='Use the current AI Pack ZIP and correct the reported fields or action structure. Preserve the intended operations and active project identity.';
    // Service and authorization errors are operator issues, not instructions
    // to regenerate a payload or weaken its approval requirements.
    if(!status||status>=500)fix='Check the queue and TaskDeck server status before retrying: the outcome may be uncertain. Do not automatically resubmit. If necessary, ask the operator to inspect server logs.';
    else if(status===401||status===403)fix='Check the active workspace, session and permissions. Do not bypass approval or access restrictions. If approval is required, use the normal review flow.';
    else if(status===409)fix='Check the active workspace, project identity availability and queue state. Resolve the reported conflict before retrying; do not alter the payload merely to bypass the conflict.';
    else if(/project.*(?:identity|key|id)|TASKDECK_PROJECT_(?:KEY|ID)/i.test(detail))
      fix='Copy the exact project.key and project.id (or both manual Python project headers) from the current workspace AI Pack. Never guess or reuse another project identity.';
    else if(/duplicate|unique JSON|ambiguous/i.test(detail))
      fix='Return one JSON object with unique keys and only one supported payload format. Validate with a strict JSON parser.';
    else if(/conversation.*ref|raw UCE|reviewed shell/i.test(detail))
      fix='Use project-bound literal paths and the manual formats in the AI Pack ZIP. Conversation references and reviewed shell scripts require the appropriate Agent Chat flow.';
    else if(/COLLECT_REQUEST_JSON|triple.quote/i.test(detail))
      fix='Prefer a single complete COLLECT JSON object. If using the legacy COLLECT_REQUEST_JSON literal, enclose only valid JSON in matching triple quotes; do not provide executable Python.';
    else if(/invalid (?:COLLECT|paste) JSON|invalid character|unexpected end/i.test(detail))
      fix='Correct the JSON syntax near the reported location. Escape inner quotes and regex backslashes, remove stray Markdown escaping and trailing commas, and validate the complete JSON object with a strict parser.';
    else if(/at least one action|field "actions"|field .*actions/i.test(detail))
      fix='Set the top-level actions field to a non-empty JSON array of supported COLLECT actions from the current AI Pack.';
    else if(/manual UCC|UCC_[A-Z_]+/i.test(detail))
      fix='Correct the UCC program in the c field using the reported line, error code and current AI Pack grammar. Use literal project paths and preserve command approval requirements.';
    else if(/cannot unmarshal|unknown field|expects /i.test(detail))
      fix='Correct the reported field name or JSON value type according to the current AI Pack schema. Preserve all intended actions.';
    return pasteIssue(status?'PASTE_SERVER_HTTP_'+status:'PASTE_REQUEST_UNCONFIRMED',message,fix,'Server response: '+detail,false);
  }
  function formatPasteRepairReport(issue,kind){
    return ['TaskDeck — Paste PATCH / COLLECTION text',
      (issue.blocking?'Error':issue.code==='PASTE_REGEX_BACKSPACE'?'Warning':'Request error')+': '+issue.message,
      'Code: '+issue.code,
      'Stage: '+(issue.code.startsWith('PASTE_SERVER_HTTP_')||issue.code==='PASTE_REQUEST_UNCONFIRMED'?'Server / request':'Local validation')+(kind?'\nDetected format: '+(pasteFormatLabels[kind]||kind):''),
      issue.detail,'How to fix: '+issue.fix,
      'AI: diagnose the reported issue and, if the payload needs correction, return the complete corrected payload in the supported format. Keep the original task intent, actions, project identity and approval requirements. Do not invent IDs or execute anything. For service/permission errors, explain the required operator action instead.'].filter(Boolean).join('\n\n');
  }
  const pasteFormatLabels={
    'patch-ops':'PATCH · Compact OPS (recommended)',
    'collect':'COLLECT · JSON / Python JSON literal',
    'collect-ucc':'COLLECT · UCC (project-bound)',
    'patch-manifest':'COMMAND · Command-only manifest',
    'patch-python':'PATCH · Legacy manual Python'
  };
  pasteHelp.textContent='Paste project-bound UCC, Compact OPS, COLLECT JSON / Python literal, command-only manifest, or manual Python. Format is detected automatically. Nothing runs until normal queue confirmation. External AI examples are in the AI Pack ZIP.';
  let pasteServerIssue=null;
  function renderPasteDiagnostic(issue,kind){
    pasteDiagnostic.hidden=!issue;
    const report=issue?formatPasteRepairReport(issue,kind):'';
    if(pasteDiagnosticReport.value!==report){
      pasteDiagnosticReport.value=report;
      pasteCopyStatus.textContent='';
    }
    pasteDiagnosticTitle.textContent=issue?(issue.code==='PASTE_REGEX_BACKSPACE'?'Warning — check before submitting':'Error details and repair instructions'):'';
  }
  const updatePasteDetection=()=>{
    const text=pasteSource.value;
    if(pasteServerIssue&&(pasteServerIssue.source!==text||pasteServerIssue.name!==pasteName.value))pasteServerIssue=null;
    const oversized=new TextEncoder().encode(text).length>8*1024*1024;
    const result=oversized?{kind:'',issue:pasteIssue('PASTE_TOO_LARGE','Input exceeds 8 MiB.',
      'Split the request into smaller independent supported payloads, each within 8 MiB and with the same active project identity.')}:detectPasteInputKind(text);
    const kind=result.kind;
    const issue=pasteServerIssue?.issue||result.issue;
    pasteKindStatus.textContent=issue&&issue.blocking?issue.message:!text.trim()?'Detected format: —':kind?'Detected format: '+pasteFormatLabels[kind]:'Unrecognized or incomplete input format.';
    renderPasteDiagnostic(issue,kind);
    pasteSubmit.disabled=uploadBusy||!kind||Boolean(result.issue?.blocking);
  };
  pasteKindStatus.textContent='Detected format: —';
  pasteSource.oninput=updatePasteDetection;
  pasteName.oninput=updatePasteDetection;
  pasteCopyError.onclick=async()=>{
    const report=pasteDiagnosticReport.value;
    if(!report)return;
    let copied=false;
    if(navigator.clipboard&&window.isSecureContext){
      try{await navigator.clipboard.writeText(report);copied=true;}catch{}
    }
    if(!copied&&pasteDiagnosticReport.value!==report)return;
    if(!copied){
      pasteDiagnosticReport.focus();pasteDiagnosticReport.select();
      try{copied=document.execCommand('copy');}catch{}
    }
    if(pasteDiagnosticReport.value===report)pasteCopyStatus.textContent=copied?'Copied. Review the report before sharing with AI.':'Select the report and press Ctrl/Cmd+C to copy.';
  };
  pasteCancel.onclick=()=>pasteDialog.close();
  let uploadButton=null;
  let uploadBusy=false;
  let activeSessionId='';
  let returnViewId='';
  let tabReadOnly=false;
  let protocolPollGeneration=0;
  let lifecycleSuspended=false;
  const queueAutoRefreshIntervalMS=5000;
  const queueAutoRefreshRetryMS=1000;
  let activePatchMode='queue';
  let queueAutoRefreshTimer=0;
  let queueAutoRefreshBusy=false;
  let queueLastPointerActionAt=0;
  let queueSilentRefreshPending=false;
  let lastQueueSnapshotSessionId='';
  let latestQueueSnapshot=null;
  let queueSummaryView='queue';
  let queueSearchQuery='';
  let activeQueuePrompt=null;
  let activeQueuePromptSessionId='';
  let queuePromptLoadPending=false;
  let latestResumeSnapshot=null;
  let activeResumePrompt=null;
  let resumeBusy=false;
  let actionBusy=false;
  let actionPollGeneration=0;
  let queueMutationBusy=false;
  let queueMutationPollGeneration=0;
  let historyPollGeneration=0;
  let latestHistorySnapshot=null;
  let latestHistoryReport=null;
  let activeHistoryPrompt=null;
  let activeHistoryRunID='';
  let historySearchQuery='';
  let latestHistoryCleanupPreview=null;
  let historyBusy=false;
  let historyManagementBusy=false;
  let historyManagementPollGeneration=0;
  let historySupportBusy=false;
  let historySupportPollGeneration=0;
  let historyCleanupBusy=false;
  let historyCleanupPollGeneration=0;
  let historyMode=false;
  let latestPlanSnapshot=null;
  let planMode=false;
  let latestHealthSnapshot=null;
  let healthMode=false;
  let aiPackBusy=false;
  let latestAIPack=null;
  let runningMode=false;
  let runningFinished=false;
  let runningStartedAtMs=0;
  let runningLastEventCount=-1;
  let runningLastEventAtMs=0;
  let parallelCollectBusy=false;
  let parallelCollectPollGeneration=0;
  const parallelCollectRuns=new Map();
  const dismissedNativeRuns=new Set();
  let nativeRunDiscoveryTimer=0,nativeRunDiscoveryBusy=false,nativeRunDiscoveryGeneration=0;
  let foregroundRunDescriptor=null;
  let foregroundProtocolState=null;
  const commandOpenPaths=new Set();
  const commandConsoleCache=new Map();
  const commandConsoleLastFetch=new Map();
  const commandConsolePending=new Map();
  const commandConsoleNodes=new Map();
  // Preserve the user's scroll position across protocol-driven row rebuilds.
  // A newly opened console follows the live tail until the user scrolls away.
  const commandConsoleScrollState=new Map();
  let patchChangesKey='',patchChangesSequence=0;
  for(const [mode,label,detail] of actionDefs){
    const button=document.createElement('button');
    button.type='button';
    button.className='task-patch-action';
    button.dataset.patchMode=mode;
    const strong=document.createElement('strong');strong.textContent=label;
    const span=document.createElement('span');span.textContent=detail;
    button.append(strong,span);
    if(mode==='upload')uploadButton=button;
    button.onclick=()=>{
      if(mode==='upload'){choosePatchUpload().catch(app.showError);return;}
      if(mode==='paste'){
        if(!patchUploadAllowed()){app.showError(new Error('Patch upload requires patch.run permission'));return;}
        if(runningMode){app.showError(new Error('Finish the current PATCH/COLLECT run before pasting new input'));return;}
        updatePasteDetection();pasteDialog.showModal();pasteSource.focus();return;
      }
      if(mode==='ai-pack'){prepareAIPack(button).catch(app.showError);return;}
      if(mode==='nim-gateway'){openNimGateway().catch(app.showError);return;}
      start(mode,button).catch(app.showError);
    };
    actions.append(button);buttons.push(button);
  }
  patchUploadInput.onchange=()=>{
    const files=[...(patchUploadInput.files||[])];
    patchUploadInput.value='';
    if(!files.length)return;
    const textual=files.filter(file=>/\\.(txt|json)$/i.test(file.name));
    if(textual.length){
      if(files.length!==1){app.showError(new Error('Upload text files one at a time so PATCH/COLLECT mode can be checked'));return;}
      const file=textual[0];
      if(file.size>8*1024*1024){app.showError(new Error('Text inputs must be under 8 MiB'));return;}
      file.text().then(text=>{
        pasteName.value=file.name.replace(/\\.(txt|json)$/i,'');
        pasteSource.value=text;
        updatePasteDetection();
        pasteDialog.showModal();
      }).catch(app.showError);
      return;
    }
    uploadPatchPackages(files).catch(app.showError);
  };

  function setReadOnly(enabled){
    tabReadOnly=Boolean(enabled);
    patchTab.classList.toggle('taskdeck-tab-readonly',tabReadOnly);
    if(tabReadOnly)panel.dataset.taskdeckReadonly='1';else delete panel.dataset.taskdeckReadonly;
    panel.setAttribute('aria-readonly',tabReadOnly?'true':'false');
    if(uploadButton)uploadButton.disabled=tabReadOnly||uploadBusy||(app.sharedMode&&!app.hasPermission?.('patch.run'));
    return tabReadOnly;
  }

  function patchUploadAllowed(){
    return !tabReadOnly&&(!app.sharedMode||Boolean(app.hasPermission?.('patch.run')));
  }

  async function choosePatchUpload(){
    if(uploadBusy)return;
    if(!patchUploadAllowed())throw new Error('Patch upload requires patch.run permission');
    patchUploadInput.click();
  }

  async function uploadPatchPackage(file,overwrite=false){
    const form=new FormData();
    form.append('file',file,file.name||'patch-package.zip');
    const response=await app.fetchWithLease('/api/patch/upload'+(overwrite?'?overwrite=1':''),{
      method:'POST',body:form,cache:'no-store'
    });
    if(response.status===409&&!overwrite){
      const message=(await response.text()).trim();
      if(message.includes('already exists')&&window.confirm((file.name||'Package')+' already exists in Patch queue. Overwrite it?')){
        return uploadPatchPackage(file,true);
      }
      if(message.includes('already exists'))return {skipped:true,name:file.name||'package'};
      throw new Error(message||response.statusText);
    }
    if(!response.ok)throw new Error((await response.text()).trim()||response.statusText);
    return response.json();
  }

  async function uploadPastedPythonFile(file){
    if(file.size>8*1024*1024)throw new Error('Standalone Python PATCH must be no larger than 8 MiB');
    const response=await app.fetchWithLease('/api/patch/paste',{
      method:'POST',headers:{'Content-Type':'application/json'},cache:'no-store',
      body:JSON.stringify({kind:'patch-python',name:file.name.replace(/\\.py$/i,''),text:await file.text()})
    });
    if(!response.ok)throw new Error((await response.text()).trim()||response.statusText);
    return response.json();
  }

  function renderPatchUploadStatus(title,meta,output=''){
    actionResultTitle.textContent=title;
    actionResultMeta.textContent=meta;
    actionResultOutput.textContent=output;
    actionResultBox.hidden=false;
  }

  async function refreshPatchQueueAfterUpload(){
    if(runningMode){
      await openQueueWhileRunning();
      return;
    }
    if(activeSessionId){
      await refreshQueueSessionSilently(activeSessionId);
      return;
    }
    await start('queue');
  }

  async function uploadPatchPackages(files){
    if(uploadBusy||!files?.length)return [];
    if(!patchUploadAllowed())throw new Error('Patch upload requires patch.run permission');
    if(runningMode)throw new Error('A PATCH/COLLECT run is active. Upload after it finishes, or return to Queue first.');
    uploadBusy=true;
    if(uploadButton)uploadButton.disabled=true;
    const uploaded=[],skipped=[];
    try{
      for(let i=0;i<files.length;i+=1){
        const file=files[i];
        renderPatchUploadStatus('Upload PATCH/COLLECT',`Uploading ${i+1}/${files.length} · ${file.name}`,'Packages are published directly to patchs/ and then classified by the Patch runtime.');
        const result=/\\.py$/i.test(file.name)
          ? await uploadPastedPythonFile(file)
          : await uploadPatchPackage(file,false);
        if(result?.skipped){skipped.push(result.name||file.name);continue;}
        uploaded.push(result);
      }
      const names=uploaded.map(item=>String(item?.name||'')).filter(Boolean);
      const parts=[uploaded.length+' uploaded'];
      if(skipped.length)parts.push(skipped.length+' skipped');
      renderPatchUploadStatus('Upload PATCH/COLLECT',parts.join(' · '),names.length?'Queued in patchs/:\n'+names.join('\n'):'No package was uploaded.');
      if(uploaded.length){
        summaryStatus.textContent='Uploaded '+uploaded.length+' package(s) · refreshing Queue…';
        await refreshPatchQueueAfterUpload();
      }
      return uploaded;
    }finally{
      uploadBusy=false;
      if(uploadButton)uploadButton.disabled=tabReadOnly||(app.sharedMode&&!app.hasPermission?.('patch.run'));
    }
  }

  async function queuePastedText(){
    if(uploadBusy||!patchUploadAllowed()||runningMode)throw new Error('PATCH/COLLECT paste is not permitted while running');
    uploadBusy=true;pasteSubmit.disabled=true;
    pasteSource.readOnly=true;pasteName.readOnly=true;
    pasteServerIssue=null;
    updatePasteDetection();
    try{
      const source=pasteSource.value,name=pasteName.value;
      let response,result;
      try{
        response=await app.fetchWithLease('/api/patch/paste',{
          method:'POST',headers:{'Content-Type':'application/json'},cache:'no-store',
          body:JSON.stringify({kind:'auto',name:pasteName.value,text:pasteSource.value})
        });
        if(!response.ok){
          const reason=(await response.text()).trim()||response.statusText;
          pasteServerIssue={source,name,issue:describePasteServerFailure(response.status,reason)};
          return;
        }
        result=await response.json();
      }catch(error){
        pasteServerIssue={source,name,issue:describePasteServerFailure(0,String(error?.message||error))};
        return;
      }
      pasteDialog.close();
      pasteSource.value='';pasteName.value='';
      renderPatchUploadStatus('Pasted PATCH/COLLECT',result.queue_path||result.name,
        'A standard queue ZIP was generated. Select and run the item using the normal Patch Tool confirmation workflow.');
      await refreshPatchQueueAfterUpload();
      return result;
    }finally{
      uploadBusy=false;
      pasteSource.readOnly=false;pasteName.readOnly=false;
      updatePasteDetection();
    }
  }
  pasteSubmit.onclick=()=>queuePastedText().catch(app.showError);

  function cancelPatchPanelPolling(){
    protocolPollGeneration+=1;
    actionPollGeneration+=1;
    queueMutationPollGeneration+=1;
    historyPollGeneration+=1;
    historyManagementPollGeneration+=1;
    historySupportPollGeneration+=1;
    historyCleanupPollGeneration+=1;
    parallelCollectPollGeneration+=1;
    cancelNativeRunDiscovery();
  }
  function resumePatchPanelPolling(){
    if(activeSessionId)void pollProtocol(activeSessionId,!runningMode&&!planMode&&!healthMode,true);
    if(parallelCollectRuns.size)void pollParallelCollectRuns();
  }
  function suspendPatchPanelLifecycle(){
    if(lifecycleSuspended)return;
    lifecycleSuspended=true;
    cancelPatchPanelPolling();
  }
  function resumePatchPanelLifecycle(){
    if(!lifecycleSuspended)return;
    lifecycleSuspended=false;
    resumePatchPanelPolling();
  }
  function patchQueueListActive(){
    return patchUIMode()==='native'
      &&String(app.active||'')==='external:patch'
      &&panel.classList.contains('visible')
      &&document.visibilityState!=='hidden'
      &&activePatchMode==='queue'
      &&!runningMode&&!historyMode&&!planMode&&!healthMode;
  }
  function patchQueueBrowserActive(){
    return patchQueueListActive()&&(typeof document.hasFocus!=='function'||document.hasFocus());
  }
  function cancelQueueAutoRefreshTimer(){
    if(queueAutoRefreshTimer){clearTimeout(queueAutoRefreshTimer);queueAutoRefreshTimer=0;}
  }
  function scheduleQueueAutoRefresh(delay=queueAutoRefreshIntervalMS){
    cancelQueueAutoRefreshTimer();
    if(!patchQueueBrowserActive())return;
    queueAutoRefreshTimer=setTimeout(()=>{
      queueAutoRefreshTimer=0;
      void refreshQueueForActivity('interval');
    },Math.max(0,Number(delay)||0));
  }
  function queueSessionSnapshotSettled(){
    // A snapshot can arrive before Python has emitted its actionable prompt.
    // Do not stop/restart that session while it is still preparing the prompt.
    return !queuePromptLoadPending&&!queueSilentRefreshPending
      &&(!activeSessionId||lastQueueSnapshotSessionId===activeSessionId);
  }
  // The refresh starts a new Python queue session; do not terminate the
  // prompt while the pointer is on an actionable item or just pressed it.
  // Explicit manual Refresh is unaffected. Keyboard selection stays alive
  // through the keyed DOM update and saved selection restoration.
  function queuePointerInteractionActive(){
    const targets='.task-patch-summary-item button:hover, '+
      '.task-patch-prompt-item:hover, .task-patch-prompt-tools button:hover, '+
      '.task-patch-prompt-buttons button:hover, .task-patch-summary-warning button:hover';
    return Date.now()-queueLastPointerActionAt<1200||Boolean(panel.querySelector(targets));
  }
  panel.addEventListener('pointerdown',event=>{
    if(event.target?.closest?.('.task-patch-summary-item, .task-patch-prompt-item, .task-patch-prompt-tools, .task-patch-prompt-buttons')){
      queueLastPointerActionAt=Date.now();
    }
  },true);
  async function refreshQueueForActivity(reason='activity'){
    if(!patchQueueBrowserActive()){cancelQueueAutoRefreshTimer();return false;}
    if(queuePointerInteractionActive()){
      scheduleQueueAutoRefresh(queueAutoRefreshRetryMS);
      return false;
    }
    if(queueAutoRefreshBusy){scheduleQueueAutoRefresh(queueAutoRefreshRetryMS);return false;}
    if(!queueSessionSnapshotSettled()){scheduleQueueAutoRefresh(queueAutoRefreshRetryMS);return false;}
    queueAutoRefreshBusy=true;
    try{
      await refreshQueueSilently();
      return true;
    }catch(error){
      console.warn('Patch Queue auto-refresh failed ('+reason+'):',error);
      return false;
    }finally{
      queueAutoRefreshBusy=false;
      scheduleQueueAutoRefresh();
    }
  }
  function setVisible(value){
    const visible=Boolean(value);
    const changed=panel.classList.contains('visible')!==visible;
    panel.classList.toggle('visible',visible);
    patchTab.classList.toggle('active',visible);
    if(!visible){cancelQueueAutoRefreshTimer();cancelNativeRunDiscovery();}
    else scheduleNativeRunDiscovery(0);
    if(changed)window.dispatchEvent(new CustomEvent('taskmenu:patch-panel-visible',{detail:{visible}}));
  }
  function rememberReturnView(){
    const current=String(app.active||'');
    if(current&&current!=='external:patch')returnViewId=current;
  }
  function restoreReturnView(){
    const target=String(returnViewId||'');
    if(target&&app.views.has(target)){app.activateView(target);return;}
    if(target.startsWith('external:')){app.activateExternalView(target.slice('external:'.length));return;}
    const first=app.views.keys().next();
    if(!first.done)app.activateView(first.value);
  }
  function open(){
    if(patchUIMode()==='terminal'){
      start('queue').catch(app.showError);
      return;
    }
    if(!panel.classList.contains('visible'))rememberReturnView();
    resumePatchPanelLifecycle();
    patchTab.hidden=false;
    window.dispatchEvent(new Event('taskmenu:workspace-tab-changed'));
    app.claimForegroundView?.('external:patch');
    app.activateExternalView('patch',{force:true});
    setVisible(true);
    void refreshQueueForActivity('patch-tab');
  }
  function deactivate(){
    if(panel.classList.contains('visible'))setVisible(false);
    app.releaseForegroundView?.('external:patch');
  }
  function close(){
    const wasVisible=panel.classList.contains('visible');
    suspendPatchPanelLifecycle();
    setVisible(false);
    patchTab.hidden=true;
    window.dispatchEvent(new Event('taskmenu:workspace-tab-changed'));
    app.releaseForegroundView?.('external:patch');
    if(wasVisible||String(app.active||'')==='external:patch')restoreReturnView();
  }
  function toggle(){panel.classList.contains('visible')?close():open();}
  patchTab.onclick=()=>open();
  patchTabClose.onclick=event=>{event.stopPropagation();close();};
  window.addEventListener('taskmenu:patch-ui-mode',event=>{
    if(String(event.detail?.mode||'')==='terminal'){
      suspendPatchPanelLifecycle();
      setVisible(false);
      patchTab.hidden=true;
      window.dispatchEvent(new Event('taskmenu:workspace-tab-changed'));
      app.releaseForegroundView?.('external:patch');
      restoreReturnView();
    }
  });
  window.addEventListener('taskmenu:view-activated',()=>{
    const patchActive=String(app.active||'')==='external:patch';
    if(patchActive){
      patchTab.hidden=false;
      setVisible(true);
      void refreshQueueForActivity('view-activated');
      return;
    }
    // Core foreground locking is authoritative. If another view really became
    // active, that transition was allowed by a trusted tab click; Patch Tool
    // simply deactivates. Do not recursively re-activate Patch here because
    // nested view-activated events race with other feature listeners.
    deactivate();
  });
  window.addEventListener('focus',()=>{void refreshQueueForActivity('window-focus');});
  document.addEventListener('visibilitychange',()=>{
    if(document.visibilityState==='visible'){
      void refreshQueueForActivity('visibility');scheduleNativeRunDiscovery(0);
    }else{cancelQueueAutoRefreshTimer();cancelNativeRunDiscovery();}
  });

  function resetSummary(status='Not loaded'){
    latestQueueSnapshot=null;
    queueSearchQuery='';
    summarySearchInput.value='';
    summarySearchInput.disabled=true;
    summarySearchClear.disabled=true;
    summaryStatus.textContent=status;
    queueTab.textContent='Queue';
    failedTab.textContent='Failed';
    summaryCounts.replaceChildren();
    summaryList.replaceChildren();
    summaryWarnings.replaceChildren();
    invalidQueueList.replaceChildren();
    invalidQueueList.hidden=true;
  }

  function clearResumeView(){
    latestResumeSnapshot=null;
    activeResumePrompt=null;
    resumeBusy=false;
    resumeBox.hidden=true;
    resumeStatus.textContent='';
    resumeCounts.replaceChildren();
    resumeItems.replaceChildren();
    resumeOptions.replaceChildren();
    resumeNote.textContent='';
  }

  function resumeFailedRows(source){
    return Array.isArray(source?.failed_items)?source.failed_items:[];
  }

  function selectedResumeIndexes(){
    return [...resumeItems.querySelectorAll('input[type="checkbox"]:checked')]
      .map(input=>Number(input.dataset.resumeFailedIndex))
      .filter(index=>Number.isInteger(index)&&index>0);
  }

  function resumeCapabilityForAction(action){
    return {failed:'can_retry',collect_failed:'can_collect',delete_failed:'can_delete'}[action]||'';
  }

  function renderResumeSnapshot(snapshot){
    latestResumeSnapshot=snapshot&&typeof snapshot==='object'?snapshot:null;
    if(!latestResumeSnapshot){
      if(!activeResumePrompt)resumeBox.hidden=true;
      return;
    }
    resumeBox.hidden=false;
    const summary=latestResumeSnapshot.summary&&typeof latestResumeSnapshot.summary==='object'?latestResumeSnapshot.summary:{};
    resumeStatus.textContent=latestResumeSnapshot.status==='empty'?'No recovery work':'Recovery available';
    resumeCounts.replaceChildren();
    for(const [key,label] of [['replay','Replay'],['failed','Failed'],['remaining','Remaining']]){
      const count=Number(summary[key]||0);
      const chip=document.createElement('span');chip.className='task-patch-resume-count';chip.textContent=`${label}: ${Number.isFinite(count)?count:0}`;
      resumeCounts.append(chip);
    }
    if(!activeResumePrompt){
      resumeItems.replaceChildren();
      const rows=Array.isArray(latestResumeSnapshot.items)?latestResumeSnapshot.items:[];
      for(const item of rows.slice(0,30)){
        const row=document.createElement('div');row.className='task-patch-resume-item';
        const copy=document.createElement('span');copy.className='task-patch-resume-item-copy';
        const name=document.createElement('span');name.className='task-patch-resume-item-name';name.textContent=String(item?.name||'');
        const detail=document.createElement('span');detail.className='task-patch-resume-item-detail';detail.textContent=[item?.group,item?.kind,item?.detail].filter(Boolean).join(' · ');
        copy.append(name,detail);row.append(copy);resumeItems.append(row);
      }
      resumeNote.textContent='Waiting for Python Smart Resume actions…';
    }
  }

  function resumeActionAllowed(prompt,action){
    return new Set(Array.isArray(prompt?.actions)?prompt.actions.map(String):[]).has(action);
  }

  function resumeSelectionActions(prompt){
    const constraints=prompt?.constraints&&typeof prompt.constraints==='object'?prompt.constraints:{};
    return new Set(Array.isArray(constraints.selection_actions)?constraints.selection_actions.map(String):[]);
  }

  function renderResumeFailedItems(prompt){
    resumeItems.replaceChildren();
    const rows=resumeFailedRows(prompt);
    for(const item of rows){
      const index=Number(item?.index);
      if(!Number.isInteger(index)||index<1)continue;
      const label=document.createElement('label');label.className='task-patch-resume-item';
      const input=document.createElement('input');input.type='checkbox';input.dataset.resumeFailedIndex=String(index);input.disabled=resumeBusy;
      const copy=document.createElement('span');copy.className='task-patch-resume-item-copy';
      const name=document.createElement('span');name.className='task-patch-resume-item-name';name.textContent=`${index}. ${String(item?.name||'')}`;
      const failure=item?.failure&&typeof item.failure==='object'?item.failure:{};
      const capabilities=[
        item?.can_retry?'retry':'',
        item?.can_collect?'collect':'',
        item?.can_delete?'delete':'',
      ].filter(Boolean).join('/');
      const detail=document.createElement('span');detail.className='task-patch-resume-item-detail';
      detail.textContent=[
        String(item?.queue_name||''),
        String(failure?.status||''),
        String(failure?.diagnosis_kind||''),
        capabilities?('actions: '+capabilities):'',
      ].filter(Boolean).join(' · ');
      copy.append(name,detail);label.append(input,copy);resumeItems.append(label);
    }
  }

  async function submitResumeAction(sessionId,prompt,action){
    if(resumeBusy)return null;
    if(!resumeActionAllowed(prompt,action))throw new Error(`Resume action ${action} is not advertised by Python`);
    const selectionActions=resumeSelectionActions(prompt);
    const payload={prompt_id:String(prompt?.prompt_id||''),action};
    if(selectionActions.has(action)){
      const indexes=selectedResumeIndexes();
      if(!indexes.length){
        resumeNote.textContent='Select at least one failed item for this action.';
        return null;
      }
      const capability=resumeCapabilityForAction(action);
      const byIndex=new Map(resumeFailedRows(prompt).map(item=>[Number(item?.index),item]));
      const unavailable=indexes.find(index=>!byIndex.get(index)?.[capability]);
      if(unavailable){
        resumeNote.textContent=`Selected item ${unavailable} is not available for this action.`;
        return null;
      }
      payload.failed_indexes=indexes;
      if(action==='delete_failed'&&!window.confirm(`Remove ${indexes.length} selected failed PATCH item(s) from the queue?`))return null;
    }
    resumeBusy=true;
    for(const button of resumeOptions.querySelectorAll('button'))button.disabled=true;
    for(const input of resumeItems.querySelectorAll('input'))input.disabled=true;
    resumeNote.textContent='Submitting Smart Resume action…';
    try{
      await app.jsonFetch(`/api/sessions/${encodeURIComponent(sessionId)}/resume-action`,{
        method:'POST',
        headers:{'Content-Type':'application/json'},
        body:JSON.stringify(payload),
      });
      activeResumePrompt=null;
      resumeBox.hidden=true;
      resumeBusy=false;
      if(action==='history'){
        await start('history');
        return true;
      }
      if(['all','failed','remaining','collect_failed'].includes(action)){
        enterRunningView();
        void pollProtocol(sessionId,false,true);
      }else{
        void pollProtocol(sessionId,true,true);
      }
      return true;
    }catch(error){
      resumeBusy=false;
      renderResumePrompt(sessionId,prompt);
      resumeNote.textContent=String(error?.message||error);
      throw error;
    }
  }

  function renderResumePrompt(sessionId,prompt){
    if(prompt?.type!=='prompt'||prompt?.prompt_kind!=='resume_action'||!prompt?.prompt_id)return false;
    activeResumePrompt=prompt;
    activeQueuePrompt=null;
    promptBox.hidden=true;
    resumeBox.hidden=false;
    resumeBusy=false;
    resumeTitle.textContent=String(prompt.title||'Smart Resume');
    resumeStatus.textContent='Choose recovery action';
    renderResumeFailedItems(prompt);
    resumeOptions.replaceChildren();
    const options=Array.isArray(prompt.options)?prompt.options:[];
    for(const option of options){
      const action=String(option?.key||'');
      if(!action||option?.available!==true||!resumeActionAllowed(prompt,action))continue;
      const button=document.createElement('button');button.type='button';button.className='task-patch-resume-option';button.dataset.resumeAction=action;
      const strong=document.createElement('strong');strong.textContent=String(option?.label||action);
      const description=document.createElement('span');
      const count=Number(option?.count||0);
      description.textContent=[String(option?.description||''),count>0?(`count=${count}`):''].filter(Boolean).join(' · ');
      button.append(strong,description);
      button.onclick=()=>submitResumeAction(sessionId,prompt,action).catch(app.showError);
      resumeOptions.append(button);
    }
    resumeNote.textContent='Recovery policy and availability come from the Python Patch Tool.';
    return true;
  }

  function enterHistoryView(){
    historyMode=true;
    panel.classList.add('history');
    historyBox.hidden=false;
    historyStatus.textContent='Loading…';
  }

  function leaveHistoryView(){
    historyMode=false;
    panel.classList.remove('history');
    historyBox.hidden=true;
    latestHistorySnapshot=null;
    latestHistoryReport=null;
    activeHistoryPrompt=null;
    activeHistoryRunID='';
    historyBusy=false;
    historyManagementBusy=false;
    historySupportBusy=false;
    historyCleanupBusy=false;
    historySearchQuery='';
    latestHistoryCleanupPreview=null;
    historySearchInput.value='';
    historySearchClear.disabled=true;
    historyPollGeneration+=1;
    historyManagementPollGeneration+=1;
    historySupportPollGeneration+=1;
    historyCleanupPollGeneration+=1;
    historyCleanup.hidden=true;
    historyCleanupSummary.textContent='';
    historyCleanupCandidates.replaceChildren();
    historyCleanupDelete.hidden=true;
    historyCleanupToggle.disabled=false;
    historyCleanupPreviewButton.disabled=false;
    historyRuns.replaceChildren();
    historyManagement.hidden=true;
    historyManagementMessage.textContent='';
    historyManagementFiles.replaceChildren();
    historyDetail.hidden=true;
    historyDetailTitle.textContent='';
    historyDetailMeta.textContent='';
    historyFiles.replaceChildren();
    historyItems.replaceChildren();
    historyWarnings.textContent='';
  }

  function historySafeProjectPath(value){
    const path=String(value||'').trim();
    if(!path||path.startsWith('/')||path.includes('\\'))return '';
    const parts=path.split('/');
    if(parts.some(part=>!part||part==='.'||part==='..'))return '';
    return path;
  }

  function historyTextFile(path){
    return /\.(?:txt|log|json|md|markdown|patch|diff|csv|xml|ya?ml|ini|cfg|conf)$/i.test(path);
  }

  function fullProjectPath(path){
    const root=String(app.taskData?.workspace||'').replace(/[\\/]+$/,'');
    const rel=String(path||'').replace(/^\/+/, '');
    return root&&rel?root+'/'+rel:rel;
  }

  async function copyFullPath(path,button){
    const text=fullProjectPath(path);
    if(!text)return false;
    let copied=false;
    if(navigator.clipboard&&window.isSecureContext){
      try{await navigator.clipboard.writeText(text);copied=true;}catch{}
    }
    if(!copied){
      const area=document.createElement('textarea');area.value=text;area.setAttribute('readonly','');area.style.position='fixed';area.style.left='-9999px';area.style.top='0';
      document.body.append(area);area.select();
      try{copied=document.execCommand('copy');}finally{area.remove();}
    }
    if(!copied)throw new Error('Cannot copy full path');
    if(button){
      const original=button.textContent;button.textContent='✓ Copied';
      setTimeout(()=>{if(button.isConnected)button.textContent=original;},1200);
    }
    return true;
  }

  function openProjectFile(path){
    const editor=globalThis.TaskMenuEditor;
    if(editor?.openFile){
      editor.openFile(path).catch(app.showError);
      return;
    }
    window.dispatchEvent(new CustomEvent('taskmenu:project-file-open-request',{detail:{path}}));
  }

  function historyArtifactFormat(path){
    if(/\.zip$/i.test(String(path||'')))return 'ZIP';
    if(historyTextFile(path))return 'TXT';
    return 'FILE';
  }

  function historyArtifactGroupLabel(files){
    const labels=files.map(file=>String(file?.label||''));
    if(labels.some(value=>/^FAIL handoff/i.test(value)))return 'FAIL handoff';
    if(labels.some(value=>/^COLLECT (?:result|text|ZIP)/i.test(value)))return 'COLLECT result';
    if(labels.some(value=>/^AI sync/i.test(value)))return 'AI sync';
    const first=labels.find(Boolean)||'File';
    return first.replace(/\s+(?:TXT|ZIP|text)$/i,'');
  }

  function groupHistoryFiles(files){
    const groups=new Map();
    for(const file of (Array.isArray(files)?files:[])){
      const path=historySafeProjectPath(file?.path);
      if(!path)continue;
      const format=historyArtifactFormat(path);
      const stem=(format==='ZIP'||format==='TXT')?path.replace(/\.(?:zip|txt)$/i,''):path;
      let group=groups.get(stem);
      if(!group){group={files:[],upload:false};groups.set(stem,group);}
      group.files.push({...file,path,format});group.upload=group.upload||file?.upload_required===true;
    }
    return [...groups.values()];
  }

  // One action per artifact group: the TXT companion carries the same
  // evidence as the paired ZIP and is directly readable by the Agent.
  function appendSendArtifactToAgent(host,path){
    if(!path||!historyTextFile(path))return;
    const button=document.createElement('button');button.type='button';
    const label='Send to AI Agent Chat';
    button.textContent=label;
    button.title='Attach the complete text artifact to the selected conversation draft. Does not send a provider request.';
    button.onclick=async()=>{
      if(button.disabled)return;
      button.disabled=true;button.textContent='Attaching…';
      try{
        const agent=globalThis.TaskMenuAgentChat;
        if(!agent?.attachPatchArtifact)throw new Error('AI Agent Chat artifact attachments are unavailable');
        const target=agent.selectedSessionID||null;
        const result=await agent.attachPatchArtifact(path,{session_id:target});
        if(!result?.ok)throw new Error(result?.error||'Artifact was not attached');
        button.textContent=result.duplicate?'Already attached':'✓ Attached';
        setTimeout(()=>{if(button.isConnected)button.textContent=label;},1800);
      }catch(error){button.textContent=label;app.showError(error);}
      finally{button.disabled=false;}
    };
    host.append(button);
  }

  function appendHistoryFiles(host,files){
    for(const group of groupHistoryFiles(files)){
      const row=document.createElement('div');row.className='task-patch-history-file';
      const head=document.createElement('div');head.className='task-patch-history-file-head';
      const label=document.createElement('span');label.className='task-patch-history-file-label';label.textContent=historyArtifactGroupLabel(group.files);head.append(label);
      if(group.upload){const badge=document.createElement('span');badge.className='task-patch-history-upload';badge.textContent='UPLOAD';head.append(badge);}
      const variants=document.createElement('div');variants.className='task-patch-history-variants';
      const filesSorted=group.files.slice().sort((a,b)=>String(a.format).localeCompare(String(b.format)));
      const line=document.createElement('div');line.className='task-patch-history-variant';
      const format=document.createElement('span');format.className='task-patch-history-format';format.textContent=filesSorted.map(file=>String(file.format||'FILE')).join(' / ');
      const displayPath=pairedVariantPath(filesSorted);
      const pathNode=document.createElement('span');pathNode.className='task-patch-history-path';pathNode.textContent=displayPath;pathNode.title=filesSorted.map(file=>String(file.path||'')).join('\n');
      const actionsNode=document.createElement('div');actionsNode.className='task-patch-history-file-actions';
      for(const file of filesSorted){
        const download=document.createElement('a');download.textContent=file.format+' Download';download.href='/api/files/download?path='+encodeURIComponent(file.path);download.download='';actionsNode.append(download);
      }
      for(const file of filesSorted){
        const copyPath=document.createElement('button');copyPath.type='button';copyPath.textContent=file.format+' Copy path';copyPath.title='Copy full project path';copyPath.onclick=()=>copyFullPath(file.path,copyPath).catch(app.showError);actionsNode.append(copyPath);
      }
      const textFile=filesSorted.find(file=>file.format==='TXT');
      if(textFile){const open=document.createElement('button');open.type='button';open.textContent='Open TXT';open.onclick=()=>openProjectFile(textFile.path);actionsNode.append(open);appendSendArtifactToAgent(actionsNode,textFile.path);}
      line.append(format,pathNode,actionsNode);variants.append(line);
      row.append(head,variants);host.append(row);
    }
  }

  function appendHistoryFile(host,file){appendHistoryFiles(host,[file]);}

  function clearHistoryManagementResult(){
    historyManagement.hidden=true;
    historyManagementMessage.textContent='';
    historyManagementFiles.replaceChildren();
  }

  function renderHistoryManagementResult(result){
    if(!result||typeof result!=='object'){clearHistoryManagementResult();return false;}
    const status=String(result.status||'');
    const action=String(result.action||'');
    const rc=Number(result.rc);
    historyManagementMessage.textContent=[
      String(result.message||'History management result'),
      status,
      Number.isFinite(rc)?('rc='+rc):'',
    ].filter(Boolean).join(' · ');
    historyManagementFiles.replaceChildren();
    if(result.artifact&&typeof result.artifact==='object')appendHistoryFile(historyManagementFiles,result.artifact);
    historyManagement.hidden=false;
    return true;
  }

  function renderHistorySupportResult(result){
    if(!result||typeof result!=='object')return false;
    historyManagementMessage.textContent=[
      String(result.message||'History support result'),
      String(result.status||''),
      result.item_name?('item='+String(result.item_name)):'',
    ].filter(Boolean).join(' · ');
    historyManagementFiles.replaceChildren();
    if(result.artifact&&typeof result.artifact==='object')appendHistoryFile(historyManagementFiles,result.artifact);
    historyManagement.hidden=false;
    return true;
  }

  function historyItemSupportAllowed(item){
    const constraints=activeHistoryPrompt?.constraints&&typeof activeHistoryPrompt.constraints==='object'?activeHistoryPrompt.constraints:{};
    const advertised=new Set(Array.isArray(constraints.item_actions)?constraints.item_actions.map(value=>String(value).toLowerCase()):[]);
    const actions=new Set(Array.isArray(item?.actions)?item.actions.map(value=>String(value).toLowerCase()):[]);
    return advertised.has('support')&&actions.has('support');
  }

  async function waitForHistorySupport(sessionId,supportID,promptID,runID,itemIndex){
    const generation=++historySupportPollGeneration;
    for(let attempt=0;attempt<1200;attempt+=1){
      if(generation!==historySupportPollGeneration||lifecycleSuspended||sessionId!==activeSessionId)return null;
      const state=await app.jsonFetch(`/api/sessions/${encodeURIComponent(sessionId)}/protocol`);
      const result=state?.history_support_result;
      if(result?.support_id===supportID){
        if(String(result?.prompt_id||'')!==promptID||
           String(result?.run_id||'')!==runID||
           Number(result?.item_index)!==itemIndex){
          throw new Error('Patch History support result correlation mismatch');
        }
        renderHistorySupportResult(result);
        return result;
      }
      if(state?.last_event?.type==='run_finished')throw new Error('Patch History session finished before support result arrived');
      await new Promise(resolve=>setTimeout(resolve,250));
    }
    throw new Error('Timed out waiting for native Patch History support ZIP');
  }

  async function submitHistorySupport(sessionId,prompt,runID,item,sourceButton){
    if(historyBusy||historyManagementBusy||historySupportBusy||historyCleanupBusy||!sessionId||!prompt)return null;
    if(prompt?.prompt_kind!=='history_action'||String(prompt?.prompt_id||'')==='')throw new Error('Native History support requires the active History prompt');
    if(String(runID||'')!==activeHistoryRunID)throw new Error('History support requires the currently displayed report');
    if(!historyItemSupportAllowed(item))throw new Error('History Support is not advertised for this item');
    const itemIndex=Number(item?.index);
    if(!Number.isInteger(itemIndex)||itemIndex<1)throw new Error('History support item index is unavailable');
    const promptID=String(prompt.prompt_id||'');
    historySupportBusy=true;
    if(sourceButton?.isConnected)sourceButton.disabled=true;
    historyManagement.hidden=false;
    historyManagementFiles.replaceChildren();
    historyManagementMessage.textContent=`Creating support ZIP for ${String(item?.name||'item')}…`;
    try{
      const response=await app.jsonFetch(`/api/sessions/${encodeURIComponent(sessionId)}/history-support`,{
        method:'POST',
        headers:{'Content-Type':'application/json'},
        body:JSON.stringify({prompt_id:promptID,run_id:runID,item_index:itemIndex}),
      });
      const supportID=String(response?.support_id||'');
      if(!supportID)throw new Error('TaskDeck did not return a support_id');
      return await waitForHistorySupport(sessionId,supportID,promptID,runID,itemIndex);
    }finally{
      historySupportBusy=false;
      if(sourceButton?.isConnected)sourceButton.disabled=false;
      if(latestHistoryReport)renderHistoryReport(latestHistoryReport);
    }
  }

  function historyPromptRun(runID){
    const runs=Array.isArray(activeHistoryPrompt?.runs)?activeHistoryPrompt.runs:[];
    return runs.find(row=>String(row?.run_id||'')===String(runID||''))||null;
  }

  function historyCleanupProjection(prompt){
    if(prompt?.type!=='prompt'||prompt?.prompt_kind!=='history_action'||!prompt?.prompt_id)return null;
    const actions=new Set(Array.isArray(prompt.actions)?prompt.actions.map(value=>String(value).toLowerCase()):[]);
    const constraints=prompt?.constraints&&typeof prompt.constraints==='object'?prompt.constraints:{};
    const destructive=new Set(Array.isArray(constraints.destructive_actions)?constraints.destructive_actions.map(value=>String(value).toLowerCase()):[]);
    const cleanup=constraints.cleanup&&typeof constraints.cleanup==='object'?constraints.cleanup:null;
    if(!actions.has('cleanup')||!destructive.has('cleanup')||!cleanup)return null;
    if(String(cleanup.age_policy||'')!=='remove_unpinned_older_than_days')return null;
    const minDays=Number(cleanup.min_days);
    const maxDays=Number(cleanup.max_days);
    if(!Number.isInteger(minDays)||!Number.isInteger(maxDays)||minDays<1||maxDays<minDays)return null;
    const advertised=Array.isArray(cleanup.day_options)?cleanup.day_options.map(Number):[];
    const dayOptions=[...new Set([...(minDays===1?[1]:[]),...advertised.filter(value=>Number.isInteger(value)&&value>=minDays&&value<=maxDays)])];
    if(!dayOptions.length)dayOptions.push(Math.min(maxDays,Math.max(minDays,30)));
    return {
      agePolicy:String(cleanup.age_policy),
      minDays,maxDays,dayOptions,
      pinned:Number.isInteger(Number(cleanup.pinned))?Math.max(0,Number(cleanup.pinned)):0,
    };
  }

  function historyRunMatchesSearch(run){
    const query=historySearchQuery.trim().toLocaleLowerCase();
    if(!query)return true;
    const names=Array.isArray(run?.search_names)?run.search_names:[run?.primary_name];
    return names.some(value=>String(value||'').toLocaleLowerCase().includes(query));
  }

  function setHistorySearchQuery(value){
    historySearchQuery=String(value||'');
    historySearchInput.value=historySearchQuery;
    historySearchClear.disabled=!historySearchQuery;
    renderHistoryRuns();
  }

  function populateHistoryCleanupDays(cleanup){
    const current=Number(historyCleanupDays.value);
    const options=cleanup?.dayOptions||[];
    const signature=options.join(',');
    if(historyCleanupDays.dataset.options===signature)return;
    historyCleanupDays.replaceChildren();
    for(const days of options){
      const option=document.createElement('option');option.value=String(days);option.textContent=days+' day'+(days===1?'':'s');historyCleanupDays.append(option);
    }
    historyCleanupDays.dataset.options=signature;
    const preferred=options.includes(current)?current:(options.includes(30)?30:options[0]);
    historyCleanupDays.value=String(preferred);
  }

  function renderHistoryCleanupCapability(prompt){
    const cleanup=historyCleanupProjection(prompt);
    historyCleanupToggle.hidden=!cleanup;
    if(!cleanup){
      historyCleanup.hidden=true;
      historyCleanupSummary.textContent='';
      historyCleanupCandidates.replaceChildren();
      historyCleanupDelete.hidden=true;
      latestHistoryCleanupPreview=null;
      return false;
    }
    populateHistoryCleanupDays(cleanup);
    historyCleanupToggle.disabled=historyBusy||historyManagementBusy||historySupportBusy||historyCleanupBusy;
    historyCleanupPreviewButton.disabled=historyCleanupBusy||historyBusy||historyManagementBusy||historySupportBusy;
    if(latestHistoryCleanupPreview){
      const eligible=Number(latestHistoryCleanupPreview.eligible_before||0);
      historyCleanupDelete.disabled=historyCleanupBusy||historyBusy||historyManagementBusy||historySupportBusy||eligible<=0||latestHistoryCleanupPreview.candidates_truncated===true;
    }
    if(historyCleanup.hidden)return true;
    if(!latestHistoryCleanupPreview){
      historyCleanupSummary.textContent='Pinned runs are preserved'+(cleanup.pinned?(' · '+cleanup.pinned+' pinned'):'')+'. Select an age and preview before deleting.';
      historyCleanupCandidates.replaceChildren();
      historyCleanupDelete.hidden=true;
    }
    return true;
  }

  function renderHistoryCleanupResult(result){
    if(!result||typeof result!=='object')return false;
    const mode=String(result.mode||'');
    if(mode==='preview'){
      latestHistoryCleanupPreview=result;
      historyCleanup.hidden=false;
      historyCleanupCandidates.replaceChildren();
      const candidates=Array.isArray(result.candidates)?result.candidates:[];
      historyCleanupSummary.textContent=[
        String(result.message||'Cleanup preview'),
        String(Number(result.eligible_before||0))+' eligible',
        String(Number(result.pinned||0))+' pinned preserved',
        result.candidates_truncated===true?'preview truncated':'',
      ].filter(Boolean).join(' · ');
      for(const candidate of candidates){
        const row=document.createElement('div');row.className='task-patch-history-cleanup-candidate';
        const candidateNames=Array.isArray(candidate?.search_names)&&candidate.search_names.length?candidate.search_names:[candidate?.primary_name||candidate?.run_id||''];
        const name=document.createElement('span');name.className='task-patch-history-cleanup-candidate-name';name.textContent=candidateNames.map(value=>String(value||'')).filter(Boolean).join(', ');
        name.title=name.textContent;
        const meta=document.createElement('span');meta.className='task-patch-history-cleanup-candidate-meta';
        meta.textContent=[candidate?.display_time,candidate?.status,candidate?.item_count===undefined?'':String(candidate.item_count)+' item(s)'].filter(Boolean).join(' · ');
        row.append(name,meta);historyCleanupCandidates.append(row);
      }
      const eligible=Number(result.eligible_before||0);
      historyCleanupDelete.textContent='Delete '+eligible+' entr'+(eligible===1?'y':'ies');
      historyCleanupDelete.hidden=eligible<=0||result.candidates_truncated===true;
      historyCleanupDelete.disabled=historyCleanupBusy;
      return true;
    }

    latestHistoryCleanupPreview=null;
    historyCleanupCandidates.replaceChildren();
    historyCleanupDelete.hidden=true;
    historyManagementMessage.textContent=[
      String(result.message||'History cleanup result'),
      'removed='+Number(result.removed||0),
      'pinned='+Number(result.pinned||0),
      'remaining='+Number(result.remaining||0),
    ].join(' · ');
    historyManagementFiles.replaceChildren();
    historyManagement.hidden=false;
    return true;
  }

  async function waitForHistoryCleanup(sessionId,cleanupID,promptID,snapshotBefore){
    const generation=++historyCleanupPollGeneration;
    let matched=null;
    for(let attempt=0;attempt<240;attempt+=1){
      if(generation!==historyCleanupPollGeneration||lifecycleSuspended||sessionId!==activeSessionId)return null;
      const state=await app.jsonFetch(`/api/sessions/${encodeURIComponent(sessionId)}/protocol`);
      const result=state?.history_cleanup_result;
      if(result?.cleanup_id===cleanupID){
        if(String(result?.prompt_id||'')!==promptID)throw new Error('Patch History cleanup result correlation mismatch');
        matched=result;
        renderHistoryCleanupResult(result);
        if(result?.history_changed!==true)return result;
      }
      if(matched?.history_changed===true&&state?.history_snapshot){
        const snapshotToken=JSON.stringify(state.history_snapshot);
        if(snapshotToken!==snapshotBefore){
          const prompt=state?.prompt;
          const freshPrompt=prompt?.type==='prompt'&&prompt?.prompt_kind==='history_action'&&String(prompt?.prompt_id||'')!==promptID;
          const finished=state?.last_event?.type==='run_finished';
          if(freshPrompt||finished||!prompt){
            renderHistorySnapshot(state.history_snapshot);
            if(freshPrompt)renderHistoryPrompt(sessionId,prompt);
            else{
              activeHistoryPrompt=null;
              activeHistoryRunID='';
              latestHistoryReport=null;
              historyDetail.hidden=true;
              renderHistoryCleanupCapability(null);
              renderHistoryRuns();
            }
            return matched;
          }
        }
      }
      if(state?.last_event?.type==='run_finished'&&!matched)throw new Error('Patch History session finished before cleanup result arrived');
      await new Promise(resolve=>setTimeout(resolve,250));
    }
    throw new Error('Timed out waiting for native Patch History cleanup');
  }

  async function submitHistoryCleanupPreview(sessionId,prompt){
    if(historyBusy||historyManagementBusy||historySupportBusy||historyCleanupBusy||!sessionId||!prompt)return null;
    const cleanup=historyCleanupProjection(prompt);
    if(!cleanup)throw new Error('History Cleanup is not advertised by the active Python prompt');
    const olderThanDays=Number(historyCleanupDays.value);
    if(!Number.isInteger(olderThanDays)||olderThanDays<cleanup.minDays||olderThanDays>cleanup.maxDays)throw new Error('Invalid History cleanup age');
    const promptID=String(prompt.prompt_id||'');
    const snapshotBefore=JSON.stringify(latestHistorySnapshot||{});
    historyCleanupBusy=true;
    latestHistoryCleanupPreview=null;
    historyCleanupCandidates.replaceChildren();
    historyCleanupDelete.hidden=true;
    historyCleanupSummary.textContent='Finding unpinned History older than '+olderThanDays+' day'+(olderThanDays===1?'':'s')+'…';
    renderHistoryCleanupCapability(prompt);
    renderHistoryRuns();
    try{
      const response=await app.jsonFetch(`/api/sessions/${encodeURIComponent(sessionId)}/history-cleanup`,{
        method:'POST',
        headers:{'Content-Type':'application/json'},
        body:JSON.stringify({prompt_id:promptID,older_than_days:olderThanDays,confirmed:false}),
      });
      const cleanupID=String(response?.cleanup_id||'');
      if(!cleanupID)throw new Error('TaskDeck did not return a cleanup_id');
      return await waitForHistoryCleanup(sessionId,cleanupID,promptID,snapshotBefore);
    }finally{
      historyCleanupBusy=false;
      renderHistoryCleanupCapability(activeHistoryPrompt);
      renderHistoryRuns();
    }
  }

  async function submitHistoryCleanupDelete(sessionId,prompt){
    const preview=latestHistoryCleanupPreview;
    if(historyBusy||historyManagementBusy||historySupportBusy||historyCleanupBusy||!sessionId||!prompt||!preview)return null;
    const eligible=Number(preview.eligible_before||0);
    const olderThanDays=Number(preview.older_than_days);
    if(!Number.isInteger(eligible)||eligible<=0||!Number.isInteger(olderThanDays))return null;
    const confirmed=window.confirm(
      'Delete '+eligible+' unpinned Patch Tool History entr'+(eligible===1?'y':'ies')+' older than '+olderThanDays+' day'+(olderThanDays===1?'':'s')+'? Only the entries shown in the reviewed preview are eligible; pinned runs are preserved.'
    );
    if(!confirmed)return null;
    const promptID=String(prompt.prompt_id||'');
    const snapshotBefore=JSON.stringify(latestHistorySnapshot||{});
    historyCleanupBusy=true;
    historyCleanupDelete.disabled=true;
    historyCleanupSummary.textContent='Deleting reviewed History entries…';
    renderHistoryCleanupCapability(prompt);
    renderHistoryRuns();
    try{
      const response=await app.jsonFetch(`/api/sessions/${encodeURIComponent(sessionId)}/history-cleanup`,{
        method:'POST',
        headers:{'Content-Type':'application/json'},
        body:JSON.stringify({
          prompt_id:promptID,
          older_than_days:olderThanDays,
          confirmed:true,
          preview_cleanup_id:String(preview.cleanup_id||''),
        }),
      });
      const cleanupID=String(response?.cleanup_id||'');
      if(!cleanupID)throw new Error('TaskDeck did not return a cleanup_id');
      return await waitForHistoryCleanup(sessionId,cleanupID,promptID,snapshotBefore);
    }finally{
      historyCleanupBusy=false;
      renderHistoryCleanupCapability(activeHistoryPrompt);
      renderHistoryRuns();
    }
  }

  function historyActionsForRun(runID){
    const top=new Set(Array.isArray(activeHistoryPrompt?.actions)?activeHistoryPrompt.actions.map(value=>String(value).toLowerCase()):[]);
    const row=historyPromptRun(runID);
    const actions=Array.isArray(row?.actions)?row.actions.map(value=>String(value).toLowerCase()):[];
    return new Set(actions.filter(action=>top.has(action)));
  }

  async function waitForHistoryManagement(sessionId,managementID,promptID,runID,snapshotBefore){
    const generation=++historyManagementPollGeneration;
    let matched=null;
    for(let attempt=0;attempt<240;attempt+=1){
      if(generation!==historyManagementPollGeneration||lifecycleSuspended||sessionId!==activeSessionId)return null;
      const state=await app.jsonFetch(`/api/sessions/${encodeURIComponent(sessionId)}/protocol`);
      const result=state?.history_management_result;
      if(result?.management_id===managementID){
        matched=result;
        renderHistoryManagementResult(result);
        if(result?.history_changed!==true)return result;
      }
      if(matched?.history_changed===true&&state?.history_snapshot){
        const snapshotToken=JSON.stringify(state.history_snapshot);
        const runs=Array.isArray(state.history_snapshot?.runs)?state.history_snapshot.runs:[];
        const prompt=state?.prompt;
        const freshPrompt=prompt?.type==='prompt'&&prompt?.prompt_kind==='history_action'&&String(prompt?.prompt_id||'')!==promptID;
        if(snapshotToken!==snapshotBefore&&(runs.length===0||freshPrompt)){
          const activeStillExists=runs.some(row=>String(row?.run_id||'')===activeHistoryRunID);
          if(activeHistoryRunID&&!activeStillExists){
            activeHistoryRunID='';
            historyDetail.hidden=true;
            historyDetailTitle.textContent='';
            historyDetailMeta.textContent='';
            historyFiles.replaceChildren();
            historyItems.replaceChildren();
            historyWarnings.textContent='';
          }else if(activeHistoryRunID===runID){
            historyDetail.hidden=true;
          }
          renderHistorySnapshot(state.history_snapshot);
          if(runs.length&&freshPrompt)renderHistoryPrompt(sessionId,prompt);
          else if(!runs.length){
            activeHistoryPrompt=null;
            historyStatus.textContent='0 run(s) · native';
            renderHistoryRuns();
          }
          return matched;
        }
      }
      if(state?.last_event?.type==='run_finished'&&!matched)throw new Error('Patch History session finished before management result arrived');
      await new Promise(resolve=>setTimeout(resolve,250));
    }
    throw new Error('Timed out waiting for native Patch History management result');
  }

  async function submitHistoryManagement(sessionId,prompt,action,runID){
    if(historyManagementBusy||historyBusy||historySupportBusy||!sessionId||!prompt)return null;
    action=String(action||'').toLowerCase();
    const allowed=historyActionsForRun(runID);
    if(!allowed.has(action))throw new Error(`History action ${action} is not advertised for this run`);
    const confirmed=action==='delete';
    if(confirmed&&!window.confirm(`Delete Patch Tool History run ${runID}? This removes its stored report/run artifacts.`))return null;
    const promptID=String(prompt.prompt_id||'');
    const snapshotBefore=JSON.stringify(latestHistorySnapshot||{});
    historyManagementBusy=true;
    historyManagement.hidden=false;
    historyManagementFiles.replaceChildren();
    historyManagementMessage.textContent=`${action.charAt(0).toUpperCase()+action.slice(1)}…`;
    renderHistoryRuns();
    try{
      const response=await app.jsonFetch(`/api/sessions/${encodeURIComponent(sessionId)}/history-manage`,{
        method:'POST',
        headers:{'Content-Type':'application/json'},
        body:JSON.stringify({prompt_id:promptID,action,run_id:runID,confirmed}),
      });
      const managementID=String(response?.management_id||'');
      if(!managementID)throw new Error('TaskDeck did not return a management_id');
      return await waitForHistoryManagement(sessionId,managementID,promptID,runID,snapshotBefore);
    }finally{
      historyManagementBusy=false;
      renderHistoryRuns();
    }
  }

  function renderHistoryRuns(){
    renderHistoryCleanupCapability(activeHistoryPrompt);
    historyRuns.replaceChildren();
    const runs=Array.isArray(latestHistorySnapshot?.runs)?latestHistorySnapshot.runs:[];
    const filteredRuns=runs.filter(historyRunMatchesSearch);
    const total=Number(latestHistorySnapshot?.total??runs.length);
    historyStatus.textContent=historySearchQuery
      ? `${filteredRuns.length}/${runs.length} shown · ${Number.isFinite(total)?total:runs.length} total`
      : `${runs.length}/${Number.isFinite(total)?total:runs.length} run(s) · native`;
    if(!runs.length){
      const empty=document.createElement('div');empty.className='task-patch-summary-empty';empty.textContent='No Patch Tool history yet';historyRuns.append(empty);
      return;
    }
    if(!filteredRuns.length){
      const empty=document.createElement('div');empty.className='task-patch-summary-empty';empty.textContent='No History run matches this file name';historyRuns.append(empty);
      return;
    }
    for(const run of filteredRuns){
      const runID=String(run?.run_id||'');
      if(!runID)continue;
      const allowed=historyActionsForRun(runID);
      const row=document.createElement('div');row.className='task-patch-history-run-row';
      const button=document.createElement('button');button.type='button';button.className='task-patch-history-run';button.classList.toggle('active',runID===activeHistoryRunID);
      button.disabled=historyBusy||historyManagementBusy||historySupportBusy||historyCleanupBusy||!allowed.has('detail');
      const name=document.createElement('span');name.className='task-patch-history-run-name';name.textContent=String(run?.primary_name||runID);
      const elapsed=Number(run?.elapsed_seconds);
      const meta=document.createElement('span');meta.className='task-patch-history-run-meta';
      meta.textContent=[run?.display_time,run?.status,run?.pinned?'PINNED':'',Number.isFinite(elapsed)?elapsed.toFixed(1)+'s':'',run?.item_count===undefined?'':String(run.item_count)+' item(s)'].filter(Boolean).join(' · ');
      button.append(name,meta);
      button.onclick=()=>submitHistoryDetail(activeSessionId,activeHistoryPrompt,runID).catch(app.showError);
      row.append(button);
      const managementActions=document.createElement('div');managementActions.className='task-patch-history-run-actions';
      for(const action of ['pin','unpin','export','delete']){
        if(!allowed.has(action))continue;
        const manage=document.createElement('button');manage.type='button';manage.dataset.historyAction=action;
        manage.textContent={pin:'Pin',unpin:'Unpin',export:'Export',delete:'Delete'}[action]||action;
        manage.disabled=historyBusy||historyManagementBusy||historySupportBusy||historyCleanupBusy;
        if(action==='delete')manage.className='task-patch-history-delete';
        manage.onclick=()=>submitHistoryManagement(activeSessionId,activeHistoryPrompt,action,runID).catch(app.showError);
        managementActions.append(manage);
      }
      if(managementActions.childElementCount)row.append(managementActions);
      historyRuns.append(row);
    }
  }

  function renderHistorySnapshot(snapshot){
    latestHistorySnapshot=snapshot&&typeof snapshot==='object'?snapshot:{status:'empty',runs:[],total:0};
    enterHistoryView();
    const runs=Array.isArray(latestHistorySnapshot.runs)?latestHistorySnapshot.runs:[];
    const total=Number(latestHistorySnapshot.total??runs.length);
    historyStatus.textContent=latestHistorySnapshot.status==='empty'?'Empty':`${runs.length}/${Number.isFinite(total)?total:runs.length} run(s)`;
    renderHistoryRuns();
  }


  function commandEvidencePath(value){
    const raw=historySafeProjectPath(value);
    return raw&&raw.startsWith('artifacts/patch_tool/runs/')&&
      raw.includes('/command_items/')&&raw.includes('/command_logs/')&&raw.endsWith('.log')?raw:'';
  }
  async function readCommandConsole(path){
    const safe=commandEvidencePath(path);
    if(!safe)throw new Error('Invalid command console evidence path');
    const response=await fetch('/api/files/download?path='+encodeURIComponent(safe),{
      credentials:'same-origin',cache:'no-store'
    });
    if(!response.ok)throw new Error('Command console unavailable (HTTP '+response.status+')');
    const blob=await response.blob();
    if(blob.size>1048576)throw new Error('Command console exceeds the 1 MiB UI reading limit');
    return blob.text();
  }
  async function copyCommandText(value,button){
    let copied=false;
    if(navigator.clipboard&&window.isSecureContext){
      try{await navigator.clipboard.writeText(value);copied=true;}catch{}
    }
    if(!copied){
      const area=document.createElement('textarea');area.value=value;area.setAttribute('readonly','');
      area.style.position='fixed';area.style.left='-9999px';document.body.append(area);area.select();
      try{copied=document.execCommand('copy');}finally{area.remove();}
    }
    if(!copied)throw new Error('Could not copy command console');
    const previous=button.textContent;button.textContent='Copied ✓';
    setTimeout(()=>{if(button.isConnected)button.textContent=previous;},1200);
  }
  function commandElapsedText(row){
    const raw=String(row?.status||'').toUpperCase();
    const started=Date.parse(String(row?.started_at||''));
    const stored=Number(row?.elapsed_seconds);
    const seconds=raw==='RUNNING'&&Number.isFinite(started)
      ?Math.max(0,(Date.now()-started)/1000)
      :Number.isFinite(stored)&&stored>=0?stored:null;
    if(seconds===null)return '';
    const total=Math.floor(seconds),hours=Math.floor(total/3600),mins=Math.floor(total%3600/60),secs=total%60;
    return hours?hours+'h '+mins+'m '+secs+'s':mins?mins+'m '+secs+'s':secs+'s';
  }
  function commandDisplayStatus(status){
    const raw=String(status||'').toUpperCase();
    if(raw==='PASS'||raw==='SUCCESS')return 'DONE';
    if(raw==='SKIPPED')return 'SKIPPED';
    return raw||'QUEUE';
  }
  function commandConsoleAtBottom(node){
    return node.scrollHeight-node.clientHeight-node.scrollTop<=32;
  }
  function recordCommandConsoleScroll(path,node){
    if(!node||node.hidden||!node.isConnected)return;
    commandConsoleScrollState.set(path,{follow:commandConsoleAtBottom(node),top:node.scrollTop});
  }
  function restoreCommandConsoleScroll(path,node){
    if(!node||node.hidden)return;
    const state=commandConsoleScrollState.get(path);
    node.scrollTop=state?.follow===false?state.top:node.scrollHeight;
  }
  async function refreshCommandConsole(path,running=false,force=false){
    const now=Date.now();
    if(commandConsolePending.has(path))return commandConsolePending.get(path);
    const cached=commandConsoleCache.get(path);
    if(!force && cached!==undefined && (!running || now-Number(commandConsoleLastFetch.get(path)||0)<900))return cached;
    commandConsoleLastFetch.set(path,now);
    const promise=readCommandConsole(path).then(text=>{
      commandConsoleCache.set(path,text);
      const node=commandConsoleNodes.get(path);
      if(node&&node.isConnected){
        const previousTop=node.scrollTop;
        const followTail=commandConsoleScrollState.get(path)?.follow!==false;
        node.textContent=text||'(Console chưa có output)';
        if(!node.hidden)node.scrollTop=followTail?node.scrollHeight:previousTop;
      }
      return text;
    }).catch(error=>{
      // A command event can arrive before its log file is created.
      // Keep the nested row visible and retry on the next RUNNING poll.
      const node=commandConsoleNodes.get(path);
      if(node&&node.isConnected){
        const previousTop=node.scrollTop;
        const followTail=commandConsoleScrollState.get(path)?.follow!==false;
        node.textContent=running?'Đang chờ console output…':'Console không khả dụng: '+error.message;
        if(!node.hidden)node.scrollTop=followTail?node.scrollHeight:previousTop;
      }
      if(!running)throw error;
      return '';
    }).finally(()=>commandConsolePending.delete(path));
    commandConsolePending.set(path,promise);
    return promise;
  }
  function appendCommandEvidence(host,commands){
    const list=Array.isArray(commands)?commands.slice(0,64):[];
    if(!list.length)return 0;
    const outer=document.createElement('div');outer.className='task-patch-command-list';
    const heading=document.createElement('div');heading.className='task-patch-command-heading';
    heading.textContent='Commands · '+list.length;
    outer.append(heading);
    for(const item of list){
      const raw=String(item?.status||'QUEUE').toUpperCase();
      const active=raw==='RUNNING',done=raw==='PASS'||raw==='SUCCESS';
      const row=document.createElement('div');
      row.className='task-patch-command-row '+(active?'running':done?'passed':raw==='QUEUE'?'queued':raw==='FAIL'||raw==='INTERRUPTED'?'failed':'');
      const top=document.createElement('div');top.className='task-patch-command-top';
      const meta=document.createElement('div');meta.className='task-patch-command-meta';
      meta.textContent=Number(item?.index||0)+'. '+String(item?.name||'Command')+(item?.stage?' · '+String(item.stage):'');
      const state=document.createElement('span');state.className='task-patch-command-status '+(active?'running':raw==='FAIL'?'failed':'');
      const duration=commandElapsedText(item),rc=item?.rc;
      state.textContent=commandDisplayStatus(raw)+(duration?' ('+duration+')':'')+
        (rc===undefined||rc===null||done?'':' · rc='+String(rc));
      top.append(meta,state);row.append(top);
      const argv=document.createElement('div');argv.className='task-patch-command-argv';
      argv.textContent=Array.isArray(item?.argv)?item.argv.map(x=>JSON.stringify(x)).join(' '):'';
      if(argv.textContent)row.append(argv);
      const path=commandEvidencePath(item?.log_path);
      if(path){
        const actions=document.createElement('div');actions.className='task-patch-command-actions';
        const view=document.createElement('button');view.type='button';
        view.textContent=commandOpenPaths.has(path)?'Hide console':'View console';
        const copy=document.createElement('button');copy.type='button';copy.textContent='Copy console';
        const pre=document.createElement('pre');pre.className='task-patch-command-output';
        pre.hidden=!commandOpenPaths.has(path);
        pre.textContent=commandConsoleCache.has(path)?commandConsoleCache.get(path):'Đang tải console…';
        commandConsoleNodes.set(path,pre);
        pre.addEventListener('scroll',()=>recordCommandConsoleScroll(path,pre));
        view.onclick=()=>{
          if(commandOpenPaths.has(path)){
            commandOpenPaths.delete(path);
            commandConsoleScrollState.delete(path);
            pre.hidden=true;view.textContent='View console';
          }else{
            // Always start at the latest line when opening (including when
            // a RUNNING command already has a long cached console).
            commandOpenPaths.add(path);
            commandConsoleScrollState.set(path,{follow:true,top:0});
            pre.hidden=false;view.textContent='Hide console';
            restoreCommandConsoleScroll(path,pre);
            void refreshCommandConsole(path,active,true).catch(app.showError);
          }
        };
        copy.onclick=()=>{
          void (async()=>{
            // Always copy the latest file content, even while RUNNING.
            const text=await readCommandConsole(path);
            await copyCommandText(text,copy);
          })().catch(app.showError);
        };
        actions.append(view,copy);row.append(actions,pre);
        if(!pre.hidden){
          // Rows are recreated during live polls. Restore only after this
          // element is attached; do not reset scroll when reading old logs.
          requestAnimationFrame(()=>{
            if(commandConsoleNodes.get(path)===pre&&pre.isConnected&&!pre.hidden){
              restoreCommandConsoleScroll(path,pre);
            }
          });
          void refreshCommandConsole(path,active,false).catch(()=>{});
        }
      }
      outer.append(row);
    }
    host.append(outer);
    return list.length;
  }

  function renderHistoryReport(report){
    if(!report||typeof report!=='object')return false;
    latestHistoryReport=report;
    historyDetail.hidden=false;
    historyFiles.replaceChildren();historyItems.replaceChildren();historyWarnings.textContent='';
    if(report.status!=='available'){
      latestHistoryReport=null;
      historyDetailTitle.textContent='History run unavailable';
      historyDetailMeta.textContent=String(report.run_id||'');
      return false;
    }
    const run=report.run&&typeof report.run==='object'?report.run:{};
    activeHistoryRunID=String(run.run_id||activeHistoryRunID);
    const elapsed=Number(run.elapsed_seconds);
    historyDetailTitle.textContent=String(run.primary_name||run.run_id||'History run');
    historyDetailMeta.textContent=[run.display_time,run.status,run.pinned?'PINNED':'',Number.isFinite(elapsed)?elapsed.toFixed(2)+'s':'',run.failure_policy?('failure='+run.failure_policy):'',run.transaction_policy?('transaction='+run.transaction_policy):''].filter(Boolean).join(' · ');
    appendHistoryFiles(historyFiles,Array.isArray(report.files)?report.files:[]);
    for(const item of Array.isArray(report.items)?report.items:[]){
      const row=document.createElement('div');row.className='task-patch-history-item';
      const head=document.createElement('div');head.className='task-patch-history-item-head';
      const name=document.createElement('span');name.className='task-patch-history-item-name';name.textContent=`${Number(item?.index||0)}. ${String(item?.name||'')}`;
      const status=document.createElement('span');status.className='task-patch-history-item-status';
      status.textContent=[item?.status,item?.rc===undefined?'':('rc='+item.rc)].filter(Boolean).join(' ');
      head.append(name,status);
      const detail=document.createElement('div');detail.className='task-patch-history-item-detail';
      const elapsedItem=Number(item?.elapsed_seconds);
      detail.textContent=[item?.kind,item?.diagnosis,item?.summary,item?.batch_rolled_back?'rolled back':'',Number.isFinite(elapsedItem)?elapsedItem.toFixed(2)+'s':'',item?.changed_count===undefined?'':('changed='+item.changed_count)].filter(Boolean).join(' · ');
      row.append(head,detail);
      appendCommandEvidence(row,item?.commands);
      const artifacts=Array.isArray(item?.artifacts)?item.artifacts:[];
      if(artifacts.length){
        const files=document.createElement('div');files.className='task-patch-history-files';
        appendHistoryFiles(files,artifacts);
        row.append(files);
      }
      if(historyItemSupportAllowed(item)){
        const itemActions=document.createElement('div');itemActions.className='task-patch-history-item-actions';
        const support=document.createElement('button');support.type='button';support.className='task-patch-history-support';support.textContent='Support';
        support.disabled=historyBusy||historyManagementBusy||historySupportBusy||historyCleanupBusy;
        support.onclick=()=>submitHistorySupport(activeSessionId,activeHistoryPrompt,activeHistoryRunID,item,support).catch(app.showError);
        itemActions.append(support);row.append(itemActions);
      }
      historyItems.append(row);
    }
    const totalItems=Number(report.total_items||0);
    if(report.items_truncated)historyWarnings.textContent=`Showing bounded History detail; total items=${Number.isFinite(totalItems)?totalItems:'?'}.`;
    const warnings=Array.isArray(report.warnings)?report.warnings:[];
    if(warnings.length)historyWarnings.textContent=[historyWarnings.textContent,warnings.slice(0,10).join(' | ')].filter(Boolean).join(' ');
    renderHistoryRuns();
    return true;
  }

  async function waitForHistoryReport(sessionId,runID){
    const generation=++historyPollGeneration;
    for(let attempt=0;attempt<240;attempt+=1){
      if(generation!==historyPollGeneration||lifecycleSuspended||sessionId!==activeSessionId)return null;
      const state=await app.jsonFetch(`/api/sessions/${encodeURIComponent(sessionId)}/protocol`);
      const report=state?.history_report;
      if(report?.status==='available'&&String(report?.run?.run_id||'')===runID){
        renderHistoryReport(report);
        return report;
      }
      if(state?.last_event?.type==='run_finished')throw new Error('Patch History session finished before detail arrived');
      await new Promise(resolve=>setTimeout(resolve,250));
    }
    throw new Error('Timed out waiting for native Patch History detail');
  }

  async function submitHistoryDetail(sessionId,prompt,runID){
    if(historyBusy||historyManagementBusy||historySupportBusy||historyCleanupBusy||!sessionId||!prompt)return null;
    const actionsAllowed=new Set(Array.isArray(prompt.actions)?prompt.actions.map(String):[]);
    const advertised=new Set(Array.isArray(prompt.runs)?prompt.runs.map(row=>String(row?.run_id||'')):[]);
    if(!actionsAllowed.has('detail')||!advertised.has(runID))throw new Error('History run is not advertised by the active Python prompt');
    historyBusy=true;activeHistoryRunID=runID;latestHistoryReport=null;renderHistoryRuns();
    historyDetail.hidden=false;historyDetailTitle.textContent='Loading History run…';historyDetailMeta.textContent=runID;historyFiles.replaceChildren();historyItems.replaceChildren();historyWarnings.textContent='';
    try{
      await app.jsonFetch(`/api/sessions/${encodeURIComponent(sessionId)}/history-detail`,{
        method:'POST',headers:{'Content-Type':'application/json'},
        body:JSON.stringify({prompt_id:String(prompt.prompt_id||''),run_id:runID}),
      });
      return await waitForHistoryReport(sessionId,runID);
    }finally{
      historyBusy=false;renderHistoryRuns();
    }
  }

  function renderHistoryPrompt(sessionId,prompt){
    if(prompt?.type!=='prompt'||prompt?.prompt_kind!=='history_action'||!prompt?.prompt_id)return false;
    activeHistoryPrompt=prompt;
    enterHistoryView();
    renderHistoryCleanupCapability(prompt);
    if(!latestHistorySnapshot)renderHistorySnapshot({status:Array.isArray(prompt.runs)&&prompt.runs.length?'available':'empty',runs:Array.isArray(prompt.runs)?prompt.runs:[],total:Array.isArray(prompt.runs)?prompt.runs.length:0,default_run_id:prompt.default_run_id||''});
    else renderHistoryRuns();
    const defaultRun=String(prompt.default_run_id||latestHistorySnapshot?.default_run_id||'');
    if(defaultRun&&!activeHistoryRunID&&!historyBusy){
      void submitHistoryDetail(sessionId,prompt,defaultRun).catch(error=>{historyWarnings.textContent=String(error?.message||error);});
    }
    return true;
  }

  async function stopHistoryAndBack(){
    const sessionId=activeSessionId;
    historyPollGeneration+=1;protocolPollGeneration+=1;
    if(sessionId){
      try{await app.jsonFetch(`/api/sessions/${encodeURIComponent(sessionId)}/stop`,{method:'POST'});}catch{}
    }
    activeSessionId='';
    leaveHistoryView();
    resetSummary();
    activePatchMode='queue';
    await start('queue');
  }

  function enterPlanView(){
    planMode=true;
    panel.classList.add('plan');
    planBox.hidden=false;
    planStatus.textContent='Loading…';
    planWarnings.textContent='';
  }

  function leavePlanView(){
    planMode=false;
    panel.classList.remove('plan');
    planBox.hidden=true;
    latestPlanSnapshot=null;
    planStatus.textContent='';
    planOverview.replaceChildren();
    planPrevious.textContent='';
    planItems.replaceChildren();
    planConflicts.replaceChildren();
    planResources.replaceChildren();
    planPreviews.replaceChildren();
    planWarnings.textContent='';
  }

  function formatPlanBytes(value){
    const bytes=Number(value);
    if(!Number.isFinite(bytes)||bytes<0)return '';
    if(bytes<1024)return bytes+' B';
    const units=['KiB','MiB','GiB','TiB'];
    let current=bytes/1024,unit=units[0];
    for(let i=1;i<units.length&&current>=1024;i+=1){current/=1024;unit=units[i];}
    return current.toFixed(current>=10?1:2)+' '+unit;
  }

  function appendPlanChip(label,value){
    if(value===undefined||value===null||String(value)==='')return;
    const chip=document.createElement('span');chip.className='task-patch-plan-chip';chip.textContent=`${label}: ${String(value)}`;planOverview.append(chip);
  }

  function appendPlanRow(host,name,status,detail){
    const row=document.createElement('div');row.className='task-patch-plan-row';
    const head=document.createElement('div');head.className='task-patch-plan-row-head';
    const nameNode=document.createElement('span');nameNode.className='task-patch-plan-row-name';nameNode.textContent=String(name||'');
    head.append(nameNode);
    if(status!==undefined&&status!==null&&String(status)!==''){
      const statusNode=document.createElement('span');statusNode.className='task-patch-plan-row-status';statusNode.textContent=String(status);head.append(statusNode);
    }
    row.append(head);
    if(detail){
      const detailNode=document.createElement('div');detailNode.className='task-patch-plan-row-detail';detailNode.textContent=String(detail);row.append(detailNode);
    }
    host.append(row);
  }

  function renderPlanSnapshot(snapshot){
    if(!snapshot||typeof snapshot!=='object')return false;
    latestPlanSnapshot=snapshot;
    planBox.hidden=false;
    planStatus.textContent=String(snapshot.status||'');
    planOverview.replaceChildren();
    appendPlanChip('Failure',snapshot.failure_policy);
    appendPlanChip('Transaction',snapshot.transaction_policy);
    appendPlanChip('Items',Array.isArray(snapshot.items)?snapshot.items.length:0);

    const previous=snapshot.previous_failure_action&&typeof snapshot.previous_failure_action==='object'?snapshot.previous_failure_action:null;
    planPrevious.textContent=previous
      ? ['Previous failure action: '+String(previous.action||''),String(previous.reason||'')].filter(Boolean).join(' · ')
      : '';

    planItems.replaceChildren();
    for(const item of (Array.isArray(snapshot.items)?snapshot.items:[])){
      const deps=Array.isArray(item?.depends_on)?item.depends_on:[];
      const detail=[
        item?.patch_id?('id='+String(item.patch_id)):'',
        Number.isFinite(Number(item?.target_count))?('targets='+Number(item.target_count)):'',
        deps.length?('depends='+deps.join(', ')):'',
        Number(item?.id_reuse_count)>0?('id reuse='+Number(item.id_reuse_count)):'',
        item?.package_sha256?('sha256='+String(item.package_sha256).slice(0,12)+'…'):'',
      ].filter(Boolean).join(' · ');
      appendPlanRow(planItems,`${Number(item?.index||0)}. ${String(item?.name||'')}`,'',detail);
    }
    planItemsSection.hidden=planItems.childElementCount===0;

    planConflicts.replaceChildren();
    for(const row of (Array.isArray(snapshot.static_conflicts)?snapshot.static_conflicts:[])){
      const overlap=Array.isArray(row?.overlap)?row.overlap:[];
      const detail=[
        String(row?.relation||''),
        row?.dependency_ordered===true?'dependency ordered':'',
        overlap.length?('overlap: '+overlap.join(', ')):'',
      ].filter(Boolean).join(' · ');
      appendPlanRow(planConflicts,`${String(row?.left||'')} ↔ ${String(row?.right||'')}`,'',detail);
    }
    planConflictsSection.hidden=planConflicts.childElementCount===0;

    planResources.replaceChildren();
    const resources=snapshot.resources&&typeof snapshot.resources==='object'?snapshot.resources:null;
    if(resources){
      const project=[formatPlanBytes(resources.actual_project_free_bytes),formatPlanBytes(resources.required_project_free_bytes)].filter(Boolean);
      const temp=[formatPlanBytes(resources.actual_temp_free_bytes),formatPlanBytes(resources.required_temp_free_bytes)].filter(Boolean);
      appendPlanRow(planResources,'Resource gate',resources.status,[
        project.length?('project free/required: '+project.join(' / ')):'',
        temp.length?('temp free/required: '+temp.join(' / ')):'',
      ].filter(Boolean).join(' · '));
    }
    planResourcesSection.hidden=planResources.childElementCount===0;

    planPreviews.replaceChildren();
    for(const preview of (Array.isArray(snapshot.previews)?snapshot.previews:[])){
      const detail=[
        preview?.stage?('stage='+String(preview.stage)):'',
        preview?.rc===undefined||preview?.rc===null?'':('rc='+String(preview.rc)),
        Number.isFinite(Number(preview?.target_count))?('targets='+Number(preview.target_count)):'',
        preview?.diagnosis_kind?String(preview.diagnosis_kind):'',
        preview?.message?String(preview.message):'',
      ].filter(Boolean).join(' · ');
      appendPlanRow(planPreviews,String(preview?.name||''),preview?.status,detail);
    }
    planPreviewsSection.hidden=planPreviews.childElementCount===0;

    const warnings=Array.isArray(snapshot.warnings)?snapshot.warnings:[];
    const error=snapshot.error&&typeof snapshot.error==='object'?snapshot.error:null;
    planWarnings.textContent=[
      ...warnings.map(value=>'Warning: '+String(value)),
      error?('Error: '+[error.kind,error.message].filter(Boolean).join(' · ')):'',
    ].filter(Boolean).join(' | ');
    return true;
  }

  function enterHealthView(){
    healthMode=true;
    panel.classList.add('health');
    healthBox.hidden=false;
    healthStatus.textContent='Loading…';
    healthMessages.textContent='';
  }

  function leaveHealthView(){
    healthMode=false;
    panel.classList.remove('health');
    healthBox.hidden=true;
    latestHealthSnapshot=null;
    healthStatus.textContent='';
    healthOverview.replaceChildren();
    healthChecks.replaceChildren();
    healthMessages.textContent='';
  }

  function appendHealthChip(label,value){
    const chip=document.createElement('span');chip.className='task-patch-health-chip';chip.textContent=`${label}: ${String(value)}`;healthOverview.append(chip);
  }

  function renderHealthSnapshot(snapshot){
    if(!snapshot||typeof snapshot!=='object')return false;
    latestHealthSnapshot=snapshot;
    healthBox.hidden=false;
    healthStatus.textContent=[String(snapshot.status||''),String(snapshot.tool_version||'')].filter(Boolean).join(' · ');
    healthOverview.replaceChildren();
    const summary=snapshot.summary&&typeof snapshot.summary==='object'?snapshot.summary:{};
    appendHealthChip('PASS',Number(summary.pass||0));
    appendHealthChip('WARN',Number(summary.warn||0));
    appendHealthChip('FAIL',Number(summary.fail||0));
    appendHealthChip('Total',Number(summary.total||0));

    healthChecks.replaceChildren();
    for(const check of (Array.isArray(snapshot.checks)?snapshot.checks:[])){
      const row=document.createElement('div');row.className='task-patch-health-row';
      const rowHead=document.createElement('div');rowHead.className='task-patch-health-row-head';
      const name=document.createElement('span');name.className='task-patch-health-row-name';name.textContent=String(check?.name||'');
      const status=document.createElement('span');status.className='task-patch-health-row-status';status.textContent=String(check?.status||'');
      rowHead.append(name,status);row.append(rowHead);
      const detail=[
        check?.detail?String(check.detail):'',
        check?.entries===undefined?'':('entries='+String(check.entries)),
        check?.failures===undefined?'':('failures='+String(check.failures)),
        check?.missing_managed===undefined?'':('missing='+String(check.missing_managed)),
        check?.stale_managed===undefined?'':('stale='+String(check.stale_managed)),
        check?.files===undefined?'':('files='+String(check.files)),
        check?.dirs===undefined?'':('dirs='+String(check.dirs)),
        check?.actual===undefined?'':('actual='+String(check.actual)),
      ].filter(Boolean).join(' · ');
      if(detail){
        const detailNode=document.createElement('div');detailNode.className='task-patch-health-row-detail';detailNode.textContent=detail;row.append(detailNode);
      }
      healthChecks.append(row);
    }
    const warnings=Array.isArray(snapshot.warnings)?snapshot.warnings:[];
    const errors=Array.isArray(snapshot.errors)?snapshot.errors:[];
    healthMessages.textContent=[
      ...warnings.map(value=>'Warning: '+String(value)),
      ...errors.map(value=>'Error: '+String(value)),
    ].join(' | ');
    return true;
  }

  function enterRunningView(){
    runningMode=true;
    runningFinished=false;
    runningStartedAtMs=Date.now();
    runningLastEventCount=-1;
    runningLastEventAtMs=runningStartedAtMs;
    commandOpenPaths.clear();
    commandConsoleCache.clear();
    commandConsoleNodes.clear();
    commandConsoleScrollState.clear();
    commandConsoleLastFetch.clear();
    panel.classList.add('running');
    runningTitle.textContent='Current run';
    runningHead.classList.remove('finished','collect-success','failed');
    runningMeta.classList.remove('stale');
    runningMeta.textContent='Starting Python execution…';
    copyFailureLog.hidden=true;
    terminalEvidence.hidden=false;
    runningBack.textContent='Back to Queue / Add more';
    runningBack.hidden=false;
    runBox.hidden=false;
  }

  function finishRunningView(){
    if(!runningMode)return;
    runningFinished=true;
    updateForegroundHeading(foregroundProtocolState);
    runningMeta.classList.remove('stale');
    const completedName=foregroundRunName(foregroundProtocolState);
    const outcome=foregroundRunOutcome(foregroundProtocolState);
    const failed=stateHasFailure(foregroundProtocolState);
    const exitDetail=failed&&outcome?.exitCode!==null?' rc='+outcome.exitCode+'.':'';
    runningMeta.textContent=(completedName?completedName+' · ':'')+(failed?'failed.'+exitDetail+' Failure reason, recent console output, and handoff/artifacts are available below.':'completed successfully. Result and artifacts below are the latest foreground run.');
    runningBack.hidden=false;
  }

  function leaveRunningView(){
    runningMode=false;
    runningFinished=false;
    runningStartedAtMs=0;
    runningLastEventCount=-1;
    runningLastEventAtMs=0;
    panel.classList.remove('running');
    runningTitle.textContent='Current run';
    runningHead.classList.remove('finished','collect-success','failed');
    runningMeta.classList.remove('stale');
    runningMeta.textContent='Waiting for Python execution state…';
    runningBack.hidden=true;
    copyFailureLog.hidden=true;
    terminalEvidence.hidden=false;
    foregroundRunDescriptor=null;
    foregroundProtocolState=null;
    commandOpenPaths.clear();
    commandConsoleNodes.clear();
    commandConsoleCache.clear();
    commandConsoleScrollState.clear();
    commandConsoleLastFetch.clear();
    patchChangesKey='';patchChangesSequence++;renderChangedFiles([]);
    renderProgress(null);
    renderItemLifecycle([]);
    renderArtifacts([]);
    if(latestQueueSnapshot)renderQueueSnapshot(latestQueueSnapshot);
    renderParallelCollectRuns();
    if(parallelCollectRuns.size)void pollParallelCollectRuns();
  }

  // Gateway setup is a separate dialog: it does not switch the active PATCH
  // mode, consume a queue item, or send anything to a provider.
  let nimGatewayView=null,nimGatewayBusy=false;
  const nimGatewayDialog=document.createElement('dialog');
  nimGatewayDialog.className='task-patch-paste-dialog';
  nimGatewayDialog.style.cssText='width:min(760px,94vw);max-height:90vh;overflow:auto;padding:18px;background:#17202b;color:#f5f6f8;border:1px solid #66758d;border-radius:9px';
  function nimElement(tag,text='',className=''){
    const el=document.createElement(tag);el.textContent=text;if(className)el.className=className;return el;
  }
  function nimButton(label,fn){
    const el=nimElement('button',label);el.type='button';el.onclick=()=>Promise.resolve().then(fn).catch(app.showError);return el;
  }
  const nimTitle=nimElement('h3','Nim Gateway');
  const nimStatus=nimElement('p','');
  nimStatus.setAttribute('role','status');nimStatus.setAttribute('aria-live','polite');
  const nimMeta=nimElement('div','','task-patch-ai-pack-meta');
  const nimSelect=nimElement('select');nimSelect.setAttribute('aria-label','Existing Nim gateway script');
  nimSelect.style.cssText='max-width:100%;margin:6px 0';
  const nimDigest=nimElement('div','','task-patch-ai-pack-meta');
  const nimPath=nimElement('input');nimPath.type='text';nimPath.placeholder='e.g. nim-gateway-v4/nim-agent.sh';nimPath.maxLength=512;
  nimPath.setAttribute('aria-label','Custom project-relative gateway path');
  nimPath.style.cssText='width:min(360px,100%);box-sizing:border-box';
  const nimFind=nimButton('Find script',()=>loadNimGateway(nimPath.value.trim()));
  const nimRefresh=nimButton('Refresh',()=>loadNimGateway(nimSelect.value||nimPath.value.trim()));
  const nimRegister=nimButton('Register / Update',()=>registerNimGateway());
  const nimRevoke=nimButton('Revoke',()=>revokeNimGateway());
  const nimFile=nimElement('input');nimFile.type='file';nimFile.accept='.sh,text/x-shellscript,text/plain';nimFile.hidden=true;
  const nimInstall=nimButton('Install from file…',()=>{if(!patchUploadAllowed()||runningMode)throw new Error('Gateway installation requires a writable idle Patch Tool');nimFile.click();});
  const nimPrompt=nimElement('textarea');nimPrompt.readOnly=true;nimPrompt.rows=10;nimPrompt.spellcheck=false;
  nimPrompt.setAttribute('aria-label','Nim Gateway sample prompt');
  nimPrompt.style.cssText='width:100%;box-sizing:border-box;resize:vertical;font:12px/1.45 monospace';
  const nimCopy=nimButton('Copy AI Prompt',()=>copyNimGatewayPrompt());
  const nimClose=nimButton('Close',()=>nimGatewayDialog.close());
  const nimActions=nimElement('div','','task-patch-ai-pack-actions');
  nimActions.append(nimRefresh,nimInstall,nimRegister,nimRevoke);
  const nimPathActions=nimElement('div','','task-patch-ai-pack-actions');nimPathActions.append(nimPath,nimFind);
  const nimFooter=nimElement('div','','task-patch-ai-pack-actions');nimFooter.append(nimCopy,nimClose);
  nimGatewayDialog.append(nimTitle,nimStatus,nimMeta,
    nimElement('p','TaskDeck detects existing gateway scripts and creates the project-bound registration automatically when you approve. No sudo, Docker installation or manual JSON required. Only register a script you trust and whose container mount matches this project.'),
    nimElement('strong','Existing gateway'),nimSelect,nimDigest,nimPathActions,nimFile,nimActions,
    nimElement('h4','Sample prompt for AI Agent'),nimPrompt,nimFooter);
  document.body.append(nimGatewayDialog);
  function updateNimGatewayControls(){
    const c=nimGatewayView?.candidates?.find(x=>x.script===nimSelect.value);
    const writable=patchUploadAllowed()&&!runningMode&&!nimGatewayBusy;
    nimDigest.textContent=c?'SHA-256: '+c.sha256:'No gateway selected';
    nimRegister.disabled=!writable||!c;
    nimInstall.disabled=!writable;
    nimRevoke.disabled=!writable||!nimGatewayView?.registration_present;
    nimRefresh.disabled=nimGatewayBusy;nimFind.disabled=nimGatewayBusy;nimSelect.disabled=nimGatewayBusy;nimPath.disabled=nimGatewayBusy;
    nimCopy.disabled=nimGatewayBusy||!nimGatewayView?.registered||!nimPrompt.value;
  }
  function renderNimGateway(v,preferred=''){
    nimGatewayView=v;
    nimStatus.textContent=String(v.status||'');
    nimMeta.textContent='Project: '+String(v.project_root||'')+' · '+String(v.project_id||'Project ID will be initialized on registration');
    nimSelect.replaceChildren();
    for(const c of v.candidates||[]){
      const opt=nimElement('option',c.script);opt.value=c.script;nimSelect.append(opt);
    }
    if((v.candidates||[]).some(c=>c.script===preferred))nimSelect.value=preferred;
    else if(v.registered_script)nimSelect.value=v.registered_script;
    nimPrompt.value=v.registered?String(v.prompt||''):'';
    updateNimGatewayControls();
  }
  async function nimGatewayRequest(url,options,preferred=''){
    if(nimGatewayBusy)return;
    nimGatewayBusy=true;nimPrompt.value='';updateNimGatewayControls();nimStatus.textContent='Checking Nim Gateway…';
    try{const v=await app.jsonFetch(url,options);renderNimGateway(v,preferred);}
    catch(e){nimGatewayView=null;nimSelect.replaceChildren();nimMeta.textContent='';nimStatus.textContent=String(e?.message||e);throw e;}
    finally{nimGatewayBusy=false;updateNimGatewayControls();}
  }
  function loadNimGateway(script=''){
    return nimGatewayRequest('/api/patch/nim-gateway'+(script?'?script='+encodeURIComponent(script):''),undefined,script);
  }
  async function openNimGateway(){
    if(app.sharedMode)throw new Error('Nim Gateway is local-only');
    if(!nimGatewayDialog.open)nimGatewayDialog.showModal();
    await loadNimGateway();
  }
  function nimGatewayMutation(payload,preferred=''){
    if(!patchUploadAllowed()||runningMode||nimGatewayBusy||!nimGatewayView)throw new Error('Gateway setup requires a writable idle Patch Tool');
    return nimGatewayRequest('/api/patch/nim-gateway',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({...payload,project_root:nimGatewayView.project_root,confirm:true})},preferred);
  }
  async function registerNimGateway(){
    const c=nimGatewayView?.candidates?.find(x=>x.script===nimSelect.value);
    if(!c)return;
    const replace=nimGatewayView.registration_present?' This replaces the existing account-wide gateway registration if necessary.':'';
    if(!window.confirm('Authorize the reviewed gateway '+c.script+' for '+nimGatewayView.project_root+'? SHA-256: '+c.sha256+'.'+replace))return;
    await nimGatewayMutation({action:'register',script:c.script,sha256:c.sha256},c.script);
  }
  async function revokeNimGateway(){
    if(!window.confirm('Revoke future Nim gateway access for this project? Already queued work is not cancelled.'))return;
    await nimGatewayMutation({action:'revoke'});
  }
  nimSelect.onchange=updateNimGatewayControls;
  nimFile.onchange=async()=>{
    const f=nimFile.files?.[0];nimFile.value='';
    if(!f)return;
    try{
      if(f.name!=='nim-agent.sh'||f.size<1||f.size>1024*1024)throw new Error('Choose the reviewed nim-agent.sh file (at most 1 MiB)');
      if(!window.confirm('Install this selected script as nim-agent.sh in '+nimGatewayView?.project_root+'? Existing files are never overwritten. Registration is a separate step.'))return;
      const text=new TextDecoder('utf-8',{fatal:true}).decode(await f.arrayBuffer());
      await nimGatewayMutation({action:'install',script:'nim-agent.sh',content:text},'nim-agent.sh');
    }catch(e){app.showError(e);}
  };
  async function copyNimGatewayPrompt(){
    // Revalidate before copying so a changed script cannot produce an old prompt.
    await loadNimGateway(nimSelect.value);
    if(!nimGatewayView?.registered||!nimPrompt.value)throw new Error('Register the current gateway before copying the prompt');
    let copied=false;
    if(navigator.clipboard&&window.isSecureContext){try{await navigator.clipboard.writeText(nimPrompt.value);copied=true;}catch{}}
    if(!copied){nimPrompt.focus();nimPrompt.select();copied=document.execCommand('copy');}
    if(!copied)throw new Error('Copy failed; select and copy the visible prompt manually');
    nimStatus.textContent='Prompt copied. Paste into your current AI Agent conversation.';
  }
  updateNimGatewayControls();

  async function copyAIPackPrompt(button,full=false){
    if(!latestAIPack)throw new Error('Prepare AI Pack before copying');
    if(aiPackRulesText.value!==String(latestAIPack.project_rules||'')){
      await saveAIPackRules();
      await prepareAIPack();
    }
    const text=String(full?latestAIPack?.text_content:(latestAIPack?.prompt||''));
    if(!text)return false;
    let copied=false;
    if(navigator.clipboard&&window.isSecureContext){
      try{await navigator.clipboard.writeText(text);copied=true;}catch{}
    }
    if(!copied){
      const area=document.createElement('textarea');area.value=text;area.setAttribute('readonly','');area.style.position='fixed';area.style.left='-9999px';area.style.top='0';
      document.body.append(area);area.select();
      try{copied=document.execCommand('copy');}finally{area.remove();}
    }
    if(!copied)throw new Error(full?'Cannot copy full Patch Tool AI Pack text':'Cannot copy Patch Tool AI prompt');
    if(button){
      const original=button.textContent;button.textContent='✓ Copied';
      setTimeout(()=>{if(button.isConnected)button.textContent=original;},1200);
    }
    return true;
  }

  async function saveAIPackRules(){
    if(!latestAIPack)throw new Error('Prepare AI Pack before saving project rules');
    aiPackRulesSave.disabled=true;aiPackRulesStatus.textContent='Saving rules…';
    try{
      const response=await app.jsonFetch('/api/patch/project-rules',{
        method:'PUT',headers:{'Content-Type':'application/json'},
        body:JSON.stringify({rules:aiPackRulesText.value})
      });
      const expected=latestAIPack.project_identity||{};
      if(response?.project_identity?.key!==expected.key||response?.project_identity?.id!==expected.id){
        throw new Error('Project identity changed while saving AI rules; refusing to mix projects');
      }
      aiPackRulesText.value=String(response.rules||'');
      latestAIPack.project_rules=aiPackRulesText.value;
      aiPackRulesStatus.textContent='Rules saved for this project';
      return response;
    }catch(error){
      aiPackRulesStatus.textContent='Rules could not be saved: '+String(error?.message||error);
      aiPackRulesSave.disabled=false;
      throw error;
    }
  }

  function renderAIPack(result){
    if(!result||typeof result!=='object')return false;
    const path=historySafeProjectPath(result.path);
    const textPath=historySafeProjectPath(result.text_path);
    const fullText=String(result.text_content||'');
    const prompt=String(result.prompt||'').trim();
    const fingerprint=String(result.fingerprint||'').trim().toLowerCase();
    const projectKey=String(result.project_identity?.key||'').trim();
    const projectId=String(result.project_identity?.id||'').trim();
    const docCount=Number(result.doc_count||0);
    if(!path||!textPath||!fullText.includes('BEGIN STANDARD PROMPT')||!fullText.includes(projectId)||!prompt||!projectKey||!/^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$/.test(projectId)||!prompt.includes(projectId)||!/^[0-9a-f]{64}$/.test(fingerprint)||!Number.isInteger(docCount)||docCount<1){
      throw new Error('TaskDeck returned an invalid AI Pack result');
    }
    latestAIPack={...result,path,text_path:textPath,text_content:fullText,prompt,fingerprint,doc_count:docCount};
    aiPackRulesText.value=String(result.project_rules||'');
    aiPackRulesSave.disabled=true;
    aiPackRulesStatus.textContent='Saved per workspace · '+new TextEncoder().encode(aiPackRulesText.value).length+'/32768 bytes';
    aiPackBox.hidden=false;
    aiPackStatus.textContent=result.cached===true?'Cache current':'Rebuilt';
    aiPackMeta.textContent=[
      docCount+' essential docs',
      'project '+projectKey+' · '+projectId,
      'fingerprint '+fingerprint.slice(0,12)+'…',
      result.source?('source '+String(result.source)):'',
      result.generated_at?String(result.generated_at):'',
    ].filter(Boolean).join(' · ');
    aiPackPromptText.textContent=prompt;
    aiPackCopyPrompt.disabled=false;
    aiPackCopyText.disabled=false;
    aiPackCopyPath.disabled=false;
    aiPackDownload.href='/api/files/download?path='+encodeURIComponent(path);
    aiPackDownload.hidden=false;
    aiPackDownloadText.href='/api/files/download?path='+encodeURIComponent(textPath);
    aiPackDownloadText.hidden=false;
    return true;
  }

  async function prepareAIPack(sourceButton=null){
    if(aiPackBusy)return latestAIPack;
    aiPackBusy=true;
    if(sourceButton?.isConnected)sourceButton.disabled=true;
    aiPackRefresh.disabled=true;
    aiPackBox.hidden=false;
    aiPackStatus.textContent='Checking current docs…';
    aiPackMeta.textContent='Hashing only the core PATCH/COLLECT contract docs. ZIP is rebuilt only when those packaged docs change.';
    try{
      if(latestAIPack&&aiPackRulesText.value!==String(latestAIPack.project_rules||''))await saveAIPackRules();
      const result=await app.jsonFetch('/api/patch/ai-pack',{method:'POST'});
      renderAIPack(result);
      return result;
    }catch(error){
      aiPackStatus.textContent='Failed';
      aiPackMeta.textContent=String(error?.message||error);
      throw error;
    }finally{
      aiPackBusy=false;
      aiPackRefresh.disabled=false;
      if(sourceButton?.isConnected)sourceButton.disabled=false;
    }
  }

  async function openTerminalEvidenceForSession(sessionId){
    if(!sessionId)return false;
    if(!app.views.has(sessionId)){
      const meta=await app.jsonFetch(`/api/sessions/${encodeURIComponent(sessionId)}`);
      app.materializeSession(meta,false);
    }
    deactivate();
    app.activateView(sessionId,{force:true});
    returnViewId=sessionId;
    return true;
  }

  async function openTerminalEvidence(){
    if(activeSessionId&&!runningMode&&(activePatchMode==='queue'||activePatchMode==='resume')){
      await app.jsonFetch('/api/sessions/'+encodeURIComponent(activeSessionId)+'/mutation-lock',{method:'POST'});
    }
    return openTerminalEvidenceForSession(activeSessionId);
  }

  async function openLegacyHistoryTerminal(){
    const meta=await app.jsonFetch('/api/sessions',{
      method:'POST',
      headers:{'Content-Type':'application/json'},
      body:JSON.stringify({kind:'patch',patch_mode:'history',patch_ui:'terminal'}),
    });
    if(!meta?.id)throw new Error('Terminal History session metadata is incomplete');
    deactivate();
    app.materializeSession(meta,false);
    app.activateView(meta.id,{force:true});
    returnViewId=String(meta.id);
    return meta;
  }

  function clearActionResult(){
    actionResultBox.hidden=true;
    actionResultTitle.textContent='';
    actionResultMeta.textContent='';
    actionResultOutput.textContent='';
  }

  function renderActionResult(result){
    if(!result||typeof result!=='object'){clearActionResult();return;}
    const action=String(result.action||'Action');
    const item=String(result.item_name||'');
    const status=String(result.status||'');
    const rc=result.rc;
    const elapsed=Number(result.elapsed_seconds||0);
    actionResultTitle.textContent=`${action.charAt(0).toUpperCase()+action.slice(1)} · ${item}`;
    actionResultMeta.textContent=[status,rc===undefined||rc===null?'':`rc=${rc}`,Number.isFinite(elapsed)?elapsed.toFixed(2)+'s':'',result.output_truncated?'output truncated':''].filter(Boolean).join(' · ');
    actionResultOutput.textContent=String(result.output||'');
    actionResultBox.hidden=false;
  }

  function renderActionPending(action,item){
    actionResultTitle.textContent=`${action.charAt(0).toUpperCase()+action.slice(1)} · ${String(item?.name||'')}`;
    actionResultMeta.textContent='Running…';
    actionResultOutput.textContent='';
    actionResultBox.hidden=false;
  }

  function promptItemForQueueItem(item){
    if(!activeQueuePrompt)return null;
    const rows=Array.isArray(activeQueuePrompt.items)?activeQueuePrompt.items:[];
    const name=String(item?.name||'');
    const kind=String(item?.kind||'');
    const group=String(item?.group||'');
    return rows.find(row=>String(row?.name||'')===name&&String(row?.kind||'')===kind&&(!row?.group||!group||String(row.group)===group))||null;
  }

  function actionAllowed(action){
    return new Set(Array.isArray(activeQueuePrompt?.item_actions)?activeQueuePrompt.item_actions.map(String):[]).has(action);
  }

  function queueActionAllowed(action){
    return new Set(Array.isArray(activeQueuePrompt?.queue_actions)?activeQueuePrompt.queue_actions.map(String):[]).has(action);
  }

  function queuePromptSessionReady(sessionId=activeSessionId,prompt=activeQueuePrompt){
    return Boolean(sessionId&&sessionId===activeSessionId
      &&activeQueuePromptSessionId===sessionId
      &&prompt&&prompt===activeQueuePrompt
      &&!queuePromptLoadPending&&!queueSilentRefreshPending);
  }

  function refreshActionDisabledState(){
    const busy=actionBusy||queueMutationBusy||parallelCollectBusy;
    // Background polling must not disable a button under the pointer.
    const promptActionBusy=busy||queuePromptLoadPending||queueSilentRefreshPending
      ||Boolean(activeQueuePrompt&&activeQueuePromptSessionId!==activeSessionId);
    summaryRefresh.disabled=busy||queuePromptLoadPending;
    for(const button of summaryList.querySelectorAll('.task-patch-item-action,.task-patch-queue-delete'))button.disabled=promptActionBusy;
    for(const button of promptItems.querySelectorAll('.task-patch-prompt-delete'))button.disabled=promptActionBusy||button.dataset.patchLocked==='1';
    for(const button of promptButtons.querySelectorAll('button'))button.disabled=promptActionBusy;
    for(const button of promptTools.querySelectorAll('button'))button.disabled=busy||button.dataset.patchLocked==='1';
    for(const input of promptItems.querySelectorAll('input[type="checkbox"]'))input.disabled=busy||input.dataset.patchLocked==='1';
    for(const select of promptItems.querySelectorAll('select[data-patch-priority-index]'))select.disabled=busy||select.dataset.patchLocked==='1';
  }

  async function waitForQueueMutation(sessionId,mutationID,oldPromptID){
    const generation=++queueMutationPollGeneration;
    for(let attempt=0;attempt<240;attempt+=1){
      if(generation!==queueMutationPollGeneration||lifecycleSuspended||sessionId!==activeSessionId)return null;
      const state=await app.jsonFetch(`/api/sessions/${encodeURIComponent(sessionId)}/protocol`);
      const result=state?.queue_mutation_result;
      if(result?.mutation_id===mutationID){
        if(result.status!=='PASS'){
          summaryStatus.textContent='Delete failed';
          summaryStatus.title=String(result.message||'Queue delete failed');
          return result;
        }
        if(Number(result.remaining)===0){
          const snapshot=state?.queue_snapshot;
          const items=Array.isArray(snapshot?.items)?snapshot.items:[];
          if(snapshot&&items.length===0){
            renderQueueSnapshot(snapshot);
            clearPrompt();
            summaryStatus.title=String(result.message||'Queue item deleted');
            return result;
          }
        }else{
          const prompt=state?.prompt;
          if(prompt?.prompt_kind==='queue_selection'&&String(prompt?.prompt_id||'')&&String(prompt.prompt_id)!==oldPromptID&&state?.queue_snapshot){
            renderQueueSnapshot(state.queue_snapshot);
            renderQueuePrompt(sessionId,prompt);
            summaryStatus.title=String(result.message||'Queue item deleted');
            return result;
          }
        }
      }
      if(state?.last_event?.type==='run_finished'){
        if(result?.mutation_id===mutationID&&result.status==='PASS'){
          if(state?.queue_snapshot)renderQueueSnapshot(state.queue_snapshot);
          clearPrompt();
          return result;
        }
        throw new Error('Patch session finished before Queue delete result arrived');
      }
      await new Promise(resolve=>setTimeout(resolve,250));
    }
    throw new Error('Timed out waiting for native Queue delete refresh');
  }

  async function submitQueueDelete(item,promptItem){
    if(!queuePromptSessionReady()||actionBusy||queueMutationBusy)return null;
    if(!queueActionAllowed('delete'))throw new Error('Queue delete is not advertised by the active Python prompt');
    const index=Number(promptItem?.index);
    if(!Number.isInteger(index)||index<1)throw new Error('Patch Queue delete index is unavailable');
    const name=String(item?.name||'queue item');
    if(!window.confirm(`Delete ${name} from patchs/? This cannot be undone.`))return null;
    const promptID=String(activeQueuePrompt.prompt_id||'');
    queueMutationBusy=true;
    applyQueuePromptSearch();
    renderQueueRows();
    refreshActionDisabledState();
    try{
      const response=await app.jsonFetch(`/api/sessions/${encodeURIComponent(activeSessionId)}/queue-delete`,{
        method:'POST',
        headers:{'Content-Type':'application/json'},
        body:JSON.stringify({prompt_id:promptID,index}),
      });
      const mutationID=String(response?.mutation_id||'');
      if(!mutationID)throw new Error('TaskDeck did not return a mutation_id');
      return await waitForQueueMutation(activeSessionId,mutationID,promptID);
    }finally{
      queueMutationBusy=false;
      renderQueueRows();
      refreshActionDisabledState();
    }
  }

  async function waitForActionResult(sessionId,actionID){
    const generation=++actionPollGeneration;
    for(let attempt=0;attempt<3700;attempt+=1){
      if(generation!==actionPollGeneration||lifecycleSuspended||sessionId!==activeSessionId)return null;
      const state=await app.jsonFetch(`/api/sessions/${encodeURIComponent(sessionId)}/protocol`);
      if(state?.action_result?.action_id===actionID){renderActionResult(state.action_result);return state.action_result;}
      if(state?.last_event?.type==='run_finished')throw new Error('Patch session finished before native action result arrived');
      await new Promise(resolve=>setTimeout(resolve,500));
    }
    throw new Error('Timed out waiting for native Patch action result');
  }

  async function submitItemAction(item,promptItem,action){
    if(!queuePromptSessionReady()||actionBusy||queueMutationBusy)return null;
    if(!actionAllowed(action))throw new Error(`Patch action ${action} is not advertised by the active Python prompt`);
    const index=Number(promptItem?.index);
    if(!Number.isInteger(index)||index<1)throw new Error('Patch item action index is unavailable');
    actionBusy=true;
    renderActionPending(action,item);
    renderQueueRows();
    refreshActionDisabledState();
    try{
      const response=await app.jsonFetch(`/api/sessions/${encodeURIComponent(activeSessionId)}/item-action`,{
        method:'POST',
        headers:{'Content-Type':'application/json'},
        body:JSON.stringify({prompt_id:String(activeQueuePrompt.prompt_id||''),action,index}),
      });
      const actionID=String(response?.action_id||'');
      if(!actionID)throw new Error('TaskDeck did not return an action_id');
      return await waitForActionResult(activeSessionId,actionID);
    }catch(error){
      actionResultMeta.textContent='Failed to request native action';
      actionResultOutput.textContent=String(error?.message||error);
      actionResultBox.hidden=false;
      throw error;
    }finally{
      actionBusy=false;
      renderQueueRows();
      refreshActionDisabledState();
    }
  }
  function normalizeQueueSearchQuery(value){
    return String(value||'').trim().toLocaleLowerCase();
  }

  function queueItemSearchText(item){
    return String(item?.search?.text||'');
  }

  function queueItemMatchesSearch(item){
    if(!queueSearchQuery)return true;
    const text=queueItemSearchText(item);
    return Boolean(text)&&text.includes(queueSearchQuery);
  }

  function queueSearchAvailable(snapshot){
    const items=Array.isArray(snapshot?.items)?snapshot.items:[];
    return items.length===0||items.some(item=>Boolean(queueItemSearchText(item)));
  }

  function snapshotItemForPromptItem(promptItem){
    const rows=Array.isArray(latestQueueSnapshot?.items)?latestQueueSnapshot.items:[];
    const name=String(promptItem?.name||'');
    const kind=String(promptItem?.kind||'');
    const group=String(promptItem?.group||'');
    return rows.find(item=>
      String(item?.name||'')===name&&
      String(item?.kind||'')===kind&&
      (!group||!item?.group||String(item.group)===group)
    )||null;
  }

  function applyQueuePromptSearch(){
    if(!activeQueuePrompt)return;
    const promptRows=new Map((Array.isArray(activeQueuePrompt.items)?activeQueuePrompt.items:[]).map(item=>[Number(item?.index),item]));
    for(const row of promptItems.querySelectorAll('.task-patch-prompt-item[data-patch-prompt-index]')){
      const index=Number(row.dataset.patchPromptIndex);
      const promptItem=promptRows.get(index);
      const snapshotItem=snapshotItemForPromptItem(promptItem);
      row.hidden=Boolean(queueSearchQuery)&&(!snapshotItem||!queueItemMatchesSearch(snapshotItem));
      if(row.hidden){
        const input=row.querySelector('input[type="checkbox"][data-patch-index]');
        if(input)input.checked=false;
        clearPromptPriority(index);
      }
    }
  }

  function setQueueSearchQuery(value){
    queueSearchQuery=normalizeQueueSearchQuery(value);
    summarySearchInput.value=String(value||'');
    renderQueueRows();
    applyQueuePromptSearch();
  }

  function queueViewItems(snapshot,view){
    const items=Array.isArray(snapshot?.items)?snapshot.items:[];
    const hasGroups=items.some(item=>item?.group==='new'||item?.group==='failed');
    if(!hasGroups)return view==='queue'?items:[];
    return items.filter(item=>view==='failed'?item?.group==='failed':item?.group==='new');
  }

  function downloadInvalidHandoff(item){
    const content=String(item?.handoff||'');
    if(!content)throw new Error('Invalid COLLECT diagnostic handoff is unavailable; refresh Queue.');
    const filename=String(item?.handoff_name||'COLLECT_INVALID_HANDOFF.md').replace(/[^A-Za-z0-9._-]/g,'_');
    const objectUrl=URL.createObjectURL(new Blob([content],{type:'text/markdown;charset=utf-8'}));
    const link=document.createElement('a');
    link.href=objectUrl;link.download=filename;link.style.display='none';
    document.body.append(link);
    try{link.click();}finally{
      link.remove();
      setTimeout(()=>URL.revokeObjectURL(objectUrl),3000);
    }
  }
  // Reconcile by stable semantic identity. Unchanged nodes (and their focused
  // buttons, checked inputs, open <details>, event handlers and scroll state)
  // are never detached. Insert/remove only changed queue rows.
  function reconcilePatchRows(host,desired){
    const previous=new Map();
    for(const node of [...host.children]){
      const key=node.dataset.patchRowKey;
      if(key&&!previous.has(key))previous.set(key,node);
    }
    const nextKeys=new Set();
    const kept=new Set();
    let cursor=host.firstChild;
    for(const proposed of desired){
      const key=proposed.dataset.patchRowKey;
      if(!key||nextKeys.has(key))continue;
      nextKeys.add(key);
      const existing=previous.get(key);
      const node=existing&&existing.dataset.patchRowVersion===proposed.dataset.patchRowVersion
        ?existing:proposed;
      if(node!==cursor)host.insertBefore(node,cursor);
      kept.add(node);
      cursor=node.nextSibling;
    }
    for(const node of [...host.children]){
      if(!kept.has(node))node.remove();
    }
  }
  function patchRow(host,key,signature,node){
    node.dataset.patchRowKey=key;
    node.dataset.patchRowVersion=signature;
    return node;
  }
  function patchRowStable(value){
    return JSON.stringify(value);
  }

  function renderInvalidQueueHandoffs(snapshot){
    const desired=[];
    const rows=(Array.isArray(snapshot?.items)?snapshot.items:[])
      .filter(item=>String(item?.kind||'').toUpperCase()==='COLLECT INVALID');
    invalidQueueList.hidden=rows.length===0;
    for(const item of rows){
      const card=document.createElement('div');card.className='task-patch-invalid-card';
      const header=document.createElement('strong');
      header.textContent='COLLECT INVALID — '+String(item.name||'');
      const reason=document.createElement('div');reason.className='reason';
      reason.textContent=String(item.diagnosis||item.detail||'Invalid COLLECT request');
      const note=document.createElement('div');
      note.textContent='Not executable. Original ZIP is preserved. Send the handoff to an AI for an independently reviewed repair.';
      const controls=document.createElement('div');controls.className='actions';
      const details=document.createElement('details');
      const toggle=document.createElement('summary');toggle.textContent='View AI handoff';
      const content=document.createElement('pre');content.textContent=String(item.handoff||'Diagnostic handoff unavailable: refresh Queue.');
      details.append(toggle,content);
      const viewButton=document.createElement('button');viewButton.type='button';viewButton.textContent='View';
      viewButton.onclick=()=>{details.open=!details.open;};
      const copy=document.createElement('button');copy.type='button';copy.textContent='Copy handoff';
      copy.onclick=async()=>{
        try{
          if(!navigator.clipboard?.writeText)throw new Error('Clipboard unavailable in this browser context; use View to copy manually.');
          await navigator.clipboard.writeText(String(item.handoff||''));
          copy.textContent='Copied';
        }catch(error){app.showError(error);}
      };
      const download=document.createElement('button');download.type='button';download.textContent='Download handoff .md';
      download.onclick=()=>{try{downloadInvalidHandoff(item);}catch(error){app.showError(error);}};
      controls.append(viewButton,copy,download);
      card.append(header,reason,note,controls,details);
      desired.push(patchRow(invalidQueueList,
        patchRowStable(['invalid',item?.kind,item?.name]),
        patchRowStable([item?.diagnosis,item?.detail,item?.handoff,item?.handoff_name]),
        card));
    }
    reconcilePatchRows(invalidQueueList,desired);
  }

  function renderQueueRows(){
    const snapshot=latestQueueSnapshot;
    if(!snapshot){
      reconcilePatchRows(summaryList,[]);
      return;
    }
    const groupItems=queueViewItems(snapshot,queueSummaryView);
    const items=groupItems.filter(queueItemMatchesSearch);
    const groupCounts=snapshot?.group_counts&&typeof snapshot.group_counts==='object'?snapshot.group_counts:{};
    const allItems=Array.isArray(snapshot?.items)?snapshot.items:[];
    const hasGroups=allItems.some(item=>item?.group==='new'||item?.group==='failed');
    const queueCount=hasGroups?Number(groupCounts.new??queueViewItems(snapshot,'queue').length):allItems.length;
    const failedCount=hasGroups?Number(groupCounts.failed??queueViewItems(snapshot,'failed').length):0;
    queueTab.textContent=`Queue (${queueCount})`;
    failedTab.textContent=`Failed (${failedCount})`;
    queueTab.classList.toggle('active',queueSummaryView==='queue');
    failedTab.classList.toggle('active',queueSummaryView==='failed');
    failedTab.classList.toggle('has-failures',failedCount>0);
    summaryTitle.textContent=queueSummaryView==='failed'?'Failed':'Queue';
    summaryStatus.textContent=queueSearchQuery
      ? `${items.length}/${groupItems.length} match`
      : (items.length?`${items.length} item(s)`:'Empty');
    const desired=[];
    const visible=items.slice(0,50);
    for(const item of visible){
      const itemFailed=String(item?.group||'').toLowerCase()==='failed';
      const row=document.createElement('div');row.className='task-patch-summary-item';row.classList.toggle('failed',itemFailed);
      const name=document.createElement('span');name.className='task-patch-summary-name';name.textContent=String(item?.name||'');
      const detail=document.createElement('span');detail.className='task-patch-summary-detail';
      detail.textContent=[item?.kind,item?.detail].filter(Boolean).join(' · ');
      row.append(name,detail);
      if(queueSummaryView==='failed'){
        const failure=item?.failure&&typeof item.failure==='object'?item.failure:{};
        const failureLine=document.createElement('span');failureLine.className='task-patch-summary-failure';
        const rc=failure?.rc;
        const status=String(failure?.status||'');
        const diagnosis=String(failure?.diagnosis_kind||'');
        const message=String(failure?.message||'');
        failureLine.textContent=[
          status+(rc===undefined||rc===null?'':` rc=${rc}`),
          diagnosis,
          message,
        ].filter(Boolean).join(' · ');
        if(failureLine.textContent)row.append(failureLine);
      }
      const promptItem=promptItemForQueueItem(item);
      if(promptItem){
        const itemActions=document.createElement('div');itemActions.className='task-patch-summary-item-actions';
        if(String(item?.kind||'').toUpperCase()==='PATCH'){
          for(const action of ['inspect','preview','validate']){
            if(!actionAllowed(action))continue;
            const button=document.createElement('button');button.type='button';button.className='task-patch-item-action';button.textContent=action.charAt(0).toUpperCase()+action.slice(1);button.disabled=actionBusy||queueMutationBusy;
            button.onclick=()=>submitItemAction(item,promptItem,action).catch(app.showError);
            itemActions.append(button);
          }
        }
        if(queueActionAllowed('delete')){
          const remove=document.createElement('button');remove.type='button';remove.className='task-patch-queue-delete';remove.textContent='Delete';remove.disabled=actionBusy||queueMutationBusy;
          remove.onclick=()=>submitQueueDelete(item,promptItem).catch(app.showError);
          itemActions.append(remove);
        }
        if(itemActions.childElementCount)row.append(itemActions);
      }
      const promptIndex=Number(promptItem?.index||0);
      desired.push(patchRow(summaryList,
        patchRowStable(['item',queueSummaryView,item?.group,item?.kind,item?.name]),
        patchRowStable([item,promptIndex,Boolean(queueActionAllowed('delete')),
          ['inspect','preview','validate'].filter(actionAllowed),actionBusy,queueMutationBusy]),
        row));
    }
    if(!visible.length){
      const empty=document.createElement('div');empty.className='task-patch-summary-empty';
      empty.textContent=queueSearchQuery
        ? 'No item matches search'
        : (queueSummaryView==='failed'?'No unresolved failed item':'No new queue item');
      desired.push(patchRow(summaryList,'empty',patchRowStable([queueSummaryView,queueSearchQuery]),empty));
    }else if(items.length>visible.length){
      const more=document.createElement('div');more.className='task-patch-summary-warning';more.textContent=`+${items.length-visible.length} more item(s)`;
      desired.push(patchRow(summaryList,'more',String(items.length-visible.length),more));
    }
    reconcilePatchRows(summaryList,desired);
  }

  function setQueueSummaryView(view){
    queueSummaryView=view==='failed'?'failed':'queue';
    renderQueueRows();
  }

  function renderQueueSnapshot(snapshot){
    latestQueueSnapshot=snapshot&&typeof snapshot==='object'?snapshot:{items:[],counts:{},group_counts:{},warnings:[],total:0,status:'empty'};
    lastQueueSnapshotSessionId=String(activeSessionId||'');
    const counts=latestQueueSnapshot?.counts&&typeof latestQueueSnapshot.counts==='object'?latestQueueSnapshot.counts:{};
    const countNodes=[];
    for(const [kind,count] of Object.entries(counts).sort(([a],[b])=>a.localeCompare(b))){
      const chip=document.createElement('span');
      chip.className='task-patch-summary-count';
      chip.textContent=`${kind}: ${count}`;
      countNodes.push(patchRow(summaryCounts,'count:'+kind,String(count),chip));
    }
    reconcilePatchRows(summaryCounts,countNodes);
    const warnings=Array.isArray(latestQueueSnapshot?.warnings)?latestQueueSnapshot.warnings:[];
    const skippedRows=Array.isArray(latestQueueSnapshot?.skipped)?latestQueueSnapshot.skipped:[];
    const skippedByWarning=new Map(skippedRows.map(row=>[String(row?.warning||''),row]));
    const warningNodes=[];
    if(warnings.length){
      const title=document.createElement('div');title.className='task-patch-summary-warning-title';title.textContent=String(warnings.length)+' warning(s):';
      warningNodes.push(patchRow(summaryWarnings,'title',String(warnings.length),title));
      for(const warning of warnings){
        const warningText=String(warning||'');
        const line=document.createElement('div');line.className='task-patch-summary-warning-line';
        const text=document.createElement('span');text.className='task-patch-summary-warning-text';text.textContent=warningText;line.append(text);
        const skipped=skippedByWarning.get(warningText);
        const promptItem=skipped?promptItemForQueueItem(skipped):null;
        if(skipped&&promptItem&&queueActionAllowed('delete')){
          const remove=document.createElement('button');remove.type='button';remove.className='task-patch-summary-warning-delete';remove.textContent='Delete';
          remove.onclick=()=>submitQueueDelete(skipped,promptItem).catch(app.showError);line.append(remove);
        }
        warningNodes.push(patchRow(summaryWarnings,
          patchRowStable(['warning',warningText]),
          patchRowStable([warningText,skipped?.name,promptItem?.index,queueActionAllowed('delete')]),
          line));
      }
    }
    reconcilePatchRows(summaryWarnings,warningNodes);
    const searchReady=queueSearchAvailable(latestQueueSnapshot);
    summarySearchInput.disabled=!searchReady;
    summarySearchClear.disabled=!searchReady;
    if(!searchReady){
      queueSearchQuery='';
      summarySearchInput.value='';
      summarySearchInput.placeholder='Search unavailable — update Patch runtime';
    }else{
      summarySearchInput.placeholder='Search name / id / summary / target';
    }
    renderQueueRows();
    renderInvalidQueueHandoffs(latestQueueSnapshot);
    applyQueuePromptSearch();
    scheduleQueueAutoRefresh();
  }

  function foregroundRunName(state=foregroundProtocolState){
    const descriptorNames=Array.isArray(foregroundRunDescriptor?.names)?foregroundRunDescriptor.names.filter(Boolean):[];
    if(descriptorNames.length===1)return String(descriptorNames[0]);
    const items=Array.isArray(state?.items)?state.items:[];
    const running=items.find(item=>String(item?.status||'').toUpperCase()==='RUNNING');
    const latest=running||items[items.length-1];
    return String(latest?.name||descriptorNames[0]||'');
  }

  function normalizedLifecycleStatus(value){return String(value||'').trim().toUpperCase();}
  function lifecycleState(value){
    const status=normalizedLifecycleStatus(value);
    if(['RUNNING','STARTING'].includes(status))return 'running';
    if(['PASS','PASSED','SUCCESS'].includes(status))return 'passed';
    if(['FAIL','FAILED','PREFLIGHT_FAIL','INCOMPLETE'].includes(status))return 'failed';
    if(['BLOCKED','NOT_EXECUTED','CANCELLED'].includes(status))return 'warning';
    return '';
  }
  function patchItemKind(value){return String(value||'').trim().toUpperCase();}
  function isCollectKind(value){return patchItemKind(value)==='COLLECT';}
  function foregroundRunKinds(state=foregroundProtocolState){
    const descriptorKinds=Array.isArray(foregroundRunDescriptor?.kinds)?foregroundRunDescriptor.kinds.map(patchItemKind).filter(Boolean):[];
    if(descriptorKinds.length)return descriptorKinds;
    return (Array.isArray(state?.items)?state.items:[]).map(item=>patchItemKind(item?.kind)).filter(Boolean);
  }
  function foregroundIsCollectOnly(state=foregroundProtocolState){
    const kinds=foregroundRunKinds(state);
    return kinds.length>0&&kinds.every(kind=>kind==='COLLECT');
  }
  function foregroundRunOutcome(state){
    const event=state?.last_event&&typeof state.last_event==='object'?state.last_event:null;
    if(String(event?.type||'')!=='run_finished')return null;
    const status=String(event?.status||'').trim().toLowerCase();
    const rawExit=event?.exit_code;
    const exitCode=rawExit===undefined||rawExit===null?null:Number(rawExit);
    const failed=status==='failed'||status==='fail'||status==='error'||(Number.isFinite(exitCode)&&exitCode!==0);
    return {failed,exitCode:Number.isFinite(exitCode)?exitCode:null,status};
  }

  function stateHasFailure(state){
    const outcome=foregroundRunOutcome(state);
    if(outcome?.failed)return true;
    return (Array.isArray(state?.items)?state.items:[]).some(item=>lifecycleState(item?.status)==='failed');
  }

  async function projectIdentityEvidenceHeader(){
    // Request current workspace identity at copy time, not from an old tab/cache.
    const identity=await app.jsonFetch('/api/patch/project-identity',{method:'POST'});
    const key=String(identity?.key||'').trim();
    const id=String(identity?.id||'').trim();
    if(!key||! /^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$/.test(id)){
      throw new Error('Project identity is missing or invalid; refusing to copy unbound evidence');
    }
    return [
      'PROJECT IDENTITY (REQUIRED — authoritative active workspace)',
      JSON.stringify({key,id},null,2),
      'AI INSTRUCTION: Match BOTH project.key and project.id in the incoming PATCH / COLLECTION / FAIL_HANDOFF with the active target identity.',
      'If either is absent, unknown or differs, STOP. Do not process the artifact, infer identity from filenames, or combine sources from different projects unless the user explicitly confirms the source and target identities.',
      'Every new PATCH manifest and COLLECT request must include exactly this project.key and project.id.'
    ].join('\n');
  }

  function foregroundErrorLogText(state=foregroundProtocolState){
    const rows=Array.isArray(state?.items)?state.items:[];
    let failed=rows.filter(item=>lifecycleState(item?.status)==='failed');
    if(!failed.length){
      const fallback=[...rows].reverse().find(item=>String(item?.failure_reason||item?.repair_hint||item?.discovery_detail||item?.diagnosis_kind||item?.output_tail||'').trim());
      if(fallback)failed=[fallback];
    }

    const sections=[];
    const header=['TaskDeck Patch Tool failure evidence'];
    const workspace=String(app.taskData?.workspace||'').trim();
    const name=foregroundRunName(state);
    const outcome=foregroundRunOutcome(state);
    if(workspace)header.push('Project: '+workspace);
    if(activeSessionId)header.push('Session: '+activeSessionId);
    if(name)header.push('Run: '+name);
    if(outcome&&outcome.exitCode!==null)header.push('Exit: rc='+outcome.exitCode+(outcome.status?' · status='+outcome.status:''));
    sections.push(header.join('\n'));

    for(const item of failed){
      const rc=item?.rc;
      const lines=[
        [String(item?.name||''),String(item?.kind||''),String(item?.status||'FAIL'),rc===undefined||rc===null?'':`rc=${rc}`].filter(Boolean).join(' · ')
      ];
      const diagnosis=String(item?.diagnosis_kind||'').trim();
      const reason=String(item?.failure_reason||'').trim();
      const repair=String(item?.repair_hint||'').trim();
      const discovery=String(item?.discovery_detail||'').trim();
      const outputTail=String(item?.output_tail||'').trim();
      if(diagnosis)lines.push('Diagnosis: '+diagnosis);
      if(reason)lines.push('Reason: '+reason);
      if(discovery)lines.push('Discovery detail: '+discovery);
      if(repair)lines.push('How to fix: '+repair);
      if(outputTail)lines.push('', 'Recent console output:', outputTail);
      sections.push(lines.join('\n').trim());
    }

    const runErrors=Array.isArray(state?.run_errors)?state.run_errors:[];
    const protocolStateError=String(state?.error||'').trim();
    if(runErrors.length||protocolStateError){
      const lines=['Run-level protocol errors:'];
      for(const error of runErrors){
        const phase=String(error?.phase||'').trim();
        const message=String(error?.message||'').trim();
        if(message)lines.push('- '+(phase?phase+': ':'')+message);
      }
      if(protocolStateError)lines.push('- protocol state: '+protocolStateError);
      sections.push(lines.join('\n'));
    }

    if(!failed.length){
      const event=state?.last_event&&typeof state.last_event==='object'?state.last_event:{};
      const lines=[];
      for(const value of [event?.error,event?.message,event?.detail]){
        const text=String(value||'').trim();
        if(text&&!lines.includes(text))lines.push(text);
      }
      if(lines.length)sections.push(lines.join('\n'));
    }

    const artifactPaths=[];
    for(const artifact of (Array.isArray(state?.artifacts)?state.artifacts:[])){
      const family=String(artifact?.artifact_kind||'').replace(/_(?:zip|text)$/i,'');
      if(family!=='fail_handoff'&&family!=='ai_sync'&&family!=='collect_result')continue;
      const path=String(artifact?.path||'').trim();
      if(path&&!artifactPaths.includes(path))artifactPaths.push(path);
    }
    if(artifactPaths.length){
      sections.push('Failure handoff / AI artifacts:\n'+artifactPaths.map(path=>'- '+path).join('\n'));
    }
    return sections.filter(Boolean).join('\n\n---\n\n').trim();
  }

  async function copyForegroundErrorLog(button){
    const identityHeader=await projectIdentityEvidenceHeader();
    const text=identityHeader+'\n\n'+foregroundErrorLogText(foregroundProtocolState);
    if(!text)throw new Error('No Patch failure console log is available');
    let copied=false;
    if(navigator.clipboard&&window.isSecureContext){
      try{await navigator.clipboard.writeText(text);copied=true;}catch{}
    }
    if(!copied){
      const area=document.createElement('textarea');area.value=text;area.setAttribute('readonly','');area.style.position='fixed';area.style.left='-9999px';area.style.top='0';
      document.body.append(area);area.select();
      try{copied=document.execCommand('copy');}finally{area.remove();}
    }
    if(!copied)throw new Error('Cannot copy Patch error log');
    if(button){
      const original=button.textContent;button.textContent='✓ Copied error log';
      setTimeout(()=>{if(button.isConnected)button.textContent=original;},1200);
    }
    return true;
  }

  function updateForegroundHeading(state=foregroundProtocolState){
    const name=foregroundRunName(state);
    const failed=stateHasFailure(state);
    const collectSuccess=!failed&&foregroundIsCollectOnly(state);
    copyFailureLog.hidden=!failed;
    if(runningFinished){
      runningTitle.textContent=failed?(name?'Latest failed · '+name:'Latest failed'):(name?'Latest completed · '+name:'Latest completed');
      runningHead.classList.toggle('finished',!failed&&!collectSuccess);
      runningHead.classList.toggle('collect-success',collectSuccess);
      runningHead.classList.toggle('failed',failed);
      return;
    }
    runningTitle.textContent=name?'Current run · '+name:'Current run';
    runningHead.classList.remove('finished','collect-success','failed');
  }

  function renderRunningHeartbeat(state){
    if(!runningMode||runningFinished)return;
    updateForegroundHeading(state);
    const now=Date.now();
    if(!runningStartedAtMs)runningStartedAtMs=now;
    const eventCount=Number(state?.event_count||0);
    if(eventCount!==runningLastEventCount){
      runningLastEventCount=eventCount;
      runningLastEventAtMs=now;
    }else if(!runningLastEventAtMs){
      runningLastEventAtMs=now;
    }
    const activityAge=Math.max(0,(now-runningLastEventAtMs)/1000);
    const progress=state?.progress&&typeof state.progress==='object'?state.progress:null;
    const runningItem=Array.isArray(state?.items)?state.items.find(item=>String(item?.status||'').toUpperCase()==='RUNNING'):null;
    const localElapsed=Math.max(0,(now-runningStartedAtMs)/1000);
    const progressElapsed=Number(progress?.elapsed_seconds);
    const elapsed=progress&&Number.isFinite(progressElapsed)?Math.max(localElapsed,progressElapsed):localElapsed;
    const kind=String(progress?.item_kind||runningItem?.kind||'Work');
    const phase=String(progress?.phase||'');
    const output=Number(progress?.output_lines);
    const parts=[kind+' running',elapsed.toFixed(1)+'s elapsed'];
    if(phase)parts.push('phase '+phase);
    if(progress&&Number.isFinite(output))parts.push(Math.max(0,output)+' output lines');
    parts.push('protocol events '+Math.max(0,eventCount));
    if(activityAge>=5)parts.push('no new protocol event for '+Math.floor(activityAge)+'s');
    else parts.push('last activity '+activityAge.toFixed(1)+'s ago');
    runningMeta.textContent=parts.join(' · ');
    runningMeta.classList.toggle('stale',activityAge>=10);
  }

  function renderProgress(progress){
    if(!progress||typeof progress!=='object'){
      progressNode.hidden=true;
      progressHead.textContent='';
      progressDetail.textContent='';
      return;
    }
    const status=String(progress.status||'');
    const phase=String(progress.phase||'');
    const elapsed=Number(progress.elapsed_seconds||0);
    const output=Number(progress.output_lines||0);
    const item=String(progress.item_name||'');
    progressHead.textContent=[item,status,phase,Number.isFinite(elapsed)?elapsed.toFixed(1)+'s':'',Number.isFinite(output)?output+' lines':''].filter(Boolean).join(' · ');
    progressDetail.textContent=String(progress.detail||'');
    progressDetail.title=progressDetail.textContent;
    progressNode.hidden=false;
    runBox.hidden=false;
  }

  function failureArtifactsForItem(item){
    const itemName=String(item?.name||'');
    return (Array.isArray(foregroundProtocolState?.artifacts)?foregroundProtocolState.artifacts:[]).filter(artifact=>{
      if(itemName&&String(artifact?.item_name||'')!==itemName)return false;
      const family=String(artifact?.artifact_kind||'').replace(/_(?:zip|text)$/i,'');
      return family==='fail_handoff'||family==='ai_sync'||family==='collect_result';
    });
  }

  function failureEvidenceText(item){
    const status=String(item?.status||'FAIL');
    const rc=item?.rc;
    const lines=[
      [String(item?.name||''),String(item?.kind||''),status,rc===undefined||rc===null?'':`rc=${rc}`].filter(Boolean).join(' · '),
    ];
    const diagnosis=String(item?.diagnosis_kind||'').trim();
    const reason=String(item?.failure_reason||'').trim();
    const repair=String(item?.repair_hint||'').trim();
    const discovery=String(item?.discovery_detail||'').trim();
    const outputTail=String(item?.output_tail||'').trim();
    if(diagnosis)lines.push('Diagnosis: '+diagnosis);
    if(reason)lines.push('Reason: '+reason);
    if(discovery)lines.push('Discovery detail: '+discovery);
    if(repair)lines.push('How to fix: '+repair);
    if(outputTail)lines.push('', 'Recent console output:', outputTail);
    const artifacts=failureArtifactsForItem(item);
    if(artifacts.length){
      lines.push('', 'Failure handoff / AI artifacts:');
      for(const artifact of artifacts)lines.push('- '+String(artifact?.path||''));
    }
    return lines.join('\n').trim();
  }

  async function copyFailureEvidence(item,button){
    const identityHeader=await projectIdentityEvidenceHeader();
    const text=identityHeader+'\n\n'+failureEvidenceText(item);
    if(!text)return false;
    let copied=false;
    if(navigator.clipboard&&window.isSecureContext){
      try{await navigator.clipboard.writeText(text);copied=true;}catch{}
    }
    if(!copied){
      const area=document.createElement('textarea');area.value=text;area.setAttribute('readonly','');area.style.position='fixed';area.style.left='-9999px';area.style.top='0';
      document.body.append(area);area.select();
      try{copied=document.execCommand('copy');}finally{area.remove();}
    }
    if(!copied)throw new Error('Cannot copy Patch failure details');
    if(button){
      const original=button.textContent;button.textContent='✓ Copied';
      setTimeout(()=>{if(button.isConnected)button.textContent=original;},1200);
    }
    return true;
  }

  function renderItemLifecycle(items){
    const rows=Array.isArray(items)?items:[];
    runItems.replaceChildren();
    if(!rows.length){
      runBox.hidden=!runningMode;
      return;
    }
    runBox.hidden=false;
    for(const item of rows){
      const itemStatus=String(item?.status||'');
      const lifecycle=lifecycleState(itemStatus);
      const failed=lifecycle==='failed';
      const row=document.createElement('div');row.className='task-patch-run-item';
      if(lifecycle)row.classList.add(lifecycle);
      if(lifecycle==='passed'&&isCollectKind(item?.kind))row.classList.add('collect-success');
      const name=document.createElement('span');name.className='task-patch-run-name';
      name.textContent=`${Number(item?.index||0)}. ${String(item?.name||'')} · ${String(item?.kind||'')}`;
      const status=document.createElement('span');status.className='task-patch-run-status';
      const rc=item?.rc;
      const itemDuration=commandElapsedText(item);
      const visibleStatus=commandDisplayStatus(itemStatus);
      status.textContent=visibleStatus+(itemDuration?' ('+itemDuration+')':'')+
        (rc===undefined||rc===null?'':' · rc='+rc);
      row.append(name,status);
      appendCommandEvidence(row,item?.commands);
      if(failed){
        const failure=document.createElement('div');failure.className='task-patch-run-failure';
        const reason=document.createElement('div');reason.className='task-patch-run-failure-reason';
        const diagnosis=String(item?.diagnosis_kind||'').trim();
        const failureReason=String(item?.failure_reason||'').trim();
        reason.textContent=failureReason||diagnosis||`${String(item?.kind||'Work')} failed${rc===undefined||rc===null?'':` (rc=${rc})`}`;
        const repair=String(item?.repair_hint||'').trim();
        const discovery=String(item?.discovery_detail||'').trim();
        const failureActions=document.createElement('div');failureActions.className='task-patch-run-failure-actions';
        const copy=document.createElement('button');copy.type='button';copy.textContent='Copy failure + handoff';copy.title='Copy failure reason, recent console output, and published handoff paths';
        copy.onclick=()=>copyFailureEvidence(item,copy).catch(app.showError);
        failureActions.append(copy);
        if(failureArtifactsForItem(item).length){
          const viewArtifacts=document.createElement('button');viewArtifacts.type='button';viewArtifacts.textContent='View handoff / artifacts';
          viewArtifacts.onclick=()=>{artifactBox.hidden=false;artifactBox.scrollIntoView({behavior:'smooth',block:'nearest'});};
          failureActions.append(viewArtifacts);
        }
        failure.append(reason);
        if(discovery){
          const evidence=document.createElement('div');evidence.className='task-patch-run-failure-discovery';
          evidence.textContent='Discovery: '+discovery;failure.append(evidence);
        }
        if(repair){
          const guidance=document.createElement('div');guidance.className='task-patch-run-failure-fix';
          guidance.textContent='How to fix: '+repair;failure.append(guidance);
        }
        failure.append(failureActions);
        const outputTail=String(item?.output_tail||'').trim();
        if(outputTail){
          const details=document.createElement('details');details.className='task-patch-run-failure-console';
          const summary=document.createElement('summary');summary.textContent='Recent console output';
          const pre=document.createElement('pre');pre.textContent=outputTail;
          details.append(summary,pre);failure.append(details);
        }
        row.append(failure);
      }
      runItems.append(row);
    }
  }


  function safeChangePath(raw){
    const path=String(raw||'');
    return path&&path.length<=2048&&!path.startsWith('/')&&!/^[A-Za-z]:/.test(path)&&!path.includes('\\')&&!path.includes('\0')&&
      !path.split('/').some(part=>part===''||part==='.'||part==='..')?path:'';
  }
  const changeDownload=path=>'/api/files/download?path='+encodeURIComponent(path);
  function fileChangeAction(label,fn){
    const b=document.createElement('button');b.type='button';b.textContent=label;
    b.onclick=()=>Promise.resolve().then(fn).catch(app.showError);return b;
  }
  async function previewPatchFile(path){
    if(/\.(?:png|jpe?g|gif|webp|svg|bmp|ico|avif)$/i.test(path)){
      const preview=globalThis.TaskMenuFilePreview;
      if(!preview?.open)throw new Error('Image Preview unavailable');
      preview.open({kind:'image',path,url:changeDownload(path)});return;
    }
    if(/\.(?:md|markdown)$/i.test(path)){
      const response=await fetch(changeDownload(path),{credentials:'same-origin',cache:'no-store'});
      if(!response.ok)throw Error('Markdown preview unavailable (HTTP '+response.status+')');
      const blob=await response.blob();if(blob.size>1048576)throw Error('Markdown preview limited to 1 MiB');
      const preview=globalThis.TaskMenuMarkdownPreview;
      if(!preview?.open)throw Error('Markdown Preview unavailable');
      preview.open({kind:'markdown',path,size:blob.size,content:await blob.text()});return;
    }
    openProjectFile(path);
  }
  async function gitDiffPatchFile(path,deleted){
    const compare=globalThis.TaskMenuFileCompare,git=globalThis.TaskMenuGitFiles;
    if(!compare?.openGitStatePair||!git?.repositoryForProjectPath)throw Error('Git/File Compare unavailable');
    let match=git.repositoryForProjectPath(path);
    if(!match){await git.openWorkspaceFileView?.(path,'history');match=git.repositoryForProjectPath(path);}
    if(!match?.repo?.id)throw Error('No Git repository contains '+path);
    const rel=match.root?path.slice(match.root.length+1):path;
    if(deleted){
      return compare.open({title:'Git HEAD ↔ Deleted · '+path,
        left:compare.gitStateSource(match.repo.id,rel,'head'),
        right:compare.emptyCompareSource('Working file deleted')});
    }
    return compare.openGitStatePair(match.repo.id,rel,path,'head-worktree');
  }
  function exactPatchDiff(row){
    const compare=globalThis.TaskMenuFileCompare;
    if(!compare?.open||!compare?.projectSource)throw Error('File Compare unavailable');
    if(row.snapshot_available!==true)throw Error('No exact patch snapshots');
    const before=String(row.before_snapshot||''),after=String(row.after_snapshot||'');
    for(const snapshot of [before,after]){
      if(snapshot&&(!safeChangePath(snapshot)||!snapshot.startsWith('artifacts/patch_tool/runs/'))){
        throw Error('Invalid PATCH snapshot path');
      }
    }
    const left=before?compare.projectSource(before,{label:'BEFORE PATCH · '+row.path}):compare.emptyCompareSource('Before · absent');
    const right=after?compare.projectSource(after,{label:'AFTER PATCH · '+row.path}):compare.emptyCompareSource('After · absent');
    return compare.open({title:'Patch diff · '+row.path,left,right});
  }
  function renderChangedFiles(reports){
    changesList.replaceChildren();let count=0,truncated=false;
    for(const report of reports){
      if(report?.format!=='taskdeck.patch.changed-files.v1'||report.status!=='PASS')continue;
      truncated=truncated||report.truncated===true;
      for(const row of (Array.isArray(report.files)?report.files:[])){
        const path=safeChangePath(row?.path);if(!path||count>=256)continue;
        count++;
        const line=document.createElement('div');line.className='patch-changes-row';
        const name=document.createElement('span');name.className='patch-changes-name';name.textContent=path;
        const status=document.createElement('span');status.className='patch-changes-status';status.textContent=String(row.status||'changed');
        const actions=document.createElement('div');actions.className='patch-changes-actions';
        if(row.status!=='deleted'){
          actions.append(fileChangeAction('View',()=>openProjectFile(path)));
          const dl=document.createElement('a');dl.href=changeDownload(path);dl.download='';dl.textContent='Download';actions.append(dl);
          if(/\.(?:md|markdown|png|jpe?g|gif|webp|svg|bmp|ico|avif)$/i.test(path))
            actions.append(fileChangeAction('Preview',()=>previewPatchFile(path)));
        }
        actions.append(fileChangeAction('Git diff',()=>gitDiffPatchFile(path,row.status==='deleted')));
        if(row.snapshot_available===true)actions.append(fileChangeAction('Patch diff',()=>exactPatchDiff(row)));
        else{const note=document.createElement('span');note.textContent='Patch diff unavailable (no text snapshots)';actions.append(note);}
        line.append(name,status,actions);changesList.append(line);
      }
    }
    changesBox.hidden=count===0;
    changesTitle.textContent='Files affected by PATCH · '+count;
    changesNote.textContent=(truncated?'List truncated. ':'')+
      'View/Download/Preview read the current file. Git diff compares HEAD to current state; Patch diff uses before/after snapshots from this patch, not unrelated changes.';
  }
  function loadPatchChangedFiles(artifacts){
    const rows=(Array.isArray(artifacts)?artifacts:[]).filter(a=>
      a?.artifact_kind==='patch_changes_json'&&safeChangePath(a?.path).startsWith('artifacts/')&&
      String(a?.item_kind||'').toUpperCase()==='PATCH');
    const key=rows.map(a=>a.path).join('|');
    if(key===patchChangesKey)return;
    patchChangesKey=key;const generation=++patchChangesSequence;renderChangedFiles([]);
    if(!rows.length)return;
    Promise.all(rows.slice(0,16).map(async row=>{
      const response=await fetch(changeDownload(row.path),{credentials:'same-origin',cache:'no-store'});
      if(!response.ok)throw Error('Cannot read changed-file report (HTTP '+response.status+')');
      const file=await response.blob();if(file.size>524288)throw Error('Report too large');
      const report=JSON.parse(await file.text());
      if(report?.item_name!==row.item_name||String(report?.run_id||'')!==String(row.run_id||'')||
         report?.format!=='taskdeck.patch.changed-files.v1'||report?.status!=='PASS')
        throw Error('Change report identity mismatch');
      return report;
    })).then(reports=>{if(generation===patchChangesSequence)renderChangedFiles(reports);})
       .catch(err=>{if(generation===patchChangesSequence){
         changesBox.hidden=false;changesTitle.textContent='Affected files unavailable';
         changesNote.textContent=String(err?.message||err);
       }});
  }
  const artifactFamilyLabels={
    fail_handoff:'FAIL handoff',
    ai_sync:'AI sync',
    collect_result:'COLLECT result',
  };

  function artifactFormat(kind,path){
    const normalized=String(kind||'').toLowerCase();
    if(normalized.endsWith('_zip')||/\.zip$/i.test(String(path||'')))return 'ZIP';
    if(normalized.endsWith('_text')||/\.txt$/i.test(String(path||'')))return 'TXT';
    return 'FILE';
  }

  function artifactFamily(kind){return String(kind||'').replace(/_(?:zip|text)$/i,'')||'artifact';}

  function groupProtocolArtifacts(artifacts){
    const groups=new Map();
    for(const artifact of (Array.isArray(artifacts)?artifacts:[])){
      const path=String(artifact?.path||'');
      if(!path.startsWith('artifacts/')||path.includes('..')||path.includes('\\'))continue;
      const family=artifactFamily(artifact?.artifact_kind);
      const item=String(artifact?.item_name||'');
      const index=Number(artifact?.index||0);
      const format=artifactFormat(artifact?.artifact_kind,path);
      const stem=(format==='ZIP'||format==='TXT')?path.replace(/\.(?:zip|txt)$/i,''):path;
      const key=[family,item,index,stem].join('\u0000');
      let group=groups.get(key);
      if(!group){group={family,item,index,primary:false,variants:[]};groups.set(key,group);}
      group.primary=group.primary||artifact?.primary===true;
      group.variants.push({...artifact,path,format:artifactFormat(artifact?.artifact_kind,path)});
    }
    return [...groups.values()];
  }

  function pairedVariantPath(variants){
    const rows=Array.isArray(variants)?variants:[];
    if(!rows.length)return '';
    if(rows.length===1)return String(rows[0]?.path||'');
    const stems=new Set(rows.map(row=>{
      const path=String(row?.path||'');
      const format=String(row?.format||'');
      return (format==='ZIP'||format==='TXT')?path.replace(/\.(?:zip|txt)$/i,''):path;
    }));
    if(stems.size===1){
      const stem=[...stems][0];
      const extensions=rows.map(row=>String(row?.format||'').toLowerCase()).filter(Boolean);
      return stem+'.{'+extensions.join('|')+'}';
    }
    return rows.map(row=>String(row?.path||'')).filter(Boolean).join(' · ');
  }

  function appendArtifactVariantGroup(host,variants){
    const rows=(Array.isArray(variants)?variants:[]).slice().sort((a,b)=>String(a.format).localeCompare(String(b.format)));
    if(!rows.length)return;
    const line=document.createElement('div');line.className='task-patch-artifact-variant';
    const formats=rows.map(row=>String(row.format||'FILE'));
    const formatNode=document.createElement('span');formatNode.className='task-patch-artifact-format';formatNode.textContent=formats.join(' / ');
    const displayPath=pairedVariantPath(rows);
    const pathNode=document.createElement('span');pathNode.className='task-patch-artifact-variant-path';pathNode.textContent=displayPath;pathNode.title=rows.map(row=>String(row.path||'')).join('\n');
    const actionsNode=document.createElement('div');actionsNode.className='task-patch-artifact-actions';
    for(const row of rows){
      const download=document.createElement('a');download.textContent=String(row.format||'FILE')+' Download';download.href='/api/files/download?path='+encodeURIComponent(row.path);download.download='';actionsNode.append(download);
    }
    for(const row of rows){
      const copyPath=document.createElement('button');copyPath.type='button';copyPath.textContent=String(row.format||'FILE')+' Copy path';copyPath.title='Copy full project path';copyPath.onclick=()=>copyFullPath(row.path,copyPath).catch(app.showError);actionsNode.append(copyPath);
    }
    const textVariant=rows.find(row=>String(row.format)==='TXT');
    if(textVariant){const open=document.createElement('button');open.type='button';open.textContent='Open TXT';open.onclick=()=>openProjectFile(textVariant.path);actionsNode.append(open);appendSendArtifactToAgent(actionsNode,textVariant.path);}
    line.append(formatNode,pathNode,actionsNode);host.append(line);
  }

  function appendProtocolArtifactGroups(host,artifacts){
    const groups=groupProtocolArtifacts(artifacts);
    host.replaceChildren();
    for(const group of groups){
      const row=document.createElement('div');row.className='task-patch-artifact';
      const head=document.createElement('div');head.className='task-patch-artifact-head';
      const label=document.createElement('span');label.className='task-patch-artifact-label';
      const baseLabel=artifactFamilyLabels[group.family]||group.family||'Artifact';
      label.textContent=group.item?baseLabel+' · '+group.item:baseLabel;head.append(label);
      if(group.primary){const badge=document.createElement('span');badge.className='task-patch-artifact-primary';badge.textContent='PRIMARY';head.append(badge);}
      const variants=document.createElement('div');variants.className='task-patch-artifact-variants';
      appendArtifactVariantGroup(variants,group.variants);
      row.append(head,variants);host.append(row);
    }
    return groups.length;
  }

  function renderArtifacts(artifacts){
    const common=(Array.isArray(artifacts)?artifacts:[]).filter(a=>a?.artifact_kind!=='patch_changes_json');
    artifactBox.hidden=appendProtocolArtifactGroups(artifactList,common)===0;
    if(runningMode)loadPatchChangedFiles(artifacts);
  }

  function queuePromptItemIdentity(item){
    return String(item?.kind||'').toUpperCase()+'\u0000'+String(item?.name||'');
  }

  function captureQueueInteractionState(){
    if(!activeQueuePrompt)return null;
    const promptRows=new Map((Array.isArray(activeQueuePrompt.items)?activeQueuePrompt.items:[]).map(item=>[Number(item?.index),item]));
    const choices=new Map();
    for(const row of promptItems.querySelectorAll('.task-patch-prompt-item[data-patch-prompt-index]')){
      const input=row.querySelector('input[type="checkbox"][data-patch-index]');
      if(!input)continue;
      const item=promptRows.get(Number(input.dataset.patchIndex));
      if(!item)continue;
      const priority=row.querySelector('select[data-patch-priority-index]');
      choices.set(queuePromptItemIdentity(item),{checked:Boolean(input.checked),priority:String(priority?.value||'')});
    }
    let focus=null;
    const active=document.activeElement;
    const focusRow=active?.closest?.('.task-patch-prompt-item[data-patch-prompt-index]');
    if(focusRow){
      const item=promptRows.get(Number(focusRow.dataset.patchPromptIndex));
      if(item){
        focus={
          key:queuePromptItemIdentity(item),
          control:active?.matches?.('select[data-patch-priority-index]')?'priority':(active?.matches?.('input[type="checkbox"][data-patch-index]')?'checkbox':'row')
        };
      }
    }
    return {choices,promptScrollTop:promptItems.scrollTop,summaryScrollTop:summaryList.scrollTop,focus};
  }

  function restoreQueueInteractionState(state,prompt){
    if(!state||!(state.choices instanceof Map))return;
    const promptRows=new Map((Array.isArray(prompt?.items)?prompt.items:[]).map(item=>[Number(item?.index),item]));
    let focusTarget=null;
    for(const row of promptItems.querySelectorAll('.task-patch-prompt-item[data-patch-prompt-index]')){
      const index=Number(row.dataset.patchPromptIndex);
      const item=promptRows.get(index);
      if(!item)continue;
      const key=queuePromptItemIdentity(item);
      const saved=state.choices.get(key);
      const input=row.querySelector('input[type="checkbox"][data-patch-index]');
      const priority=row.querySelector('select[data-patch-priority-index]');
      if(saved&&input&&!input.disabled){
        input.checked=Boolean(saved.checked);
        if(priority&&!priority.disabled)priority.value=input.checked?String(saved.priority||''):'';
      }
      if(state.focus?.key===key){
        focusTarget=state.focus.control==='priority'?priority:(state.focus.control==='checkbox'?input:row);
      }
    }
    applyQueuePromptSearch();
    promptItems.scrollTop=Number(state.promptScrollTop)||0;
    summaryList.scrollTop=Number(state.summaryScrollTop)||0;
    if(focusTarget?.focus)focusTarget.focus({preventScroll:true});
  }

  function clearPrompt(){
    activeQueuePrompt=null;
    activeQueuePromptSessionId='';
    summary.classList.remove('prompt-active');
    promptBox.hidden=true;
    promptTitle.textContent='';
    promptNote.textContent='';
    promptTools.replaceChildren();
    promptItems.replaceChildren();
    promptButtons.replaceChildren();
    delete promptTools.dataset.patchToolsSignature;
    delete promptButtons.dataset.patchButtonsSignature;
    renderQueueRows();
  }

  function selectedPromptIndexes(){
    return [...promptItems.querySelectorAll('input[type="checkbox"]:checked')]
      .filter(input=>!input.closest('.task-patch-prompt-item')?.hidden)
      .map(input=>Number(input.dataset.patchIndex))
      .filter(index=>Number.isInteger(index)&&index>0);
  }

  function patchPriorityCapability(prompt){
    const raw=prompt?.constraints?.patch_priority;
    if(!raw||typeof raw!=='object'||String(raw.response_field||'')!=='priorities')return null;
    const min=Number(raw.min),max=Number(raw.max);
    if(!Number.isInteger(min)||!Number.isInteger(max)||min<0||max>9||min>max)return null;
    return {min,max};
  }

  function promptInputByIndex(index){
    return promptItems.querySelector(`input[type="checkbox"][data-patch-index="${index}"]`);
  }

  function clearPromptPriority(index){
    const select=promptItems.querySelector(`select[data-patch-priority-index="${index}"]`);
    if(select)select.value='';
  }

  function selectedPromptPriorities(){
    const rows=[];
    for(const select of promptItems.querySelectorAll('select[data-patch-priority-index]')){
      if(select.value==='')continue;
      const index=Number(select.dataset.patchPriorityIndex);
      const priority=Number(select.value);
      const input=promptInputByIndex(index);
      if(input?.checked&&!input.closest('.task-patch-prompt-item')?.hidden&&Number.isInteger(index)&&index>0&&Number.isInteger(priority)&&priority>=0&&priority<=9){
        rows.push({index,priority});
      }
    }
    return rows;
  }

  function parallelCollectCapability(prompt){
    const raw=prompt?.constraints?.parallel_collect_processes;
    if(!raw||typeof raw!=='object'||String(raw.strategy||'')!=='independent_processes')return null;
    const max=Number(raw.max);
    if(!Number.isInteger(max)||max<2||max>16)return null;
    return {max};
  }

  function selectedPromptInputs(){
    return [...promptItems.querySelectorAll('input[type="checkbox"]:checked')].filter(input=>!input.disabled&&!input.closest('.task-patch-prompt-item')?.hidden);
  }

  function selectedPromptKinds(){return selectedPromptInputs().map(input=>String(input.dataset.patchKind||'').toUpperCase());}

  function selectAllPromptCollects(prompt){
    const capability=parallelCollectCapability(prompt);
    if(!capability)return;
    let selected=0;
    const limit=queueKindBlocked('COLLECT')?0:Math.max(0,capability.max-activeRunningRunCount());
    for(const input of promptItems.querySelectorAll('input[type="checkbox"]')){
      const kind=String(input.dataset.patchKind||'').toUpperCase();
      const hidden=Boolean(input.closest('.task-patch-prompt-item')?.hidden);
      input.checked=!hidden&&!input.disabled&&kind==='COLLECT'&&selected<limit;
      if(input.checked)selected+=1;
      clearPromptPriority(Number(input.dataset.patchIndex));
    }
    for(const select of promptItems.querySelectorAll('select[data-patch-priority-index]'))select.value='';
    promptNote.textContent='Selected '+selected+' COLLECT request(s). They will run as independent parallel processes.'+(limit===0?' No parallel slot is currently available.':(selected===limit?' '+limit+' available slot(s) selected.':''));
  }

  function selectAllPromptPatches(prompt){
    for(const input of promptItems.querySelectorAll('input[type="checkbox"]')){
      const kind=String(input.dataset.patchKind||'').toUpperCase();
      const hidden=Boolean(input.closest('.task-patch-prompt-item')?.hidden);
      input.checked=!hidden&&!input.disabled&&!queueKindBlocked('PATCH')&&kind==='PATCH';
      clearPromptPriority(Number(input.dataset.patchIndex));
    }
    promptNote.textContent=queueSearchQuery
      ? 'All visible PATCH items selected. Priorities cleared.'
      : 'All PATCH items selected in queue order. Priorities cleared.';
  }

  function clearPromptSelection(){
    for(const input of promptItems.querySelectorAll('input[type="checkbox"]')){
      input.checked=false;
      clearPromptPriority(Number(input.dataset.patchIndex));
    }
    promptNote.textContent='Selection cleared.';
  }

  function applyPromptConstraints(changed,prompt){
    if(!changed)return;
    const changedIndex=Number(changed.dataset.patchIndex);
    if(!changed.checked){clearPromptPriority(changedIndex);return;}
    if(queueKindBlocked(changed.dataset.patchKind)){
      changed.checked=false;
      clearPromptPriority(changedIndex);
      promptNote.textContent='Finish all active '+[...activeExecutionKinds()].join('/')+' runs before selecting the other type.';
      return;
    }
    const constraints=prompt?.constraints&&typeof prompt.constraints==='object'?prompt.constraints:{};
    if(constraints.collect_exclusive!==true)return;
    const changedKind=String(changed.dataset.patchKind||'').toUpperCase();
    const parallel=parallelCollectCapability(prompt);
    if(parallel){
      if(changedKind==='COLLECT'){
        for(const input of promptItems.querySelectorAll('input[type="checkbox"]')){
          if(input===changed||!input.checked)continue;
          if(String(input.dataset.patchKind||'').toUpperCase()==='PATCH'){input.checked=false;clearPromptPriority(Number(input.dataset.patchIndex));}
        }
        const selectedCollects=selectedPromptInputs().filter(input=>String(input.dataset.patchKind||'').toUpperCase()==='COLLECT');
        if(selectedCollects.length>parallel.max){
          changed.checked=false;
          promptNote.textContent='Parallel COLLECT limit is '+parallel.max+' independent requests.';
          return;
        }
        for(const select of promptItems.querySelectorAll('select[data-patch-priority-index]'))select.value='';
        promptNote.textContent=selectedCollects.length>1?selectedCollects.length+' COLLECT requests selected for parallel execution.':'COLLECT runs independently; select more COLLECT requests to run them in parallel.';
        return;
      }
      if(changedKind==='PATCH'){
        for(const input of promptItems.querySelectorAll('input[type="checkbox"]')){
          if(input!==changed&&input.checked&&String(input.dataset.patchKind||'').toUpperCase()==='COLLECT')input.checked=false;
        }
        return;
      }
    }
    for(const input of promptItems.querySelectorAll('input[type="checkbox"]')){
      if(input===changed||!input.checked)continue;
      const kind=String(input.dataset.patchKind||'').toUpperCase();
      if(changedKind==='COLLECT'||kind==='COLLECT'){input.checked=false;clearPromptPriority(Number(input.dataset.patchIndex));}
    }
    if(changedKind==='COLLECT')for(const select of promptItems.querySelectorAll('select[data-patch-priority-index]'))select.value='';
  }

  function activeRunningEntries(){
    return [...parallelCollectRuns.entries()].filter(([_key,run])=>run&&run.active!==false&&!run.error);
  }

  function activeRunningRuns(){return activeRunningEntries().map(([_key,run])=>run);}

  function activeRunningRunCount(){return activeRunningEntries().length;}

  // The execution kind belongs to every live worker, not only the currently
  // displayed foreground panel. Completed workers do not lock the queue.
  function activeExecutionKinds(){
    const kinds=new Set();
    if(runningMode&&!runningFinished)
      for(const kind of foregroundRunKinds())if(kind==='PATCH'||kind==='COLLECT')kinds.add(kind);
    for(const run of activeRunningRuns())
      for(const kind of (Array.isArray(run.kinds)?run.kinds:[])){
        const normalized=patchItemKind(kind);
        if(normalized==='PATCH'||normalized==='COLLECT')kinds.add(normalized);
      }
    return kinds;
  }
  function queueKindBlocked(kind){
    const active=activeExecutionKinds();
    // If an older version already started opposite kinds concurrently, do
    // not admit anything else until the unsafe overlap has ended.
    return active.size>1||(active.size>0&&!active.has(patchItemKind(kind)));
  }

  function sessionMetadataRunning(meta){
    return String(meta?.status||'').toLowerCase()==='running';
  }

  function protocolRunFinished(state){
    return state?.last_event?.type==='run_finished';
  }

  function activeRunningNames(){
    const names=new Set();
    for(const run of activeRunningRuns()){
      for(const name of (Array.isArray(run.names)?run.names:[run.name])){
        const value=String(name||'').trim();
        if(value)names.add(value);
      }
    }
    return names;
  }

  function foregroundDescriptorFromPrompt(prompt,indexes){
    const selected=new Set(Array.isArray(indexes)?indexes.map(Number):[]);
    const rows=(Array.isArray(prompt?.items)?prompt.items:[]).filter(item=>selected.has(Number(item?.index)));
    return {
      names:rows.map(item=>String(item?.name||'')).filter(Boolean),
      kinds:rows.map(item=>String(item?.kind||'').toUpperCase()).filter(Boolean),
    };
  }

  async function rememberForegroundRun(sessionId){
    sessionId=String(sessionId||'');
    if(!sessionId)return null;
    const state=foregroundProtocolState&&typeof foregroundProtocolState==='object'?foregroundProtocolState:null;
    const key='session:'+sessionId;
    let meta=null;
    try{meta=await app.jsonFetch('/api/sessions/'+encodeURIComponent(sessionId));}
    catch(error){
      if(runningFinished||protocolRunFinished(state)){parallelCollectRuns.delete(key);return null;}
      console.warn('Active run metadata unavailable while returning to Queue:',error);
    }
    if((meta&&!sessionMetadataRunning(meta))||runningFinished||protocolRunFinished(state)){
      parallelCollectRuns.delete(key);
      return null;
    }
    const stateItems=Array.isArray(state?.items)?state.items:[];
    const names=(Array.isArray(foregroundRunDescriptor?.names)&&foregroundRunDescriptor.names.length
      ? foregroundRunDescriptor.names
      : stateItems.map(item=>String(item?.name||'')).filter(Boolean));
    const kinds=(Array.isArray(foregroundRunDescriptor?.kinds)&&foregroundRunDescriptor.kinds.length
      ? foregroundRunDescriptor.kinds
      : stateItems.map(item=>String(item?.kind||'').toUpperCase()).filter(Boolean));
    const label=names.length===1?names[0]:(names.length?((kinds[0]||'PATCH')+' batch · '+names.length+' items'):'Patch Tool run');
    const existing=parallelCollectRuns.get(key);
    const eventCount=Number(state?.event_count||0);
    const run={
      ...(existing||{}),
      active:true,
      name:label,
      names,
      kinds,
      sessionId,
      error:String(existing?.error||''),
      metadata:meta||existing?.metadata||null,
      state:state||existing?.state||null,
      startedAt:Number(existing?.startedAt||runningStartedAtMs||Date.now()),
      lastEventCount:Number.isFinite(eventCount)?eventCount:Number(existing?.lastEventCount??-1),
      lastEventAt:Number(existing?.lastEventAt||runningLastEventAtMs||Date.now()),
    };
    parallelCollectRuns.set(key,run);
    return run;
  }

  async function openQueueWhileRunning(){
    if(activeSessionId&&runningMode)await rememberForegroundRun(activeSessionId);
    protocolPollGeneration+=1;
    activeSessionId='';
    runningMode=false;
    runningFinished=false;
    panel.classList.remove('running');
    runBox.hidden=true;
    artifactBox.hidden=true;
    terminalEvidence.hidden=false;
    foregroundRunDescriptor=null;
    foregroundProtocolState=null;
    await start('queue');
    renderParallelCollectRuns();
    if(parallelCollectRuns.size)void pollParallelCollectRuns();
  }

  async function refreshQueueFromSummary(){
    if(actionBusy||queueMutationBusy||parallelCollectBusy)return;
    if(activeSessionId)return refreshQueueSession(activeSessionId);
    return start('queue');
  }

  async function refreshQueueSession(sessionId){
    sessionId=String(sessionId||'');
    if(sessionId&&sessionId===activeSessionId){
      protocolPollGeneration+=1;
      try{await app.jsonFetch('/api/sessions/'+encodeURIComponent(sessionId)+'/stop',{method:'POST'});}catch{}
      activeSessionId='';
    }
    clearPrompt();
    await start('queue');
    renderParallelCollectRuns();
    if(parallelCollectRuns.size)void pollParallelCollectRuns();
  }

  async function refreshQueueSilently(){
    if(actionBusy||queueMutationBusy||parallelCollectBusy)return;
    if(activeSessionId)return refreshQueueSessionSilently(activeSessionId);
    queueSilentRefreshPending=Boolean(activeQueuePrompt);
    refreshActionDisabledState();
    try{return await start('queue');}
    catch(error){
      queueSilentRefreshPending=false;
      refreshActionDisabledState();
      throw error;
    }
  }

  async function refreshQueueSessionSilently(sessionId){
    sessionId=String(sessionId||'');
    queueSilentRefreshPending=true;
    refreshActionDisabledState();
    try{
      if(sessionId&&sessionId===activeSessionId){
        protocolPollGeneration+=1;
        try{await app.jsonFetch('/api/sessions/'+encodeURIComponent(sessionId)+'/stop',{method:'POST'});}catch{}
        activeSessionId='';
      }
      await start('queue');
      renderParallelCollectRuns();
      if(parallelCollectRuns.size)void pollParallelCollectRuns();
    }catch(error){
      // Keep the existing Queue controls and selection visible when the
      // replacement Python session fails. The prompt-ownership gate below
      // independently refuses execution against a stale session, so
      // clearing the DOM here would only lose user selection/focus.
      queueSilentRefreshPending=false;
      queuePromptLoadPending=false;
      refreshActionDisabledState();
      throw error;
    }
  }

  summaryRefresh.onclick=()=>refreshQueueFromSummary().catch(app.showError);

  async function removeRunFromActive(key,run,sourceButton){
    if(sourceButton)sourceButton.disabled=true;
    try{
      if(run?.sessionId){
        const meta=await app.jsonFetch('/api/sessions/'+encodeURIComponent(run.sessionId));
        run.metadata=meta;
        if(sessionMetadataRunning(meta)){
          throw new Error('This session is still running. It cannot be removed from Active runs yet.');
        }
      }
      if(run?.sessionId)dismissedNativeRuns.add(String(run.sessionId));
      parallelCollectRuns.delete(key);
      renderParallelCollectRuns();
      refreshActionDisabledState();
      return true;
    }finally{
      if(sourceButton?.isConnected)sourceButton.disabled=false;
    }
  }

  function resetParallelCollectRuns(){
    parallelCollectPollGeneration+=1;
    parallelCollectBusy=false;
    parallelCollectRuns.clear();
    parallelCollectList.replaceChildren();
    parallelCollectBox.hidden=true;
  }

  function nativeRunDiscoveryVisible(){
    return !lifecycleSuspended&&patchUIMode()==='native'&&panel.classList.contains('visible')&&document.visibilityState!=='hidden';
  }
  function cancelNativeRunDiscovery(){
    nativeRunDiscoveryGeneration++;
    if(nativeRunDiscoveryTimer){clearTimeout(nativeRunDiscoveryTimer);nativeRunDiscoveryTimer=0;}
  }
  function scheduleNativeRunDiscovery(delay=1500){
    if(nativeRunDiscoveryTimer){clearTimeout(nativeRunDiscoveryTimer);nativeRunDiscoveryTimer=0;}
    if(!nativeRunDiscoveryVisible())return;
    nativeRunDiscoveryTimer=setTimeout(()=>{
      nativeRunDiscoveryTimer=0;void refreshNativeRunDiscovery();
    },delay);
  }
  function nativeRunOrigin(meta,state){
    if(String(meta?.label||'').endsWith(' · AI Agent'))return 'ai-agent';
    const ids=[state?.progress?.run_id,...(Array.isArray(state?.items)?state.items.map(item=>item?.run_id):[])];
    return ids.some(id=>/^agent_collect_[a-f0-9]{24}$/.test(String(id||'')))?'ai-agent':'native';
  }
  function nativeRunEvidence(state){
    const items=Array.isArray(state?.items)?state.items:[];
    const rows=items.filter(row=>['PATCH','COLLECT'].includes(patchItemKind(row?.kind))&&
      ['RUNNING','PASS','SUCCESS','DONE','FAIL','FAILED','INCOMPLETE','PREFLIGHT_FAIL','CANCELLED','CANCELED','STOPPED','SKIPPED'].includes(patchItemKind(row?.status)));
    const progress=state?.progress;
    const kind=patchItemKind(progress?.item_kind||progress?.scope);
    const names=rows.map(row=>String(row.name||'')).filter(Boolean);
    const kinds=rows.map(row=>patchItemKind(row.kind));
    if(['PATCH','COLLECT'].includes(kind)&&progress?.item_name){
      names.push(String(progress.item_name));kinds.push(kind);
    }
    return {names:[...new Set(names)],kinds:[...new Set(kinds)]};
  }
  async function refreshNativeRunDiscovery(){
    if(nativeRunDiscoveryBusy||!nativeRunDiscoveryVisible())return;
    nativeRunDiscoveryBusy=true;
    const generation=nativeRunDiscoveryGeneration;
    const current=()=>generation===nativeRunDiscoveryGeneration&&nativeRunDiscoveryVisible();
    try{
      const response=await app.jsonFetch('/api/sessions');
      if(!current())return;
      if(!Array.isArray(response?.sessions))throw new Error('Invalid native session list');
      const workspace=String(app.taskData?.workspace||'').replace(/[\\/]+$/,'');
      const eligible=response.sessions.filter(meta=>{
        const id=String(meta?.id||'');
        return workspace&&id&&id!==String(activeSessionId||'')&&!dismissedNativeRuns.has(id)&&Number(meta.task_id)===-1&&
          String(meta.cwd||'').replace(/[\\/]+$/,'')===workspace&&String(meta.label||'').startsWith('Patch Tool');
      });
      // Discovery is a live-session view, not a second History browser.
      // Completed Agent/native sessions already publish their durable results
      // through the native History path. Do not fetch or re-add them on reload.
      const candidates=eligible.filter(sessionMetadataRunning);
      const liveIds=new Set(candidates.map(meta=>String(meta.id)));
      for(const [key,run] of parallelCollectRuns.entries()){
        if(run.discovered&&!liveIds.has(String(run.sessionId)))parallelCollectRuns.delete(key);
      }
      const seen=new Set();
      for(const meta of candidates){
        const id=String(meta.id),key='session:'+id;
        if(seen.has(id))continue;seen.add(id);
        const existing=parallelCollectRuns.get(key);
        if(existing&&!existing.discovered)continue;
        let state;
        try{state=await app.jsonFetch('/api/sessions/'+encodeURIComponent(id)+'/protocol');}
        catch(error){
          if(!current())return;
          if(existing){existing.protocolError='Protocol state unavailable: '+String(error?.message||error);existing.metadata=meta;existing.active=sessionMetadataRunning(meta);}
          continue;
        }
        if(!current())return;
        if(id===String(activeSessionId||'')||dismissedNativeRuns.has(id))continue;
        if(parallelCollectRuns.has(key)&&!parallelCollectRuns.get(key).discovered)continue;
        // A terminal protocol event can arrive before the session metadata
        // reflects exit. Do not display it as active during that interval.
        if(protocolRunFinished(state)){
          parallelCollectRuns.delete(key);
          continue;
        }
        const origin=nativeRunOrigin(meta,state);
        const evidence=nativeRunEvidence(state);
        const direct=String(meta.label).startsWith('Patch Tool · COLLECT ·');
        // Ignore idle queue, plan and history prompts, not actual executions.
        if(!evidence.kinds.length&&!direct&&!existing)continue;
        const names=evidence.names.length?evidence.names:(existing?.names||[String(meta.label).replace(/^Patch Tool · COLLECT · /,'').replace(/ · AI Agent$/,'')]);
        const kinds=evidence.kinds.length?evidence.kinds:(existing?.kinds||(direct?['COLLECT']:[]));
        const startedAt=Number(existing?.startedAt||Date.parse(meta.started_at)||Date.now());
        const eventCount=Number(state?.event_count||0);
        const active=sessionMetadataRunning(meta)&&!protocolRunFinished(state);
        parallelCollectRuns.set(key,{...(existing||{}),discovered:true,origin,active,
          name:names.length===1?names[0]:((kinds[0]||'Native')+' batch · '+names.length+' items'),
          names,kinds,sessionId:id,metadata:meta,state,startedAt,
          completedAt:active?0:(existing?.completedAt||Date.parse(meta.ended_at)||Date.now()),
          lastEventCount:eventCount,lastEventAt:existing&&existing.lastEventCount===eventCount?existing.lastEventAt:Date.now(),protocolError:''});
      }
      // Explicitly launched workers retain their in-page results; discovery
      // must never retain a completed session in Active Runs.
      renderParallelCollectRuns();refreshActionDisabledState();
    }catch(error){console.warn('Native run discovery unavailable:',error);}
    finally{nativeRunDiscoveryBusy=false;scheduleNativeRunDiscovery();}
  }

  function parallelRunStatus(run){
    if(run.error)return 'LAUNCH FAILED';
    const items=Array.isArray(run.state?.items)?run.state.items:[];
    const item=items.find(row=>String(row?.status||'').toUpperCase()==='RUNNING')||items.find(row=>['FAIL','FAILED','INCOMPLETE'].includes(String(row?.status||'').toUpperCase()))||items[items.length-1]||null;
    const status=String(item?.status||run.state?.progress?.status||'').toUpperCase();
    if(run.active===false&&(!status||['RUNNING','STARTING','QUEUED'].includes(status))){
      return String(run.metadata?.status||'').toLowerCase()==='stopped'?'STOPPED':'RESULT UNKNOWN';
    }
    if(status)return status;
    return run.sessionId?'RUNNING':'STARTING';
  }

  function renderParallelCollectRuns(){
    parallelCollectList.replaceChildren();
    const entries=[...parallelCollectRuns.entries()]
      .filter(([_key,run])=>Boolean(run)&&(!run.discovered||run.active!==false))
      .sort((a,b)=>Number(b[1]?.startedAt||0)-Number(a[1]?.startedAt||0));
    parallelCollectTitle.textContent=runningMode?'Other runs':'Run results and active runs';
    for(const [key,run] of entries){
      const card=document.createElement('div');card.className='task-patch-parallel-run';
      const head=document.createElement('div');head.className='task-patch-parallel-run-head';
      const name=document.createElement('span');name.className='task-patch-parallel-run-name';name.textContent=run.name;
      const statusValue=parallelRunStatus(run);
      if(run.origin==='ai-agent'){
        card.classList.add('ai-agent');
        const origin=document.createElement('span');origin.className='task-patch-parallel-run-origin';origin.textContent='AI Agent';
        head.append(origin);
      }
      card.dataset.outcome=['PASS','SUCCESS','DONE','COMPLETED'].includes(statusValue)?'pass':
        ['FAIL','FAILED','INCOMPLETE','PREFLIGHT_FAIL','LAUNCH FAILED'].includes(statusValue)?'fail':
        ['RESULT UNKNOWN','STOPPED','CANCELLED','CANCELED'].includes(statusValue)?'unknown':'running';
      const status=document.createElement('span');status.className='task-patch-parallel-run-status';status.textContent=statusValue;
      head.append(name,status);card.append(head);
      const now=Date.now();
      const progress=run.state?.progress&&typeof run.state.progress==='object'?run.state.progress:null;
      const elapsedValue=Number(progress?.elapsed_seconds);
      const elapsed=Number.isFinite(elapsedValue)?elapsedValue:Math.max(0,(now-run.startedAt)/1000);
      const age=Math.max(0,(now-run.lastEventAt)/1000);
      const parts=[elapsed.toFixed(1)+'s'];
      if(progress?.phase)parts.push('phase '+String(progress.phase));
      if(Number.isFinite(Number(progress?.output_lines)))parts.push(Number(progress.output_lines)+' lines');
      parts.push('events '+Math.max(0,Number(run.state?.event_count||0)));
      if(run.active===false)parts.push('finished');
      if(run.protocolError)parts.push('protocol warning');
      parts.push(age>=5?'no new event '+Math.floor(age)+'s':'activity '+age.toFixed(1)+'s ago');
      if(run.error)parts.push('launch error: '+run.error);
      const failure=(Array.isArray(run.state?.items)?run.state.items:[]).find(item=>['FAIL','FAILED','INCOMPLETE'].includes(String(item?.status||'').toUpperCase()));
      if(failure?.failure_reason)parts.push(String(failure.failure_reason));
      const meta=document.createElement('div');meta.className='task-patch-parallel-run-meta';meta.classList.toggle('stale',run.active!==false&&(age>=10||Boolean(run.protocolError)));meta.textContent=parts.join(' · ');card.append(meta);
      const actionsNode=document.createElement('div');actionsNode.className='task-patch-parallel-run-actions';
      if(run.sessionId){
        const terminal=document.createElement('button');terminal.type='button';terminal.textContent='Terminal evidence';terminal.onclick=()=>openTerminalEvidenceForSession(run.sessionId).catch(app.showError);actionsNode.append(terminal);
        const remove=document.createElement('button');remove.type='button';remove.textContent='Remove from Active';remove.title='Remove only after TaskDeck confirms this session is no longer running';remove.onclick=()=>removeRunFromActive(key,run,remove).catch(app.showError);actionsNode.append(remove);
      }
      if(actionsNode.childNodes.length)card.append(actionsNode);
      const artifacts=document.createElement('div');artifacts.className='task-patch-parallel-artifacts';
      if(appendProtocolArtifactGroups(artifacts,run.state?.artifacts)>0)card.append(artifacts);
      parallelCollectList.append(card);
    }
    parallelCollectBox.hidden=entries.length===0;
    if(entries.length&&runningMode){
      runningBack.hidden=false;
    }
  }

  async function pollParallelCollectRuns(){
    if(!parallelCollectRuns.size)return;
    const generation=++parallelCollectPollGeneration;
    while(generation===parallelCollectPollGeneration&&!lifecycleSuspended){
      let pending=0;
      for(const [key,run] of [...parallelCollectRuns.entries()]){
        if(run.discovered)continue; // discovery owns these native sessions
        if(run.error){run.active=false;continue;}
        if(!run.sessionId){parallelCollectRuns.delete(key);continue;}
        let meta;
        try{
          meta=await app.jsonFetch('/api/sessions/'+encodeURIComponent(run.sessionId));
          run.metadata=meta;
          run.metadataError='';
        }catch(error){
          run.metadataError=String(error?.message||error);
          console.warn('Active run metadata unavailable:',error);
          pending+=1;
          continue;
        }
        // Capture final item_finished/artifact events BEFORE marking a worker
        // finished. Never erase the only in-page result on process exit.
        try{
          const state=await app.jsonFetch('/api/sessions/'+encodeURIComponent(run.sessionId)+'/protocol');
          const eventCount=Number(state?.event_count||0);
          if(eventCount!==run.lastEventCount){run.lastEventCount=eventCount;run.lastEventAt=Date.now();}
          run.state=state;
          run.protocolError='';
        }catch(error){
          run.protocolError='Protocol state unavailable: '+String(error?.message||error);
        }
        if(!sessionMetadataRunning(meta)){
          run.active=false;
          run.completedAt=run.completedAt||Date.now();
          continue;
        }
        run.active=true;
        pending+=1;
      }
      renderParallelCollectRuns();
      refreshActionDisabledState();
      if(!pending||activeRunningRunCount()===0)return;
      await new Promise(resolve=>setTimeout(resolve,1000));
    }
  }

  async function launchParallelCollect(sessionId,prompt,indexes){
    const capability=parallelCollectCapability(prompt);
    if(!capability||indexes.length<1||indexes.length>capability.max)throw new Error('Independent COLLECT worker selection is outside the advertised capability');
    if(queueKindBlocked('COLLECT'))throw new Error('PATCH is still running; COLLECT cannot run at the same time.');
    const availableSlots=Math.max(0,capability.max-activeRunningRunCount());
    if(indexes.length>availableSlots)throw new Error('Parallel COLLECT limit reached: '+activeRunningRunCount()+' active, '+availableSlots+' slot(s) available.');
    parallelCollectBusy=true;refreshActionDisabledState();
    try{
      const response=await app.jsonFetch('/api/sessions/'+encodeURIComponent(sessionId)+'/parallel-collect',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({prompt_id:String(prompt?.prompt_id||''),indexes})});
      clearPrompt();activeSessionId='';foregroundRunDescriptor=null;foregroundProtocolState=null;
      // Parallel workers have no single foreground PTY, but keep the native
      // Running header and Add more path visible while their dashboard updates.
      runningMode=false;runningFinished=false;panel.classList.add('running');
      runningTitle.textContent='Parallel COLLECT runs';
      runningMeta.textContent='Each worker has its own status and result below. You can add more COLLECT requests.';
      runningBack.textContent='Back to Queue / Add more';
      runningBack.hidden=false;
      runBox.hidden=true;parallelCollectBusy=false;
      for(const row of (Array.isArray(response?.runs)?response.runs:[])){
        const sessionId=String(row?.session?.id||'');
        const name=String(row?.name||'COLLECT');
        const key=sessionId?('session:'+sessionId):('launch-failed:'+Date.now()+':'+String(row?.index||parallelCollectRuns.size+1));
        const launchError=String(row?.error||'');
        if(launchError){
          parallelCollectRuns.set(key,{active:false,index:Number(row?.index)||0,name,names:[name],kinds:['COLLECT'],sessionId:'',error:launchError,startedAt:Date.now(),lastEventAt:Date.now()});
          console.warn('Parallel COLLECT launch failed:',name,launchError);
          continue;
        }
        parallelCollectRuns.set(key,{active:true,index:Number(row?.index)||0,name,names:[name],kinds:['COLLECT'],sessionId,error:'',metadata:row?.session||null,state:null,startedAt:Date.now(),lastEventCount:-1,lastEventAt:Date.now(),protocolError:''});
      }
      if(activeRunningRunCount()===0){
        renderParallelCollectRuns();
        throw new Error('No COLLECT worker could be started. Each failure is retained in Run results.');
      }
      renderParallelCollectRuns();void pollParallelCollectRuns();
      return response;
    }catch(error){parallelCollectBusy=false;refreshActionDisabledState();throw error;}
  }

  async function submitPromptResponse(sessionId,prompt,action){
    if(!queuePromptSessionReady(sessionId,prompt))return null;
    const payload={prompt_id:String(prompt?.prompt_id||''),action};
    let selectedDescriptor=null;
    if(action==='select'){
      payload.indexes=selectedPromptIndexes();
      selectedDescriptor=foregroundDescriptorFromPrompt(prompt,payload.indexes);
      if(selectedDescriptor.kinds.some(kind=>queueKindBlocked(kind))){
        throw new Error('PATCH and COLLECT cannot be executed simultaneously; an opposite kind is running.');
      }
      if(new Set(selectedDescriptor.kinds).size>1){
        throw new Error('Choose only PATCH or only COLLECT in one execution.');
      }
      const priorities=selectedPromptPriorities();
      if(priorities.length)payload.priorities=priorities;
    }
    for(const button of promptButtons.querySelectorAll('button'))button.disabled=true;
    try{
      await app.jsonFetch(`/api/sessions/${encodeURIComponent(sessionId)}/prompt-response`,{
        method:'POST',
        headers:{'Content-Type':'application/json'},
        body:JSON.stringify(payload),
      });
      clearPrompt();
      summaryStatus.textContent=action==='cancel'?'Cancelled':'Selection submitted';
      if(action==='select'){foregroundRunDescriptor=selectedDescriptor;foregroundProtocolState=null;enterRunningView();}
      void pollProtocol(sessionId,false,true);
    }catch(error){
      for(const button of promptButtons.querySelectorAll('button'))button.disabled=false;
      throw error;
    }
  }


  // Rebind even when the DOM buttons are intentionally reused across refreshes.
  // Their old closures must never submit against a stopped Python session.
  function bindQueuePromptButtonHandlers(sessionId){
    const select=promptButtons.querySelector('[data-patch-prompt-action="select"]');
    if(select)select.onclick=()=>{
      if(!queuePromptSessionReady(sessionId,activeQueuePrompt)){
        promptNote.textContent='Queue is refreshing. Please retry when the actions are available.';
        return;
      }
      const indexes=selectedPromptIndexes();
      if(!indexes.length){
        promptNote.textContent='Select at least one item, or Cancel.';
        return;
      }
      const kinds=selectedPromptKinds();
      if(new Set(kinds).size!==1||kinds.some(kind=>queueKindBlocked(kind))){
        promptNote.textContent='PATCH and COLLECT cannot run at the same time. Select only the active work type.';
        return;
      }
      const parallel=parallelCollectCapability(activeQueuePrompt);
      if(parallel&&kinds.every(kind=>kind==='COLLECT')&&(indexes.length>1||activeRunningRunCount()>0)){
        launchParallelCollect(sessionId,activeQueuePrompt,indexes).catch(app.showError);
        return;
      }
      submitPromptResponse(sessionId,activeQueuePrompt,'select').catch(app.showError);
    };
    const cancel=promptButtons.querySelector('[data-patch-prompt-action="cancel"]');
    if(cancel)cancel.onclick=()=>{
      if(!queuePromptSessionReady(sessionId,activeQueuePrompt))return;
      submitPromptResponse(sessionId,activeQueuePrompt,'cancel').catch(app.showError);
    };
  }

  function renderQueuePrompt(sessionId,prompt){
    if(prompt?.type!=='prompt'||prompt?.prompt_kind!=='queue_selection'||!prompt?.prompt_id)return false;
    const incremental=queueSilentRefreshPending&&activeQueuePrompt&&activeSessionId===sessionId;
    const preservedInteraction=incremental?captureQueueInteractionState():null;
    const items=Array.isArray(prompt.items)?prompt.items:[];
    const runnableItems=items.filter(item=>['PATCH','COLLECT'].includes(String(item?.kind||'').toUpperCase())&&item?.selectable!==false);
    const initial=new Set(Array.isArray(prompt.initial_selected)?prompt.initial_selected.map(Number):[]);
    const actionsAllowed=new Set(Array.isArray(prompt.actions)?prompt.actions.map(String):[]);
    if(!incremental)clearPrompt();
    activeQueuePrompt=prompt;
    activeQueuePromptSessionId=sessionId;
    queuePromptLoadPending=false;

    // SKIPPED entries stay inside the Python-owned prompt only as hidden
    // mutation identities for safe Delete. They are rendered once in the
    // Queue warning list, never duplicated in the runnable work selector.
    if(!runnableItems.length){
      // A prior prompt may have buttons with a matching capabilities signature.
      // Empty queues must invalidate them so the next nonempty queue creates actions.
      promptTools.replaceChildren();
      promptItems.replaceChildren();
      promptButtons.replaceChildren();
      delete promptTools.dataset.patchToolsSignature;
      delete promptButtons.dataset.patchButtonsSignature;
      summary.classList.remove('prompt-active');
      promptBox.hidden=true;
      if(latestQueueSnapshot)renderQueueSnapshot(latestQueueSnapshot);else renderQueueRows();
      queueSilentRefreshPending=false;
      refreshActionDisabledState();
      return 'empty';
    }

    summary.classList.add('prompt-active');
    summaryTitle.textContent='Queue overview';
    promptBox.hidden=false;
    promptTitle.textContent=String(prompt.title||'Choose PATCH/COLLECT work');
    const priorityCapability=patchPriorityCapability(prompt);
    const parallelCollect=parallelCollectCapability(prompt);
    const addingWhileRuns=activeExecutionKinds().size>0;
    const activeKinds=activeExecutionKinds();
    const runningNames=activeRunningNames();
    promptNote.textContent=addingWhileRuns
      ? 'Active '+[...activeKinds].join('/')+' runs continue in the background. You may add more of the same type only; the other type is locked.'
      : (parallelCollect?'PATCH keeps normal priority rules. Multiple COLLECT requests may be selected and TaskDeck will run each in its own independent process.':(priorityCapability?'Select work and optionally assign PATCH priority 0–9. Python validates and orders the final selection.':'Select work here, or use the terminal tab. Python validates the final selection.'));
    // Keep the tools/buttons from the previous prompt on a silent refresh
    // when capabilities and running constraints did not change.
    const toolsSignature=patchRowStable([priorityCapability,parallelCollect,
      [...activeKinds].sort(),[...runningNames].sort(),[...actionsAllowed].sort(),
      Boolean(queueKindBlocked('PATCH')),Boolean(queueKindBlocked('COLLECT'))]);
    const keepTools=incremental&&promptTools.dataset.patchToolsSignature===toolsSignature;
    if(!keepTools)promptTools.replaceChildren();
    const selectAll=document.createElement('button');selectAll.type='button';selectAll.textContent='Select all PATCH';selectAll.dataset.patchLocked=queueKindBlocked('PATCH')?'1':'0';selectAll.disabled=queueKindBlocked('PATCH');
    selectAll.onclick=()=>selectAllPromptPatches(activeQueuePrompt);
    const clearAll=document.createElement('button');clearAll.type='button';clearAll.textContent='Clear selection';
    clearAll.onclick=clearPromptSelection;
    if(!keepTools)promptTools.append(selectAll);
    if(!keepTools&&parallelCollect&&runnableItems.some(item=>String(item?.kind||'').toUpperCase()==='COLLECT')){
      const selectCollect=document.createElement('button');selectCollect.type='button';selectCollect.textContent='Select all COLLECT (parallel)';selectCollect.onclick=()=>selectAllPromptCollects(activeQueuePrompt);promptTools.append(selectCollect);
    }
    if(!keepTools)promptTools.append(clearAll);
    promptTools.dataset.patchToolsSignature=toolsSignature;
    const desiredPromptRows=[];
    for(const item of runnableItems){
      const index=Number(item?.index);
      if(!Number.isInteger(index)||index<1)continue;
      const itemGroup=String(item?.group||'').toLowerCase();
      const itemName=String(item?.name||'');
      const itemKind=String(item?.kind||'').toUpperCase();
      const row=document.createElement('div');row.className='task-patch-prompt-item';row.dataset.patchPromptIndex=String(index);row.classList.toggle('failed',itemGroup==='failed');
      const duplicateRunning=runningNames.has(itemName);
      const addModePatch=queueKindBlocked(itemKind);
      const locked=duplicateRunning||addModePatch;
      const input=document.createElement('input');input.type='checkbox';input.dataset.patchIndex=String(index);input.dataset.patchKind=String(item?.kind||'');input.dataset.patchLocked=locked?'1':'0';
      input.id='task-patch-prompt-select-'+index;
      input.disabled=locked;
      input.checked=!locked&&initial.has(index);
      input.onchange=()=>applyPromptConstraints(input,activeQueuePrompt);
      const copy=document.createElement('label');copy.className='task-patch-prompt-copy';copy.htmlFor=input.id;
      const name=document.createElement('span');name.className='task-patch-prompt-name';
      name.textContent=`${index}. ${itemName}`;
      const detail=document.createElement('span');detail.className='task-patch-prompt-detail';
      detail.textContent=[itemGroup==='failed'?'FAILED':item?.group,item?.kind,item?.detail,duplicateRunning?'already running':(addModePatch?'locked while active run exists':'')].filter(Boolean).join(' · ');
      copy.append(name,detail);
      row.append(input,copy);
      if(priorityCapability&&itemKind==='PATCH'){
        const priorityWrap=document.createElement('label');priorityWrap.className='task-patch-prompt-priority';priorityWrap.textContent='Priority';
        const priority=document.createElement('select');priority.dataset.patchPriorityIndex=String(index);priority.dataset.patchLocked=locked?'1':'0';priority.disabled=locked;
        const none=document.createElement('option');none.value='';none.textContent='—';priority.append(none);
        for(let value=priorityCapability.min;value<=priorityCapability.max;value+=1){
          const option=document.createElement('option');option.value=String(value);option.textContent=String(value);priority.append(option);
        }
        priority.onchange=()=>{
          if(priority.value!==''){
            input.checked=true;
            applyPromptConstraints(input,activeQueuePrompt);
          }
        };
        priorityWrap.append(priority);
        row.append(priorityWrap);
      }
      if(queueActionAllowed('delete')){
        const remove=document.createElement('button');remove.type='button';remove.className='task-patch-prompt-delete';remove.textContent='Delete';remove.dataset.patchLocked=duplicateRunning?'1':'0';remove.disabled=duplicateRunning;
        remove.onclick=()=>submitQueueDelete(item,item).catch(app.showError);
        row.append(remove);
      }
      desiredPromptRows.push(patchRow(promptItems,
        queuePromptItemIdentity(item),
        patchRowStable([item,index,locked,priorityCapability,
          Boolean(queueActionAllowed('delete')),duplicateRunning]),
        row));
    }
    reconcilePatchRows(promptItems,desiredPromptRows);
    // Rebind preserved DOM controls to the newest Python prompt identity.
    // Item indices are included in row versions: a reordered item is rebuilt.
    for(const row of promptItems.children){
      const input=row.querySelector('input[data-patch-index]');
      if(input)input.onchange=()=>applyPromptConstraints(input,activeQueuePrompt);
      const priority=row.querySelector('select[data-patch-priority-index]');
      if(priority&&input)priority.onchange=()=>{
        if(priority.value!==''){
          input.checked=true;
          applyPromptConstraints(input,activeQueuePrompt);
        }
      };
    }
    const buttonsSignature=patchRowStable([Array.from(actionsAllowed).sort(),
      Boolean(parallelCollect),[...activeKinds].sort()]);
    const expectedButtons=Number(actionsAllowed.has('select'))+Number(actionsAllowed.has('cancel'));
    const keepButtons=incremental&&promptButtons.dataset.patchButtonsSignature===buttonsSignature
      &&promptButtons.children.length===expectedButtons
      &&(!actionsAllowed.has('select')||Boolean(promptButtons.querySelector('[data-patch-prompt-action="select"]')))
      &&(!actionsAllowed.has('cancel')||Boolean(promptButtons.querySelector('[data-patch-prompt-action="cancel"]')));
    if(!keepButtons){
      promptButtons.replaceChildren();
      if(actionsAllowed.has('select')){
        const select=document.createElement('button');select.type='button';select.textContent='Run selected';
        select.dataset.patchPromptAction='select';
        promptButtons.append(select);
      }
      if(actionsAllowed.has('cancel')){
        const cancel=document.createElement('button');cancel.type='button';cancel.textContent='Cancel';
        cancel.dataset.patchPromptAction='cancel';
        promptButtons.append(cancel);
      }
    }
    promptButtons.dataset.patchButtonsSignature=buttonsSignature;
    bindQueuePromptButtonHandlers(sessionId);
    if(latestQueueSnapshot)renderQueueSnapshot(latestQueueSnapshot);else renderQueueRows();
    if(preservedInteraction)restoreQueueInteractionState(preservedInteraction,prompt);
    queueSilentRefreshPending=false;
    refreshActionDisabledState();
    return 'selection';
  }

  async function pollProtocol(sessionId,expectPrompt=false,followLifecycle=false){
    const generation=++protocolPollGeneration;
    try{
    const preserveQueueUI=queueSilentRefreshPending&&activePatchMode==='queue';
    if(!preserveQueueUI){
      resetSummary('Loading…');
      clearPrompt();
    }
    let haveSnapshot=false;
    let haveResumeSnapshot=false;
    let haveHistorySnapshot=false;
    let havePlanSnapshot=false;
    let haveHealthSnapshot=false;
    const maxAttempts=followLifecycle?7200:40;
    const delayMs=followLifecycle?1000:250;
    for(let attempt=0;attempt<maxAttempts;attempt+=1){
      if(generation!==protocolPollGeneration||lifecycleSuspended)return;
      let state;
      try{
        state=await app.jsonFetch(`/api/sessions/${encodeURIComponent(sessionId)}/protocol`);
      }catch(error){
        if(runningMode&&sessionId===activeSessionId&&!runningFinished){
          // Temporary HTTP/session fetch errors must not abandon the only
          // live UI poll loop. Preserve already shown child commands and
          // resume reading the run-owned journal on the next request.
          if(attempt%5===0)console.warn('Temporary PATCH protocol fetch error; retrying:',error);
          runningMeta.textContent='Đang khôi phục trạng thái Task Run…';
          await new Promise(resolve=>setTimeout(resolve,delayMs));
          continue;
        }
        resetSummary('Native state unavailable · Terminal fallback available');
        console.warn('Patch protocol state unavailable:',error);
        summaryWarnings.textContent='Patch protocol state unavailable. Open terminal evidence/fallback if needed.';
        return;
      }
      // A superseded refresh cannot repaint controls using its old prompt.
      if(generation!==protocolPollGeneration||lifecycleSuspended||sessionId!==activeSessionId)return;
      if(state?.available===false){
        if(healthMode){
          healthStatus.textContent='PTY fallback';
          healthMessages.textContent='Native Health protocol state unavailable. Use Terminal evidence/fallback.';
          return;
        }
        if(planMode){
          planStatus.textContent='PTY fallback';
          planWarnings.textContent='Native Plan protocol state unavailable. Use Terminal evidence/fallback.';
          return;
        }
        resetSummary('Native unavailable · Terminal fallback available');
        summaryWarnings.textContent='Open terminal evidence/fallback if needed.';
        return;
      }
      if(state?.queue_snapshot&&!haveSnapshot){
        renderQueueSnapshot(state.queue_snapshot);
        haveSnapshot=true;
      }
      if(state?.resume_snapshot&&!haveResumeSnapshot){
        renderResumeSnapshot(state.resume_snapshot);
        haveResumeSnapshot=true;
      }
      if(state?.history_snapshot&&!haveHistorySnapshot){
        renderHistorySnapshot(state.history_snapshot);
        haveHistorySnapshot=true;
      }
      if(state?.history_report)renderHistoryReport(state.history_report);
      if(state?.plan_snapshot&&!havePlanSnapshot){
        renderPlanSnapshot(state.plan_snapshot);
        havePlanSnapshot=true;
      }
      if(state?.health_snapshot&&!haveHealthSnapshot){
        renderHealthSnapshot(state.health_snapshot);
        haveHealthSnapshot=true;
      }
      if(state?.history_management_result)renderHistoryManagementResult(state.history_management_result);
      if(runningMode&&sessionId===activeSessionId){foregroundProtocolState=state;updateForegroundHeading(state);}
      renderItemLifecycle(state?.items);
      renderProgress(state?.progress);
      renderRunningHeartbeat(state);
      if(state?.action_result)renderActionResult(state.action_result);
      renderArtifacts(state?.artifacts);
      if(expectPrompt&&state?.commands_enabled===false&&(haveSnapshot||haveResumeSnapshot||haveHistorySnapshot)){
        summaryStatus.textContent+=' · Terminal fallback available';
        if(haveResumeSnapshot)resumeNote.textContent='Native Resume command channel unavailable. Open terminal fallback if needed.';
        if(haveHistorySnapshot)historyWarnings.textContent='Native History command channel unavailable. Open terminal fallback if needed.';
        if(!historyMode)summaryWarnings.textContent='Native command channel unavailable. Open terminal evidence/fallback if needed.';
        return;
      }
      if(expectPrompt&&state?.prompt&&renderHistoryPrompt(sessionId,state.prompt)){
        return;
      }
      if(expectPrompt&&state?.prompt&&renderResumePrompt(sessionId,state.prompt)){
        summaryStatus.textContent+=' · Smart Resume';
        return;
      }
      if(expectPrompt&&state?.prompt){
        const queuePromptMode=renderQueuePrompt(sessionId,state.prompt);
        if(queuePromptMode){
          if(queuePromptMode==='selection')summaryStatus.textContent+=' · Awaiting selection';
          return;
        }
      }
      if(state?.last_event?.type==='run_finished'){
        if(haveSnapshot)summaryStatus.textContent+=' · Finished';
        finishRunningView();
        return;
      }
      if(!expectPrompt&&havePlanSnapshot)return;
      if(!expectPrompt&&haveHealthSnapshot)return;
      if(!expectPrompt&&haveSnapshot&&!followLifecycle)return;
      if(state?.error){
        // A transient/malformed event must not permanently stop the Task Run
        // polling loop. The per-command run journal can still recover current
        // QUEUE/RUNNING/finished rows on the next protocol snapshot.
        if(runningMode&&sessionId===activeSessionId&&!runningFinished){
          console.warn('Transient PATCH protocol error; continuing live polling:',state.error);
        }else if(healthMode){
          healthStatus.textContent='Protocol error';
          healthMessages.textContent=String(state.error);
          return;
        }
        if(planMode){
          planStatus.textContent='Protocol error';
          planWarnings.textContent=String(state.error);
          return;
        }
        if(!haveSnapshot)resetSummary('Protocol error');
        summaryWarnings.textContent=String(state.error);
        return;
      }
      await new Promise(resolve=>setTimeout(resolve,delayMs));
    }
    if(healthMode){
      healthStatus.textContent=haveHealthSnapshot?healthStatus.textContent:'PTY fallback';
      if(!haveHealthSnapshot)healthMessages.textContent='Native Health snapshot unavailable or timed out. Use Terminal evidence/fallback.';
      return;
    }
    if(planMode){
      planStatus.textContent=havePlanSnapshot?planStatus.textContent:'PTY fallback';
      if(!havePlanSnapshot)planWarnings.textContent='Native Plan snapshot unavailable or timed out. Use Terminal evidence/fallback.';
      return;
    }
    if(haveSnapshot||haveResumeSnapshot||haveHistorySnapshot){
      summaryStatus.textContent+=' · Terminal fallback available';
      if(haveResumeSnapshot)resumeNote.textContent='Native Resume prompt timed out. Open terminal fallback if needed.';
      if(haveHistorySnapshot)historyWarnings.textContent='Native History prompt timed out. Open terminal fallback if needed.';
    }else{
      resetSummary('Snapshot timeout · Terminal fallback available');
    }
    if(sessionId===activeSessionId&&!runningMode&&!historyMode){
      summaryWarnings.textContent='Native state timed out. Open terminal evidence/fallback if needed.';
    }
    }finally{
      if(generation===protocolPollGeneration&&sessionId===activeSessionId
          &&activePatchMode==='queue'&&queuePromptLoadPending){
        queuePromptLoadPending=false;
        if(queueSilentRefreshPending){
          queueSilentRefreshPending=false;
          if(activeQueuePromptSessionId!==sessionId)clearPrompt();
          summaryStatus.textContent='Queue actions unavailable · retrying refresh';
        }
        refreshActionDisabledState();
        scheduleQueueAutoRefresh(queueAutoRefreshRetryMS);
      }
    }
  }

  async function assertHeadlessNativeSession(meta){
    if(!meta?.id)throw new Error('Patch session metadata is incomplete');
    if(Number(meta.task_id)!==-1){
      try{await app.jsonFetch(`/api/sessions/${encodeURIComponent(meta.id)}/stop`,{method:'POST'});}catch{}
      throw new Error('Native Patch invariant failed: backend returned a non-headless session');
    }
    if(app.views.has(meta.id)){
      throw new Error('Native Patch invariant failed: session was materialized as a terminal tab');
    }
    return meta;
  }

  async function start(mode,sourceButton=null){
    if(sourceButton)sourceButton.disabled=true;
    try{
      const meta=await app.jsonFetch('/api/sessions',{
        method:'POST',
        headers:{'Content-Type':'application/json'},
        body:JSON.stringify({kind:'patch',patch_mode:mode,patch_ui:patchUIMode()}),
      });
      if(patchUIMode()==='terminal'){
        activeSessionId=meta.id;
        patchTab.hidden=true;
        deactivate();
        app.materializeSession(meta,false);
        app.activateView(meta.id,{force:true});
        return meta;
      }
      await assertHeadlessNativeSession(meta);
      activePatchMode=mode;
      if(mode!=='queue')cancelQueueAutoRefreshTimer();
      activeSessionId=meta.id;
      queuePromptLoadPending=mode==='queue';
      actionPollGeneration+=1;
      queueMutationPollGeneration+=1;
      queueMutationBusy=false;
      historyPollGeneration+=1;
      historyManagementPollGeneration+=1;
      historyCleanupPollGeneration+=1;
      historyManagementBusy=false;
      historyCleanupBusy=false;
      leaveRunningView();
      if(mode==='history')enterHistoryView();else leaveHistoryView();
      if(mode==='plan')enterPlanView();else leavePlanView();
      if(mode==='health')enterHealthView();else leaveHealthView();
      clearActionResult();
      clearResumeView();
      renderProgress(null);
      renderArtifacts([]);
      window.dispatchEvent(new CustomEvent('taskmenu:patch-session-started',{detail:{mode,meta}}));
      if(mode==='queue'||mode==='resume'||mode==='history'||mode==='plan'||mode==='health'){
        void pollProtocol(meta.id,mode==='queue'||mode==='resume'||mode==='history',mode==='resume'||mode==='history'||mode==='plan'||mode==='health');
      }
      return meta;
    }finally{
      if(sourceButton?.isConnected)sourceButton.disabled=false;
    }
  }

  copyFailureLog.onclick=()=>copyForegroundErrorLog(copyFailureLog).catch(app.showError);
  terminalEvidence.onclick=()=>openTerminalEvidence().catch(app.showError);
  historyTerminal.onclick=()=>openLegacyHistoryTerminal().catch(app.showError);
  historySearchInput.oninput=()=>setHistorySearchQuery(historySearchInput.value);
  historySearchClear.onclick=()=>{setHistorySearchQuery('');historySearchInput.focus();};
  historyCleanupToggle.onclick=()=>{
    historyCleanup.hidden=!historyCleanup.hidden;
    if(!historyCleanup.hidden){
      latestHistoryCleanupPreview=null;
      renderHistoryCleanupCapability(activeHistoryPrompt);
    }
  };
  historyCleanupClose.onclick=()=>{historyCleanup.hidden=true;latestHistoryCleanupPreview=null;historyCleanupCandidates.replaceChildren();historyCleanupDelete.hidden=true;};
  historyCleanupDays.onchange=()=>{latestHistoryCleanupPreview=null;historyCleanupCandidates.replaceChildren();historyCleanupDelete.hidden=true;renderHistoryCleanupCapability(activeHistoryPrompt);};
  historyCleanupPreviewButton.onclick=()=>submitHistoryCleanupPreview(activeSessionId,activeHistoryPrompt).catch(app.showError);
  historyCleanupDelete.onclick=()=>submitHistoryCleanupDelete(activeSessionId,activeHistoryPrompt).catch(app.showError);
  historyBack.onclick=()=>stopHistoryAndBack().catch(app.showError);
  planTerminal.onclick=()=>openTerminalEvidence().catch(app.showError);
  planBack.onclick=()=>refreshQueueFromSummary().catch(app.showError);
  healthTerminal.onclick=()=>openTerminalEvidence().catch(app.showError);
  healthBack.onclick=()=>refreshQueueFromSummary().catch(app.showError);
  aiPackRulesText.addEventListener('input',()=>{
    aiPackRulesSave.disabled=!latestAIPack||aiPackRulesText.value===String(latestAIPack.project_rules||'');
    aiPackRulesStatus.textContent=aiPackRulesSave.disabled?'Saved':'Unsaved changes · save before copying';
  });
  aiPackRulesSave.onclick=async()=>{
    try{await saveAIPackRules();await prepareAIPack();}catch(error){app.showError(error);}
  };
  aiPackRefresh.onclick=()=>prepareAIPack(aiPackRefresh).catch(app.showError);
  aiPackCopyPrompt.onclick=()=>copyAIPackPrompt(aiPackCopyPrompt).catch(app.showError);
  aiPackCopyText.onclick=()=>copyAIPackPrompt(aiPackCopyText,true).catch(app.showError);
  aiPackCopyPath.onclick=()=>latestAIPack&&copyFullPath(latestAIPack.path,aiPackCopyPath).catch(app.showError);
  aiPackClose.onclick=()=>{aiPackBox.hidden=true;};
  runningBack.onclick=()=>openQueueWhileRunning().catch(app.showError);
  actionResultClose.onclick=clearActionResult;
  queueTab.onclick=()=>setQueueSummaryView('queue');
  failedTab.onclick=()=>setQueueSummaryView('failed');
  summarySearchInput.oninput=()=>setQueueSearchQuery(summarySearchInput.value);
  summarySearchClear.onclick=()=>{setQueueSearchQuery('');summarySearchInput.focus();};
  closeButton.onclick=close;
  function patchOperationStateLabel(value){
    value=String(value||'').toUpperCase();
    if(['FAIL','FAILED','INCOMPLETE','LAUNCH FAILED'].includes(value))return 'failed';
    if(['PASS','SUCCESS','DONE','COMPLETED'].includes(value))return 'completed';
    if(['STOPPED','CANCELED','CANCELLED'].includes(value))return 'canceled';
    return 'running';
  }
  function patchOperationSnapshot(){
    const operations=[],seen=new Set();
    if(activeSessionId&&runningMode){
      const id=String(activeSessionId),state=foregroundProtocolState||{};
      const items=Array.isArray(state?.items)?state.items:[];
      const last=items[items.length-1]||{};
      const rawStatus=runningFinished?(last.status||state?.progress?.status||'completed'):(last.status||state?.progress?.status||'running');
      const names=Array.isArray(foregroundRunDescriptor?.names)?foregroundRunDescriptor.names.filter(Boolean):[];
      operations.push({
        source:'patch',id,title:names.length?names.join(', '):'Patch Tool run',
        detail:String(state?.progress?.phase||'Patch Tool'),status:patchOperationStateLabel(rawStatus),
        error:String(state?.error||last?.error||''),created_at:runningStartedAtMs?new Date(runningStartedAtMs).toISOString():'',
        can_cancel:!runningFinished,can_retry:false,can_open:true,session_id:id
      });seen.add(id);
    }
    for(const [key,run] of parallelCollectRuns.entries()){
      const id=String(run?.sessionId||key);if(!id||seen.has(id))continue;
      const raw=run?.error?'LAUNCH FAILED':parallelRunStatus(run);
      operations.push({
        source:'patch',id,title:String(run?.name||'Patch Tool run'),detail:run.origin==='ai-agent'?'AI Agent native run':'Patch Tool background run',
        status:patchOperationStateLabel(raw),error:String(run?.error||run?.protocolError||''),
        created_at:run?.startedAt?new Date(Number(run.startedAt)).toISOString():'',
        can_cancel:Boolean(run?.sessionId)&&patchOperationStateLabel(raw)==='running',can_retry:false,can_open:true,session_id:String(run?.sessionId||'')
      });
    }
    return operations;
  }
  async function patchOperationControl(operation,action){
    if(action==='open'){open();return true;}
    if(action==='cancel'){
      const sessionID=String(operation?.session_id||operation?.id||'').trim();
      if(!sessionID)throw new Error('Patch session is unavailable');
      return app.jsonFetch('/api/sessions/'+encodeURIComponent(sessionID)+'/stop',{method:'POST'});
    }
    throw new Error('Unsupported Patch operation action');
  }

    globalThis.TaskMenuPatchPanel={open,close,deactivate,toggle,start,choosePatchUpload,uploadPatchPackage,uploadPatchPackages,prepareAIPack,renderAIPack,copyAIPackPrompt,openLegacyHistoryTerminal,openQueueWhileRunning,refreshQueueSession,refreshQueueSilently,refreshQueueSessionSilently,refreshQueueForActivity,scheduleQueueAutoRefresh,removeRunFromActive,launchParallelCollect,pollParallelCollectRuns,renderParallelCollectRuns,enterRunningView,finishRunningView,leaveRunningView,openTerminalEvidence,renderQueueSnapshot,setQueueSummaryView,renderQueuePrompt,selectedPromptPriorities,selectAllPromptPatches,clearPromptSelection,renderResumeSnapshot,renderResumePrompt,submitResumeAction,renderHistorySnapshot,renderHistoryPrompt,renderHistoryReport,submitHistoryDetail,submitHistoryManagement,renderHistoryManagementResult,historyItemSupportAllowed,submitHistorySupport,renderHistorySupportResult,historyCleanupProjection,renderHistoryCleanupCapability,setHistorySearchQuery,submitHistoryCleanupPreview,submitHistoryCleanupDelete,renderHistoryCleanupResult,enterPlanView,leavePlanView,renderPlanSnapshot,enterHealthView,leaveHealthView,renderHealthSnapshot,submitItemAction,submitQueueDelete,renderActionResult,renderItemLifecycle,renderProgress,renderArtifacts,operationSnapshot:patchOperationSnapshot,operationControl:patchOperationControl,setReadOnly,isReadOnly:()=>tabReadOnly,get tab(){return patchTab;},get panel(){return panel;},get visible(){return panel.classList.contains('visible');},get lifecycleSuspended(){return lifecycleSuspended;}};
  globalThis.TaskMenuTabContext?.registerTab?.(patchTab);
  return true;
}

function safeInstallPatchPanel(){
  try{installPatchPanel();}
  catch(error){console.warn('Patch panel enhancement disabled:',error);}
}

if(app?.taskData?.workspace)safeInstallPatchPanel();
else window.addEventListener('taskmenu:tasks',safeInstallPatchPanel,{once:true});
