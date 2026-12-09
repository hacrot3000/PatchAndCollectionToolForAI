package server

import (
 "errors"
 "os"
 "path/filepath"
 "strings"

 "bletonfc/vscode_tasks_menu/internal/patchtool"
)

// Never silently fall back to a project/legacy runtime that ignores exact
// Agent queue admission. The bundled runtime is installed by the host admin.
func requireAgentExactNativeRuntime(workspace string)error{
 exe,err:=os.Executable();if err!=nil{return err}
 runtime,err:=patchtool.Resolve(workspace,exe)
 if err!=nil{return err}
 if runtime.Kind!=patchtool.KindBundledEntry{return errors.New("shared Agent requires bundled runtime")}
 source,err:=os.ReadFile(filepath.Join(filepath.Dir(runtime.Path),"_patch_lib","python_patch_queue_dispatcher.py"))
 if err!=nil{return err}
 if !strings.Contains(string(source),"TASKDECK_AGENT_EXACT_QUEUE_V1")||!strings.Contains(string(source),"TASKDECK_AGENT_PRIVATE_QUEUE_V1"){return errors.New("runtime lacks exact Agent queue support")}
 return nil
}
