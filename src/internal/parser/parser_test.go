package parser

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestSplitRowAndTableSep(t *testing.T) {
	got := SplitRow(`| 名稱 | 值 A \| 值 B | 備註 |`)
	want := []string{"名稱", "值 A | 值 B", "備註"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("SplitRow = %#v, want %#v", got, want)
	}
	if !IsTableSep("|---|:---:|---:|") {
		t.Error("expected valid separator")
	}
	if IsTableSep("-----") {
		t.Error("row without pipe should not be a table separator")
	}
}

func TestParseBlocksAndIndexFigures(t *testing.T) {
	md := strings.Join([]string{
		"# 第 1 章 登入",
		"",
		"開啟首頁並輸入帳號密碼 (圖 1.1)。",
		"",
		"![](../figures/01-login.png)",
		"",
		"圖 1.1. 系統登入頁",
		"",
		"| 欄位 | 說明 |",
		"|---|---|",
		"| 帳號 | 必填 |",
		"",
		"結尾段落。",
	}, "\n")

	blocks := ParseBlocks(md)
	if len(blocks) != 6 {
		t.Fatalf("got %d blocks, want 6: %+v", len(blocks), blocks)
	}
	if blocks[4].Kind != BlockTable || len(blocks[4].Rows) != 2 {
		t.Fatalf("expected 2-row table at block 4, got %+v", blocks[4])
	}

	dir := t.TempDir()
	chPath := filepath.Join(dir, "01-登入.md")
	_ = os.WriteFile(chPath, []byte(md+"\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "README.md"), []byte("# ignore\n"), 0o644)

	files, err := ListChapterFiles(dir)
	if err != nil || len(files) != 1 {
		t.Fatalf("ListChapterFiles = %v, %v", files, err)
	}
	titles, err := ExtractTocTitles(files)
	if err != nil || len(titles) != 1 || titles[0] != "第 1 章 登入" {
		t.Fatalf("ExtractTocTitles = %v, %v", titles, err)
	}
	idx := IndexFigures(files)
	loc, ok := idx["1.1"]
	if !ok {
		t.Fatalf("figure 1.1 not indexed: %+v", idx)
	}
	if loc.Chapter != "01-登入.md" || loc.PrevParaLn != 3 || loc.ImageLine != 5 || loc.CaptionLn != 7 {
		t.Errorf("unexpected FigureLocation: %+v", loc)
	}
}

func BenchmarkParseBlocks(b *testing.B) {
	var sb strings.Builder
	sb.WriteString("# 第 1 章 壓力測試\n\n")
	for i := 0; i < 40; i++ {
		sb.WriteString("這是一段標準說明文字，搭配 `code` 與 ==重點提示== 以及參考 (圖 1.1)。\n\n")
		sb.WriteString("| 欄位 | 型別 | 說明 |\n|---|---|---|\n| 名稱 | string | 必填項目 |\n| 數量 | int | 正整數 |\n\n")
	}
	text := sb.String()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = ParseBlocks(text)
	}
}
