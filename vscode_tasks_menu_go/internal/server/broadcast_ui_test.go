package server

import (
	"strings"
	"testing"

	webassets "bletonfc/vscode_tasks_menu/web"
)

func TestBroadcastFeatureModule(t *testing.T) {
	data, err := webassets.Files.ReadFile("featuremods/broadcast.js")
	if err != nil {
		t.Fatal(err)
	}
	js := string(data)
	for _, want := range []string{
		"Broadcast: '+label+' ▾'",
		"host.prepend(headerMenu)",
		"if(!host)return false;",
		"window.addEventListener('taskmenu:tasks',()=>installHeaderMenu(),{once:true})",
		"const existing=host.querySelector('.broadcast-menu')",
		"for(const mode of ['none','all','group','split'])",
		"const disposable=view.term.onData(data=>{",
		"if(view.smartTerminalInputIntercepted)return",
		"function forwardCompletion(view,data,{replacesLine=false}={})",
		"return queueBroadcast(view,data)",
		"action:'input',source_id:sourceID,data,expected_mode:mode",
		"state.mode==='none'",
		"state.mode==='group'&&!state.assignments?.[view.meta.id]",
		"inputQueues.get(sourceID)||Promise.resolve()",
		"function broadcastTargetCount(view)",
		"function riskyBroadcastInput(data)",
		"function confirmBroadcastInput(view,data)",
		"data.includes('\\x1b[200~')",
		"lines>=2||data.length>=256",
		"Send to broadcast targets?",
		"if(!confirmed&&!confirmBroadcastInput(view,data))return false",
		"contextActions(view)",
		"Create new group",
		"Remove from group",
		"broadcast-grouped",
		"--broadcast-tab-bg",
		"--broadcast-tab-fg",
		"Create broadcast group",
		"Tab color preset",
		"delete_group",
		"update_group",
		"Environment for new terminals in this group",
		"function parseEnvironmentText(value)",
		"function startGroupTerminal(group)",
		"NEW TERMINAL IN GROUP",
		"env:normalizeGroupEnvironment(group.environment)",
		"action:'assign',session_id:meta.id,group_id:group.id",
	} {
		if !strings.Contains(js, want) {
			t.Fatalf("broadcast.js missing %q", want)
		}
	}
	for _, preset := range []string{
		"slate:", "ocean:", "forest:", "amber:",
		"violet:", "rose:", "cyan:", "lime:",
	} {
		if !strings.Contains(js, preset) {
			t.Fatalf("broadcast.js missing preset %q", preset)
		}
	}
	if strings.Contains(js, "MutationObserver") {
		t.Fatal("broadcast feature must not add a global DOM MutationObserver")
	}
}

func TestTabContextIncludesBroadcastGroupActions(t *testing.T) {
	data, err := webassets.Files.ReadFile("featuremods/tabcontext.js")
	if err != nil {
		t.Fatal(err)
	}
	js := string(data)
	for _, want := range []string{
		"TaskMenuBroadcast?.contextActions?.(view)",
		"{label:'Broadcast group',children:broadcastActions}",
		"Promise.resolve(action.run?.(targetView)).catch(app.showError)",
		"action.preset",
		"item.style.background=action.preset.bg||''",
		"item.style.color=action.preset.fg||''",
		"item.textContent=action.label||'Action'",
		"action.danger",
	} {
		if !strings.Contains(js, want) {
			t.Fatalf("tabcontext.js missing broadcast context integration %q", want)
		}
	}
}

func TestBroadcastLoadsBetweenMenusAndTabContext(t *testing.T) {
	data, err := webassets.Files.ReadFile("featuremods/next.js")
	if err != nil {
		t.Fatal(err)
	}
	next := string(data)
	menus := strings.Index(next, "import '/featuremods/menus.js';")
	broadcast := strings.Index(next, "import '/featuremods/broadcast.js';")
	context := strings.Index(next, "import '/featuremods/tabcontext.js';")
	if menus < 0 || broadcast < 0 || context < 0 {
		t.Fatalf("missing loader entries: menus=%d broadcast=%d context=%d", menus, broadcast, context)
	}
	if !(menus < broadcast && broadcast < context) {
		t.Fatalf("broadcast must load after menus and before tab context: menus=%d broadcast=%d context=%d", menus, broadcast, context)
	}
}

func TestBroadcastUIStaysDisabledInSharedMode(t *testing.T) {
	data, err := webassets.Files.ReadFile("featuremods/broadcast.js")
	if err != nil {
		t.Fatal(err)
	}
	js := string(data)
	for _, want := range []string{
		"if(app.sharedMode)return state",
		"Broadcast is unavailable in shared-server mode",
		"if(!app.sharedMode){",
	} {
		if !strings.Contains(js, want) {
			t.Fatalf("broadcast shared-mode guard missing %q", want)
		}
	}
}


func TestBroadcastPublishesBeforeInitialRefresh(t *testing.T) {
 data, err := webassets.Files.ReadFile("featuremods/broadcast.js")
 if err != nil {t.Fatal(err)}
 js := string(data)
 publish := strings.Index(js, "globalThis.TaskMenuBroadcast={")
 refresh := strings.Index(js, "await refreshState().catch")
 if publish < 0 || refresh < 0 || publish >= refresh {
  t.Fatal("initial broadcast event must see the public group lookup")
 }
 for _, want := range []string{"serializeStateOperation", "if(refreshPending)return refreshPending", "view.meta.id!==sourceID", "taskmenu:session-retargeted", "✓ No group"} {
  if !strings.Contains(js,want){t.Errorf("missing broadcast lifecycle guard %q",want)}
 }
}
