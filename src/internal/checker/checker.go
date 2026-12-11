package checker

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/AcaiHi/writing-manuals/internal/config"
	"github.com/AcaiHi/writing-manuals/internal/parser"
)

const CaptionMaxRunes = 20

var (
	chapTitleNumRe = regexp.MustCompile(`^第 (\d+) 章`)
	refRe          = regexp.MustCompile(`圖 ?(\d+)\.(\d+)((?:\([a-z]\))*)`)
	refTailRe      = regexp.MustCompile(`^(?:、|\s*至\s*(?:圖 ?)?)(\d+)\.(\d+)`)
	subfigRe       = regexp.MustCompile(`圖 ?\d+\.\d+\s*\([a-z]\)`)
	oldFmtRe       = regexp.MustCompile(`【圖|圖 ?\d+-\d+`)
	captionSubRe   = regexp.MustCompile(`\([a-z]\)`)
	quoteOrCodeRe  = regexp.MustCompile("「[^」]*」|`[^`]*`")
	highlightRe    = regexp.MustCompile(`==([^=\n]+)==`)
	cjkAsciiRe     = regexp.MustCompile(`[\p{Han}][A-Za-z0-9]|[A-Za-z0-9][\p{Han}]`)
	cjkHalfPunctRe = regexp.MustCompile(`[\p{Han}][,;:!?]|[,;:!?][\p{Han}]`)
)

// Issue represents one validation problem found in chapter Markdown files.
type Issue struct {
	Kind  string `json:"kind"`
	Where string `json:"where"`
	Msg   string `json:"msg"`
}

// Report aggregates all check findings and document statistics.
type Report struct {
	Issues            []Issue  `json:"issues"`
	Chapters          int      `json:"chapters"`
	Tables            int      `json:"tables"`
	FiguresDefined    int      `json:"figures_defined"`
	ImagesUsed        int      `json:"images_used"`
	PhotoCreditCount  int      `json:"photo_credit_count"`
	PhotoCreditFigs   int      `json:"photo_credit_figures"`
	SkippedOptionals  []string `json:"skipped_optionals"`
	FixedFiles        int      `json:"fixed_files"`
}

type planEntry struct {
	Num  string
	Sub  string
	Kind string
}

type creditEntry struct {
	Author  string
	License string
	URL     string
}

type figDef struct {
	Subs    []string
	Caption string
	Chapter int
	Where   string
}

type figRef struct {
	Chapter int
	Para    string
	Key     string
	Where   string
}

// Options controls checker behavior.
type Options struct {
	Fix bool
}

// Run validates all NN-*.md chapters according to cfg.
func Run(cfg config.ManualConfig, opts Options) (*Report, error) {
	chDir := config.ResolvePath(cfg.BaseDir, cfg.ChaptersDir)
	figDir := config.ResolvePath(cfg.BaseDir, cfg.FiguresDir)

	files, err := parser.ListChapterFiles(chDir)
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("章節資料夾 %s 中沒有 NN-*.md 章節檔", chDir)
	}

	figRel, err := filepath.Rel(chDir, figDir)
	if err != nil {
		figRel = "../figures"
	}
	figRel = filepath.ToSlash(figRel)

	planPath, err := optionalPath(cfg.BaseDir, cfg.FigurePlan, "figurePlan", false)
	if err != nil {
		return nil, err
	}
	credPath, err := optionalPath(cfg.BaseDir, cfg.PhotoCredits, "photoCredits", false)
	if err != nil {
		return nil, err
	}
	boxPat, err := optionalPath(cfg.BaseDir, cfg.Annotations, "annotations", true)
	if err != nil {
		return nil, err
	}

	planMap, err := loadPlan(planPath)
	if err != nil {
		return nil, err
	}
	credMap, err := loadCredits(credPath)
	if err != nil {
		return nil, err
	}
	boxMap, err := loadBoxes(boxPat)
	if err != nil {
		return nil, err
	}

	rep := &Report{Chapters: len(files)}
	addIssue := func(kind, where, msg string) {
		rep.Issues = append(rep.Issues, Issue{Kind: kind, Where: where, Msg: msg})
	}

	checkChapterFiles(files, addIssue)

	cited := map[string][]string{}
	used := map[string][]string{}
	figDefs := map[string]figDef{}
	var refs []figRef
	lastFig := ""

	for _, fpath := range files {
		fname := filepath.Base(fpath)
		chap, _ := strconv.Atoi(fname[:2])
		rawBytes, err := os.ReadFile(fpath)
		if err != nil {
			return nil, err
		}
		lines := parser.SplitLines(string(rawBytes))
		rep.Tables += checkTables(fname, lines, addIssue)

		type h1Hit struct {
			ln   int
			text string
		}
		var h1s []h1Hit
		for i, l := range lines {
			if m := parser.HeadingRe.FindStringSubmatch(l); m != nil && m[1] == "#" {
				h1s = append(h1s, h1Hit{ln: i + 1, text: m[2]})
			}
		}
		if len(h1s) != 1 {
			addIssue("heading", fname, fmt.Sprintf("每個章節檔應恰有一個「# 」章標題，實際 %d 個", len(h1s)))
		} else if cm := chapTitleNumRe.FindStringSubmatch(h1s[0].text); cm != nil {
			n, _ := strconv.Atoi(cm[1])
			if n != chap {
				addIssue("heading", fmt.Sprintf("%s:%d", fname, h1s[0].ln), fmt.Sprintf("標題寫第 %d 章，但檔號是第 %d 章", n, chap))
			}
		}

		sec, sub := 0, 0
		var newLines []string
		changed := false
		var pendingFID, pendingWhere string
		expect := 0
		prevNonBlank := ""

		for i, line := range lines {
			ln := i + 1
			where := fmt.Sprintf("%s:%d", fname, ln)

			if hm := parser.HeadingRe.FindStringSubmatch(line); hm != nil && len(hm[1]) >= 2 {
				if nm := parser.SecNumRe.FindStringSubmatch(hm[2]); nm != nil {
					a, _ := strconv.Atoi(nm[1])
					b, _ := strconv.Atoi(nm[2])
					cStr := nm[3]
					numText := strings.TrimSpace(nm[0])
					if (len(hm[1]) == 2) != (cStr == "") {
						addIssue("heading", where, fmt.Sprintf("標題層級 %d 與編號 %s 不符（## 用 N.M，### 用 N.M.K）", len(hm[1]), numText))
					} else if a != chap {
						addIssue("heading", where, fmt.Sprintf("節編號 %s 出現在第 %d 章", numText, chap))
					} else if cStr == "" {
						if b != sec+1 {
							addIssue("heading", where, fmt.Sprintf("節 %s：應為 %d.%d", numText, chap, sec+1))
						}
						sec, sub = b, 0
					} else {
						cNum, _ := strconv.Atoi(cStr)
						if b != sec {
							addIssue("heading", where, fmt.Sprintf("小節 %s 不在第 %d.%d 節之下", numText, chap, sec))
						} else if cNum != sub+1 {
							addIssue("heading", where, fmt.Sprintf("小節 %s：應為 %d.%d.%d", numText, chap, b, sub+1))
						}
						sub = cNum
					}
				}
			}

			if om := oldFmtRe.FindString(line); om != "" {
				addIssue("format", where, fmt.Sprintf("舊式圖號（請用 圖 N.M / 圖 N.M. 名稱）：%s", om))
			}
			if sm := subfigRe.FindString(line); sm != "" {
				addIssue("subfig", where, fmt.Sprintf("不可使用子圖編號：%s", sm))
			}

			im := parser.ImgLineRe.FindStringSubmatch(line)
			if im != nil {
				link := im[1]
				ext := filepath.Ext(link)
				baseName := filepath.Base(link)
				fid := strings.TrimSuffix(baseName, ext)
				want := figRel + "/" + fid + ".png"
				if _, err := os.Stat(filepath.Join(figDir, fid+".png")); err == nil && link != want {
					addIssue("link", where, fmt.Sprintf("%s：%s -> %s", fid, link, want))
					if opts.Fix {
						line = fmt.Sprintf("![](%s)", want)
						link = want
						changed = true
					}
				}
				resolved := config.ResolvePath(chDir, link)
				if _, err := os.Stat(resolved); err != nil {
					addIssue("link", where, fmt.Sprintf("圖片檔不存在 %s", link))
				}
				used[fid] = append(used[fid], where)
				if pendingFID != "" {
					addIssue("caption", pendingWhere, fmt.Sprintf("圖片 %s 之後沒有自己的圖說", pendingFID))
				}
				pendingFID, pendingWhere = fid, where
			}

			cm := parser.CaptionRe.FindStringSubmatch(line)
			if cm != nil {
				n, _ := strconv.Atoi(cm[1])
				k, _ := strconv.Atoi(cm[2])
				rest := cm[3]
				key := fmt.Sprintf("%d.%d", n, k)
				if n != chap {
					addIssue("number", where, fmt.Sprintf("圖說 圖 %s 出現在第 %d 章", key, chap))
				}
				if _, dup := figDefs[key]; dup {
					addIssue("number", where, fmt.Sprintf("圖說 圖 %s 重複", key))
				}
				if pendingFID == "" || !parser.ImgLineRe.MatchString(prevNonBlank) {
					addIssue("caption", where, fmt.Sprintf("圖 %s：圖說不在圖片正下方", key))
				}
				expect++
				if k != expect {
					addIssue("number", where, fmt.Sprintf("圖 %s：依順序應為 圖 %d.%d", key, chap, expect))
				}
				fid := pendingFID
				lastFig = key
				var subs []string
				if fid != "" {
					subs = []string{fid}
				}
				figDefs[key] = figDef{Subs: subs, Caption: rest, Chapter: chap, Where: where}
				name := strings.TrimSpace(rest)
				if !strings.HasPrefix(rest, " ") || name == "" {
					addIssue("caption", where, fmt.Sprintf("圖 %s：圖說缺少名稱（格式「圖 N.M. 名稱」）", key))
				}
				if utf8.RuneCountInString(name) > CaptionMaxRunes {
					addIssue("caption", where, fmt.Sprintf("圖 %s：圖名超過 %d 字（%d）", key, CaptionMaxRunes, utf8.RuneCountInString(name)))
				}
				if captionSubRe.MatchString(name) {
					addIssue("subfig", where, fmt.Sprintf("圖 %s：圖說列出子圖", key))
				}
				if fid != "" {
					if pl, ok := planMap[fid]; ok && pl.Num != "圖 "+key {
						addIssue("plan", where, fmt.Sprintf("%s：計畫為 %s，手冊為 %s", fid, pl.Num, key))
					}
				}
				pendingFID, pendingWhere = "", ""
			} else if pendingFID != "" && strings.TrimSpace(line) != "" && im == nil {
				addIssue("caption", where, fmt.Sprintf("圖片 %s 之後沒有圖說", pendingFID))
				pendingFID, pendingWhere = "", ""
			}

			ph := parser.PhotoRe.FindStringSubmatch(line)
			if ph != nil {
				if !parser.CaptionRe.MatchString(prevNonBlank) {
					addIssue("credit", where, "照片來源行不在圖說正下方")
				}
				seenNames := map[string]bool{}
				for _, entry := range strings.Split(ph[1], "；") {
					rawParts := strings.Split(entry, "，")
					if len(rawParts) != 4 {
						addIssue("credit", where, fmt.Sprintf("每筆需為「名稱，作者，授權，網址」：%s", truncateRunes(entry, 40)))
						continue
					}
					name := strings.TrimSpace(rawParts[0])
					author := strings.TrimSpace(rawParts[1])
					lic := strings.TrimSpace(rawParts[2])
					u := strings.TrimSpace(rawParts[3])
					if credPath != "" {
						row, ok := credMap[name]
						if !ok {
							addIssue("credit", where, fmt.Sprintf("「%s」不在照片來源清單中", name))
						} else if row.Author != author || row.License != lic || row.URL != u {
							addIssue("credit", where, fmt.Sprintf("%s：作者 / 授權 / 網址與清單不同 (%s, %s, %s)", name, row.Author, row.License, row.URL))
						} else if !strings.HasPrefix(lic, "CC BY") {
							addIssue("credit", where, fmt.Sprintf("%s：%s 不需標註來源，請刪除", name, lic))
						}
					}
					if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
						addIssue("credit", where, fmt.Sprintf("%s：網址須以 http:// 或 https:// 開頭", name))
					}
					if seenNames[name] {
						addIssue("credit", where, fmt.Sprintf("%s 在同一行標註兩次", name))
					}
					seenNames[name] = true
					cited[name] = append(cited[name], lastFig)
				}
			}

			if strings.TrimSpace(line) != "" {
				prevNonBlank = line
			}

			if !strings.HasPrefix(line, "#") && im == nil && cm == nil && ph == nil && strings.TrimSpace(line) != "" {
				for _, idx := range refRe.FindAllStringSubmatchIndex(line, -1) {
					chNum := line[idx[2]:idx[3]]
					figNum := line[idx[4]:idx[5]]
					refs = append(refs, figRef{Chapter: chap, Para: line, Key: chNum + "." + figNum, Where: where})
					pos := idx[1]
					for pos < len(line) {
						tm := refTailRe.FindStringSubmatchIndex(line[pos:])
						if tm == nil {
							break
						}
						// Make sure not followed by a digit (negative lookahead (?!\d))
						endAbs := pos + tm[1]
						if endAbs < len(line) && line[endAbs] >= '0' && line[endAbs] <= '9' {
							break
						}
						seg := line[pos : pos+tm[1]]
						tCh := line[pos+tm[2] : pos+tm[3]]
						tFig := line[pos+tm[4] : pos+tm[5]]
						if strings.Contains(seg, "至") && tCh == chNum {
							a, _ := strconv.Atoi(figNum)
							b, _ := strconv.Atoi(tFig)
							for x := a + 1; x <= b; x++ {
								refs = append(refs, figRef{Chapter: chap, Para: line, Key: fmt.Sprintf("%s.%d", chNum, x), Where: where})
							}
						} else {
							refs = append(refs, figRef{Chapter: chap, Para: line, Key: tCh + "." + tFig, Where: where})
						}
						pos = endAbs
					}
				}

				if !opts.Fix {
					if idx, ok := findFullWidthParenOutsideQuotes(line); ok {
						addIssue("typo", where, fmt.Sprintf("全形括號（第 %d 字）：…%s…", idx, contextAroundRune(line, idx, 8)))
					}
				}

				// Deterministic order for term checks
				termKeys := make([]string, 0, len(cfg.Terms))
				for k := range cfg.Terms {
					termKeys = append(termKeys, k)
				}
				sort.Strings(termKeys)
				for _, bad := range termKeys {
					if strings.Contains(line, bad) {
						good := cfg.Terms[bad]
						if good != nil && *good != "" {
							addIssue("term", where, fmt.Sprintf("「%s」 -> 「%s」", bad, *good))
						} else {
							addIssue("term", where, fmt.Sprintf("「%s」（不可使用）", bad))
						}
					}
				}

				// Strip 「...」 and `...` BEFORE checking == pairs, spacing, and half-width punctuation.
				stripped := quoteOrCodeRe.ReplaceAllString(line, "「」")
				if strings.Count(stripped, "==")%2 != 0 {
					addIssue("typo", where, "未閉合的 ==重點底線== 標記")
				}
				stripped = highlightRe.ReplaceAllString(stripped, "$1")
				for _, m := range cjkAsciiRe.FindAllString(stripped, -1) {
					addIssue("spacing", where, fmt.Sprintf("中文與英數字相鄰未空格「%s」", m))
				}
				for _, m := range cjkHalfPunctRe.FindAllString(stripped, -1) {
					addIssue("typo", where, fmt.Sprintf("中文旁使用半形標點「%s」", m))
				}
			}

			if opts.Fix {
				fixed := FixParens(line)
				if fixed != line {
					line = fixed
					changed = true
				}
			}
			newLines = append(newLines, line)
		}

		if opts.Fix && changed {
			content := strings.Join(newLines, "\n") + "\n"
			if err := os.WriteFile(fpath, []byte(content), 0o644); err != nil {
				return nil, err
			}
			rep.FixedFiles++
		}
	}

	// Photo credits coverage
	if credPath != "" {
		names := make([]string, 0, len(credMap))
		for k := range credMap {
			names = append(names, k)
		}
		sort.Strings(names)
		for _, name := range names {
			row := credMap[name]
			if strings.HasPrefix(row.License, "CC BY") && len(cited[name]) == 0 {
				addIssue("credit", filepath.Base(credPath), fmt.Sprintf("%s（%s）從未在手冊中標註", name, row.License))
			}
		}
	}

	// Numbering continuity per chapter
	byCh := map[int][]int{}
	for key, d := range figDefs {
		parts := strings.Split(key, ".")
		num, _ := strconv.Atoi(parts[1])
		byCh[d.Chapter] = append(byCh[d.Chapter], num)
	}
	chKeys := make([]int, 0, len(byCh))
	for k := range byCh {
		chKeys = append(chKeys, k)
	}
	sort.Ints(chKeys)
	for _, ch := range chKeys {
		nums := byCh[ch]
		sort.Ints(nums)
		ok := true
		for i, v := range nums {
			if v != i+1 {
				ok = false
				break
			}
		}
		if !ok {
			addIssue("number", fmt.Sprintf("ch%d", ch), fmt.Sprintf("圖號不連續：%v", nums))
		}
	}

	// Usage checks
	usedKeys := make([]string, 0, len(used))
	for k := range used {
		usedKeys = append(usedKeys, k)
	}
	sort.Strings(usedKeys)
	for _, fid := range usedKeys {
		ws := used[fid]
		if len(ws) > 1 {
			addIssue("usage", strings.Join(ws, ", "), fmt.Sprintf("%s 使用了 %d 次（每張圖只能用一次）", fid, len(ws)))
		}
		if planPath != "" {
			if pl, ok := planMap[fid]; ok {
				if pl.Kind == "只拍不放" {
					addIssue("usage", ws[0], fmt.Sprintf("%s 在計畫中為「只拍不放」卻被使用", fid))
				}
			} else {
				addIssue("usage", ws[0], fmt.Sprintf("%s 不在圖表計畫中", fid))
			}
		}
	}
	if planPath != "" {
		pKeys := make([]string, 0, len(planMap))
		for k := range planMap {
			pKeys = append(pKeys, k)
		}
		sort.Strings(pKeys)
		for _, fid := range pKeys {
			pl := planMap[fid]
			if pl.Kind == "放入" && len(used[fid]) == 0 {
				addIssue("usage", filepath.Base(planPath), fmt.Sprintf("%s（%s%s）計畫放入但未使用", fid, pl.Num, pl.Sub))
			}
		}
	}

	// Reference checks
	refd := map[string]bool{}
	for _, r := range refs {
		if _, ok := figDefs[r.Key]; !ok {
			addIssue("ref", r.Where, fmt.Sprintf("引用了不存在的 圖 %s", r.Key))
			continue
		}
		refd[r.Key] = true
	}
	defKeys := make([]string, 0, len(figDefs))
	for k := range figDefs {
		defKeys = append(defKeys, k)
	}
	sort.Strings(defKeys)
	for _, key := range defKeys {
		d := figDefs[key]
		if !refd[key] {
			addIssue("ref", d.Where, fmt.Sprintf("圖 %s 從未在敘述中被引用", key))
		}
	}

	// Annotation box checks (case-insensitive: A <-> (a))
	for _, key := range defKeys {
		d := figDefs[key]
		for _, fid := range d.Subs {
			labels, ok := boxMap[fid]
			if !ok || len(labels) == 0 {
				continue
			}
			var sb strings.Builder
			for _, r := range refs {
				if r.Key == key {
					sb.WriteString(r.Para)
				}
			}
			paraText := refRe.ReplaceAllString(sb.String(), "")
			letters := make([]string, 0, len(labels))
			for l := range labels {
				letters = append(letters, l)
			}
			sort.Strings(letters)
			for _, letter := range letters {
				low := strings.ToLower(letter)
				label := labels[letter]
				if !strings.Contains(paraText, "("+low+")") && !strings.Contains(paraText, "("+letter+")") {
					msg := fmt.Sprintf("圖 %s [%s] 標註 (%s) %s 未在引用段落中提到", key, fid, low, label)
					addIssue("box", d.Where, strings.TrimSpace(strings.ReplaceAll(msg, "  ", " ")))
				}
			}
		}
	}

	rep.FiguresDefined = len(figDefs)
	rep.ImagesUsed = len(used)
	figSet := map[string]bool{}
	for _, fs := range cited {
		rep.PhotoCreditCount += len(fs)
		for _, f := range fs {
			figSet[f] = true
		}
	}
	rep.PhotoCreditFigs = len(figSet)
	if planPath == "" {
		rep.SkippedOptionals = append(rep.SkippedOptionals, "figurePlan")
	}
	if credPath == "" {
		rep.SkippedOptionals = append(rep.SkippedOptionals, "photoCredits")
	}
	if boxPat == "" {
		rep.SkippedOptionals = append(rep.SkippedOptionals, "annotations")
	}

	return rep, nil
}

func checkChapterFiles(files []string, addIssue func(string, string, string)) {
	counts := map[int]int{}
	maxNum := -1
	for _, f := range files {
		n, _ := strconv.Atoi(filepath.Base(f)[:2])
		counts[n]++
		if n > maxNum {
			maxNum = n
		}
	}
	var dups []int
	for k, c := range counts {
		if c > 1 {
			dups = append(dups, k)
		}
	}
	sort.Ints(dups)
	for _, k := range dups {
		addIssue("order", "chapters", fmt.Sprintf("章檔編號 %02d 被多個檔案使用", k))
	}
	var missing []string
	for k := 0; k <= maxNum; k++ {
		if counts[k] == 0 {
			missing = append(missing, fmt.Sprintf("%02d", k))
		}
	}
	if len(missing) > 0 {
		addIssue("order", "chapters", fmt.Sprintf("章檔編號缺號：%s", strings.Join(missing, ", ")))
	}
}

func checkTables(name string, lines []string, addIssue func(string, string, string)) int {
	n := 0
	for i := 0; i < len(lines); {
		if !strings.HasPrefix(strings.TrimSpace(lines[i]), "|") {
			i++
			continue
		}
		where := fmt.Sprintf("%s:%d", name, i+1)
		if i+1 >= len(lines) || !parser.IsTableSep(lines[i+1]) {
			addIssue("table", where, "以 | 開頭的行不屬於任何表格（需要表頭列 + |---| 分隔列）")
			i++
			continue
		}
		header := parser.SplitRow(lines[i])
		ncol := len(header)
		for _, c := range header {
			if c == "" {
				addIssue("table", where, "表頭有空白儲存格")
				break
			}
		}
		sepCols := len(parser.SplitRow(lines[i+1]))
		if sepCols != ncol {
			addIssue("table", fmt.Sprintf("%s:%d", name, i+2), fmt.Sprintf("分隔列有 %d 格，表頭有 %d 格", sepCols, ncol))
		}
		i += 2
		body := 0
		for i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), "|") {
			w := fmt.Sprintf("%s:%d", name, i+1)
			if parser.IsTableSep(lines[i]) {
				addIssue("table", w, "表格中出現第二個分隔列")
			} else {
				body++
				cells := parser.SplitRow(lines[i])
				if len(cells) != ncol {
					addIssue("table", w, fmt.Sprintf("此列有 %d 格，表頭有 %d 格（儲存格內的 | 要寫成 \\|）", len(cells), ncol))
				}
				for _, c := range cells {
					if strings.Contains(c, "![") {
						addIssue("table", w, "表格儲存格內不可放圖片")
						break
					}
				}
			}
			i++
		}
		if body == 0 {
			addIssue("table", where, "表格沒有內容列")
		}
		n++
	}
	return n
}

func optionalPath(base, val, key string, allowGlob bool) (string, error) {
	if strings.TrimSpace(val) == "" {
		return "", nil
	}
	p := config.ResolvePath(base, val)
	if !allowGlob {
		info, err := os.Stat(p)
		if err != nil || info.IsDir() {
			return "", fmt.Errorf("設定檔 %s 指向的檔案不存在：%s", key, p)
		}
	}
	return p, nil
}

func loadPlan(path string) (map[string]planEntry, error) {
	out := map[string]planEntry{}
	if path == "" {
		return out, nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	for _, line := range parser.SplitLines(string(b)) {
		trimmed := strings.Trim(strings.TrimSpace(line), "|")
		raw := strings.Split(trimmed, "|")
		if len(raw) != 8 {
			continue
		}
		cells := make([]string, 8)
		for i, c := range raw {
			cells[i] = strings.TrimSpace(c)
		}
		if cells[5] == "放入" || cells[5] == "只拍不放" {
			out[cells[3]] = planEntry{Num: cells[1], Sub: cells[2], Kind: cells[5]}
		}
	}
	return out, nil
}

func loadCredits(path string) (map[string]creditEntry, error) {
	out := map[string]creditEntry{}
	if path == "" {
		return out, nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	for _, line := range parser.SplitLines(string(b)) {
		trimmed := strings.Trim(strings.TrimSpace(line), "|")
		raw := strings.Split(trimmed, "|")
		if len(raw) != 4 {
			continue
		}
		c0 := strings.TrimSpace(raw[0])
		if c0 == "" || c0 == "File" || strings.Trim(c0, "-") == "" {
			continue
		}
		stem := strings.TrimSuffix(filepath.Base(c0), filepath.Ext(c0))
		name := strings.SplitN(stem, "_", 2)[0]
		out[name] = creditEntry{
			Author:  strings.TrimSpace(raw[2]),
			License: strings.TrimSpace(raw[3]),
			URL:     strings.TrimSpace(raw[1]),
		}
	}
	return out, nil
}

// loadBoxes supports both legacy *.boxes.json and capturing-journeys manifest.json.
func loadBoxes(pattern string) (map[string]map[string]string, error) {
	out := map[string]map[string]string{}
	if pattern == "" {
		return out, nil
	}
	var matches []string
	if info, err := os.Stat(pattern); err == nil && !info.IsDir() {
		matches = []string{pattern}
	} else {
		var err error
		matches, err = filepath.Glob(pattern)
		if err != nil {
			return nil, fmt.Errorf("annotations glob 無效 %q：%w", pattern, err)
		}
		sort.Strings(matches)
	}
	for _, f := range matches {
		b, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		b = []byte(strings.TrimPrefix(string(b), "\uFEFF"))
		var raw map[string]json.RawMessage
		if err := json.Unmarshal(b, &raw); err != nil {
			return nil, fmt.Errorf("標註檔 %s 不是有效的 JSON：%w", f, err)
		}
		if screensRaw, hasScreens := raw["screens"]; hasScreens {
			var screens []struct {
				ID    string                     `json:"id"`
				Boxes map[string]json.RawMessage `json:"boxes"`
			}
			if err := json.Unmarshal(screensRaw, &screens); err == nil {
				for _, s := range screens {
					if s.ID == "" || len(s.Boxes) == 0 {
						continue
					}
					entry := map[string]string{}
					for letter, metaRaw := range s.Boxes {
						var meta struct {
							Label string `json:"label"`
						}
						_ = json.Unmarshal(metaRaw, &meta)
						entry[letter] = meta.Label
					}
					out[s.ID] = entry
				}
				continue
			}
		}
		for fid, boxesRaw := range raw {
			var boxMap map[string]json.RawMessage
			if err := json.Unmarshal(boxesRaw, &boxMap); err != nil {
				continue
			}
			entry := map[string]string{}
			for letter, metaRaw := range boxMap {
				var meta struct {
					Label string `json:"label"`
				}
				_ = json.Unmarshal(metaRaw, &meta)
				entry[letter] = meta.Label
			}
			out[fid] = entry
		}
	}
	return out, nil
}

func quoteFlags(runes []rune) []bool {
	flags := make([]bool, len(runes))
	depth := 0
	inCode := false
	for i, r := range runes {
		if r == '`' {
			inCode = !inCode
		} else if !inCode && r == '「' {
			depth++
		} else if !inCode && r == '」' {
			if depth > 0 {
				depth--
			}
		}
		flags[i] = depth > 0 || inCode
	}
	return flags
}

func findFullWidthParenOutsideQuotes(line string) (int, bool) {
	runes := []rune(line)
	flags := quoteFlags(runes)
	for i, r := range runes {
		if !flags[i] && (r == '（' || r == '）') {
			return i, true
		}
	}
	return -1, false
}

func needsSpaceBeforeOpen(r rune) bool {
	return unicode.Is(unicode.Han, r) || (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '」'
}

func needsSpaceAfterClose(r rune) bool {
	return unicode.Is(unicode.Han, r) || (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '「'
}

// FixParens converts full-width parens outside 「」/`code` into spaced half-width parens.
func FixParens(line string) string {
	if strings.HasPrefix(line, "#") || parser.ImgLineRe.MatchString(line) {
		return line
	}
	runes := []rune(line)
	flags := quoteFlags(runes)
	var out []rune
	for i, r := range runes {
		if !flags[i] && (r == '（' || r == '）') {
			if r == '（' {
				if len(out) > 0 && needsSpaceBeforeOpen(out[len(out)-1]) {
					out = append(out, ' ')
				}
				out = append(out, '(')
			} else {
				out = append(out, ')')
				if i+1 < len(runes) && needsSpaceAfterClose(runes[i+1]) {
					out = append(out, ' ')
				}
			}
		} else {
			out = append(out, r)
		}
	}
	return string(out)
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

func contextAroundRune(s string, idx, radius int) string {
	r := []rune(s)
	start := idx - radius
	if start < 0 {
		start = 0
	}
	end := idx + radius
	if end > len(r) {
		end = len(r)
	}
	return string(r[start:end])
}

// FormatReport renders a human-readable summary identical in structure to check_manual.py.
func FormatReport(rep *Report) string {
	var sb strings.Builder
	order := []string{}
	grouped := map[string][]Issue{}
	for _, iss := range rep.Issues {
		if _, exists := grouped[iss.Kind]; !exists {
			order = append(order, iss.Kind)
		}
		grouped[iss.Kind] = append(grouped[iss.Kind], iss)
	}
	for _, k := range order {
		items := grouped[k]
		fmt.Fprintf(&sb, "## %s (%d)\n", k, len(items))
		for _, it := range items {
			fmt.Fprintf(&sb, "- %s: %s\n", it.Where, it.Msg)
		}
	}
	if len(order) > 0 {
		sb.WriteString("\n")
	}
	fmt.Fprintf(&sb, "TOTAL %d issues; chapters %d; tables %d; figures defined %d; images used %d; photo credits %d entries on %d figures\n",
		len(rep.Issues), rep.Chapters, rep.Tables, rep.FiguresDefined, rep.ImagesUsed, rep.PhotoCreditCount, rep.PhotoCreditFigs)
	if len(rep.SkippedOptionals) > 0 {
		fmt.Fprintf(&sb, "（設定檔未指定，已略過相關檢查：%s）\n", strings.Join(rep.SkippedOptionals, ", "))
	}
	return sb.String()
}
