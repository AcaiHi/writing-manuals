package blank

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	_ "image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/AcaiHi/writing-manuals/internal/parser"
)

const (
	WhiteThreshold = 235
	ptPerCm        = 72.0 / 2.54
)

var (
	leaderRe    = regexp.MustCompile(`[.．…]{5,}`)
	tocEntryRe  = regexp.MustCompile(`^(.+?)\s*[.．…]{3,}\s*(\d+)\s*$`)
	figCaptionR = regexp.MustCompile(`圖\s*(\d+\.\d+)\.`)
)

// PageMetrics holds blank measurements and chapter/locator hints for one PDF page.
type PageMetrics struct {
	Page          int      `json:"page"`
	BlankPct      float64  `json:"blank_pct"`
	TrailCm       float64  `json:"trail_cm"`
	GapsCm        float64  `json:"gaps_cm"`
	BlankCm       float64  `json:"blank_cm"`
	Chars         int      `json:"chars"`
	Chapter       string   `json:"chapter"`
	Starts        []string `json:"starts,omitempty"`
	Last          bool     `json:"last"`
	NextPageFig   string   `json:"next_page_fig,omitempty"`
	FillHint      string   `json:"fill_hint,omitempty"`
}

// TocMismatch reports a TOC page number differing from actual PDF chapter placement.
type TocMismatch struct {
	Title    string `json:"title"`
	TocPage  int    `json:"toc_page"`
	BodyPage int    `json:"body_page"`
}

// Summary aggregates overall PDF blank metrics and optional verification results.
type Summary struct {
	PDF           string        `json:"pdf"`
	Pages         int           `json:"pages"`
	FirstBodyPage int           `json:"first_body_page"`
	ThresholdPct  float64       `json:"threshold_pct"`
	GapCm         float64       `json:"gap_cm"`
	MarginCm      float64       `json:"margin_cm"`
	CharsPerCm    int           `json:"chars_per_cm"`
	PagesOver     []int         `json:"pages_over"`
	NOver         int           `json:"n_over"`
	NMeasured     int           `json:"n_measured"`
	Worst         int           `json:"worst"`
	TotalBlankCm  float64       `json:"total_blank_cm"`
	TocVerified   bool          `json:"toc_verified,omitempty"`
	TocChecked    int           `json:"toc_checked,omitempty"`
	TocMismatches []TocMismatch `json:"toc_mismatches,omitempty"`
	SampleFiles   []string      `json:"sample_files,omitempty"`
}

// Report is the complete output of blank analysis.
type Report struct {
	Summary Summary       `json:"summary"`
	Pages   []PageMetrics `json:"pages"`
}

// Options configures blank analysis and optional PDF verification/sampling.
type Options struct {
	PDFPath      string
	ChaptersDir  string
	ThresholdPct float64
	GapCm        float64
	DPI          int
	MarginCm     float64
	CharsPerCm   int
	VerifyTOC    bool
	SampleDir    string
}

// BlankRuns finds consecutive runs of true values as (start, length) pairs.
func BlankRuns(rowsBlank []bool) [][2]int {
	var runs [][2]int
	start := -1
	for i := 0; i <= len(rowsBlank); i++ {
		b := i < len(rowsBlank) && rowsBlank[i]
		if b && start == -1 {
			start = i
		} else if !b && start != -1 {
			runs = append(runs, [2]int{start, i - start})
			start = -1
		}
	}
	return runs
}

// AnalyzeGrayImage computes vertical blank space inside the text box of a rendered PDF page.
func AnalyzeGrayImage(img image.Image, pageHeightPt float64, dpi int, gapCm, marginCm float64, charsPerCm int) PageMetrics {
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	scale := float64(dpi) / 72.0
	top := int(marginCm * ptPerCm * scale)
	bottom := int((pageHeightPt - marginCm*ptPerCm) * scale)
	if top < 0 {
		top = 0
	}
	if bottom > h {
		bottom = h
	}
	if bottom <= top {
		return PageMetrics{}
	}

	rows := make([]bool, bottom-top)
	allWhite := true
	for y := top; y < bottom; y++ {
		minGray := uint8(255)
		for x := 0; x < w; x++ {
			r, g, b, _ := img.At(bounds.Min.X+x, bounds.Min.Y+y).RGBA()
			// Standard luminance in 0..255
			gray := uint8((19595*r + 38470*g + 7471*b + 1<<15) >> 24)
			if gray < minGray {
				minGray = gray
				if minGray < WhiteThreshold {
					break
				}
			}
		}
		isBlank := minGray >= WhiteThreshold
		rows[y-top] = isBlank
		if !isBlank {
			allWhite = false
		}
	}

	cmPerPx := 2.54 / float64(dpi)
	heightCm := float64(len(rows)) * cmPerPx
	runs := BlankRuns(rows)
	trail := 0
	gaps := 0
	for _, r := range runs {
		if r[0]+r[1] == len(rows) {
			trail = r[1]
		} else if float64(r[1])*cmPerPx >= gapCm {
			gaps += r[1]
		}
	}
	if allWhite {
		gaps = 0
	}
	trailCm := float64(trail) * cmPerPx
	gapsCm := float64(gaps) * cmPerPx
	blankCm := trailCm + gapsCm
	pct := 0.0
	if heightCm > 0 {
		pct = 100.0 * blankCm / heightCm
	}
	return PageMetrics{
		TrailCm:  math.Round(trailCm*100) / 100,
		GapsCm:   math.Round(gapsCm*100) / 100,
		BlankCm:  math.Round(blankCm*100) / 100,
		BlankPct: math.Round(pct*10) / 10,
		Chars:    int(blankCm * float64(charsPerCm)),
	}
}

func squash(s string) string {
	return strings.Join(strings.Fields(s), "")
}

// FirstBodyPage finds the 1-based first page after cover (page 1) and dot-leader TOC pages.
func FirstBodyPage(pageTexts []string) int {
	p := 2
	for p <= len(pageTexts) {
		leaders := 0
		hasTocHeading := false
		for _, ln := range parser.SplitLines(pageTexts[p-1]) {
			if squash(ln) == "目錄" {
				hasTocHeading = true
			}
			if leaderRe.MatchString(ln) {
				leaders++
			}
		}
		if leaders >= 2 || (hasTocHeading && leaders >= 1) {
			p++
			continue
		}
		break
	}
	return p
}

// VerifyTOCPages compares dot-leader TOC entries against actual chapter heading page numbers.
func VerifyTOCPages(pageTexts []string, firstBody int, chapterTitles []string) (checked int, mismatches []TocMismatch) {
	if firstBody <= 2 {
		return 0, nil
	}
	titleBySquash := map[string]string{}
	for _, t := range chapterTitles {
		titleBySquash[squash(t)] = t
	}
	// Find actual page where each title first appears in body pages.
	actualPage := map[string]int{}
	for p := firstBody; p <= len(pageTexts); p++ {
		for _, ln := range parser.SplitLines(pageTexts[p-1]) {
			sq := squash(ln)
			if orig, ok := titleBySquash[sq]; ok {
				if _, seen := actualPage[orig]; !seen {
					actualPage[orig] = p
				}
			}
		}
	}
	// Parse TOC lines from pages 2..firstBody-1.
	for p := 2; p < firstBody && p <= len(pageTexts); p++ {
		for _, ln := range parser.SplitLines(pageTexts[p-1]) {
			m := tocEntryRe.FindStringSubmatch(strings.TrimSpace(ln))
			if m == nil {
				continue
			}
			rawTitle := strings.TrimSpace(m[1])
			tocPg, _ := strconv.Atoi(m[2])
			orig, ok := titleBySquash[squash(rawTitle)]
			if !ok {
				orig = rawTitle
			}
			checked++
			act := actualPage[orig]
			if act != tocPg {
				mismatches = append(mismatches, TocMismatch{
					Title:    orig,
					TocPage:  tocPg,
					BodyPage: act,
				})
			}
		}
	}
	return checked, mismatches
}

// DetectFirstFigureOnPage returns the first "N.M" figure caption key appearing on a page's text.
func DetectFirstFigureOnPage(pageText string) string {
	lines := parser.SplitLines(pageText)
	limit := len(lines)
	if limit > 12 {
		limit = 12
	}
	for i := 0; i < limit; i++ {
		if m := figCaptionR.FindStringSubmatch(lines[i]); m != nil {
			return m[1]
		}
	}
	if m := figCaptionR.FindStringSubmatch(pageText); m != nil {
		return m[1]
	}
	return ""
}

type pdfExtractResult struct {
	PageHeightPt float64  `json:"page_height_pt"`
	Texts        []string `json:"texts"`
	PNGDir       string   `json:"png_dir"`
	SampleFiles  []string `json:"sample_files"`
}

const pyRenderBridge = `
import json, sys
from pathlib import Path
try:
    import pymupdf as fitz
except ImportError:
    import fitz

req = json.loads(sys.stdin.read())
doc = fitz.open(req["pdf"])
out_dir = Path(req["png_dir"])
out_dir.mkdir(parents=True, exist_ok=True)
dpi = int(req["dpi"])
texts = []
height_pt = doc[0].rect.height if len(doc) else 841.89
for i, page in enumerate(doc, 1):
    texts.append(page.get_text())
    pix = page.get_pixmap(dpi=dpi, colorspace=fitz.csGRAY, alpha=False)
    pix.save(str(out_dir / f"page-{i:04d}.png"))

sample_files = []
if req.get("sample_dir") and len(doc):
    sdir = Path(req["sample_dir"])
    sdir.mkdir(parents=True, exist_ok=True)
    picks = [1]
    if len(doc) >= 2:
        picks.append(2)
    fig_pg = next((i for i, t in enumerate(texts, 1) if i >= 3 and "圖 " in t), None)
    if fig_pg:
        picks.append(fig_pg)
    if len(doc) >= 3:
        picks.append(len(doc))
    seen = set()
    for p in picks:
        if p in seen:
            continue
        seen.add(p)
        sp = sdir / f"sample-p{p:03d}.png"
        doc[p - 1].get_pixmap(dpi=150, alpha=False).save(str(sp))
        sample_files.append(str(sp))

print(json.dumps({"page_height_pt": height_pt, "texts": texts, "png_dir": str(out_dir), "sample_files": sample_files}, ensure_ascii=False))
`

func extractPDFPages(pdfPath string, dpi int, pngDir, sampleDir string) (*pdfExtractResult, error) {
	// Strategy 1: Python + PyMuPDF via stdin (zero temp .py files on disk, extracts both text and gray PNGs).
	for _, py := range []string{"python", "python3"} {
		if _, err := exec.LookPath(py); err != nil {
			continue
		}
		payload, _ := json.Marshal(map[string]any{
			"pdf":        pdfPath,
			"dpi":        dpi,
			"png_dir":    pngDir,
			"sample_dir": sampleDir,
		})
		cmd := exec.Command(py, "-c", pyRenderBridge)
		cmd.Env = append(os.Environ(), "PYTHONIOENCODING=utf-8")
		cmd.Stdin = bytes.NewReader(payload)
		var outBuf, errBuf bytes.Buffer
		cmd.Stdout = &outBuf
		cmd.Stderr = &errBuf
		if err := cmd.Run(); err == nil {
			var res pdfExtractResult
			if uErr := json.Unmarshal(outBuf.Bytes(), &res); uErr == nil {
				return &res, nil
			}
		}
	}

	// Strategy 2: External Poppler CLI (pdftoppm + pdftotext) when Python/PyMuPDF is absent.
	if pdftoppm, err := exec.LookPath("pdftoppm"); err == nil {
		prefix := filepath.Join(pngDir, "page")
		cmd := exec.Command(pdftoppm, "-gray", "-png", "-r", strconv.Itoa(dpi), pdfPath, prefix)
		if err := cmd.Run(); err == nil {
			matches, _ := filepath.Glob(filepath.Join(pngDir, "page-*.png"))
			sort.Strings(matches)
			texts := make([]string, len(matches))
			if pdftotext, err := exec.LookPath("pdftotext"); err == nil {
				for i := range matches {
					p := strconv.Itoa(i + 1)
					out, err := exec.Command(pdftotext, "-f", p, "-l", p, pdfPath, "-").Output()
					if err == nil {
						texts[i] = string(out)
					}
				}
			}
			// Rename to consistent page-0001.png numbering if needed
			for i, m := range matches {
				want := filepath.Join(pngDir, fmt.Sprintf("page-%04d.png", i+1))
				if m != want {
					_ = os.Rename(m, want)
				}
			}
			return &pdfExtractResult{
				PageHeightPt: 841.89,
				Texts:        texts,
				PNGDir:       pngDir,
			}, nil
		}
	}

	return nil, fmt.Errorf("找不到可用的 PDF 渲染器：請安裝 PyMuPDF（pip install pymupdf）或 Poppler（pdftoppm）")
}

// Run analyzes blank space on every body page of opts.PDFPath and optionally verifies TOC / exports samples.
func Run(opts Options) (*Report, error) {
	if _, err := os.Stat(opts.PDFPath); err != nil {
		return nil, fmt.Errorf("找不到 PDF %s（請先以 wumanual build 產生）", opts.PDFPath)
	}
	if opts.DPI <= 0 {
		opts.DPI = 50
	}
	if opts.ThresholdPct <= 0 {
		opts.ThresholdPct = 10.0
	}
	if opts.GapCm <= 0 {
		opts.GapCm = 1.2
	}
	if opts.MarginCm <= 0 {
		opts.MarginCm = 2.2
	}
	if opts.CharsPerCm <= 0 {
		opts.CharsPerCm = 60
	}

	var chapterFiles []string
	var chapterTitles []string
	figIndex := map[string]parser.FigureLocation{}
	if opts.ChaptersDir != "" {
		if files, err := parser.ListChapterFiles(opts.ChaptersDir); err == nil {
			chapterFiles = files
			chapterTitles, _ = parser.ExtractTocTitles(files)
			figIndex = parser.IndexFigures(files)
		}
	}
	titleBySquash := map[string]string{}
	for _, t := range chapterTitles {
		titleBySquash[squash(t)] = t
	}

	tmpDir, err := os.MkdirTemp("", "wumanual-blank-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmpDir)

	ext, err := extractPDFPages(opts.PDFPath, opts.DPI, tmpDir, opts.SampleDir)
	if err != nil {
		return nil, err
	}

	start := FirstBodyPage(ext.Texts)
	totalPages := len(ext.Texts)
	chapter := ""
	var pages []PageMetrics

	for n := start; n <= totalPages; n++ {
		var heads []string
		for _, ln := range parser.SplitLines(ext.Texts[n-1]) {
			if orig, ok := titleBySquash[squash(ln)]; ok {
				heads = append(heads, orig)
			}
		}
		if len(heads) > 0 {
			chapter = heads[len(heads)-1]
		}
		pngPath := filepath.Join(tmpDir, fmt.Sprintf("page-%04d.png", n))
		f, err := os.Open(pngPath)
		if err != nil {
			return nil, fmt.Errorf("無法讀取第 %d 頁影像：%w", n, err)
		}
		img, _, err := image.Decode(f)
		_ = f.Close()
		if err != nil {
			return nil, fmt.Errorf("無法解碼第 %d 頁影像：%w", n, err)
		}
		m := AnalyzeGrayImage(img, ext.PageHeightPt, opts.DPI, opts.GapCm, opts.MarginCm, opts.CharsPerCm)
		m.Page = n
		m.Chapter = chapter
		m.Starts = heads
		m.Last = (n == totalPages)

		// Auto-locate figure pushed to next page and map back to Markdown line!
		if !m.Last && m.BlankPct > opts.ThresholdPct && n < totalPages {
			if figKey := DetectFirstFigureOnPage(ext.Texts[n]); figKey != "" {
				m.NextPageFig = "圖 " + figKey
				if loc, ok := figIndex[figKey]; ok {
					if loc.PrevParaLn > 0 {
						m.FillHint = fmt.Sprintf("%s:%d（圖 %s 之前一段）", loc.Chapter, loc.PrevParaLn, figKey)
					} else if loc.ImageLine > 0 {
						m.FillHint = fmt.Sprintf("%s:%d（圖 %s 之前）", loc.Chapter, loc.ImageLine, figKey)
					}
				}
			}
		}
		pages = append(pages, m)
	}

	var over []PageMetrics
	var pagesOver []int
	measured := 0
	worstPage := 0
	worstPct := -1.0
	totalBlankCm := 0.0
	for _, m := range pages {
		if m.Last {
			continue
		}
		measured++
		totalBlankCm += m.BlankCm
		if m.BlankPct > worstPct {
			worstPct = m.BlankPct
			worstPage = m.Page
		}
		if m.BlankPct > opts.ThresholdPct {
			over = append(over, m)
			pagesOver = append(pagesOver, m.Page)
		}
	}

	sum := Summary{
		PDF:           opts.PDFPath,
		Pages:         totalPages,
		FirstBodyPage: start,
		ThresholdPct:  opts.ThresholdPct,
		GapCm:         opts.GapCm,
		MarginCm:      opts.MarginCm,
		CharsPerCm:    opts.CharsPerCm,
		PagesOver:     pagesOver,
		NOver:         len(over),
		NMeasured:     measured,
		Worst:         worstPage,
		TotalBlankCm:  math.Round(totalBlankCm*10) / 10,
		SampleFiles:   ext.SampleFiles,
	}

	if opts.VerifyTOC && len(chapterFiles) > 0 {
		checked, mm := VerifyTOCPages(ext.Texts, start, chapterTitles)
		sum.TocVerified = true
		sum.TocChecked = checked
		sum.TocMismatches = mm
	}

	return &Report{Summary: sum, Pages: pages}, nil
}

// FormatReport produces a concise human-readable blank report with chapter line hints.
func FormatReport(rep *Report) string {
	var sb strings.Builder
	s := rep.Summary
	fmt.Fprintf(&sb, "%s: %d pages; cover and TOC excluded -> measuring pages %d-%d\n",
		filepath.Base(s.PDF), s.Pages, s.FirstBodyPage, s.Pages)
	fmt.Fprintf(&sb, "(1 cm of blank ~ %d CJK chars; margin = %g cm; gaps = internal blank runs >= %g cm)\n",
		s.CharsPerCm, s.MarginCm, s.GapCm)
	fmt.Fprintf(&sb, "%4s %7s %9s %8s %6s  chapter\n", "page", "blank%", "trail cm", "gaps cm", "chars")
	overSet := map[int]bool{}
	for _, p := range s.PagesOver {
		overSet[p] = true
	}
	for _, m := range rep.Pages {
		flag := ""
		if m.Last {
			flag = "  (last page, not counted)"
		} else if overSet[m.Page] {
			flag = "  <-- over"
		}
		starts := ""
		if len(m.Starts) > 0 {
			starts = "  [starts: " + strings.Join(m.Starts, ", ") + "]"
		}
		fmt.Fprintf(&sb, "%4d %7.1f %9.1f %8.1f %6d  %s%s%s\n",
			m.Page, m.BlankPct, m.TrailCm, m.GapsCm, m.Chars, m.Chapter, starts, flag)
	}
	sb.WriteString("\n")
	if s.NOver == 0 {
		fmt.Fprintf(&sb, "SUMMARY: 0 of %d pages over %g%% blank\n", s.NMeasured, s.ThresholdPct)
	} else {
		nums := make([]string, len(s.PagesOver))
		for i, p := range s.PagesOver {
			nums[i] = strconv.Itoa(p)
		}
		fmt.Fprintf(&sb, "SUMMARY: %d of %d pages over %g%% blank -> pages %s\n",
			s.NOver, s.NMeasured, s.ThresholdPct, strings.Join(nums, ", "))
		overPages := make([]PageMetrics, 0, s.NOver)
		for _, m := range rep.Pages {
			if overSet[m.Page] {
				overPages = append(overPages, m)
			}
		}
		sort.Slice(overPages, func(i, j int) bool { return overPages[i].BlankPct > overPages[j].BlankPct })
		limit := len(overPages)
		if limit > 15 {
			limit = 15
		}
		for _, m := range overPages[:limit] {
			hint := ""
			if m.FillHint != "" {
				hint = "  -> 建議補字位置: " + m.FillHint
			} else if m.NextPageFig != "" {
				hint = "  -> 下頁頂端: " + m.NextPageFig
			}
			fmt.Fprintf(&sb, "  p%-3d %5.1f%%  blank %.1f cm = about %d chars  (%s)%s\n",
				m.Page, m.BlankPct, m.BlankCm, m.Chars, m.Chapter, hint)
		}
	}
	fmt.Fprintf(&sb, "total blank on counted pages: %.1f cm\n", s.TotalBlankCm)
	if s.TocVerified {
		if len(s.TocMismatches) == 0 {
			fmt.Fprintf(&sb, "TOC VERIFY: OK（共核對 %d 筆目錄頁碼，全數一致）\n", s.TocChecked)
		} else {
			fmt.Fprintf(&sb, "TOC VERIFY: FAIL（發現 %d 筆目錄頁碼不一致）\n", len(s.TocMismatches))
			for _, mm := range s.TocMismatches {
				fmt.Fprintf(&sb, "  - %s：目錄寫 p%d，實際位於 p%d\n", mm.Title, mm.TocPage, mm.BodyPage)
			}
		}
	}
	if len(s.SampleFiles) > 0 {
		fmt.Fprintf(&sb, "SAMPLES: 已匯出 %d 張抽樣頁至 %s\n", len(s.SampleFiles), filepath.Dir(s.SampleFiles[0]))
	}
	return sb.String()
}
