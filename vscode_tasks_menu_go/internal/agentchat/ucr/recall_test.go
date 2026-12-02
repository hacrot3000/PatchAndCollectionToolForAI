package ucr

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func TestRecallExcerptLineRange(t *testing.T) {
	content := []byte("one\ntwo\nthree\n")
	sum := sha256.Sum256(content)
	buf := new(bytes.Buffer)
	w := zip.NewWriter(buf)
	fw, _ := w.Create("sources/a.txt")
	_, _ = fw.Write(content)
	_ = w.Close()
	archive := filepath.Join(t.TempDir(), "recall.zip")
	if err := os.WriteFile(archive, buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.OpenReader(archive)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	m := Manifest{Files: []ManifestFile{{Path: "a.txt", ArchivePath: "sources/a.txt", SHA256: hex.EncodeToString(sum[:])}}}
	out, partial, err := RecallExcerpt(&zr.Reader, m, RecallRequest{Path: "a.txt", Start: 2, End: 2, MaxBytes: 4096})
	if err != nil || partial || out != "two" {
		t.Fatalf("recall=%q partial=%v err=%v", out, partial, err)
	}
}
