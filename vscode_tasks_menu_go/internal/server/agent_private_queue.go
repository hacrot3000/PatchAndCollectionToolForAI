package server

import (
 "context"
 "crypto/rand"
 "crypto/sha256"
 "encoding/hex"
 "errors"
 "path/filepath"
 "regexp"
 "strings"
)

const agentPrivateQueuePrefix="PATCH_CLEAR_TEXT_TASKDECK_PRIVATE_AGENT_"
const agentPrivateQueueRuntimeLabelSuffix=" [private-queue-v1]"
type agentPrivateQueueOriginKey struct{}
type agentPrivateQueueOrigin struct{owner,sessionID string}

// Native batch rollback prepends RETRY-date[-index]- on a queue collision.
// The reserved identity survives repeated rollback aliases.
var agentPrivateQueueRetryPrefix = regexp.MustCompile(`^(RETRY-[0-9]{4}-[0-9]{2}-[0-9]{2}-([0-9]+-)?)+`)

func isAgentPrivateQueueName(name string)bool{
 name = agentPrivateQueueRetryPrefix.ReplaceAllString(strings.ToUpper(name), "")
 return strings.HasPrefix(name,agentPrivateQueuePrefix)
}

func(s *Server) agentPrivateQueueName(ctx context.Context,o agentPrivateQueueOrigin)(string,error){
 if !s.Config.SharedServerEnabled||o.sessionID==""{return "",errors.New("private queue origin unavailable")}
 if e:=s.agentNativeQueueAdmission(ctx,o.owner);e!=nil{return "",e}
 prefix,e:=s.agentPrivateQueueConversationPrefix(o);if e!=nil{return "",e}
 var salt [16]byte
 if _,e=rand.Read(salt[:]);e!=nil{return "",e}
 return prefix+hex.EncodeToString(salt[:])+agentPrivatePackageStagedSuffix,nil
}

func(s *Server) agentPrivateQueueConversationPrefix(o agentPrivateQueueOrigin)(string,error){
 if !s.Config.SharedServerEnabled||o.sessionID==""{return "",errors.New("private queue origin unavailable")}
 scope,e:=s.agentArtifactOwnerScope(o.owner);if e!=nil{return "",e}
 ns:=sha256.Sum256([]byte("taskdeck-private-queue-v1\x00"+scope+"\x00"+o.sessionID))
 return agentPrivateQueuePrefix+hex.EncodeToString(ns[:16])+"_",nil
}

// Never publish a new private item into a queue observed by a pre-upgrade
// native worker. New workers use the bundled capability and stamped Label.
func(s *Server) agentPrivateQueuePublicationReady()bool{
 if s.Sessions==nil{return true}
 for _,m:=range s.Sessions.List(){
  if !strings.EqualFold(m.Status,"running")||!strings.EqualFold(m.Kind,"patch")||filepath.Clean(m.Cwd)!=filepath.Clean(s.Workspace){continue}
  if !strings.HasSuffix(m.Label,agentPrivateQueueRuntimeLabelSuffix)&&!strings.HasSuffix(m.Label,agentPrivateQueueRuntimeLabelSuffix+agentNativeRunLabelSuffix){return false}
 }
 return true
}
