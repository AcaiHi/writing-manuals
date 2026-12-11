package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/AcaiHi/writing-manuals/internal/blank"
	"github.com/AcaiHi/writing-manuals/internal/checker"
	"github.com/AcaiHi/writing-manuals/internal/config"
	"github.com/AcaiHi/writing-manuals/internal/ooxml"
	"github.com/AcaiHi/writing-manuals/internal/parser"
	"github.com/AcaiHi/writing-manuals/internal/wordbridge"
)

// version is injected at build time via -ldflags "-X main.version=v2.0.0".
var version = "dev"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printUsage(stdout)
		return 0
	}
	switch args[0] {
	case "-h", "--help", "help":
		printUsage(stdout)
		return 0
	case "-v", "--version", "version":
		fmt.Fprintf(stdout, "wumanual %s\n", version)
		return 0
	case "build":
		return runBuild(args[1:], stdout, stderr)
	case "check":
		return runCheck(args[1:], stdout, stderr)
	case "blank":
		return runBlank(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "錯誤：未知的子命令 %q\n\n", args[0])
		printUsage(stderr)
		return 1
	}
}

func printUsage(w io.Writer) {
	fmt.Fprint(w, `wumanual — 純文字外觀 Word 使用說明書建置、檢查與量測工具

用法：
  wumanual build  [--config PATH] [--style PATH] [--out DIR] [--chapters DIR] [--no-pdf] [--on-locked fail|suffix] [--suffix STR]
  wumanual check  [--config PATH] [--fix] [--json]
  wumanual blank  [PDF] [--config PATH] [--style PATH] [--threshold PCT] [--gap-cm CM] [--dpi N] [--chapters DIR] [--verify] [--sample-dir DIR] [--json]
  wumanual version
`)
}

// reorderFlags moves flag tokens before positional arguments so Go's flag package accepts both orders.
func reorderFlags(args []string, valueFlags map[string]bool) []string {
	var flags, pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			pos = append(pos, args[i:]...)
			break
		}
		if strings.HasPrefix(a, "-") && a != "-" {
			flags = append(flags, a)
			if !strings.Contains(a, "=") && valueFlags[a] && i+1 < len(args) {
				i++
				flags = append(flags, args[i])
			}
		} else {
			pos = append(pos, a)
		}
	}
	return append(flags, pos...)
}

func runBuild(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("build", flag.ContinueOnError)
	fs.SetOutput(stderr)
	cfgPath := fs.String("config", config.DefaultConfigRel, "設定檔路徑")
	stylePath := fs.String("style", "", "排版樣式檔路徑（預設同設定檔目錄的 manual.style.json）")
	outDirFlag := fs.String("out", "", "輸出資料夾（覆寫設定檔 outDir）")
	chaptersFlag := fs.String("chapters", "", "章節資料夾（覆寫設定檔 chaptersDir）")
	noPDF := fs.Bool("no-pdf", false, "不啟動 Word：只產生 DOCX，目錄頁碼維持占位符 00")
	onLocked := fs.String("on-locked", "fail", "檔案被鎖定時的行為：fail（預設，exit 2）或 suffix（自動另存後綴副本）")
	suffix := fs.String("suffix", "", "附加於輸出檔名後的後綴（例如 draft -> 書名-draft.docx）")

	reordered := reorderFlags(args, map[string]bool{
		"--config": true, "-config": true, "--style": true, "-style": true,
		"--out": true, "-out": true, "--chapters": true, "-chapters": true,
		"--on-locked": true, "-on-locked": true, "--suffix": true, "-suffix": true,
	})
	if err := fs.Parse(reordered); err != nil {
		return 1
	}
	if *onLocked != "fail" && *onLocked != "suffix" {
		fmt.Fprintf(stderr, "錯誤：--on-locked 必須是 fail 或 suffix，目前為 %q\n", *onLocked)
		return 1
	}

	cfg, err := config.LoadConfig(*cfgPath)
	if err != nil {
		fmt.Fprintf(stderr, "錯誤：%v\n", err)
		return 1
	}
	if len(cfg.UnknownKeys) > 0 {
		fmt.Fprintf(stdout, "提醒：設定檔有未使用的鍵：%s\n", strings.Join(cfg.UnknownKeys, ", "))
	}

	sp := *stylePath
	if sp == "" {
		sp = filepath.Join(cfg.BaseDir, "manual.style.json")
	}
	style, err := config.LoadStyle(sp)
	if err != nil {
		fmt.Fprintf(stderr, "錯誤：%v\n", err)
		return 1
	}
	if len(style.UnknownKeys) > 0 {
		fmt.Fprintf(stdout, "提醒：樣式檔有未使用的鍵：%s\n", strings.Join(style.UnknownKeys, ", "))
	}

	chapDir := config.ResolvePath(cfg.BaseDir, cfg.ChaptersDir)
	if *chaptersFlag != "" {
		chapDir, _ = filepath.Abs(*chaptersFlag)
	}
	chapterFiles, err := parser.ListChapterFiles(chapDir)
	if err != nil {
		fmt.Fprintf(stderr, "錯誤：%v\n", err)
		return 1
	}
	if len(chapterFiles) == 0 {
		fmt.Fprintf(stderr, "錯誤：章節資料夾 %s 中沒有 NN-*.md 章節檔\n", chapDir)
		return 1
	}
	titles, err := parser.ExtractTocTitles(chapterFiles)
	if err != nil {
		fmt.Fprintf(stderr, "錯誤：%v\n", err)
		return 1
	}
	if len(titles) == 0 {
		fmt.Fprintf(stderr, "錯誤：章節檔中沒有任何「# 」章標題\n")
		return 1
	}
	if err := ooxml.Preflight(chapterFiles); err != nil {
		fmt.Fprintf(stderr, "錯誤：%v\n", err)
		return 1
	}

	outDir := config.ResolvePath(cfg.BaseDir, cfg.OutDir)
	if *outDirFlag != "" {
		outDir, _ = filepath.Abs(*outDirFlag)
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		fmt.Fprintf(stderr, "錯誤：無法建立輸出資料夾 %s：%v\n", outDir, err)
		return 1
	}

	outDocx, outPDF, busy, switched := wordbridge.ResolveOutputPaths(outDir, cfg.Title, *onLocked, *suffix, nil)
	if len(busy) > 0 {
		fmt.Fprintf(stderr, "錯誤：下列檔案正被其他程式開啟（Word、Acrobat 等）而無法覆寫，請先關閉後再執行；本次未改動任何檔案：\n")
		for _, f := range busy {
			fmt.Fprintf(stderr, "  %s\n", f)
		}
		fmt.Fprintf(stderr, "%s\n", wordbridge.SumatraHint)
		return 2
	}
	if switched {
		fmt.Fprintf(stdout, "提醒：正式輸出檔正被其他程式開啟，已依 --on-locked suffix 改存為：%s\n", filepath.Base(outDocx))
	}

	if *noPDF {
		res, err := ooxml.BuildDOCX(outDocx, cfg, style, chapterFiles, nil)
		if err != nil {
			fmt.Fprintf(stderr, "錯誤：%v\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "docx: %s  (%d 張圖)\n", res.DocxPath, res.ImageCount)
		fmt.Fprintf(stdout, "注意：未產生 PDF 與目錄頁碼（指定了 --no-pdf）。目錄頁碼目前為占位符 00。\n")
		return 0
	}

	// Open a SINGLE Word COM session for both pass 1 (measure) and pass 2 (verify + export PDF).
	sess, err := wordbridge.OpenSession()
	if err != nil {
		if errors.Is(err, wordbridge.ErrUnavailable) {
			res, bErr := ooxml.BuildDOCX(outDocx, cfg, style, chapterFiles, nil)
			if bErr != nil {
				fmt.Fprintf(stderr, "錯誤：%v\n", bErr)
				return 1
			}
			fmt.Fprintf(stdout, "docx: %s  (%d 張圖)\n", res.DocxPath, res.ImageCount)
			fmt.Fprintf(stdout, "注意：未產生 PDF 與目錄頁碼（%v）。目錄頁碼目前為占位符 00；需在有 Microsoft Word 的 Windows 上重新執行才會回填頁碼並匯出 PDF。\n", err)
			return 0
		}
		fmt.Fprintf(stderr, "錯誤：%v\n", err)
		return 1
	}
	defer sess.Close()

	// Pass 1: build temporary DOCX inside auto-cleaned directory and measure real chapter pages.
	tmpDir, err := os.MkdirTemp("", "wumanual-pass1-*")
	if err != nil {
		fmt.Fprintf(stderr, "錯誤：%v\n", err)
		return 1
	}
	defer os.RemoveAll(tmpDir)

	tmpDocx := filepath.Join(tmpDir, "manual-pass1.docx")
	if _, err := ooxml.BuildDOCX(tmpDocx, cfg, style, chapterFiles, nil); err != nil {
		fmt.Fprintf(stderr, "錯誤：%v\n", err)
		return 1
	}
	pages, err := sess.MeasurePages(tmpDocx, titles)
	if err != nil {
		fmt.Fprintf(stderr, "錯誤：%v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "各章起始頁: %v\n", pages)

	// Pass 2: rebuild final DOCX with real TOC page numbers and export PDF in the same Word session.
	res, err := ooxml.BuildDOCX(outDocx, cfg, style, chapterFiles, pages)
	if err != nil {
		fmt.Fprintf(stderr, "錯誤：%v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "docx: %s  (%d 張圖)\n", res.DocxPath, res.ImageCount)

	totalPages, err := sess.VerifyAndExportPDF(outDocx, outPDF, titles, pages)
	if err != nil {
		fmt.Fprintf(stderr, "錯誤：%v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "pdf:  %s  (%d 頁)\n", outPDF, totalPages)
	return 0
}

func runCheck(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	cfgPath := fs.String("config", config.DefaultConfigRel, "設定檔路徑")
	fix := fs.Bool("fix", false, "套用安全的機械修正（圖片連結與全形括號）")
	asJSON := fs.Bool("json", false, "以 JSON 輸出檢查結果")

	reordered := reorderFlags(args, map[string]bool{"--config": true, "-config": true})
	if err := fs.Parse(reordered); err != nil {
		return 1
	}

	cfg, err := config.LoadConfig(*cfgPath)
	if err != nil {
		fmt.Fprintf(stderr, "錯誤：%v\n", err)
		return 1
	}
	rep, err := checker.Run(cfg, checker.Options{Fix: *fix})
	if err != nil {
		fmt.Fprintf(stderr, "錯誤：%v\n", err)
		return 1
	}
	if *asJSON {
		b, _ := json.MarshalIndent(rep, "", "  ")
		fmt.Fprintln(stdout, string(b))
	} else {
		fmt.Fprint(stdout, checker.FormatReport(rep))
	}
	if len(rep.Issues) > 0 {
		return 1
	}
	return 0
}

func runBlank(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("blank", flag.ContinueOnError)
	fs.SetOutput(stderr)
	cfgPath := fs.String("config", config.DefaultConfigRel, "設定檔路徑")
	stylePath := fs.String("style", "", "樣式檔路徑（預設同設定檔目錄的 manual.style.json）")
	threshold := fs.Float64("threshold", 10.0, "空白比例門檻 %")
	gapCm := fs.Float64("gap-cm", 1.2, "內部空白至少此高度 (cm) 才計入")
	dpi := fs.Int("dpi", 50, "轉圖解析度")
	chaptersFlag := fs.String("chapters", "", "章節資料夾")
	verify := fs.Bool("verify", false, "自動核對目錄頁碼與實際章節頁碼")
	sampleDir := fs.String("sample-dir", "", "匯出抽樣驗收頁 PNG 的目標資料夾")
	asJSON := fs.Bool("json", false, "以 JSON 輸出")

	reordered := reorderFlags(args, map[string]bool{
		"--config": true, "-config": true, "--style": true, "-style": true,
		"--threshold": true, "-threshold": true, "--gap-cm": true, "-gap-cm": true,
		"--dpi": true, "-dpi": true, "--chapters": true, "-chapters": true,
		"--sample-dir": true, "-sample-dir": true,
	})
	if err := fs.Parse(reordered); err != nil {
		return 1
	}

	pdfPath := ""
	if fs.NArg() > 0 {
		pdfPath = fs.Arg(0)
	}
	chDir := *chaptersFlag
	marginCm := config.DefaultMarginCm
	charsPerCm := config.DefaultCharsCm

	cfgBase := ""
	if cfg, err := config.LoadConfig(*cfgPath); err == nil {
		cfgBase = cfg.BaseDir
		if pdfPath == "" {
			pdfPath = filepath.Join(config.ResolvePath(cfg.BaseDir, cfg.OutDir), cfg.Title+".pdf")
		}
		if chDir == "" {
			chDir = config.ResolvePath(cfg.BaseDir, cfg.ChaptersDir)
		}
	} else if pdfPath == "" {
		fmt.Fprintf(stderr, "錯誤：%v\n", err)
		return 1
	}

	sp := *stylePath
	if sp == "" && cfgBase != "" {
		sp = filepath.Join(cfgBase, "manual.style.json")
	}
	if style, err := config.LoadStyle(sp); err == nil {
		marginCm = style.MarginCm
		charsPerCm = style.CharsPerCm()
	} else {
		fmt.Fprintf(stderr, "錯誤：%v\n", err)
		return 1
	}

	rep, err := blank.Run(blank.Options{
		PDFPath:      pdfPath,
		ChaptersDir:  chDir,
		ThresholdPct: *threshold,
		GapCm:        *gapCm,
		DPI:          *dpi,
		MarginCm:     marginCm,
		CharsPerCm:   charsPerCm,
		VerifyTOC:    *verify,
		SampleDir:    *sampleDir,
	})
	if err != nil {
		fmt.Fprintf(stderr, "錯誤：%v\n", err)
		return 1
	}
	if *asJSON {
		b, _ := json.MarshalIndent(rep, "", "  ")
		fmt.Fprintln(stdout, string(b))
	} else {
		fmt.Fprint(stdout, blank.FormatReport(rep))
	}
	if *verify && len(rep.Summary.TocMismatches) > 0 {
		return 1
	}
	return 0
}
