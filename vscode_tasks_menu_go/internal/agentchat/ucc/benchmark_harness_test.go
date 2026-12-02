package ucc

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

const ownerProgram = `dir C server/classes
dir F C/features
dir B F/newBuff
dir D docs
dir S shared
pack
C/BufferClass.nim
C/BufferParserClass.nim
C/HeroClass.nim
C/SkillClass.nim
C/ActionRecordClass.nim
C/ReactionRecordClass.nim
F/customHeroDataInitAndDestroy.nim
F/newBarrierHpRule.nim
F/changeConfig/checkHeroOnChangeHp.nim
F/changeConfig/increaseHeroHpTo64.nim
F/HeroClass/calculateAttack.nim
F/HeroClass/calculateDefend.nim
B/newBuffTanLuc.nim
B/inspectBattleElf.py
B/receivedDamageCastContext.nim
B/receivedDamageRate.nim
B/receivedDamageRateStorage.nim
B/testHookCaller.nim
B/testHookCaller.sh
B/testReceivedDamageRate.sh
B/testReceivedDamageRateStorage.nim
S/shared_enum.nim
S/shared_types.nim
end
search-r server shared ctx=4 max=1200 coverage must
(?i)receivedDamage|barrierHP|shieldHero|EFFECT_tan_luc_1_mau_khong_chet|EFFECT_TAN_LUC_CLONE_1
find . max=40 collect *.nimble nim.cfg config.nims
search-r D/battle.nim D/battle_min.nim D/battle_iol.nim ctx=3 max=400 coverage
(?i)(proc|func|template)\s+[^\n]*(changeHp|addHp|subHp|setHp|barrierHp|shieldHero|damage|deductHp)
cmd timeout=30 bytes=4096 wc -c D/battle.nim D/battle_min.nim D/battle_iol.nim D/battle_min.c D/battle_new.c D/battle.asm`

// Typed pre-UCP arguments (a9a0b13dcb): actions were required; identity
// was populated server-side. Omit all optional metadata from the baseline.
const ownerTyped = `{"actions":[
{"type":"pack","paths":[
"server/classes/BufferClass.nim","server/classes/BufferParserClass.nim","server/classes/HeroClass.nim","server/classes/SkillClass.nim",
"server/classes/ActionRecordClass.nim","server/classes/ReactionRecordClass.nim",
"server/classes/features/customHeroDataInitAndDestroy.nim","server/classes/features/newBarrierHpRule.nim",
"server/classes/features/changeConfig/checkHeroOnChangeHp.nim","server/classes/features/changeConfig/increaseHeroHpTo64.nim",
"server/classes/features/HeroClass/calculateAttack.nim","server/classes/features/HeroClass/calculateDefend.nim",
"server/classes/features/newBuff/newBuffTanLuc.nim","server/classes/features/newBuff/inspectBattleElf.py",
"server/classes/features/newBuff/receivedDamageCastContext.nim","server/classes/features/newBuff/receivedDamageRate.nim",
"server/classes/features/newBuff/receivedDamageRateStorage.nim","server/classes/features/newBuff/testHookCaller.nim",
"server/classes/features/newBuff/testHookCaller.sh","server/classes/features/newBuff/testReceivedDamageRate.sh",
"server/classes/features/newBuff/testReceivedDamageRateStorage.nim","shared/shared_enum.nim","shared/shared_types.nim"]},
{"type":"search","paths":["server","shared"],"query":"(?i)receivedDamage|barrierHP|shieldHero|EFFECT_tan_luc_1_mau_khong_chet|EFFECT_TAN_LUC_CLONE_1","regex":true,"context_lines":4,"max_matches":1200,"report_coverage":true,"must_find":true},
{"type":"find","paths":["."],"max_results":40,"collect":true,"patterns":["*.nimble","nim.cfg","config.nims"]},
{"type":"search","paths":["docs/battle.nim","docs/battle_min.nim","docs/battle_iol.nim"],"query":"(?i)(proc|func|template)\\s+[^\\n]*(changeHp|addHp|subHp|setHp|barrierHp|shieldHero|damage|deductHp)","regex":true,"context_lines":3,"max_matches":400,"report_coverage":true},
{"type":"command","argv":["wc","-c","docs/battle.nim","docs/battle_min.nim","docs/battle_iol.nim","docs/battle_min.c","docs/battle_new.c","docs/battle.asm"],"timeout_seconds":30,"max_output_bytes":4096}
]}`

func TestUCPBenchmarkOwnerFiveActionCorpus(t *testing.T) {
	compiled, err := CompileRequest(ownerProgram)
	if err != nil {
		t.Fatal(err)
	}
	var typed, lowered map[string]any
	if err := json.Unmarshal([]byte(ownerTyped), &typed); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(compiled, &lowered); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"id", "title"} {
		if v, ok := lowered[field].(string); !ok || v == "" {
			t.Fatalf("compiler did not generate %s", field)
		}
		delete(lowered, field)
	}
	if !reflect.DeepEqual(typed, lowered) {
		t.Fatalf("native action values/order/default presence differ\nwant %s\ngot %s", ownerTyped, compiled)
	}
	var baseline bytes.Buffer
	if err := json.Compact(&baseline, []byte(ownerTyped)); err != nil {
		t.Fatal(err)
	}
	wire, _ := json.Marshal(map[string]string{"c": ownerProgram})
	beforePack, rest, _ := strings.Cut(ownerProgram, "\npack\n")
	pack, afterPack, _ := strings.Cut(rest, "\nend\n")
	shortProgram := beforePack + "\npack " + strings.ReplaceAll(pack, "\n", " ") + "\n" + afterPack
	shortNative, err := CompileRequest(shortProgram)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(shortNative, &lowered); err != nil {
		t.Fatal(err)
	}
	delete(lowered, "id")
	delete(lowered, "title")
	if !reflect.DeepEqual(typed, lowered) {
		t.Fatal("inline pack changed native actions")
	}
	shortWire, _ := json.Marshal(map[string]string{"c": shortProgram})
	t.Logf("owner arguments: typed=%d compact=%d bytes (not tokens)", baseline.Len(), len(wire))
	if os.Getenv("TASKDECK_UCP_TOKEN_CORPUS") == "1" {
		numeric := strings.NewReplacer("\ndir ", "\n0 ", "\npack ", "\n1 ", "\nsearch-r ", "\n2 ", "\nfind ", "\n3 ", "\ncmd ", "\n4 ").Replace("\n" + shortProgram)[1:]
		numericWire, _ := json.Marshal(map[string]string{"c": numeric})
		for _, pair := range [][3]string{{"collect.args.owner", baseline.String(), string(shortWire)}, {"collect.args.pack_dialect", string(wire), string(shortWire)}, {"collect.args.freeform_unnegotiated", string(shortWire), shortProgram}, {"collect.args.numeric_experimental", string(shortWire), string(numericWire)}} {
			data, _ := json.Marshal(pair)
			t.Logf("UCP_PAIR %s", data)
		}
	}
}
