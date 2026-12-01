package ucc

import (
	"encoding/json"
	"reflect"
	"testing"
)

// This fixture mirrors the owner's five-action Nim investigation with the
// full 23-path pack and exact search/find/command intent. Both payloads lower
// to identical native actions; only the model-facing wire differs.
func TestUCPBenchmarkOwnerFiveActionCorpus(t *testing.T) {
	paths := []string{
		"C/BufferClass.nim", "C/BufferParserClass.nim", "C/HeroClass.nim", "C/SkillClass.nim",
		"C/ActionRecordClass.nim", "C/ReactionRecordClass.nim", "F/customHeroDataInitAndDestroy.nim",
		"F/newBarrierHpRule.nim", "F/changeConfig/checkHeroOnChangeHp.nim", "F/changeConfig/increaseHeroHpTo64.nim",
		"F/HeroClass/calculateAttack.nim", "F/HeroClass/calculateDefend.nim", "B/newBuffTanLuc.nim",
		"B/inspectBattleElf.py", "B/receivedDamageCastContext.nim", "B/receivedDamageRate.nim",
		"B/receivedDamageRateStorage.nim", "B/testHookCaller.nim", "B/testHookCaller.sh",
		"B/testReceivedDamageRate.sh", "B/testReceivedDamageRateStorage.nim", "S/shared_enum.nim", "S/shared_types.nim",
	}
	program := "dir C server/classes\ndir F server/features\ndir B F/newBuff\ndir S shared\ndir D .\npack\n"
	for _, path := range paths {
		program += " " + path + "\n"
	}
	program += "end\n" +
		"search-r server shared ctx=4 max=1200 coverage must\n(?i)receivedDamage|barrierHP|shieldHero|EFFECT_tan_luc_1_mau_khong_chet|EFFECT_TAN_LUC_CLONE_1\n" +
		"find . max=40 collect \"*.nimble\" \"nim.cfg\" \"config.nims\"\n" +
		"search-r D/battle.nim D/battle_min.nim D/battle_iol.nim ctx=3 max=400 coverage\n(?i)(proc|func|template)\\s+[^\\n]*(changeHp|addHp|subHp|setHp|barrierHp|shieldHero|damage|deductHp)\n" +
		"cmd timeout=30 bytes=4096 wc -c D/battle.nim D/battle_min.nim D/battle_iol.nim\n"
	compiled, err := CompileRequest(program)
	if err != nil {
		t.Fatal(err)
	}
	var compact map[string]any
	if err := json.Unmarshal(compiled, &compact); err != nil {
		t.Fatal(err)
	}
	actions, ok := compact["actions"].([]any)
	if !ok || len(actions) != 5 {
		t.Fatalf("expected exactly five native actions, got %#v", compact["actions"])
	}
	pack, _ := actions[0].(map[string]any)
	packedPaths, _ := pack["paths"].([]any)
	if len(packedPaths) != 23 || packedPaths[0] != "server/classes/BufferClass.nim" || packedPaths[22] != "shared/shared_types.nim" {
		t.Fatalf("pack semantics changed: %#v", pack["paths"])
	}
	search, _ := actions[1].(map[string]any)
	if search["query"] != "(?i)receivedDamage|barrierHP|shieldHero|EFFECT_tan_luc_1_mau_khong_chet|EFFECT_TAN_LUC_CLONE_1" || search["context_lines"] != float64(4) || search["max_matches"] != float64(1200) || search["must_find"] != true {
		t.Fatalf("first search options/query changed: %#v", search)
	}
	find, _ := actions[2].(map[string]any)
	patterns, _ := find["patterns"].([]any)
	if find["max_results"] != float64(40) || find["collect"] != true || len(patterns) != 3 {
		t.Fatalf("find semantics changed: %#v", find)
	}
	lastSearch, _ := actions[3].(map[string]any)
	if lastSearch["context_lines"] != float64(3) || lastSearch["max_matches"] != float64(400) || lastSearch["report_coverage"] != true {
		t.Fatalf("second search options changed: %#v", lastSearch)
	}
	command, _ := actions[4].(map[string]any)
	argv, _ := command["argv"].([]any)
	if len(argv) != 5 || argv[0] != "wc" || argv[1] != "-c" || argv[4] != "./battle_iol.nim" || command["timeout_seconds"] != float64(30) || command["max_output_bytes"] != float64(4096) {
		t.Fatalf("command semantics changed: %#v", command)
	}
	wire, _ := json.Marshal(map[string]string{"c": program})
	verbose, _ := json.Marshal(map[string]any{
		"id": "owner-request-unique-id", "title": "Inspect Nim damage and barrier behavior",
		"project":    map[string]string{"key": "nim-project", "id": "4fb18d97-cbc2-433b-8234-538b32ed0189"},
		"actions":    actions,
		"ai_context": map[string]any{"agent_id": "agent_chat:conversation-long-id", "tool_version": "native-v3"},
	})
	if !reflect.DeepEqual(actions, compact["actions"]) {
		t.Fatal("compact lowering changed the matched native action set")
	}
	reduction := 100 * float64(len(verbose)-len(wire)) / float64(len(verbose))
	if reduction <= 0 {
		t.Fatalf("compact wire must reduce matched owner corpus: compact=%d verbose=%d", len(wire), len(verbose))
	}
	t.Logf("matched owner corpus bytes: compact=%d verbose=%d reduction=%.1f%%; bytes are not tokenizer tokens", len(wire), len(verbose), reduction)
}
