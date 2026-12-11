package wordbridge

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveOutputPathsLockHandling(t *testing.T) {
	dir := t.TempDir()
	lockedSet := map[string]bool{
		filepath.Join(dir, "手冊.pdf"):        true,
		filepath.Join(dir, "手冊-draft.docx"): true,
	}
	checker := func(p string) bool { return lockedSet[p] }

	// fail mode reports busy files and does not switch
	d, p, busy, switched := ResolveOutputPaths(dir, "手冊", "fail", "", checker)
	if switched || len(busy) != 1 || busy[0] != p {
		t.Fatalf("fail mode: d=%s p=%s busy=%v switched=%v", d, p, busy, switched)
	}

	// suffix mode automatically skips locked draft and selects draft-2
	d2, p2, busy2, switched2 := ResolveOutputPaths(dir, "手冊", "suffix", "", checker)
	if !switched2 || len(busy2) != 0 {
		t.Fatalf("suffix mode: busy=%v switched=%v", busy2, switched2)
	}
	if filepath.Base(d2) != "手冊-draft-2.docx" || filepath.Base(p2) != "手冊-draft-2.pdf" {
		t.Errorf("unexpected switched paths: %s, %s", d2, p2)
	}

	// explicit suffix when unlocked
	d3, _, busy3, switched3 := ResolveOutputPaths(dir, "手冊", "fail", "preview", func(string) bool { return false })
	if switched3 || len(busy3) != 0 || filepath.Base(d3) != "手冊-preview.docx" {
		t.Errorf("explicit suffix: d=%s busy=%v switched=%v", d3, busy3, switched3)
	}
}

func TestIsLockedAndUTF16Encoding(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "nope.pdf")
	if IsLocked(missing) {
		t.Error("missing file should not be reported locked")
	}
	normal := filepath.Join(dir, "ok.txt")
	_ = os.WriteFile(normal, []byte("hello"), 0o644)
	if IsLocked(normal) {
		t.Error("writable file should not be reported locked")
	}

	enc := encodeUTF16LEBase64("ABC")
	if enc == "" || !strings.HasSuffix(enc, "=") && len(enc) < 4 {
		t.Errorf("unexpected base64: %q", enc)
	}
	if !strings.Contains(SumatraHint, "SumatraPDF") {
		t.Error("SumatraHint should mention SumatraPDF")
	}
}
