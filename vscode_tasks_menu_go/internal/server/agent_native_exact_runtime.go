package server

import (
 "errors"
 "os"
 "path/filepath"
 "strings"

 "bletonfc/vscode_tasks_menu/internal/patchtool"
 "bletonfc/vscode_tasks_menu/internal/session"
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

// _vault3 activation remains deferred until duplicate/rollback compatibility
// and broker version negotiation are complete. Never downgrade a v3 receipt.
func requireAgentPrivateRuntime(workspace string)error{
 if err:=requireAgentExactNativeRuntime(workspace);err!=nil{return err}
 exe,err:=os.Executable();if err!=nil{return err}
 runtime,err:=patchtool.Resolve(workspace,exe);if err!=nil{return err}
 lib:=filepath.Join(filepath.Dir(runtime.Path),"_patch_lib")
 state,err:=os.ReadFile(filepath.Join(lib,"python_patch_project_state.py"));if err!=nil{return err}
 if !strings.Contains(string(state),"TASKDECK_PRIVATE_CRASH_FENCE_V1"){return errors.New("private crash fence state unavailable")}
 batch,err:=os.ReadFile(filepath.Join(lib,"python_patch_batch.py"));if err!=nil{return err}
 if !strings.Contains(string(batch),"TASKDECK_AGENT_PRIVATE_RUNTIME_QUEUE_V1"){return errors.New("runtime lacks private execution directory")}
 for _,name:=range []string{"python_patch_queue_dispatcher.py","python_patch_runner.py"}{
  raw,e:=os.ReadFile(filepath.Join(lib,name));if e!=nil{return e}
  if !strings.Contains(string(raw),"exact_agent_runtime_queue"){return errors.New("private runtime adapter incomplete")}
  if !strings.Contains(string(raw),"TASKDECK_PRIVATE_MUTATION_FD_V1"){return errors.New("private runtime inherited mutation lease unavailable")}
  if !strings.Contains(string(raw),"check_private_crash_fence"){return errors.New("private runtime crash fence unavailable")}
  if !strings.Contains(string(raw),"TASKDECK_PRIVATE_RESULT_V1"){return errors.New("private runner result binding unavailable")}
  if !strings.Contains(string(raw),"TASKDECK_PRIVATE_TERMINAL_PROOF_V1"){return errors.New("private terminal proof unavailable")}
  if !strings.Contains(string(raw),"TASKDECK_PRIVATE_HISTORY_V1"){return errors.New("private History isolation unavailable")}
  if name=="python_patch_queue_dispatcher.py"&&!strings.Contains(string(raw),"TASKDECK_PRIVATE_SUCCESSOR_V1"){return errors.New("private successor support unavailable")}
  if name=="python_patch_runner.py"&&!strings.Contains(string(raw),"TASKDECK_PRIVATE_RUNTIME_DUPLICATE_GUARD_V1"){return errors.New("private runtime duplicate protection unavailable")}
 }
 return nil
}

// Never activate a private runtime on an older broker or a service that
// cannot attest the private selection/final-receipt lifecycle.
func(s *Server) requirePrivateNativeRuntimeAdmission()error{
 capability,ok:=s.Sessions.(session.PrivateNativeRuntimeCapability)
 if !ok||!capability.SupportsPrivateNativeRuntime(){return errors.New("upgrade session broker before private runtime dispatch")}
 return requireAgentPrivateRuntime(s.Workspace)
}
