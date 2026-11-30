package ucr

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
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
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	m := Manifest{Files: []ManifestFile{{Path: "a.txt", ArchivePath: "sources/a.txt", SHA256: hex.EncodeToString(sum[:])}}}
	out, partial, err := RecallExcerpt(&zip.ReadCloser{Reader: *zr}, m, RecallRequest{Path: "a.txt", Start: 2, End: 2, MaxBytes: 4096})
	if err != nil || partial || out != "two" {
		t.Fatalf("recall=%q partial=%v err=%v", out, partial, err)
	}
}
