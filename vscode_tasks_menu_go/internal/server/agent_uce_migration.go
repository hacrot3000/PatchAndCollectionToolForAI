package server

import (
 "os"
 "strings"
 "sync/atomic"
)

// Runtime config cannot re-enable AI-generated legacy PATCH. The old
// values migrate to UCE; off continues to disable source mutation.
func configuredAgentMutationMode(value string)string{
 switch strings.ToLower(strings.TrimSpace(value)){
 case "off","none","disabled":return "off"
 default:return "uce"
 }
}

// Internal policy dependency used by isolated historical compatibility
// fixtures. No release code sets it, and no environment/API enables it.
var agentMutationModeResolver atomic.Pointer[func(string)string]

func agentMutationMode()string{
 value:=os.Getenv("TASKDECK_EDIT_MODE")
 if resolve:=agentMutationModeResolver.Load();resolve!=nil{return (*resolve)(value)}
 return configuredAgentMutationMode(value)
}
func agentUCEToolEnabled()bool{return agentMutationMode()=="uce"}
func agentLegacyPatchToolEnabled()bool{return agentMutationMode()=="legacy"}
