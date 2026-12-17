package taskdeckbridge

import("os";"strings";"testing";"bletonfc/vscode_tasks_menu/internal/agentengine")
func TestPreferenceExplicitPersistedAndNoBindingChange(t *testing.T){
 a,f:=fixture(t);root:=t.TempDir();if e:=os.Chmod(root,0700);e!=nil{t.Fatal(e)};prefs,e:=agentengine.OpenPreferences(root);if e!=nil{t.Fatal(e)};a.Preferences=prefs
 p:=ExternalPrefix+"preference";w:=request(a,"GET",p,"","owner");if w.Code!=200||!strings.Contains(w.Body.String(),`"engine":"taskdeck-native"`){t.Fatal(w.Code,w.Body)}
 if w=request(a,"PUT",p,`{"engine":"third"}`,"other");w.Code!=404{t.Fatal(w.Code)}
 if w=request(a,"PUT",p,`{"engine":"third","owner":"other"}`,"owner");w.Code!=400{t.Fatal(w.Code)}
 if w=request(a,"PUT",p,`{"engine":"third"}`,"owner");w.Code!=200||f.creates!=0{t.Fatal(w.Code,w.Body)}
 a.Preferences,e=agentengine.OpenPreferences(root);if e!=nil{t.Fatal(e)}
 if e=a.Registry.Enable("third",false);e!=nil{t.Fatal(e)}
 if w=request(a,"GET",p,"","owner");w.Code!=200||!strings.Contains(w.Body.String(),`"engine":"third"`)||!strings.Contains(w.Body.String(),`"available":false`){t.Fatal(w.Code,w.Body)}
 if w=request(a,"PUT",p,`{"engine":"taskdeck-native"}`,"owner");w.Code!=200||f.creates!=0||f.submits!=0{t.Fatal(w.Code,w.Body)}
}
