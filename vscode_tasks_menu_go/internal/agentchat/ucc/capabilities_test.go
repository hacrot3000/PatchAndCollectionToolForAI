package ucc

import (
	"strings"
	"testing"
)

func TestCompactCatalogNonEmpty(t *testing.T) {
	out := CompactCatalog()
	if !strings.Contains(out, "UCC ucc-1") || !strings.Contains(out, "pack=") {
		t.Fatalf("catalog: %q", out)
	}
}
