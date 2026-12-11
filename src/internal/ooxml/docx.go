package ooxml

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"github.com/AcaiHi/writing-manuals/internal/config"
	"github.com/AcaiHi/writing-manuals/internal/parser"
)

const (
	emuPerCm      = 360000.0
	emuPerPt      = 12700.0
	emuPerTwip    = 635.0
	a4WidthCm     = 21.0
	a4HeightCm    = 29.7
	ruleSizePt    = 9.0
	tableBorderSz = 4
	tableBorderC  = "808080"
	tocTitle      = "目　錄"
	colorInk      = "16323A"
	colorGrey     = "A6A6A6"
	colorMuted    = "5B747C"
	colorAlert    = "C2372F"
)

var (
	calloutAlertRe   = regexp.MustCompile(`^(注意[：:])(.*)$`)
	faqRe            = regexp.MustCompile(`^(問|答)：(.*)$`)
	modernTokenRe    = regexp.MustCompile(`[A-Za-z0-9_.~:@!$&'()*+,;=%]+|[^!-~\s]`)
	classicTokenRe   = regexp.MustCompile(`[!-~]+|[^!-~\s]`)
)

// BuildResult summarizes a DOCX assembly run.
type BuildResult struct {
	DocxPath   string
	ImageCount int
	TocTitles  []string
}

type relEntry struct {
	ID         string
	Type       string
	Target     string
	TargetMode string
}

type mediaAsset struct {
	Name string
	Ext  string
	Data []byte
}

type builder struct {
	cfg   config.ManualConfig
	style config.ManualStyle
	teal  string
	tealD string

	marginEmu  int64
	textWEmu   int64
	maxImgHEmu int64
	outlineEmu int64
	ruleText   string
	boxRuleStr string

	body       bytes.Buffer
	rels       []relEntry
	media      []mediaAsset
	nextRelID  int
	nextDocPr  int
	lastBlank  bool
	extSet     map[string]bool
}

// Preflight checks all chapter images exist and are never reused before writing anything.
func Preflight(chapterFiles []string) error {
	seen := map[string]string{}
	for _, ch := range chapterFiles {
		b, err := os.ReadFile(ch)
		if err != nil {
			return err
		}
		lines := parser.SplitLines(string(b))
		for i, raw := range lines {
			m := parser.ImgLineRe.FindStringSubmatch(strings.TrimSpace(raw))
			if m == nil {
				continue
			}
			imgPath, err := filepath.Abs(filepath.Join(filepath.Dir(ch), m[1]))
			if err != nil {
				return err
			}
			where := fmt.Sprintf("%s:%d", filepath.Base(ch), i+1)
			info, err := os.Stat(imgPath)
			if err != nil || info.IsDir() {
				return fmt.Errorf("%s：圖片不存在 %s", where, imgPath)
			}
			if first, dup := seen[imgPath]; dup {
				return fmt.Errorf("%s：圖片 %s 重複使用（第一次在 %s），每張圖只能出現一次", where, filepath.Base(imgPath), first)
			}
			seen[imgPath] = where
		}
	}
	return nil
}

// BuildDOCX assembles a pure-text-appearance OOXML .docx file at outPath.
// If tocPages is nil, every TOC entry uses the placeholder "00" (pass 1).
func BuildDOCX(outPath string, cfg config.ManualConfig, style config.ManualStyle, chapterFiles []string, tocPages map[string]int) (*BuildResult, error) {
	titles, err := parser.ExtractTocTitles(chapterFiles)
	if err != nil {
		return nil, err
	}
	if len(titles) == 0 {
		return nil, fmt.Errorf("章節檔中沒有任何「# 」章標題")
	}

	b := &builder{
		cfg:        cfg,
		style:      style,
		teal:       cfg.AccentColor,
		tealD:      config.Darker(cfg.AccentColor, 0.75),
		marginEmu:  int64(math.Round(style.MarginCm * emuPerCm)),
		maxImgHEmu: int64(math.Round(style.MaxImageHeightCm * emuPerCm)),
		outlineEmu: int64(math.Round(style.PictureOutlinePt * emuPerPt)),
		ruleText:   strings.Repeat("─", style.RuleChars),
		boxRuleStr: strings.Repeat("─", style.BoxRuleChars),
		nextRelID:  5, // rId1..rId4 reserved for styles, settings, footer1, footer2
		nextDocPr:  1,
		extSet:     map[string]bool{},
	}
	b.textWEmu = int64(math.Round(a4WidthCm*emuPerCm)) - 2*b.marginEmu

	b.writeCover()
	b.writeTOC(titles, tocPages)

	var seenImgs = map[string]bool{}
	var renderedToc []string
	for _, ch := range chapterFiles {
		if err := b.renderChapter(ch, seenImgs, &renderedToc); err != nil {
			return nil, err
		}
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return nil, err
	}
	if err := b.writeZip(outPath); err != nil {
		return nil, err
	}
	return &BuildResult{
		DocxPath:   outPath,
		ImageCount: len(seenImgs),
		TocTitles:  renderedToc,
	}, nil
}

func (b *builder) addRel(relType, target, mode string) string {
	id := fmt.Sprintf("rId%d", b.nextRelID)
	b.nextRelID++
	b.rels = append(b.rels, relEntry{ID: id, Type: relType, Target: target, TargetMode: mode})
	return id
}

func xmlEsc(s string) string {
	var buf bytes.Buffer
	_ = xml.EscapeText(&buf, []byte(s))
	return buf.String()
}

func halfPts(pt float64) int {
	return int(math.Round(pt * 2))
}

func (b *builder) writeRun(buf *bytes.Buffer, text string, sizePt float64, bold bool, rgb string, underlineRGB string) {
	buf.WriteString("<w:r><w:rPr>")
	if bold {
		buf.WriteString("<w:b/><w:bCs/>")
	}
	if rgb != "" {
		fmt.Fprintf(buf, `<w:color w:val="%s"/>`, rgb)
	}
	if sizePt <= 0 {
		sizePt = b.style.BodySize
	}
	sz := halfPts(sizePt)
	fmt.Fprintf(buf, `<w:sz w:val="%d"/><w:szCs w:val="%d"/>`, sz, sz)
	if underlineRGB != "" {
		fmt.Fprintf(buf, `<w:u w:val="thick" w:color="%s"/>`, underlineRGB)
	}
	buf.WriteString("</w:rPr>")
	fmt.Fprintf(buf, `<w:t xml:space="preserve">%s</w:t></w:r>`, xmlEsc(text))
}

type inlineSegment struct {
	text        string
	highlighted bool
}

// splitInlineHighlight pairs "==" markers ONLY outside paired backtick (`...`) spans.
// This guarantees code spans like "`status == 1` 或 `a == b`" never trigger cross-backtick highlights.
func splitInlineHighlight(text string) []inlineSegment {
	var markers []int
	for i := 0; i < len(text); {
		if text[i] == '`' {
			end := strings.IndexByte(text[i+1:], '`')
			if end >= 0 {
				i = i + 1 + end + 1
				continue
			}
		}
		if i+1 < len(text) && text[i] == '=' && text[i+1] == '=' {
			markers = append(markers, i)
			i += 2
			continue
		}
		i++
	}
	pairs := len(markers) / 2
	if pairs == 0 {
		return []inlineSegment{{text: text, highlighted: false}}
	}
	var out []inlineSegment
	pos := 0
	for p := 0; p < pairs; p++ {
		openPos := markers[p*2]
		closePos := markers[p*2+1]
		if openPos > pos {
			out = append(out, inlineSegment{text: text[pos:openPos], highlighted: false})
		}
		if closePos > openPos+2 {
			out = append(out, inlineSegment{text: text[openPos+2 : closePos], highlighted: true})
		}
		pos = closePos + 2
	}
	if pos < len(text) {
		out = append(out, inlineSegment{text: text[pos:], highlighted: false})
	}
	return out
}

func (b *builder) writeInlineSpans(buf *bytes.Buffer, text string, sizePt float64, baseBold bool, rgb string) {
	if b.style.HighlightUnderlineColor != "" && strings.Contains(text, "==") {
		for _, seg := range splitInlineHighlight(text) {
			if seg.highlighted {
				bd := baseBold || b.style.HighlightBold
				b.writeBacktickStripped(buf, seg.text, sizePt, bd, rgb, b.style.HighlightUnderlineColor)
			} else {
				b.writeBacktickStripped(buf, seg.text, sizePt, baseBold, rgb, "")
			}
		}
		return
	}
	b.writeBacktickStripped(buf, text, sizePt, baseBold, rgb, "")
}

func (b *builder) writeBacktickStripped(buf *bytes.Buffer, text string, sizePt float64, bold bool, rgb, underlineRGB string) {
	// Strip paired `code` backticks without changing font.
	clean := stripBackticks(text)
	if clean != "" {
		b.writeRun(buf, clean, sizePt, bold, rgb, underlineRGB)
	}
}

func stripBackticks(s string) string {
	if !strings.Contains(s, "`") {
		return s
	}
	var out strings.Builder
	for i := 0; i < len(s); {
		if s[i] == '`' {
			end := strings.IndexByte(s[i+1:], '`')
			if end >= 0 {
				out.WriteString(s[i+1 : i+1+end])
				i = i + 1 + end + 1
				continue
			}
		}
		out.WriteByte(s[i])
		i++
	}
	return out.String()
}

func (b *builder) writeHyperlink(buf *bytes.Buffer, url string, sizePt float64, rgb string) {
	rid := b.addRel("http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink", url, "External")
	sz := halfPts(sizePt)
	fmt.Fprintf(buf, `<w:hyperlink r:id="%s" w:history="1"><w:r><w:rPr><w:color w:val="%s"/><w:sz w:val="%d"/><w:szCs w:val="%d"/><w:u w:val="single"/></w:rPr><w:t xml:space="preserve">%s</w:t></w:r></w:hyperlink>`,
		rid, rgb, sz, sz, xmlEsc(url))
}

type paraOpts struct {
	noIndent     bool
	hanging      bool
	align        string // "", "center", "left"
	keepNext     bool
	keepLines    bool
	pageBreak    bool
	tabRightTwip int
	markSizePt   float64
}

func (b *builder) writeParagraph(opts paraOpts, inner func(buf *bytes.Buffer)) {
	var p bytes.Buffer
	p.WriteString("<w:p><w:pPr>")
	if opts.keepNext {
		p.WriteString("<w:keepNext/>")
	}
	if opts.keepLines {
		p.WriteString("<w:keepLines/>")
	}
	if opts.tabRightTwip > 0 {
		fmt.Fprintf(&p, `<w:tabs><w:tab w:val="right" w:leader="dot" w:pos="%d"/></w:tabs>`, opts.tabRightTwip)
	}
	if opts.hanging {
		unit := int(math.Round(b.style.BodySize * 20))
		ch := b.style.FirstLineIndentChars
		fmt.Fprintf(&p, `<w:ind w:left="%d" w:leftChars="%d" w:hanging="%d" w:hangingChars="%d"/>`,
			2*ch*unit, ch*100, ch*unit, ch*100)
	} else if opts.noIndent {
		p.WriteString(`<w:ind w:firstLine="0" w:firstLineChars="0"/>`)
	}
	if opts.align != "" {
		fmt.Fprintf(&p, `<w:jc w:val="%s"/>`, opts.align)
	}
	if opts.markSizePt > 0 {
		sz := halfPts(opts.markSizePt)
		fmt.Fprintf(&p, `<w:rPr><w:sz w:val="%d"/><w:szCs w:val="%d"/></w:rPr>`, sz, sz)
	}
	p.WriteString("</w:pPr>")
	if opts.pageBreak {
		p.WriteString(`<w:r><w:br w:type="page"/></w:r>`)
	}
	hasContent := opts.pageBreak
	if inner != nil {
		before := p.Len()
		inner(&p)
		if p.Len() > before {
			hasContent = true
		}
	}
	p.WriteString("</w:p>")
	b.body.Write(p.Bytes())
	b.lastBlank = !hasContent
}

func (b *builder) writeBlankParagraph() {
	b.writeParagraph(paraOpts{noIndent: true}, nil)
}

func (b *builder) writeCover() {
	for i := 0; i < 9; i++ {
		b.writeBlankParagraph()
	}
	b.writeParagraph(paraOpts{noIndent: true}, func(buf *bytes.Buffer) {
		b.writeRun(buf, b.ruleText, ruleSizePt, false, b.teal, "")
	})
	b.writeBlankParagraph()
	b.writeParagraph(paraOpts{noIndent: true}, func(buf *bytes.Buffer) {
		b.writeRun(buf, b.cfg.Title, 28, true, b.teal, "")
	})
	b.writeParagraph(paraOpts{noIndent: true}, func(buf *bytes.Buffer) {
		if b.cfg.Subtitle != "" {
			b.writeRun(buf, b.cfg.Subtitle, 14, false, colorInk, "")
		}
	})
	b.writeBlankParagraph()
	b.writeParagraph(paraOpts{noIndent: true}, func(buf *bytes.Buffer) {
		b.writeRun(buf, b.ruleText, ruleSizePt, false, colorGrey, "")
	})
	for i := 0; i < 15; i++ {
		b.writeBlankParagraph()
	}
	b.writeParagraph(paraOpts{noIndent: true}, func(buf *bytes.Buffer) {
		if b.cfg.Org != "" {
			b.writeRun(buf, b.cfg.Org, 16, true, colorInk, "")
		}
	})
	b.writeParagraph(paraOpts{noIndent: true}, func(buf *bytes.Buffer) {
		if b.cfg.Author != "" {
			b.writeRun(buf, b.cfg.Author, 11, false, colorMuted, "")
		}
	})
	b.writeParagraph(paraOpts{noIndent: true}, func(buf *bytes.Buffer) {
		if b.cfg.VersionDate != "" {
			b.writeRun(buf, "版本日期　"+b.cfg.VersionDate, 11, false, colorMuted, "")
		}
	})
	b.writeParagraph(paraOpts{noIndent: true}, func(buf *bytes.Buffer) {
		if b.cfg.URL != "" {
			b.writeHyperlink(buf, b.cfg.URL, 10, colorMuted)
		}
	})
}

func (b *builder) writeTOC(titles []string, tocPages map[string]int) {
	b.writeParagraph(paraOpts{noIndent: true, pageBreak: true}, func(buf *bytes.Buffer) {
		b.writeRun(buf, tocTitle, b.style.H1Size, true, b.teal, "")
	})
	b.writeParagraph(paraOpts{noIndent: true}, func(buf *bytes.Buffer) {
		b.writeRun(buf, b.ruleText, ruleSizePt, false, colorGrey, "")
	})
	tabTwips := int(math.Round(float64(b.textWEmu) / emuPerTwip))
	for _, t := range titles {
		pg := "00"
		if tocPages != nil {
			if n, ok := tocPages[t]; ok {
				pg = fmt.Sprintf("%d", n)
			}
		}
		b.writeParagraph(paraOpts{noIndent: true, tabRightTwip: tabTwips}, func(buf *bytes.Buffer) {
			b.writeRun(buf, t, b.style.BodySize, false, "", "")
			buf.WriteString("<w:r><w:tab/></w:r>")
			b.writeRun(buf, pg, b.style.BodySize, false, "", "")
		})
	}
}

func (b *builder) addHeading(text string, level int, toc *[]string) {
	if level == 1 && len(*toc) > 0 && !b.lastBlank {
		b.writeBlankParagraph()
	}
	opts := paraOpts{noIndent: true, keepNext: true}
	if level == 1 {
		if len(*toc) == 0 {
			opts.pageBreak = true
		}
		*toc = append(*toc, text)
	}
	switch level {
	case 1:
		b.writeParagraph(opts, func(buf *bytes.Buffer) {
			b.writeRun(buf, text, b.style.H1Size, true, b.teal, "")
		})
		b.writeParagraph(paraOpts{noIndent: true}, func(buf *bytes.Buffer) {
			b.writeRun(buf, b.ruleText, ruleSizePt, false, colorGrey, "")
		})
	case 2:
		if text == "本章重點" || text == "常見問題" {
			b.writeParagraph(opts, func(buf *bytes.Buffer) {
				b.writeRun(buf, "── ", b.style.H3Size, false, colorGrey, "")
				b.writeRun(buf, text, b.style.H3Size, true, b.teal, "")
				b.writeRun(buf, " "+b.boxRuleStr, b.style.H3Size, false, colorGrey, "")
			})
		} else {
			b.writeParagraph(opts, func(buf *bytes.Buffer) {
				b.writeRun(buf, "▍", b.style.H2Size, true, b.teal, "")
				b.writeRun(buf, text, b.style.H2Size, true, b.tealD, "")
			})
		}
	default:
		b.writeParagraph(opts, func(buf *bytes.Buffer) {
			b.writeRun(buf, "■ ", 9, false, b.teal, "")
			b.writeRun(buf, text, b.style.H3Size, true, b.tealD, "")
		})
	}
}

func (b *builder) addImage(imgPath string) error {
	data, err := os.ReadFile(imgPath)
	if err != nil {
		return err
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("無法讀取圖片尺寸 %s：%w", imgPath, err)
	}
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(imgPath), "."))
	if ext == "" {
		ext = format
	}
	if ext == "jpeg" {
		ext = "jpg"
	}
	b.extSet[ext] = true

	mediaName := fmt.Sprintf("image%d.%s", len(b.media)+1, ext)
	b.media = append(b.media, mediaAsset{Name: mediaName, Ext: ext, Data: data})
	rid := b.addRel("http://schemas.openxmlformats.org/officeDocument/2006/relationships/image", "media/"+mediaName, "")

	availW := float64(b.textWEmu - b.outlineEmu)
	availH := float64(b.maxImgHEmu - b.outlineEmu)
	wEmu := availW
	hEmu := wEmu * float64(cfg.Height) / float64(cfg.Width)
	if hEmu > availH {
		hEmu = availH
		wEmu = availH * float64(cfg.Width) / float64(cfg.Height)
	}
	cx, cy := int64(math.Round(wEmu)), int64(math.Round(hEmu))
	halfOut := b.outlineEmu / 2
	docID := b.nextDocPr
	b.nextDocPr++

	b.writeParagraph(paraOpts{noIndent: true, align: "center", keepNext: true}, func(buf *bytes.Buffer) {
		fmt.Fprintf(buf,
			`<w:r><w:drawing><wp:inline distT="0" distB="0" distL="0" distR="0">`+
				`<wp:extent cx="%d" cy="%d"/>`+
				`<wp:effectExtent l="%d" t="%d" r="%d" b="%d"/>`+
				`<wp:docPr id="%d" name="Picture %d"/>`+
				`<wp:cNvGraphicFramePr><a:graphicFrameLocks xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" noChangeAspect="1"/></wp:cNvGraphicFramePr>`+
				`<a:graphic xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">`+
				`<a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture">`+
				`<pic:pic xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture">`+
				`<pic:nvPicPr><pic:cNvPr id="0" name="%s"/><pic:cNvPicPr/></pic:nvPicPr>`+
				`<pic:blipFill><a:blip r:embed="%s"/><a:stretch><a:fillRect/></a:stretch></pic:blipFill>`+
				`<pic:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="%d" cy="%d"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom>`+
				`<a:ln w="%d"><a:solidFill><a:srgbClr val="%s"/></a:solidFill></a:ln>`+
				`</pic:spPr></pic:pic></a:graphicData></a:graphic></wp:inline></w:drawing></w:r>`,
			cx, cy, halfOut, halfOut, halfOut, halfOut,
			docID, docID, xmlEsc(mediaName), rid, cx, cy,
			b.outlineEmu, b.style.PictureOutlineColor,
		)
	})
	return nil
}

func (b *builder) addCaption(text string, keepNext bool) {
	opts := paraOpts{noIndent: true, keepNext: keepNext}
	loc := parser.CaptionHeadRe.FindStringIndex(text)
	if loc != nil {
		opts.align = "center"
	}
	b.writeParagraph(opts, func(buf *bytes.Buffer) {
		if loc != nil {
			b.writeRun(buf, text[loc[0]:loc[1]], b.style.CaptionSize, true, b.teal, "")
			rest := strings.ReplaceAll(text[loc[1]:], "`", "")
			b.writeRun(buf, rest, b.style.CaptionSize, true, colorInk, "")
		} else {
			b.writeRun(buf, strings.ReplaceAll(text, "`", ""), b.style.CaptionSize, true, colorInk, "")
		}
	})
}

func (b *builder) addCitation(text string) {
	body := parser.PhotoHeadRe.ReplaceAllString(text, "照片來源：")
	b.writeParagraph(paraOpts{noIndent: true, align: "center", keepLines: true, markSizePt: b.style.CiteSize}, func(buf *bytes.Buffer) {
		pos := 0
		for _, loc := range parser.URLRe.FindAllStringIndex(body, -1) {
			if loc[0] > pos {
				b.writeRun(buf, body[pos:loc[0]], b.style.CiteSize, false, b.style.CiteColor, "")
			}
			b.writeHyperlink(buf, body[loc[0]:loc[1]], b.style.CiteSize, b.style.CiteColor)
			pos = loc[1]
		}
		if pos < len(body) {
			b.writeRun(buf, body[pos:], b.style.CiteSize, false, b.style.CiteColor, "")
		}
	})
}

func charWidth(r rune) float64 {
	if r > 0x7F && (unicode.Is(unicode.Han, r) || unicode.In(r, unicode.Hiragana, unicode.Katakana, unicode.Hangul) || (r >= 0x3000 && r <= 0x303F) || (r >= 0xFF00 && r <= 0xFFEF)) {
		return 1.0
	}
	if r >= 'A' && r <= 'Z' {
		return 0.74
	}
	if (r >= '0' && r <= '9') || r == '_' {
		return 0.58
	}
	if r == ' ' {
		return 0.30
	}
	if r >= 'a' && r <= 'z' {
		return 0.55
	}
	return 0.62
}

func textWidth(s string) float64 {
	total := 0.0
	for _, r := range s {
		total += charWidth(r)
	}
	return total
}

func (b *builder) cleanCellLine(s string) string {
	if b.style.HighlightUnderlineColor != "" && strings.Contains(s, "==") {
		var sb strings.Builder
		for _, seg := range splitInlineHighlight(s) {
			sb.WriteString(stripBackticks(seg.text))
		}
		return sb.String()
	}
	return stripBackticks(s)
}

func (b *builder) columnWidths(rows [][]string, total int) []int {
	em := b.style.TableSize * 20.0
	pad := float64(b.style.TableCellMarginTwips[1] + b.style.TableCellMarginTwips[3])
	ncol := len(rows[0])
	nat := make([]float64, ncol)
	mn := make([]float64, ncol)
	colCellTotals := make([][]float64, ncol)

	for ri, r := range rows {
		for c, cell := range r {
			cellSum := 0.0
			for _, rawLine := range strings.Split(cell, "<br>") {
				line := b.cleanCellLine(rawLine)
				lw := textWidth(line)
				cellSum += lw
				if lw > nat[c] {
					nat[c] = lw
				}
				if b.style.TableModern {
					tokens := modernTokenRe.FindAllString(line, -1)
					capEm := 14.0
					if strings.Contains(line, "/") {
						capEm = 11.5
					}
					tokMax := 0.0
					for _, w := range tokens {
						tw := math.Min(textWidth(w), capEm)
						if tw > tokMax {
							tokMax = tw
						}
					}
					hdrFloor := 3.0
					if ri == 0 {
						hdrFloor = math.Min(lw, 4.5)
					}
					cand := math.Max(tokMax, hdrFloor)
					if cand > mn[c] {
						mn[c] = cand
					}
				} else {
					words := classicTokenRe.FindAllString(line, -1)
					for _, w := range words {
						if tw := textWidth(w); tw > mn[c] {
							mn[c] = tw
						}
					}
				}
			}
			if ri > 0 || len(rows) == 1 {
				if cellSum < 1.0 {
					cellSum = 1.0
				}
				colCellTotals[c] = append(colCellTotals[c], cellSum)
			}
		}
	}

	sumNat, sumMn := 0.0, 0.0
	for c := 0; c < ncol; c++ {
		nat[c] = nat[c]*em*1.04 + pad
		mn[c] = math.Min(math.Max(mn[c]*1.04, 3.0)*em+pad, nat[c])
		sumNat += nat[c]
		sumMn += mn[c]
	}

	totF := float64(total)
	w := make([]float64, ncol)
	switch {
	case sumMn >= totF:
		for c := 0; c < ncol; c++ {
			w[c] = mn[c] / sumMn * totF
		}
	case sumNat <= totF:
		for c := 0; c < ncol; c++ {
			w[c] = nat[c] + (totF-sumNat)*nat[c]/sumNat
		}
	case b.style.TableModern:
		weights := make([]float64, ncol)
		for c := 0; c < ncol; c++ {
			loads := colCellTotals[c]
			if len(loads) == 0 {
				loads = []float64{1.0}
			}
			sumL, maxL := 0.0, 0.0
			for _, v := range loads {
				sumL += v
				if v > maxL {
					maxL = v
				}
			}
			meanL := sumL / float64(len(loads))
			weights[c] = math.Sqrt(meanL * maxL)
		}
		copy(w, mn)
		locked := map[int]bool{}
		sumW := func() float64 {
			s := 0.0
			for _, v := range w {
				s += v
			}
			return s
		}
		for c := 0; c < ncol; c++ {
			if nat[c] <= 10.5*em+pad && sumW()-w[c]+nat[c] <= totF {
				w[c] = nat[c]
				locked[c] = true
			}
		}
		for iter := 0; iter < ncol+2; iter++ {
			rem := totF - sumW()
			if rem <= 1 {
				break
			}
			var active []int
			wSum := 0.0
			for c := 0; c < ncol; c++ {
				if !locked[c] && w[c] < nat[c]-1 {
					active = append(active, c)
					wSum += weights[c]
				}
			}
			if len(active) == 0 {
				break
			}
			if wSum == 0 {
				wSum = 1.0
			}
			cappedAny := false
			for _, c := range active {
				targetW := w[c] + rem*(weights[c]/wSum)
				if targetW >= nat[c] {
					w[c] = nat[c]
					locked[c] = true
					cappedAny = true
				}
			}
			if !cappedAny {
				for _, c := range active {
					w[c] += rem * (weights[c] / wSum)
				}
				break
			}
		}
	default:
		lo, hi := 0.0, 0.0
		for _, n := range nat {
			if n > hi {
				hi = n
			}
		}
		for iter := 0; iter < 60; iter++ {
			t := (lo + hi) / 2
			s := 0.0
			for c := 0; c < ncol; c++ {
				s += math.Max(mn[c], math.Min(nat[c], t))
			}
			if s > totF {
				hi = t
			} else {
				lo = t
			}
		}
		sumC := 0.0
		var capped []int
		for c := 0; c < ncol; c++ {
			w[c] = math.Max(mn[c], math.Min(nat[c], lo))
			sumC += w[c]
			if nat[c] > lo && mn[c] <= lo {
				capped = append(capped, c)
			}
		}
		if len(capped) > 0 {
			extra := (totF - sumC) / float64(len(capped))
			for _, c := range capped {
				w[c] += extra
			}
		}
	}

	out := make([]int, ncol)
	sumInt := 0
	for c := 0; c < ncol; c++ {
		out[c] = int(w[c])
		sumInt += out[c]
	}
	out[ncol-1] += total - sumInt
	return out
}

func (b *builder) addTable(rows [][]string, where string) error {
	ncol := len(rows[0])
	norm := make([][]string, len(rows))
	for i, r := range rows {
		if len(r) > ncol {
			return fmt.Errorf("%s：表格列有 %d 格，表頭只有 %d 格：%s", where, len(r), ncol, r[0])
		}
		padded := make([]string, ncol)
		copy(padded, r)
		norm[i] = padded
	}
	total := int(float64(b.textWEmu) / emuPerTwip)
	widths := b.columnWidths(norm, total)
	layoutType := "fixed"
	if b.style.TableAutofit {
		layoutType = "autofit"
	}

	var tb bytes.Buffer
	tb.WriteString("<w:tbl><w:tblPr>")
	fmt.Fprintf(&tb, `<w:tblW w:w="%d" w:type="dxa"/>`, total)
	fmt.Fprintf(&tb, `<w:tblInd w:w="%d" w:type="dxa"/>`, b.style.TableCellMarginTwips[1])
	tb.WriteString("<w:tblBorders>")
	if b.style.TableModern {
		fmt.Fprintf(&tb, `<w:top w:val="single" w:sz="10" w:space="0" w:color="%s"/>`, b.teal)
		tb.WriteString(`<w:left w:val="none"/>`)
		fmt.Fprintf(&tb, `<w:bottom w:val="single" w:sz="10" w:space="0" w:color="%s"/>`, b.teal)
		tb.WriteString(`<w:right w:val="none"/>`)
		tb.WriteString(`<w:insideH w:val="single" w:sz="4" w:space="0" w:color="CBD5E1"/>`)
		tb.WriteString(`<w:insideV w:val="none"/>`)
	} else {
		for _, side := range []string{"top", "left", "bottom", "right", "insideH", "insideV"} {
			fmt.Fprintf(&tb, `<w:%s w:val="single" w:sz="%d" w:space="0" w:color="%s"/>`, side, tableBorderSz, tableBorderC)
		}
	}
	tb.WriteString("</w:tblBorders>")
	fmt.Fprintf(&tb, `<w:tblLayout w:type="%s"/>`, layoutType)
	fmt.Fprintf(&tb, `<w:tblCellMar><w:top w:w="%d" w:type="dxa"/><w:left w:w="%d" w:type="dxa"/><w:bottom w:w="%d" w:type="dxa"/><w:right w:w="%d" w:type="dxa"/></w:tblCellMar>`,
		b.style.TableCellMarginTwips[0], b.style.TableCellMarginTwips[1], b.style.TableCellMarginTwips[2], b.style.TableCellMarginTwips[3])
	tb.WriteString("</w:tblPr><w:tblGrid>")
	for _, w := range widths {
		fmt.Fprintf(&tb, `<w:gridCol w:w="%d"/>`, w)
	}
	tb.WriteString("</w:tblGrid>")

	for ri, row := range norm {
		tb.WriteString("<w:tr><w:trPr><w:cantSplit/>")
		if ri == 0 {
			tb.WriteString("<w:tblHeader/>")
		}
		tb.WriteString("</w:trPr>")
		for ci, cell := range row {
			tb.WriteString("<w:tc><w:tcPr>")
			fmt.Fprintf(&tb, `<w:tcW w:w="%d" w:type="dxa"/>`, widths[ci])
			if b.style.TableModern {
				if ri == 0 {
					fmt.Fprintf(&tb, `<w:tcBorders><w:bottom w:val="single" w:sz="8" w:space="0" w:color="%s"/></w:tcBorders>`, b.teal)
					tb.WriteString(`<w:shd w:val="clear" w:color="auto" w:fill="EBF5F7"/>`)
				} else if ri%2 == 0 {
					tb.WriteString(`<w:shd w:val="clear" w:color="auto" w:fill="F8FAFC"/>`)
				}
				vAlign := "top"
				if ri == 0 {
					vAlign = "center"
				}
				fmt.Fprintf(&tb, `<w:vAlign w:val="%s"/>`, vAlign)
			}
			tb.WriteString("</w:tcPr><w:p><w:pPr>")
			if ri == 0 && len(norm) > 1 {
				tb.WriteString("<w:keepNext/>")
			}
			tb.WriteString(`<w:ind w:firstLine="0" w:firstLineChars="0"/>`)
			if b.style.TableModern {
				tb.WriteString(`<w:jc w:val="left"/>`)
			}
			tb.WriteString("</w:pPr>")
			cellRGB := ""
			if b.style.TableModern {
				if ri == 0 {
					cellRGB = b.tealD
				} else {
					cellRGB = colorInk
				}
			}
			for n, part := range strings.Split(cell, "<br>") {
				if n > 0 {
					tb.WriteString("<w:r><w:br/></w:r>")
				}
				b.writeInlineSpans(&tb, part, b.style.TableSize, ri == 0, cellRGB)
			}
			tb.WriteString("</w:p></w:tc>")
		}
		tb.WriteString("</w:tr>")
	}
	tb.WriteString("</w:tbl>")
	b.body.Write(tb.Bytes())
	b.lastBlank = false
	b.writeBlankParagraph()
	return nil
}

func (b *builder) renderChapter(mdPath string, seenImgs map[string]bool, toc *[]string) error {
	raw, err := os.ReadFile(mdPath)
	if err != nil {
		return err
	}
	blocks := parser.ParseBlocks(string(raw))
	var pending []string

	flush := func(caption string, keepNext bool) error {
		for _, img := range pending {
			if err := b.addImage(img); err != nil {
				return err
			}
		}
		if caption != "" {
			b.addCaption(caption, keepNext)
		}
		pending = nil
		return nil
	}

	textAt := func(j int) string {
		if j < 0 || j >= len(blocks) || blocks[j].Kind != parser.BlockLine {
			return ""
		}
		return blocks[j].Line
	}

	for i, blk := range blocks {
		if blk.Kind == parser.BlockTable {
			if err := flush("", false); err != nil {
				return err
			}
			if err := b.addTable(blk.Rows, filepath.Base(mdPath)); err != nil {
				return err
			}
			continue
		}
		line := blk.Line
		if m := parser.ImgLineRe.FindStringSubmatch(line); m != nil {
			imgAbs, err := filepath.Abs(filepath.Join(filepath.Dir(mdPath), m[1]))
			if err != nil {
				return err
			}
			if seenImgs[imgAbs] {
				return fmt.Errorf("圖片重複使用 %s", imgAbs)
			}
			seenImgs[imgAbs] = true
			pending = append(pending, imgAbs)
			continue
		}
		if parser.CaptionHeadRe.MatchString(line) {
			nxt := textAt(i + 1)
			if err := flush(line, parser.PhotoHeadRe.MatchString(nxt)); err != nil {
				return err
			}
			continue
		}
		if parser.PhotoHeadRe.MatchString(line) {
			if !parser.CaptionHeadRe.MatchString(textAt(i - 1)) {
				return fmt.Errorf("%s：照片來源行必須緊接在「圖 N.M.」圖說之後：%s", filepath.Base(mdPath), line)
			}
			b.addCitation(line)
			continue
		}
		if err := flush("", false); err != nil {
			return err
		}
		switch {
		case strings.HasPrefix(line, "# "):
			b.addHeading(strings.TrimSpace(line[2:]), 1, toc)
		case strings.HasPrefix(line, "## "):
			b.addHeading(strings.TrimSpace(line[3:]), 2, toc)
		case strings.HasPrefix(line, "### "):
			b.addHeading(strings.TrimSpace(line[4:]), 3, toc)
		case strings.HasPrefix(line, ">"):
			body := strings.TrimSpace(strings.TrimLeft(line, "> "))
			b.writeParagraph(paraOpts{}, func(buf *bytes.Buffer) {
				if mm := calloutAlertRe.FindStringSubmatch(body); mm != nil {
					b.writeRun(buf, mm[1], b.style.BodySize, true, colorAlert, "")
					body = mm[2]
				}
				b.writeInlineSpans(buf, body, b.style.BodySize, false, "")
			})
		default:
			if mq := faqRe.FindStringSubmatch(line); mq != nil {
				leadColor := b.teal
				if mq[1] != "問" {
					leadColor = colorMuted
				}
				b.writeParagraph(paraOpts{hanging: true}, func(buf *bytes.Buffer) {
					b.writeRun(buf, mq[1]+"：", b.style.BodySize, true, leadColor, "")
					b.writeInlineSpans(buf, mq[2], b.style.BodySize, false, "")
				})
			} else {
				b.writeParagraph(paraOpts{}, func(buf *bytes.Buffer) {
					b.writeInlineSpans(buf, line, b.style.BodySize, false, "")
				})
			}
		}
	}
	return flush("", false)
}

func (b *builder) buildContentTypes() string {
	var sb strings.Builder
	sb.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	sb.WriteString(`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">`)
	sb.WriteString(`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>`)
	sb.WriteString(`<Default Extension="xml" ContentType="application/xml"/>`)
	for ext := range b.extSet {
		ct := "image/" + ext
		if ext == "jpg" {
			ct = "image/jpeg"
		}
		fmt.Fprintf(&sb, `<Default Extension="%s" ContentType="%s"/>`, ext, ct)
	}
	sb.WriteString(`<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>`)
	sb.WriteString(`<Override PartName="/word/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.styles+xml"/>`)
	sb.WriteString(`<Override PartName="/word/settings.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.settings+xml"/>`)
	sb.WriteString(`<Override PartName="/word/footer1.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.footer+xml"/>`)
	sb.WriteString(`<Override PartName="/word/footer2.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.footer+xml"/>`)
	sb.WriteString(`<Override PartName="/docProps/core.xml" ContentType="application/vnd.openxmlformats-package.core-properties+xml"/>`)
	sb.WriteString(`<Override PartName="/docProps/app.xml" ContentType="application/vnd.openxmlformats-officedocument.extended-properties+xml"/>`)
	sb.WriteString(`</Types>`)
	return sb.String()
}

func (b *builder) buildDocRels() string {
	var sb strings.Builder
	sb.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	sb.WriteString(`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
	sb.WriteString(`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>`)
	sb.WriteString(`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/settings" Target="settings.xml"/>`)
	sb.WriteString(`<Relationship Id="rId3" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/footer" Target="footer1.xml"/>`)
	sb.WriteString(`<Relationship Id="rId4" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/footer" Target="footer2.xml"/>`)
	for _, r := range b.rels {
		if r.TargetMode != "" {
			fmt.Fprintf(&sb, `<Relationship Id="%s" Type="%s" Target="%s" TargetMode="%s"/>`,
				r.ID, r.Type, xmlEsc(r.Target), r.TargetMode)
		} else {
			fmt.Fprintf(&sb, `<Relationship Id="%s" Type="%s" Target="%s"/>`,
				r.ID, r.Type, xmlEsc(r.Target))
		}
	}
	sb.WriteString(`</Relationships>`)
	return sb.String()
}

func (b *builder) buildStylesXML() string {
	lineTwips := int(math.Round(240.0 * b.style.LineSpacing))
	spaceTwips := int(math.Round(20.0 * b.style.ParagraphSpacingPt))
	bodySz := halfPts(b.style.BodySize)
	indentChars := b.style.FirstLineIndentChars * 100
	indentTwips := int(math.Round(float64(b.style.FirstLineIndentChars) * b.style.BodySize * 20))
	rFonts := fmt.Sprintf(`<w:rFonts w:ascii="%s" w:hAnsi="%s" w:eastAsia="%s" w:cs="%s"/>`,
		xmlEsc(b.cfg.BodyFontLatin), xmlEsc(b.cfg.BodyFontLatin), xmlEsc(b.cfg.BodyFontEastAsia), xmlEsc(b.cfg.BodyFontLatin))
	pPrBase := fmt.Sprintf(`<w:overflowPunct w:val="0"/><w:snapToGrid w:val="0"/><w:spacing w:before="%d" w:after="%d" w:line="%d" w:lineRule="auto"/>`,
		spaceTwips, spaceTwips, lineTwips)

	return fmt.Sprintf(
		`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`+
			`<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">`+
			`<w:docDefaults>`+
			`<w:rPrDefault><w:rPr>%s<w:sz w:val="%d"/><w:szCs w:val="%d"/><w:lang w:val="en-US" w:eastAsia="zh-TW"/></w:rPr></w:rPrDefault>`+
			`<w:pPrDefault><w:pPr>%s<w:jc w:val="%s"/></w:pPr></w:pPrDefault>`+
			`</w:docDefaults>`+
			`<w:style w:type="paragraph" w:default="1" w:styleId="Normal">`+
			`<w:name w:val="Normal"/><w:qFormat/>`+
			`<w:pPr>%s<w:ind w:firstLine="%d" w:firstLineChars="%d"/><w:jc w:val="%s"/></w:pPr>`+
			`<w:rPr>%s<w:sz w:val="%d"/><w:szCs w:val="%d"/></w:rPr>`+
			`</w:style>`+
			`</w:styles>`,
		rFonts, bodySz, bodySz, pPrBase, b.style.Align,
		pPrBase, indentTwips, indentChars, b.style.Align,
		rFonts, bodySz, bodySz,
	)
}

func (b *builder) buildSettingsXML() string {
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<w:settings xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">` +
		`<w:compat>` +
		`<w:doNotExpandShiftReturn/>` +
		`<w:useFELayout/>` +
		`<w:compatSetting w:name="compatibilityMode" w:uri="http://schemas.microsoft.com/office/word" w:val="14"/>` +
		`</w:compat>` +
		`<w:themeFontLang w:val="en-US" w:eastAsia="zh-TW"/>` +
		`</w:settings>`
}

func (b *builder) buildDocumentXML() string {
	wTwips := int(math.Round(a4WidthCm * emuPerCm / emuPerTwip))
	hTwips := int(math.Round(a4HeightCm * emuPerCm / emuPerTwip))
	mTwips := int(math.Round(float64(b.marginEmu) / emuPerTwip))
	var sb strings.Builder
	sb.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	sb.WriteString(`<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing">`)
	sb.WriteString(`<w:body>`)
	sb.Write(b.body.Bytes())
	// Intentionally omits <w:docGrid/> to keep snap-to-grid completely disabled.
	fmt.Fprintf(&sb,
		`<w:sectPr>`+
			`<w:footerReference w:type="first" r:id="rId3"/>`+
			`<w:footerReference w:type="default" r:id="rId4"/>`+
			`<w:pgSz w:w="%d" w:h="%d"/>`+
			`<w:pgMar w:top="%d" w:right="%d" w:bottom="%d" w:left="%d" w:header="720" w:footer="720" w:gutter="0"/>`+
			`<w:titlePg/>`+
			`</w:sectPr></w:body></w:document>`,
		wTwips, hTwips, mTwips, mTwips, mTwips, mTwips,
	)
	return sb.String()
}

func (b *builder) buildFooterFirstXML() string {
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<w:ftr xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">` +
		`<w:p><w:pPr><w:pStyle w:val="Normal"/><w:ind w:firstLine="0" w:firstLineChars="0"/></w:pPr></w:p>` +
		`</w:ftr>`
}

func (b *builder) buildFooterDefaultXML() string {
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<w:ftr xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">` +
		`<w:p><w:pPr><w:pStyle w:val="Normal"/><w:ind w:firstLine="0" w:firstLineChars="0"/><w:jc w:val="center"/></w:pPr>` +
		`<w:r><w:rPr><w:sz w:val="18"/><w:szCs w:val="18"/></w:rPr>` +
		`<w:fldChar w:fldCharType="begin"/><w:instrText xml:space="preserve">PAGE</w:instrText><w:fldChar w:fldCharType="separate"/><w:fldChar w:fldCharType="end"/>` +
		`</w:r></w:p></w:ftr>`
}

func (b *builder) buildCoreXML() string {
	return fmt.Sprintf(
		`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`+
			`<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/">`+
			`<dc:title>%s</dc:title>`+
			`<dc:creator>%s</dc:creator>`+
			`<cp:lastModifiedBy>%s</cp:lastModifiedBy>`+
			`</cp:coreProperties>`,
		xmlEsc(b.cfg.Title), xmlEsc(b.cfg.Author), xmlEsc(b.cfg.Author),
	)
}

func (b *builder) writeZip(outPath string) error {
	f, err := os.Create(outPath)
	if err != nil {
		return err
	}
	defer f.Close()

	zw := zip.NewWriter(f)
	addText := func(name, content string) error {
		w, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = w.Write([]byte(content))
		return err
	}

	rootRels := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
		`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/>` +
		`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties" Target="docProps/core.xml"/>` +
		`<Relationship Id="rId3" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/extended-properties" Target="docProps/app.xml"/>` +
		`</Relationships>`

	appXML := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<Properties xmlns="http://schemas.openxmlformats.org/officeDocument/2006/extended-properties">` +
		`<Application>wumanual</Application>` +
		`</Properties>`

	entries := []struct {
		name string
		body string
	}{
		{"[Content_Types].xml", b.buildContentTypes()},
		{"_rels/.rels", rootRels},
		{"docProps/core.xml", b.buildCoreXML()},
		{"docProps/app.xml", appXML},
		{"word/_rels/document.xml.rels", b.buildDocRels()},
		{"word/styles.xml", b.buildStylesXML()},
		{"word/settings.xml", b.buildSettingsXML()},
		{"word/footer1.xml", b.buildFooterFirstXML()},
		{"word/footer2.xml", b.buildFooterDefaultXML()},
		{"word/document.xml", b.buildDocumentXML()},
	}
	for _, e := range entries {
		if err := addText(e.name, e.body); err != nil {
			return err
		}
	}
	for _, m := range b.media {
		w, err := zw.Create("word/media/" + m.Name)
		if err != nil {
			return err
		}
		if _, err := w.Write(m.Data); err != nil {
			return err
		}
	}
	return zw.Close()
}
