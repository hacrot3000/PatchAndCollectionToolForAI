package server

import (
	"strings"
	"testing"

	webassets "bletonfc/vscode_tasks_menu/web"
)

func TestCoreSupportsGuardedExternalViewActivationWithoutSessionRegistration(t *testing.T) {
	for _, want := range []string{
		"let foregroundViewLock=''",
		"function claimForegroundView(target)",
		"function releaseForegroundView(target='')",
		"function activationAllowed(target,force=false)",
		"function activateView(id,{focus=true,force=false}={})",
		"function activateExternalView(token,{force=false}={})",
		"if(!activationAllowed(target,force))return false",
		"v.tab.classList.remove('active')",
		"v.pane.classList.add('hidden')",
		"taskmenu:view-activated",
	} {
		if !strings.Contains(appJS, want) {
			t.Fatalf("appJS missing shared foreground activation contract %q", want)
		}
	}
	for _, exported := range []string{"activateView,", "activateExternalView,", "claimForegroundView,", "releaseForegroundView,"} {
		if !strings.Contains(appJS, exported) {
			t.Fatalf("appJS missing exported foreground activation helper %q", exported)
		}
	}
}


func TestViewActivationEventsDistinguishExplicitTabSwitches(t *testing.T) {
	for _, want := range []string{
		"detail:{kind:'terminal',id,explicit:Boolean(force)}",
		"detail:{kind:'external',id:token,explicit:Boolean(force)}",
		"tab.onclick=()=>activateView(view.meta.id,{force:true})",
	} {
		if !strings.Contains(appJS, want) {
			t.Fatalf("appJS missing explicit tab activation contract %q", want)
		}
	}
	start := strings.Index(appJS, "function activationAllowed(target,force=false)")
	end := strings.Index(appJS[start:], "function activateView(")
	if start < 0 || end < 0 {
		t.Fatal("activationAllowed block unavailable")
	}
	activationBlock := appJS[start : start+end]
	for _, forbidden := range []string{
		"trustedTabActivationDepth",
		"trustedWorkspaceTabClick",
		"event.isTrusted",
		"explicitViewActivation()",
	} {
		if strings.Contains(activationBlock, forbidden) {
			t.Fatalf("core activation must not depend on fragile DOM trust/capture timing: %q", forbidden)
		}
	}
}

func TestExplicitTerminalAndTaskLaunchesBreakForegroundLock(t *testing.T) {
	for _, want := range []string{
		"hidden.delete(meta.id);attach(meta,true)",
		"if(view){updateMeta(meta);if(activate)activateView(meta.id,{force:true});return view;}",
		"connect(view,false);updateMeta(meta);if(activate)activateView(meta.id,{force:true});return view;",
		"tab.onclick=()=>activateView(view.meta.id,{force:true})",
		"if(!foregroundViewLock||foregroundViewLock===target)return true",
		"if(!force)return false",
	} {
		if !strings.Contains(appJS, want) {
			t.Fatalf("appJS missing shared foreground protection %q", want)
		}
	}
	if strings.Contains(appJS, "keepPatchVisible") {
		t.Fatal("Patch foreground protection must be centralized, not special-cased per task launcher")
	}
}






func TestExplicitForceBreaksForegroundLockWithoutDOMTrustHeuristics(t *testing.T) {
	for _, want := range []string{
		"if(!force)return false",
		"foregroundViewLock=''",
		"tab.onclick=()=>activateView(view.meta.id,{force:true})",
	} {
		if !strings.Contains(appJS, want) {
			t.Fatalf("core missing explicit foreground-break contract %q", want)
		}
	}
	start := strings.Index(appJS, "function activationAllowed(target,force=false)")
	end := strings.Index(appJS[start:], "function activateView(")
	if start < 0 || end < 0 {
		t.Fatal("activationAllowed block unavailable")
	}
	activationBlock := appJS[start : start+end]
	for _, forbidden := range []string{
		"trustedWorkspaceTabClick",
		"event.isTrusted",
		"explicitViewActivation()",
	} {
		if strings.Contains(activationBlock, forbidden) {
			t.Fatalf("explicit tab switching must not depend on DOM trust heuristics: %q", forbidden)
		}
	}
}

func TestExplicitWorkspaceOpenPathsForceForegroundWhileRestoreRemainsPassive(t *testing.T) {
	for _, want := range []string{
		"if(view){updateMeta(meta);if(activate)activateView(meta.id,{force:true});return view;}",
		"connect(view,false);updateMeta(meta);if(activate)activateView(meta.id,{force:true});return view;",
		"if(activate)activateView(meta.id,{force:true});",
		"else if(autoAttachSession(meta)&&",
		"attach(meta,false);",
		"some(view=>view.retargeting&&view.meta?.task_id===meta.task_id)",
	} {
		if !strings.Contains(appJS, want) {
			t.Fatalf("core explicit-open activation contract missing %q", want)
		}
	}

	checks := []struct {
		file     string
		required []string
	}{
		{
			file: "featuremods/database.js",
			required: []string{
				"if(activate)activateDatabaseView(meta.id,{force:true})",
				"return attachDatabaseView(meta,true)",
				"for(const meta of Array.isArray(data?.sessions)?data.sessions:[])attachDatabaseView(meta,false)",
			},
		},
		{
			file: "featuremods/filetransfer.js",
			required: []string{
				"if(views.has(id)){if(activate)activateView(id,{force:true});return views.get(id);}",
				"if(activate)activateView(id,{force:true})",
				"attachView(profile,{activate:false,session:item})",
			},
		},
		{
			file: "featuremods/editor.js",
			required: []string{
				"activateEditor(id,{force:true})",
				"activateEditor(pending.id,{force:true})",
				"activateEditor(view.id,{force:true})",
			},
		},
		{
			file: "featuremods/hexviewer.js",
			required: []string{
				"activate(view.id,{force:true})",
			},
		},
	}
	for _, check := range checks {
		data, err := webassets.Files.ReadFile(check.file)
		if err != nil {
			t.Fatalf("%s: %v", check.file, err)
		}
		js := string(data)
		for _, want := range check.required {
			if !strings.Contains(js, want) {
				t.Fatalf("%s missing explicit-open activation contract %q", check.file, want)
			}
		}
	}
}

func TestPatchForegroundLockCoversAllWorkspaceOpenPaths(t *testing.T) {
	for _, want := range []string{
		"async function startTask(t)",
		"hidden.delete(meta.id);attach(meta,true)",
		"async function startTerminal(cwd='')",
		"tab.onclick=()=>activateView(view.meta.id,{force:true})",
		"function activationAllowed(target,force=false)",
		"if(!force)return false",
	} {
		if !strings.Contains(appJS, want) {
			t.Fatalf("core foreground guard missing %q", want)
		}
	}

	checks := []struct {
		file string
		wants []string
	}{
		{
			file: "featuremods/connections.js",
			wants: []string{
				"app.materializeSession(meta,true)",
				"async function openSSH(profile)",
				"await api.openProfile(profile)",
			},
		},
		{
			file: "featuremods/editor.js",
			wants: []string{
				"function activateEditor(id,{force=false}={})",
				"return app.activateExternalView(id,{force})",
				"tab.onclick=()=>activateEditor(id,{force:true})",
			},
		},
		{
			file: "featuremods/database.js",
			wants: []string{
				"function activateDatabaseView(id,{force=false}={})",
				"if(app.activateExternalView('database:'+id,{force})===false)return false",
				"tab.onclick=()=>activateDatabaseView(meta.id,{force:true})",
			},
		},
		{
			file: "featuremods/filetransfer.js",
			wants: []string{
				"function activateView(id,{force=false}={})",
				"if(app.activateExternalView('file-transfer:'+id,{force})===false)return false",
				"tab.onclick=()=>activateView(id,{force:true})",
			},
		},
	}
	for _, check := range checks {
		data, err := webassets.Files.ReadFile(check.file)
		if err != nil {
			t.Fatalf("%s: %v", check.file, err)
		}
		js := string(data)
		for _, want := range check.wants {
			if !strings.Contains(js, want) {
				t.Fatalf("%s missing shared Patch foreground contract %q", check.file, want)
			}
		}
	}
}

