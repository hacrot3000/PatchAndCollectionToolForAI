package server

import "fmt"

// Count actual serialized feedback bytes at the projection boundary. These
// are NOT token counts or provider payload sizes: context/framing/caching
// may change independently. Keep measurements out of the provider input.
func(s *Server) agentRecordUCEProjectionSize(owner,sessionID,callID,before,after string){
 s.recordAgentDebugEvent(owner,sessionID,callID,"uce_feedback","projection.bytes","",
  fmt.Sprintf("native_feedback_bytes=%d projected_feedback_bytes=%d saved_bytes=%d (feedback only; not tokens)",len(before),len(after),len(before)-len(after)))
}
