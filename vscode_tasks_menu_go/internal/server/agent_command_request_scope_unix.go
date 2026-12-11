//go:build linux || darwin

package server

import (
	"encoding/json"
	"errors"
	"os"
	"syscall"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
)

// Bind the primary local workspace to its real filesystem directory and
// executor OS account. Directory mtime is deliberately not a generation:
// ordinary file edits must not invalidate unrelated reviews.
func commandRequestWorkspaceGeneration(root,projectID string)(string,error){
	info,err:=os.Stat(root)
	if err!=nil||!info.IsDir(){return "",errors.New("workspace unavailable")}
	stat,ok:=info.Sys().(*syscall.Stat_t)
	if !ok{return "",errors.New("workspace identity unavailable")}
	host,err:=os.Hostname()
	if err!=nil||host==""{return "",errors.New("executor identity unavailable")}
	raw,err:=json.Marshal([]any{"cer-local-v1",root,projectID,host,os.Geteuid(),stat.Dev,stat.Ino})
	if err!=nil{return "",err}
	return agentchat.BodyDigest(raw),nil
}
