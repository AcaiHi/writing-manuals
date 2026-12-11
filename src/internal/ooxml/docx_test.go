package ooxml

import (
	"archive/zip"
	"bytes"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AcaiHi/writing-manuals/internal/config"
)

func writeSamplePNG(t *testing.T, path string, w, h int) {
	t.Helper()
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{180, 210, 225, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readZipPart(t *testing.T, docxPath, part string) string {
	t.Helper()
	zr, err := zip.OpenReader(docxPath)
	if err != nil {
		t.Fatalf("open zip %s: %v", docxPath, err)
	}
	defer zr.Close()
	for _, f := range zr.File {
		if f.Name == part {
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			defer rc.Close()
			b, err := io.ReadAll(rc)
			if err != nil {
				t.Fatal(err)
			}
			return string(b)
		}
	}
	t.Fatalf("part %q not found in %s", part, docxPath)
	return ""
}

func TestBuildDOCXPureTextAndModernTable(t *testing.T) {
	dir := t.TempDir()
	chDir := filepath.Join(dir, "chapters")
	figDir := filepath.Join(dir, "figures")
	_ = os.MkdirAll(chDir, 0o755)
	writeSamplePNG(t, filepath.Join(figDir, "01-screen.png"), 1280, 800)

	ch0 := filepath.Join(chDir, "00-前言.md")
	ch1 := filepath.Join(chDir, "01-操作.md")
	_ = os.WriteFile(ch0, []byte(strings.Join([]string{
		"# 前言",
		"",
		"這一段包含 ==重要規則== 與 `inline_code`。",
		"",
		"> 注意：請先備份資料。",
		"",
		"| 欄位 | 網址 | 說明 |",
		"|---|---|---|",
		"| 首頁 | `https://example.org/long/path/manual` | 這是 ==重點== 欄位<br>第二行說明 |",
		"| 備註 | 選填 | 一般文字說明 |",
		"",
		"問：怎麼開始？",
		"",
		"答：照步驟登入即可。",
	}, "\n")+"\n"), 0o644)

	_ = os.WriteFile(ch1, []byte(strings.Join([]string{
		"# 第 1 章 操作",
		"",
		"## 1.1 基本畫面",
		"",
		"### 1.1.1 登入步驟",
		"",
		"點選登入 (圖 1.1)。",
		"",
		"![](../figures/01-screen.png)",
		"",
		"圖 1.1. 系統登入頁",
		"",
		"> 照片來源：範例圖，作者甲，CC BY 4.0，https://example.org/pic",
		"",
		"## 本章重點",
		"",
		"整理本章操作要點。",
	}, "\n")+"\n"), 0o644)

	cfg := config.DefaultConfig()
	cfg.Title = "測試系統說明書"
	cfg.Subtitle = "完整操作指南"
	cfg.Org = "範例單位"
	cfg.Author = "測試作者"
	cfg.VersionDate = "2026-12-11"
	cfg.URL = "https://example.org"
	cfg.BaseDir = dir

	style := config.DefaultStyle()
	style.HighlightUnderlineColor = "F4B400"
	style.HighlightBold = true
	style.TableModern = true

	files := []string{ch0, ch1}
	if err := Preflight(files); err != nil {
		t.Fatalf("Preflight failed: %v", err)
	}

	outDocx := filepath.Join(dir, "out.docx")
	res, err := BuildDOCX(outDocx, cfg, style, files, map[string]int{"前言": 3, "第 1 章 操作": 4})
	if err != nil {
		t.Fatalf("BuildDOCX failed: %v", err)
	}
	if res.ImageCount != 1 {
		t.Errorf("ImageCount = %d, want 1", res.ImageCount)
	}

	stylesXML := readZipPart(t, outDocx, "word/styles.xml")
	settingsXML := readZipPart(t, outDocx, "word/settings.xml")
	docXML := readZipPart(t, outDocx, "word/document.xml")
	relsXML := readZipPart(t, outDocx, "word/_rels/document.xml.rels")
	coreXML := readZipPart(t, outDocx, "docProps/core.xml")

	// Core pure-text invariants
	for _, must := range []string{
		`<w:overflowPunct w:val="0"/>`,
		`<w:snapToGrid w:val="0"/>`,
		`w:eastAsia="微軟正黑體"`,
		`w:eastAsia="zh-TW"`,
		`w:firstLineChars="200"`,
	} {
		if !strings.Contains(stylesXML, must) {
			t.Errorf("styles.xml missing %q", must)
		}
	}
	if !strings.Contains(settingsXML, `<w:doNotExpandShiftReturn/>`) {
		t.Error("settings.xml missing doNotExpandShiftReturn")
	}
	if strings.Contains(docXML, "w:docGrid") {
		t.Error("document.xml must not contain w:docGrid")
	}
	if strings.Contains(docXML, "Heading1") || strings.Contains(docXML, "Heading2") {
		t.Error("document.xml must use Normal style only, no Word heading styles")
	}
	// Highlight, modern table, FAQ hanging indent, picture outline, TOC real pages, photo credit hyperlink
	for _, must := range []string{
		`<w:u w:val="thick" w:color="F4B400"/>`,
		`w:fill="EBF5F7"`,
		`w:fill="F8FAFC"`,
		`w:hangingChars="200"`,
		`<a:ln w="12700">`,
		`<wp:effectExtent l="6350" t="6350" r="6350" b="6350"/>`,
		`w:leader="dot"`,
		`>3</w:t>`,
		`>4</w:t>`,
		`照片來源：`,
	} {
		if !strings.Contains(docXML, must) {
			t.Errorf("document.xml missing %q", must)
		}
	}
	if !strings.Contains(relsXML, `Target="https://example.org/pic" TargetMode="External"`) {
		t.Error("document.xml.rels missing photo credit hyperlink")
	}
	if !strings.Contains(coreXML, `<dc:creator>測試作者</dc:creator>`) {
		t.Error("core.xml missing author")
	}
}

func TestBuildDOCXClassicTableAndPreflightErrors(t *testing.T) {
	dir := t.TempDir()
	chDir := filepath.Join(dir, "chapters")
	figDir := filepath.Join(dir, "figures")
	_ = os.MkdirAll(chDir, 0o755)
	writeSamplePNG(t, filepath.Join(figDir, "tall.png"), 400, 2000) // triggers maxImageHeight scaling

	ch0 := filepath.Join(chDir, "00-前言.md")
	_ = os.WriteFile(ch0, []byte(
		"# 前言\n\n"+
			"| 短欄 | 超長內容欄位文字測試 |\n|---|---|\n| 甲 | 這是一段非常長的表格說明文字用來測試經典表格二分法欄寬分配邏輯與自動換行行為 |\n\n"+
			"![](../figures/tall.png)\n\n圖 0.1. 長圖\n",
	), 0o644)

	cfg := config.DefaultConfig()
	cfg.BaseDir = dir
	style := config.DefaultStyle() // TableModern=false classic table
	outDocx := filepath.Join(dir, "classic.docx")
	if _, err := BuildDOCX(outDocx, cfg, style, []string{ch0}, nil); err != nil {
		t.Fatalf("classic build failed: %v", err)
	}
	docXML := readZipPart(t, outDocx, "word/document.xml")
	if strings.Contains(docXML, `w:fill="EBF5F7"`) {
		t.Error("classic table should not add modern shading")
	}
	if !strings.Contains(docXML, `w:color="808080"`) {
		t.Error("classic table missing 808080 borders")
	}

	// Preflight must reject duplicate image usage
	chDup := filepath.Join(chDir, "01-重複.md")
	_ = os.WriteFile(chDup, []byte("# 第 1 章 重複\n\n![](../figures/tall.png)\n\n圖 1.1. 重複圖\n"), 0o644)
	if err := Preflight([]string{ch0, chDup}); err == nil || !strings.Contains(err.Error(), "重複使用") {
		t.Errorf("expected duplicate image error, got: %v", err)
	}

	// Preflight must reject missing image
	chMiss := filepath.Join(chDir, "02-缺圖.md")
	_ = os.WriteFile(chMiss, []byte("# 第 2 章 缺圖\n\n![](../figures/nope.png)\n\n圖 2.1. 缺圖\n"), 0o644)
	if err := Preflight([]string{chMiss}); err == nil || !strings.Contains(err.Error(), "圖片不存在") {
		t.Errorf("expected missing image error, got: %v", err)
	}
}

func TestWriteInlineSpansMultipleBackticksWithEquals(t *testing.T) {
	dir := t.TempDir()
	chDir := filepath.Join(dir, "chapters")
	_ = os.MkdirAll(chDir, 0o755)

	ch0 := filepath.Join(chDir, "00-前言.md")
	_ = os.WriteFile(ch0, []byte(strings.Join([]string{
		"# 前言",
		"",
		"純程式碼條件 `status == 1` 或 `a == b` 不可觸發螢光筆。",
		"",
		"混用情境：`status == 1` 時請務必 ==先核對欄位== 再確認 `a == b`。",
		"",
		"高亮內含程式碼：==條件 `x == 1` 必須成立==。",
	}, "\n")+"\n"), 0o644)

	cfg := config.DefaultConfig()
	cfg.BaseDir = dir
	style := config.DefaultStyle()
	style.HighlightUnderlineColor = "F4B400"
	style.HighlightBold = true

	outDocx := filepath.Join(dir, "backtick-eq.docx")
	if _, err := BuildDOCX(outDocx, cfg, style, []string{ch0}, nil); err != nil {
		t.Fatalf("BuildDOCX failed: %v", err)
	}
	docXML := readZipPart(t, outDocx, "word/document.xml")

	// Backticks must all be stripped cleanly, never leaked into document.xml
	if strings.Contains(docXML, "`") {
		t.Errorf("document.xml leaked backticks:\n%s", docXML)
	}
	// Exactly 2 highlighted runs: "先核對欄位" and "條件 x == 1 必須成立"
	if got := strings.Count(docXML, `<w:u w:val="thick" w:color="F4B400"/>`); got != 2 {
		t.Errorf("thick F4B400 underline count = %d, want 2", got)
	}
	for _, want := range []string{
		`純程式碼條件 status == 1 或 a == b 不可觸發螢光筆。`,
		`>先核對欄位</w:t>`,
		`>條件 x == 1 必須成立</w:t>`,
	} {
		if !strings.Contains(docXML, want) {
			t.Errorf("document.xml missing expected rendered text %q", want)
		}
	}
}

func BenchmarkBuildDOCX(b *testing.B) {
	dir := b.TempDir()
	chDir := filepath.Join(dir, "chapters")
	figDir := filepath.Join(dir, "figures")
	_ = os.MkdirAll(chDir, 0o755)
	_ = os.MkdirAll(figDir, 0o755)

	img := image.NewRGBA(image.Rect(0, 0, 640, 400))
	var pngBuf bytes.Buffer
	_ = png.Encode(&pngBuf, img)
	for i := 1; i <= 4; i++ {
		_ = os.WriteFile(filepath.Join(figDir, "fig"+string(rune('0'+i))+".png"), pngBuf.Bytes(), 0o644)
	}

	var files []string
	for c := 0; c <= 4; c++ {
		p := filepath.Join(chDir, "0"+string(rune('0'+c))+"-章節.md")
		var sb strings.Builder
		if c == 0 {
			sb.WriteString("# 前言\n\n本手冊為基準測試範例。\n\n")
		} else {
			sb.WriteString("# 第 " + string(rune('0'+c)) + " 章 操作\n\n## " + string(rune('0'+c)) + ".1 步驟\n\n")
			sb.WriteString("依步驟完成設定 ==重要檢查== (圖 " + string(rune('0'+c)) + ".1)。\n\n")
			sb.WriteString("![](../figures/fig" + string(rune('0'+c)) + ".png)\n\n")
			sb.WriteString("圖 " + string(rune('0'+c)) + ".1. 畫面\n\n")
			sb.WriteString("| 欄位 | 說明 |\n|---|---|\n| 項目 | 測試內容 |\n\n")
		}
		_ = os.WriteFile(p, []byte(sb.String()), 0o644)
		files = append(files, p)
	}

	cfg := config.DefaultConfig()
	cfg.BaseDir = dir
	style := config.DefaultStyle()
	style.HighlightUnderlineColor = "F4B400"
	style.TableModern = true
	outDocx := filepath.Join(dir, "bench.docx")

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := BuildDOCX(outDocx, cfg, style, files, nil); err != nil {
			b.Fatal(err)
		}
	}
}
