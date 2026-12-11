package blank

import (
	"image"
	"image/color"
	"math"
	"strings"
	"testing"
)

func makeSyntheticPage(w, h int, darkBands [][2]int) *image.Gray {
	img := image.NewGray(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetGray(x, y, color.Gray{Y: 255})
		}
	}
	for _, band := range darkBands {
		for y := band[0]; y < band[1] && y < h; y++ {
			for x := 20; x < w-20; x++ {
				img.SetGray(x, y, color.Gray{Y: 40})
			}
		}
	}
	return img
}

func TestAnalyzeGrayImageTrailAndInternalGap(t *testing.T) {
	// A4 height 841.89 pt at 50 DPI -> ~585 px tall; margin 2.2 cm -> ~43 px top/bottom -> text box ~499 px
	h := 585
	w := 413
	// Dark band near top (50..200), internal gap (200..260 = 60 px ~ 3.05 cm >= 1.2 cm), dark band (260..420), trailing blank (420..542 = 122 px ~ 6.2 cm)
	img := makeSyntheticPage(w, h, [][2]int{{50, 200}, {260, 420}})
	m := AnalyzeGrayImage(img, 841.89, 50, 1.2, 2.2, 60)
	if m.TrailCm <= 5.0 || m.GapsCm <= 2.5 {
		t.Errorf("expected trail > 5cm and gaps > 2.5cm, got %+v", m)
	}
	if m.BlankPct <= 30.0 || m.Chars <= 400 {
		t.Errorf("expected significant blank pct & chars, got %+v", m)
	}

	// Custom smaller marginCm & smaller charsPerCm must change result
	m2 := AnalyzeGrayImage(img, 841.89, 50, 1.2, 1.5, 40)
	if math.Abs(m2.TrailCm-m.TrailCm) < 0.3 {
		t.Errorf("smaller marginCm should change trailCm: m=%v m2=%v", m.TrailCm, m2.TrailCm)
	}

	// Completely white page has gaps=0 and blank_pct=100
	white := makeSyntheticPage(w, h, nil)
	mw := AnalyzeGrayImage(white, 841.89, 50, 1.2, 2.2, 60)
	if mw.GapsCm != 0 || mw.BlankPct != 100.0 {
		t.Errorf("white page expected gaps=0 blank=100%%, got %+v", mw)
	}
}

func TestFirstBodyPageVerifyTOCAndFigureDetect(t *testing.T) {
	pages := []string{
		"系統使用說明書\n版本日期 2026-12-11",
		"目　錄\n前言 ............... 3\n第 1 章 登入 ........ 4",
		"前言\n系統簡介",
		"第 1 章 登入\n圖 1.1. 登入畫面\n說明文字",
	}
	fb := FirstBodyPage(pages)
	if fb != 3 {
		t.Fatalf("FirstBodyPage = %d, want 3", fb)
	}

	checked, mm := VerifyTOCPages(pages, fb, []string{"前言", "第 1 章 登入"})
	if checked != 2 || len(mm) != 0 {
		t.Fatalf("VerifyTOCPages expected 2 checked 0 mismatches, got checked=%d mm=%+v", checked, mm)
	}

	// Corrupt TOC page number -> must catch mismatch
	badPages := append([]string(nil), pages...)
	badPages[1] = "目　錄\n前言 ............... 3\n第 1 章 登入 ........ 9"
	checked2, mm2 := VerifyTOCPages(badPages, fb, []string{"前言", "第 1 章 登入"})
	if checked2 != 2 || len(mm2) != 1 || mm2[0].TocPage != 9 || mm2[0].BodyPage != 4 {
		t.Fatalf("expected 1 TOC mismatch (9 vs 4), got checked=%d mm=%+v", checked2, mm2)
	}

	if fig := DetectFirstFigureOnPage(pages[3]); fig != "1.1" {
		t.Errorf("DetectFirstFigureOnPage = %q, want 1.1", fig)
	}

	rep := &Report{
		Summary: Summary{
			PDF:           "demo.pdf",
			Pages:         4,
			FirstBodyPage: 3,
			ThresholdPct:  10,
			GapCm:         1.2,
			MarginCm:      2.2,
			CharsPerCm:    60,
			PagesOver:     []int{3},
			NOver:         1,
			NMeasured:     1,
			Worst:         3,
			TotalBlankCm:  5.0,
			TocVerified:   true,
			TocChecked:    2,
			TocMismatches: mm2,
		},
		Pages: []PageMetrics{
			{Page: 3, BlankPct: 20.0, TrailCm: 5.0, BlankCm: 5.0, Chars: 300, Chapter: "前言", FillHint: "01-登入.md:3（圖 1.1 之前一段）"},
			{Page: 4, BlankPct: 12.0, TrailCm: 3.0, BlankCm: 3.0, Chars: 180, Chapter: "第 1 章 登入", Last: true},
		},
	}
	txt := FormatReport(rep)
	for _, want := range []string{"建議補字位置: 01-登入.md:3", "TOC VERIFY: FAIL", "目錄寫 p9，實際位於 p4"} {
		if !strings.Contains(txt, want) {
			t.Errorf("FormatReport missing %q:\n%s", want, txt)
		}
	}
}

func BenchmarkAnalyzeGrayImage(b *testing.B) {
	img := makeSyntheticPage(413, 585, [][2]int{{50, 200}, {260, 420}})
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = AnalyzeGrayImage(img, 841.89, 50, 1.2, 2.2, 60)
	}
}
