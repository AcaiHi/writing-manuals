package checker

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AcaiHi/writing-manuals/internal/config"
)

func makeTestPNG(t *testing.T, p string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 120, 80))
	for y := 0; y < 80; y++ {
		for x := 0; x < 120; x++ {
			img.Set(x, y, color.RGBA{200, 220, 230, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func setupProject(t *testing.T) (string, config.ManualConfig) {
	t.Helper()
	root := t.TempDir()
	manual := filepath.Join(root, "docs", "manual")
	chDir := filepath.Join(manual, "chapters")
	figDir := filepath.Join(manual, "figures")
	_ = os.MkdirAll(chDir, 0o755)
	_ = os.MkdirAll(figDir, 0o755)
	makeTestPNG(t, filepath.Join(figDir, "01-login.png"))
	makeTestPNG(t, filepath.Join(figDir, "01-home.png"))

	cfg := config.DefaultConfig()
	cfg.Title = "範例說明書"
	cfg.BaseDir = manual
	rep := "新系統"
	cfg.Terms = map[string]*string{"舊系統": &rep, "禁用詞": nil}
	return root, cfg
}

func TestCheckerCleanAndManifestAnnotations(t *testing.T) {
	root, cfg := setupProject(t)
	chDir := filepath.Join(cfg.BaseDir, "chapters")

	// capturing-journeys manifest.json with uppercase A/B keys
	manifest := filepath.Join(root, "docs", "ui-inventory", "manifest.json")
	_ = os.MkdirAll(filepath.Dir(manifest), 0o755)
	_ = os.WriteFile(manifest, []byte(`{
		"screens": [
			{"id": "01-login", "boxes": {"A": {"x": 1, "y": 1}, "B": {"x": 2, "y": 2}}}
		]
	}`), 0o644)

	// figure-plan.md (8 cols)
	planPath := filepath.Join(cfg.BaseDir, "figure-plan.md")
	_ = os.WriteFile(planPath, []byte(strings.Join([]string{
		"| 章 | 圖號 | 圖名 | id | 說明 | 分類 | 故事時點 | 標註 |",
		"|---|---|---|---|---|---|---|---|",
		"| 1 登入 | 圖 1.1 | 登入畫面 | 01-login | 登入頁 | 放入 | C0 | (a)帳號 (b)登入 |",
		"| 1 | 圖 1.2 | 載入中 | 01-home | 載入 | 只拍不放 | C0 | — |",
	}, "\n")), 0o644)

	// photo-credits.md
	credPath := filepath.Join(cfg.BaseDir, "photo-credits.md")
	_ = os.WriteFile(credPath, []byte(strings.Join([]string{
		"| File | URL | Author | License |",
		"|---|---|---|---|",
		"| 示範圖_01.jpg | https://example.org/p1 | 示範作者 | CC BY 4.0 |",
		"| 背景_02.jpg | https://example.org/p2 | 無名 | CC0 |",
	}, "\n")), 0o644)

	cfg.Annotations = "../ui-inventory/manifest.json"
	cfg.FigurePlan = "figure-plan.md"
	cfg.PhotoCredits = "photo-credits.md"

	_ = os.WriteFile(filepath.Join(chDir, "00-前言.md"), []byte(
		"# 前言\n\n"+
			"判斷式 `a == b` 或引用「==」不會誤報，==重要提醒== 正常通過。\n",
	), 0o644)
	_ = os.WriteFile(filepath.Join(chDir, "01-登入.md"), []byte(
		"# 第 1 章 登入\n\n"+
			"## 1.1 登入流程\n\n"+
			"### 1.1.1 帳號輸入\n\n"+
			"輸入帳號 (a) 並點擊「登入」(b) 按鈕 (圖 1.1)。\n\n"+
			"![](../figures/01-login.png)\n\n"+
			"圖 1.1. 登入畫面\n\n"+
			"> 照片來源：示範圖，示範作者，CC BY 4.0，https://example.org/p1\n\n"+
			"| 欄位 | 說明 |\n|---|---|\n| 帳號 | 必填 |\n",
	), 0o644)

	rep, err := Run(cfg, Options{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(rep.Issues) != 0 {
		t.Fatalf("expected 0 issues, got:\n%s", FormatReport(rep))
	}
	out := FormatReport(rep)
	if !strings.Contains(out, "TOTAL 0 issues; chapters 2; tables 1; figures defined 1; images used 1") {
		t.Errorf("unexpected summary: %s", out)
	}
}

func TestCheckerCatchesAllViolationKindsAndFix(t *testing.T) {
	_, cfg := setupProject(t)
	chDir := filepath.Join(cfg.BaseDir, "chapters")

	// Missing 00- chapter, wrong section number, unclosed ==, spacing, half-width punct, full-width parens, old format, subfig, term, bad table, unused figure, missing ref
	_ = os.WriteFile(filepath.Join(chDir, "02-錯誤示範.md"), []byte(strings.Join([]string{
		"# 第 1 章 檔號不符",
		"",
		"## 2.2 跳號節",
		"### 2.1.2 錯層小節",
		"",
		"這是舊系統與禁用詞，而且共3筆,完成（後台）加上 ==未閉合。",
		"引用不存在的 圖 2.9 以及 【圖 1】 與 圖 2.1(a)。",
		"",
		"| 單欄 |",
		"|---|---|",
		"| ![img](x.png) | 超過欄數 |",
		"",
		"![](../figures/01-login.png)",
		"",
		"圖 2.1. 這個圖名刻意寫得非常非常非常非常非常超過二十個字元",
		"",
		"> 照片來源：缺少欄位的來源",
	}, "\n")+"\n"), 0o644)

	rep, err := Run(cfg, Options{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	seenKinds := map[string]bool{}
	for _, iss := range rep.Issues {
		seenKinds[iss.Kind] = true
	}
	for _, want := range []string{"order", "heading", "format", "subfig", "table", "caption", "credit", "term", "typo", "spacing", "ref"} {
		if !seenKinds[want] {
			t.Errorf("expected issue kind %q, got kinds=%v\n%s", want, seenKinds, FormatReport(rep))
		}
	}

	// Test --fix rewrites full-width parens outside 「」/`code`
	fixed := FixParens("系統（後台）與「保留（原樣）」和 `code（保留）` 測試")
	wantFixed := "系統 (後台) 與「保留（原樣）」和 `code（保留）` 測試"
	if fixed != wantFixed {
		t.Errorf("FixParens = %q, want %q", fixed, wantFixed)
	}
}

func TestCheckerLegacyBoxesRangeRefsAndPlanViolations(t *testing.T) {
	root, cfg := setupProject(t)
	chDir := filepath.Join(cfg.BaseDir, "chapters")
	figDir := filepath.Join(cfg.BaseDir, "figures")
	makeTestPNG(t, filepath.Join(figDir, "01-extra.png"))

	// Legacy *.boxes.json glob
	boxesDir := filepath.Join(root, "docs", "ui-inventory", "states")
	_ = os.MkdirAll(boxesDir, 0o755)
	_ = os.WriteFile(filepath.Join(boxesDir, "auth.boxes.json"), []byte(`{
		"01-login": {"a": {"label": "帳號框"}, "b": {"label": "登入鈕"}}
	}`), 0o644)

	// Figure plan with 放入 unused + 只拍不放 used + missing from plan
	planPath := filepath.Join(cfg.BaseDir, "figure-plan.md")
	_ = os.WriteFile(planPath, []byte(strings.Join([]string{
		"| 章 | 圖號 | 圖名 | id | 說明 | 分類 | 故事時點 | 標註 |",
		"|---|---|---|---|---|---|---|---|",
		"| 1 | 圖 1.1 | 登入 | 01-login | 登入 | 放入 | C0 | (a)(b) |",
		"| 1 | 圖 1.2 | 備用 | 01-home | 備用 | 只拍不放 | C0 | — |",
		"| 1 | 圖 1.3 | 未使用 | 01-missing | 未用 | 放入 | C0 | — |",
	}, "\n")), 0o644)

	cfg.Annotations = "../ui-inventory/states/*.boxes.json"
	cfg.FigurePlan = "figure-plan.md"

	_ = os.WriteFile(filepath.Join(chDir, "00-前言.md"), []byte("# 前言\n\n說明。\n"), 0o644)
	_ = os.WriteFile(filepath.Join(chDir, "01-操作.md"), []byte(strings.Join([]string{
		"# 第 1 章 操作",
		"",
		"請見 圖 1.1 至 1.3 說明 (a) 欄位。",
		"",
		"![](../figures/01-login.png)",
		"",
		"圖 1.1. 登入畫面",
		"",
		"![](../figures/01-home.png)",
		"",
		"圖 1.2. 首頁畫面",
		"",
		"![](../figures/01-extra.png)",
		"",
		"圖 1.3. 未計畫畫面",
	}, "\n")+"\n"), 0o644)

	rep, err := Run(cfg, Options{Fix: true})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	out := FormatReport(rep)
	for _, want := range []string{"標註 (b)", "只拍不放", "不在圖表計畫中", "計畫放入但未使用"} {
		if !strings.Contains(out, want) {
			t.Errorf("expected %q in report:\n%s", want, out)
		}
	}
}

func BenchmarkCheckManual(b *testing.B) {
	root := b.TempDir()
	manual := filepath.Join(root, "docs", "manual")
	chDir := filepath.Join(manual, "chapters")
	figDir := filepath.Join(manual, "figures")
	_ = os.MkdirAll(chDir, 0o755)
	_ = os.MkdirAll(figDir, 0o755)

	img := image.NewRGBA(image.Rect(0, 0, 64, 40))
	var pngBuf bytes.Buffer
	_ = png.Encode(&pngBuf, img)
	_ = os.WriteFile(filepath.Join(figDir, "fig-01.png"), pngBuf.Bytes(), 0o644)

	_ = os.WriteFile(filepath.Join(chDir, "00-前言.md"), []byte("# 前言\n\n本手冊說明系統功能。\n"), 0o644)
	var ch strings.Builder
	ch.WriteString("# 第 1 章 操作\n\n## 1.1 總覽\n\n請參考畫面操作說明 (圖 1.1)。\n\n![](../figures/fig-01.png)\n\n圖 1.1. 總覽畫面\n\n")
	for i := 0; i < 60; i++ {
		ch.WriteString("這是一段用來量測檢查器吞吐量的標準中文段落，包含 `code == 1` 與 ==重點強調== 以及 100 筆資料。\n\n")
	}
	_ = os.WriteFile(filepath.Join(chDir, "01-操作.md"), []byte(ch.String()), 0o644)

	cfg := config.DefaultConfig()
	cfg.BaseDir = manual
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rep, err := Run(cfg, Options{})
		if err != nil || len(rep.Issues) != 0 {
			b.Fatalf("bench check failed: err=%v issues=%d", err, len(rep.Issues))
		}
	}
}
