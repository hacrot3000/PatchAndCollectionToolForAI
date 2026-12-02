package server

import (
 "strings"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
)

type cacheDiagnosticCapture map[string]string
func(c cacheDiagnosticCapture)RecordProviderDiagnostic(e agentchat.DiagnosticEvent){c[e.Event]=agentchat.SafeProviderText(e.SafeMessage)}
func TestAgentCacheDiagnosticsRemainVisibleAfterRedactionCap(t *testing.T){
 prefix:="reason=history_prefix_changed; instructions_digest="+strings.Repeat("a",64)+"; tools_digest="+strings.Repeat("b",64)+"; common_prefix_segment_bytes=123456; common_input_items=128; previous_attempt_gap=12345.0s; provider_input_tokens=200000; measured_wire_bytes_per_input_token=4.00"
 success:="last_success_reason=append_only; last_success_gap=12345.0s; last_success_common_segment_bytes=123456; last_success_common_items=128; last_success_common_instruction_block_bytes=65536"
 learning:="token_samples=16; learned_input_estimate=112004"
 stats:="scope attempts=100; success=95; read_reported=94; zero_read=3; reported_cache_read_total=5000000; write_reported=0; reported_cache_write_total=unreported; comparable_weighted_hit=88.0%"
 nearZero:="near_zero_samples=94; near_zero_hits=4; near_zero_rate=4.3%"
 quality:="previous_coverage=100.00%; current_coverage=97.00%; common_segment_bytes=123456; reason=append_only; signal=zero_read_stable_local_prefix"
 note:=prefix+"; "+success+"; "+learning+"; prefix_quality="+quality
 if len(note)<=512{t.Fatal("fixture does not exceed redaction cap")}
 c:=cacheDiagnosticCapture{}
 breakdown:="stable_prefix_samples=50; stable_prefix_zero=10; stable_prefix_zero_rate=20.0%; changed_or_short_prefix_samples=44; changed_or_short_prefix_zero=3; changed_or_short_prefix_zero_rate=6.8%"
 recordAgentCacheObservationDiagnostics(c,note,stats+"; "+nearZero+"; "+breakdown)
 for k,want:=range map[string]string{"cache.prefix_quality":quality,"cache.prefix":prefix,"cache.last_success_prefix":success,"cache.token_learning":learning,"cache.session_stats":stats,"cache.near_zero":nearZero,"cache.miss_breakdown":breakdown}{if c[k]!=want{t.Fatalf("%s truncated or missing: %q",k,c[k])}}
}
