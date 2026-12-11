package parser

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var (
	ChapterFileRe = regexp.MustCompile(`^[0-9]{2}-.*\.md$`)
	HeadingRe     = regexp.MustCompile(`^(#{1,3}) (.*)$`)
	SecNumRe      = regexp.MustCompile(`^(\d+)\.(\d+)(?:\.(\d+))?(?:\s|$)`)
	ImgLineRe     = regexp.MustCompile(`^!\[[^\]]*\]\(([^)]+)\)\s*$`)
	CaptionRe     = regexp.MustCompile(`^圖 (\d+)\.(\d+)\.(.*)$`)
	CaptionHeadRe = regexp.MustCompile(`^圖 \d+\.\d+\.`)
	PhotoRe       = regexp.MustCompile(`^>\s*照片來源：(.*)$`)
	PhotoHeadRe   = regexp.MustCompile(`^>\s*照片來源：`)
	URLRe         = regexp.MustCompile(`https?://[!-~]+`)
)

// IsTableSep reports whether line is a Markdown table separator row like |---|:--:|.
// Go's RE2 does not support lookahead, so we check '|' presence explicitly.
func IsTableSep(line string) bool {
	s := strings.TrimSpace(line)
	if !strings.Contains(s, "|") {
		return false
	}
	return tableSepRE2.MatchString(s)
}

var tableSepRE2 = regexp.MustCompile(`^\|?\s*:?-+:?\s*(\|\s*:?-+:?\s*)*\|?\s*$`)

// BlockKind identifies a parsed Markdown chapter block.
type BlockKind int

const (
	BlockLine BlockKind = iota
	BlockTable
)

// Block is either a single trimmed non-blank line or a parsed Markdown table.
type Block struct {
	Kind BlockKind
	Line string
	Rows [][]string
}

// SplitRow splits one Markdown table row into cells, handling escaped \|.
func SplitRow(line string) []string {
	s := strings.TrimSpace(line)
	if strings.HasPrefix(s, "|") {
		s = s[1:]
	}
	if strings.HasSuffix(s, "|") && !strings.HasSuffix(s, `\|`) {
		s = s[:len(s)-1]
	}
	var cells []string
	var cur strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) && s[i+1] == '|' {
			cur.WriteByte('|')
			i++
			continue
		}
		if s[i] == '|' {
			cells = append(cells, strings.TrimSpace(cur.String()))
			cur.Reset()
			continue
		}
		cur.WriteByte(s[i])
	}
	cells = append(cells, strings.TrimSpace(cur.String()))
	return cells
}

// ParseBlocks parses chapter Markdown text into sequential non-blank lines and tables.
func ParseBlocks(text string) []Block {
	raw := SplitLines(text)
	var items []Block
	for i := 0; i < len(raw); {
		s := strings.TrimSpace(raw[i])
		if s == "" {
			i++
			continue
		}
		if strings.HasPrefix(s, "|") && i+1 < len(raw) && IsTableSep(raw[i+1]) {
			rows := [][]string{SplitRow(s)}
			i += 2
			for i < len(raw) && strings.HasPrefix(strings.TrimSpace(raw[i]), "|") {
				rows = append(rows, SplitRow(raw[i]))
				i++
			}
			items = append(items, Block{Kind: BlockTable, Rows: rows})
			continue
		}
		items = append(items, Block{Kind: BlockLine, Line: s})
		i++
	}
	return items
}

// SplitLines splits text on \r\n or \n without preserving line endings.
func SplitLines(text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.TrimSuffix(text, "\n")
	if text == "" {
		return nil
	}
	return strings.Split(text, "\n")
}

// ListChapterFiles returns sorted NN-*.md files inside chaptersDir.
func ListChapterFiles(chaptersDir string) ([]string, error) {
	entries, err := os.ReadDir(chaptersDir)
	if err != nil {
		return nil, fmt.Errorf("找不到章節資料夾 %s：%w", chaptersDir, err)
	}
	var files []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if ChapterFileRe.MatchString(e.Name()) {
			files = append(files, filepath.Join(chaptersDir, e.Name()))
		}
	}
	sort.Strings(files)
	return files, nil
}

// ExtractTocTitles returns all level-1 ("# ") headings across chapter files in order.
func ExtractTocTitles(files []string) ([]string, error) {
	var titles []string
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		for _, line := range SplitLines(string(b)) {
			if strings.HasPrefix(line, "# ") {
				titles = append(titles, strings.TrimSpace(line[2:]))
			}
		}
	}
	return titles, nil
}

// FigureLocation records where a figure ("圖 N.M.") is defined in chapter Markdown.
type FigureLocation struct {
	Key        string // e.g. "2.1"
	Chapter    string // filename e.g. "02-上架申請.md"
	ImageLine  int    // 1-based line number of ![](...)
	CaptionLn  int    // 1-based line number of 圖 N.M.
	PrevParaLn int    // 1-based line number of nearest non-blank paragraph before image
	Caption    string
}

// IndexFigures scans chapter files and maps "N.M" -> FigureLocation (used by blank-page locator).
func IndexFigures(files []string) map[string]FigureLocation {
	out := make(map[string]FigureLocation)
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		lines := SplitLines(string(b))
		imgLn := 0
		prevPara := 0
		for i, line := range lines {
			ln := i + 1
			s := strings.TrimSpace(line)
			if s == "" {
				continue
			}
			if ImgLineRe.MatchString(s) {
				imgLn = ln
				continue
			}
			if m := CaptionRe.FindStringSubmatch(s); m != nil {
				key := m[1] + "." + m[2]
				out[key] = FigureLocation{
					Key:        key,
					Chapter:    filepath.Base(f),
					ImageLine:  imgLn,
					CaptionLn:  ln,
					PrevParaLn: prevPara,
					Caption:    strings.TrimSpace(m[3]),
				}
				imgLn = 0
				continue
			}
			if !strings.HasPrefix(s, "#") && !PhotoHeadRe.MatchString(s) {
				prevPara = ln
			}
		}
	}
	return out
}
