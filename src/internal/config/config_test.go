package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadConfigValidAndBOM(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "manual.config.json")
	raw := "\xEF\xBB\xBF" + `{
		"title": "排班系統使用說明書",
		"subtitle": "護理排班指南",
		"org": "資訊部",
		"author": "文件組",
		"versionDate": "2026-12-11",
		"url": "https://example.org",
		"accentColor": "#028090",
		"terms": {"舊詞": "新詞", "禁詞": null},
		"extraKey": "ignored"
	}`
	if err := os.WriteFile(cfgPath, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(cfgPath)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.AccentColor != "028090" {
		t.Errorf("accentColor = %q, want 028090", cfg.AccentColor)
	}
	if cfg.ChaptersDir != "chapters" || cfg.BodyFontEastAsia != "微軟正黑體" {
		t.Errorf("defaults not preserved: %+v", cfg)
	}
	if len(cfg.UnknownKeys) != 1 || cfg.UnknownKeys[0] != "extraKey" {
		t.Errorf("unknown keys = %v, want [extraKey]", cfg.UnknownKeys)
	}
	if cfg.Terms["禁詞"] != nil {
		t.Errorf("expected nil pointer for banned term")
	}
	if cfg.Terms["舊詞"] == nil || *cfg.Terms["舊詞"] != "新詞" {
		t.Errorf("unexpected replacement term: %v", cfg.Terms["舊詞"])
	}
}

func TestLoadConfigErrors(t *testing.T) {
	dir := t.TempDir()
	if _, err := LoadConfig(filepath.Join(dir, "missing.json")); err == nil {
		t.Error("expected error for missing config")
	}

	cases := []struct {
		name string
		body string
		want string
	}{
		{"bad json", "{bad", "不是有效的 JSON"},
		{"non-object", "null", "最外層必須是物件"},
		{"bad color", `{"title":"OK","accentColor":"XYZ"}`, "accentColor"},
		{"empty title", `{"title":"  "}`, "title"},
		{"invalid filename char", `{"title":"a/b"}`, "title"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := filepath.Join(dir, tc.name+".json")
			_ = os.WriteFile(p, []byte(tc.body), 0o644)
			_, err := LoadConfig(p)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("got err=%v, want substring %q", err, tc.want)
			}
		})
	}
}

func TestLoadStyleValidAndErrors(t *testing.T) {
	dir := t.TempDir()
	// Missing file -> defaults
	st, err := LoadStyle(filepath.Join(dir, "absent.json"))
	if err != nil {
		t.Fatalf("missing style should return defaults: %v", err)
	}
	if st.MarginCm != 2.2 || st.CharsPerCm() != 60 {
		t.Errorf("unexpected defaults: margin=%v chars=%v", st.MarginCm, st.CharsPerCm())
	}

	p := filepath.Join(dir, "manual.style.json")
	_ = os.WriteFile(p, []byte(`{
		"_comment": "ok",
		"bodySize": 12,
		"lineSpacing": 1.5,
		"marginCm": 1.5,
		"align": "left",
		"tableCellMarginTwips": [40, 80, 40, 80],
		"highlightUnderlineColor": "#f4b400",
		"highlightBold": true,
		"tableModern": true,
		"unusedFlag": 1
	}`), 0o644)
	st, err = LoadStyle(p)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if st.HighlightUnderlineColor != "F4B400" || !st.TableModern || st.Align != "left" {
		t.Errorf("unexpected parsed style: %+v", st)
	}
	if st.TableCellMarginTwips != [4]int{40, 80, 40, 80} {
		t.Errorf("margins = %v", st.TableCellMarginTwips)
	}
	if st.CharsPerCm() >= 60 {
		t.Errorf("12pt 1.5 spacing should fit fewer chars/cm than 60, got %d", st.CharsPerCm())
	}
	if len(st.UnknownKeys) != 1 || st.UnknownKeys[0] != "unusedFlag" {
		t.Errorf("unknown keys = %v", st.UnknownKeys)
	}

	badCases := []string{
		`{"align": "justify"}`,
		`{"citeColor": "12345"}`,
		`{"highlightUnderlineColor": "GGGGGG"}`,
		`{"tableCellMarginTwips": [1, 2]}`,
		`{"tableCellMarginTwips": [-1, 0, 0, 0]}`,
	}
	for i, body := range badCases {
		bp := filepath.Join(dir, "bad-"+string(rune('a'+i))+".json")
		_ = os.WriteFile(bp, []byte(body), 0o644)
		if _, err := LoadStyle(bp); err == nil {
			t.Errorf("case %d (%s): expected error", i, body)
		}
	}
}

func TestDarkerAndResolvePath(t *testing.T) {
	if got := Darker("028090", 0.75); got != "01606C" {
		t.Errorf("Darker(028090, 0.75) = %q, want 01606C", got)
	}
	if got := Darker("bad", 0.75); got != "bad" {
		t.Errorf("Darker(bad) = %q", got)
	}
	abs := ResolvePath("/base/dir", "chapters")
	if !strings.HasSuffix(filepath.ToSlash(abs), "base/dir/chapters") {
		t.Errorf("ResolvePath = %q", abs)
	}
	if ResolvePath("/base", "") != "" {
		t.Error("expected empty for empty rel")
	}
}
