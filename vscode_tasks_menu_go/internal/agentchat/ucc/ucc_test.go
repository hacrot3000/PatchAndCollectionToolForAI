package ucc

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestUCCNimFiveActionSample(t *testing.T) {
	prog := `dir C server/classes
dir F C/features
dir B F/newBuff
dir D docs
dir S shared
pack
 C/BufferClass.nim
 F/customHeroDataInitAndDestroy.nim
 S/shared_enum.nim
end
search-r server shared ctx=4 max=1200 coverage must
(?i)receivedDamage|barrierHP
find . max=40 collect "*.nimble"
cmd timeout=30 bytes=4096 wc -c D/battle.nim
`
	body, err := CompileRequest(prog)
	if err != nil {
		t.Fatal(err)
	}
	var root map[string]any
	if err := json.Unmarshal(body, &root); err != nil {
		t.Fatal(err)
	}
	actions := root["actions"].([]any)
	if len(actions) != 4 {
			t.Fatalf("expected 4 actions, got %d", len(actions))
	}
	pack := actions[0].(map[string]any)
	if pack["type"] != "pack" {
		t.Fatalf("first action must be pack: %#v", pack)
	}
	paths := pack["paths"].([]any)
	if len(paths) != 3 {
		t.Fatalf("expected 3 pack paths, got %d", len(paths))
	}
	search := actions[1].(map[string]any)
	if search["query"] == nil || !strings.Contains(search["query"].(string), "receivedDamage") {
		t.Fatalf("search query missing: %#v", search)
	}
	if search["must_find"] != true || search["report_coverage"] != true {
		t.Fatalf("search flags not preserved: %#v", search)
	}
	cmd := actions[3].(map[string]any)
	argv := cmd["argv"].([]any)
	if len(argv) < 2 || argv[0] != "wc" {
		t.Fatalf("cmd argv not preserved: %#v", argv)
	}
}

func TestUCCRejectsUnknownVerb(t *testing.T) {
	if _, err := Parse("explode .\n"); err == nil {
		t.Fatal("expected reject")
	}
}
