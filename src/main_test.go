package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setupCLISample(t *testing.T) (string, string) {
	t.Helper()
	root := t.TempDir()
	manual := filepath.Join(root, "docs", "manual")
	chDir := filepath.Join(manual, "chapters")
	figDir := filepath.Join(manual, "figures")
	_ = os.MkdirAll(chDir, 0o755)
	_ = os.MkdirAll(figDir, 0o755)

	img := image.NewRGBA(image.Rect(0, 0, 320, 200))
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	_ = os.WriteFile(filepath.Join(figDir, "01-home.png"), buf.Bytes(), 0o644)

	cfgPath := filepath.Join(manual, "manual.config.json")
	_ = os.WriteFile(cfgPath, []byte(`{
		"title": "CLI 測試手冊",
		"author": "自動化測試",
		"accentColor": "028090",
		"chaptersDir": "chapters",
		"figuresDir": "figures",
		"outDir": "."
	}`), 0o644)
	_ = os.WriteFile(filepath.Join(manual, "manual.style.json"), []byte(`{
		"highlightUnderlineColor": "F4B400",
		"tableModern": true
	}`), 0o644)
	_ = os.WriteFile(filepath.Join(chDir, "00-前言.md"), []byte(
		"# 前言\n\n本手冊說明系統（後台）與 ==重要提示==，程式碼 `x == 1` 不誤報。\n",
	), 0o644)
	_ = os.WriteFile(filepath.Join(chDir, "01-首頁.md"), []byte(
		"# 第 1 章 首頁\n\n檢視系統首頁 (圖 1.1)。\n\n![](../figures/01-home.png)\n\n圖 1.1. 系統首頁\n",
	), 0o644)
	return root, cfgPath
}

func TestCLIVersionHelpAndUnknown(t *testing.T) {
	var out, errBuf bytes.Buffer
	if code := run([]string{"version"}, &out, &errBuf); code != 0 || !strings.Contains(out.String(), "wumanual ") {
		t.Fatalf("version failed: code=%d out=%q", code, out.String())
	}
	out.Reset()
	if code := run([]string{"--help"}, &out, &errBuf); code != 0 || !strings.Contains(out.String(), "wumanual build") {
		t.Fatalf("help failed: code=%d out=%q", code, out.String())
	}
	if code := run([]string{"unknown-cmd"}, &out, &errBuf); code != 1 {
		t.Fatalf("unknown cmd expected exit 1, got %d", code)
	}
}

func TestCLICheckFixAndBuildNoPDF(t *testing.T) {
	_, cfgPath := setupCLISample(t)

	// 1. check detects full-width parens in 00-前言.md
	var out, errBuf bytes.Buffer
	if code := run([]string{"check", "--config", cfgPath}, &out, &errBuf); code != 1 {
		t.Fatalf("expected check to fail on full-width parens, got code=%d out=%s err=%s", code, out.String(), errBuf.String())
	}

	// 2. check --fix resolves full-width parens
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"check", "--fix", "--config", cfgPath}, &out, &errBuf); code != 0 {
		t.Fatalf("check --fix failed: code=%d out=%s err=%s", code, out.String(), errBuf.String())
	}

	// 3. check --json returns valid JSON with 0 issues
	out.Reset()
	if code := run([]string{"check", "--json", "--config", cfgPath}, &out, &errBuf); code != 0 {
		t.Fatalf("check --json failed: code=%d out=%s", code, out.String())
	}
	var parsed map[string]any
	if err := json.Unmarshal(out.Bytes(), &parsed); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, out.String())
	}

	// 4. build --no-pdf with --suffix produces DOCX cleanly
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"build", "--config", cfgPath, "--no-pdf", "--suffix", "preview"}, &out, &errBuf); code != 0 {
		t.Fatalf("build --no-pdf failed: code=%d out=%s err=%s", code, out.String(), errBuf.String())
	}
	outDocx := filepath.Join(filepath.Dir(cfgPath), "CLI 測試手冊-preview.docx")
	if _, err := os.Stat(outDocx); err != nil {
		t.Fatalf("expected output docx at %s: %v", outDocx, err)
	}
}

func TestCLIErrorBranchesAndFlagReordering(t *testing.T) {
	dir := t.TempDir()
	var out, errBuf bytes.Buffer

	// Empty args prints usage and returns 0
	if code := run(nil, &out, &errBuf); code != 0 {
		t.Fatalf("empty args expected 0, got %d", code)
	}
	// Invalid --on-locked value
	if code := run([]string{"build", "--on-locked", "overwrite"}, &out, &errBuf); code != 1 {
		t.Fatalf("invalid --on-locked expected 1, got %d", code)
	}
	// Missing config on build / check / blank
	missingCfg := filepath.Join(dir, "nope.json")
	if code := run([]string{"build", "--config", missingCfg, "--no-pdf"}, &out, &errBuf); code != 1 {
		t.Fatalf("missing config build expected 1, got %d", code)
	}
	if code := run([]string{"check", "--config", missingCfg}, &out, &errBuf); code != 1 {
		t.Fatalf("missing config check expected 1, got %d", code)
	}
	if code := run([]string{"blank", filepath.Join(dir, "missing.pdf"), "--config", missingCfg}, &out, &errBuf); code != 1 {
		t.Fatalf("missing pdf blank expected 1, got %d", code)
	}

	// Flag reordering puts flags before positional args
	reordered := reorderFlags([]string{"demo.pdf", "--threshold", "12", "--verify"}, map[string]bool{"--threshold": true})
	if len(reordered) != 4 || reordered[0] != "--threshold" || reordered[3] != "demo.pdf" {
		t.Errorf("unexpected reorderFlags result: %v", reordered)
	}
}
