package server

import "fmt"

// Count actual serialized feedback bytes at the projection boundary. These
// are NOT token counts or provider payload sizes: context/framing/caching
// may change independently. Keep measurements out of the provider input.
func(s *Server) agentRecordUCEProjectionSize(owner,sessionID,callID,stage,before,after string){
 s.recordAgentDebugEvent(owner,sessionID,callID,"uce_feedback","projection.bytes","",
  fmt.Sprintf("stage=%s before_feedback_bytes=%d after_feedback_bytes=%d saved_bytes=%d (feedback only; not tokens)",stage,len(before),len(after),len(before)-len(after)))
}
