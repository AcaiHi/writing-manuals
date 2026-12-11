package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const (
	DefaultConfigRel = "docs/manual/manual.config.json"
	DefaultMarginCm  = 2.2
	DefaultCharsCm   = 60
)

var (
	hexColorRe     = regexp.MustCompile(`^[0-9A-F]{6}$`)
	invalidTitleRe = regexp.MustCompile(`[\\/:*?"<>|]`)
)

// ManualConfig represents manual.config.json.
type ManualConfig struct {
	Title            string             `json:"title"`
	Subtitle         string             `json:"subtitle"`
	Org              string             `json:"org"`
	Author           string             `json:"author"`
	VersionDate      string             `json:"versionDate"`
	URL              string             `json:"url"`
	AccentColor      string             `json:"accentColor"`
	ChaptersDir      string             `json:"chaptersDir"`
	FiguresDir       string             `json:"figuresDir"`
	OutDir           string             `json:"outDir"`
	BodyFontEastAsia string             `json:"bodyFontEastAsia"`
	BodyFontLatin    string             `json:"bodyFontLatin"`
	Terms            map[string]*string `json:"terms"`
	FigurePlan       string             `json:"figurePlan"`
	PhotoCredits     string             `json:"photoCredits"`
	Annotations      string             `json:"annotations"`

	// Resolved directory containing the config file (not serialized).
	BaseDir string `json:"-"`
	// Unknown top-level keys reported as non-fatal reminders.
	UnknownKeys []string `json:"-"`
}

// ManualStyle represents manual.style.json.
type ManualStyle struct {
	BodySize                float64    `json:"bodySize"`
	H1Size                  float64    `json:"h1Size"`
	H2Size                  float64    `json:"h2Size"`
	H3Size                  float64    `json:"h3Size"`
	CaptionSize             float64    `json:"captionSize"`
	TableSize               float64    `json:"tableSize"`
	CiteSize                float64    `json:"citeSize"`
	CiteColor               string     `json:"citeColor"`
	FirstLineIndentChars    int        `json:"firstLineIndentChars"`
	Align                   string     `json:"align"`
	LineSpacing             float64    `json:"lineSpacing"`
	ParagraphSpacingPt      float64    `json:"paragraphSpacingPt"`
	PictureOutlineColor     string     `json:"pictureOutlineColor"`
	PictureOutlinePt        float64    `json:"pictureOutlinePt"`
	MarginCm                float64    `json:"marginCm"`
	MaxImageHeightCm        float64    `json:"maxImageHeightCm"`
	TableCellMarginTwips    [4]int     `json:"tableCellMarginTwips"`
	RuleChars               int        `json:"ruleChars"`
	BoxRuleChars            int        `json:"boxRuleChars"`
	TableAutofit            bool       `json:"tableAutofit"`
	HighlightUnderlineColor string     `json:"highlightUnderlineColor"`
	HighlightBold           bool       `json:"highlightBold"`
	TableModern             bool       `json:"tableModern"`
	UnknownKeys             []string   `json:"-"`
}

// DefaultConfig returns a ManualConfig populated with built-in defaults.
func DefaultConfig() ManualConfig {
	return ManualConfig{
		Title:            "使用說明書",
		AccentColor:      "028090",
		ChaptersDir:      "chapters",
		FiguresDir:       "figures",
		OutDir:           ".",
		BodyFontEastAsia: "微軟正黑體",
		BodyFontLatin:    "Arial",
		Terms:            map[string]*string{},
	}
}

// DefaultStyle returns a ManualStyle populated with built-in defaults.
func DefaultStyle() ManualStyle {
	return ManualStyle{
		BodySize:                11,
		H1Size:                  18,
		H2Size:                  14,
		H3Size:                  12,
		CaptionSize:             10,
		TableSize:               10,
		CiteSize:                4,
		CiteColor:               "A6A6A6",
		FirstLineIndentChars:    2,
		Align:                   "both",
		LineSpacing:             1.0,
		ParagraphSpacingPt:      0,
		PictureOutlineColor:     "A6A6A6",
		PictureOutlinePt:        1,
		MarginCm:                DefaultMarginCm,
		MaxImageHeightCm:        21.5,
		TableCellMarginTwips:    [4]int{0, 0, 0, 0},
		RuleChars:               73,
		BoxRuleChars:            46,
		TableAutofit:            false,
		HighlightUnderlineColor: "",
		HighlightBold:           true,
		TableModern:             false,
	}
}

var knownConfigKeys = map[string]bool{
	"title": true, "subtitle": true, "org": true, "author": true,
	"versionDate": true, "url": true, "accentColor": true,
	"chaptersDir": true, "figuresDir": true, "outDir": true,
	"bodyFontEastAsia": true, "bodyFontLatin": true, "terms": true,
	"figurePlan": true, "photoCredits": true, "annotations": true,
}

var knownStyleKeys = map[string]bool{
	"bodySize": true, "h1Size": true, "h2Size": true, "h3Size": true,
	"captionSize": true, "tableSize": true, "citeSize": true, "citeColor": true,
	"firstLineIndentChars": true, "align": true, "lineSpacing": true,
	"paragraphSpacingPt": true, "pictureOutlineColor": true, "pictureOutlinePt": true,
	"marginCm": true, "maxImageHeightCm": true, "tableCellMarginTwips": true,
	"ruleChars": true, "boxRuleChars": true, "tableAutofit": true,
	"highlightUnderlineColor": true, "highlightBold": true, "tableModern": true,
}

func stripUTF8BOM(b []byte) []byte {
	return bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF})
}

// LoadConfig reads and validates manual.config.json.
func LoadConfig(path string) (ManualConfig, error) {
	cfg := DefaultConfig()
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, fmt.Errorf("找不到設定檔 %s（請在專案根目錄執行，或以 --config 指定）", path)
		}
		return cfg, fmt.Errorf("無法讀取設定檔 %s：%w", path, err)
	}
	raw = stripUTF8BOM(raw)

	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return cfg, fmt.Errorf("設定檔 %s 不是有效的 JSON：%w", path, err)
	}
	if obj == nil {
		return cfg, fmt.Errorf("設定檔 %s 的最外層必須是物件", path)
	}

	for k := range obj {
		if !knownConfigKeys[k] && !strings.HasPrefix(k, "_") {
			cfg.UnknownKeys = append(cfg.UnknownKeys, k)
		}
	}
	sort.Strings(cfg.UnknownKeys)

	// Unmarshal non-null keys onto defaults.
	filtered := make(map[string]json.RawMessage, len(obj))
	for k, v := range obj {
		if bytes.Equal(bytes.TrimSpace(v), []byte("null")) {
			continue
		}
		filtered[k] = v
	}
	repacked, _ := json.Marshal(filtered)
	if err := json.Unmarshal(repacked, &cfg); err != nil {
		return cfg, fmt.Errorf("設定檔 %s 欄位型別錯誤：%w", path, err)
	}
	if cfg.Terms == nil {
		cfg.Terms = map[string]*string{}
	}

	color := strings.ToUpper(strings.TrimPrefix(strings.TrimSpace(cfg.AccentColor), "#"))
	if !hexColorRe.MatchString(color) {
		return cfg, fmt.Errorf("設定檔 accentColor 必須是 6 位十六進位色碼（例如 028090），目前為 %q", cfg.AccentColor)
	}
	cfg.AccentColor = color

	if strings.TrimSpace(cfg.Title) == "" || invalidTitleRe.MatchString(cfg.Title) {
		return cfg, fmt.Errorf("設定檔 title 不可為空，也不可含檔名禁用字元 \\ / : * ? \" < > |")
	}

	absPath, err := filepath.Abs(path)
	if err != nil {
		return cfg, err
	}
	cfg.BaseDir = filepath.Dir(absPath)
	return cfg, nil
}

// LoadStyle reads optional manual.style.json; missing file yields DefaultStyle.
func LoadStyle(path string) (ManualStyle, error) {
	style := DefaultStyle()
	if strings.TrimSpace(path) == "" {
		return style, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return style, nil
		}
		return style, fmt.Errorf("無法讀取樣式檔 %s：%w", path, err)
	}
	raw = stripUTF8BOM(raw)

	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return style, fmt.Errorf("樣式檔 %s 不是有效的 JSON：%w", path, err)
	}
	if obj == nil {
		return style, fmt.Errorf("樣式檔 %s 的最外層必須是物件", path)
	}

	for k := range obj {
		if !knownStyleKeys[k] && !strings.HasPrefix(k, "_") {
			style.UnknownKeys = append(style.UnknownKeys, k)
		}
	}
	sort.Strings(style.UnknownKeys)

	// Validate tableCellMarginTwips explicitly if present and non-null.
	if rawMar, ok := obj["tableCellMarginTwips"]; ok && !bytes.Equal(bytes.TrimSpace(rawMar), []byte("null")) {
		var vals []float64
		if err := json.Unmarshal(rawMar, &vals); err != nil || len(vals) != 4 {
			return style, fmt.Errorf("樣式檔 tableCellMarginTwips 必須是 4 個非負數字的陣列：[上, 左, 下, 右]（twips）")
		}
		for i, v := range vals {
			if v < 0 {
				return style, fmt.Errorf("樣式檔 tableCellMarginTwips 不可為負數")
			}
			style.TableCellMarginTwips[i] = int(math.Round(v))
		}
		delete(obj, "tableCellMarginTwips")
	}

	filtered := make(map[string]json.RawMessage, len(obj))
	for k, v := range obj {
		if bytes.Equal(bytes.TrimSpace(v), []byte("null")) || strings.HasPrefix(k, "_") {
			continue
		}
		filtered[k] = v
	}
	repacked, _ := json.Marshal(filtered)
	if err := json.Unmarshal(repacked, &style); err != nil {
		return style, fmt.Errorf("樣式檔 %s 欄位型別錯誤：%w", path, err)
	}

	for name, ptr := range map[string]*string{
		"citeColor":           &style.CiteColor,
		"pictureOutlineColor": &style.PictureOutlineColor,
	} {
		v := strings.ToUpper(strings.TrimPrefix(strings.TrimSpace(*ptr), "#"))
		if !hexColorRe.MatchString(v) {
			return style, fmt.Errorf("樣式檔 %s 必須是 6 位十六進位色碼，目前為 %q", name, *ptr)
		}
		*ptr = v
	}

	hl := strings.ToUpper(strings.TrimPrefix(strings.TrimSpace(style.HighlightUnderlineColor), "#"))
	if hl != "" && !hexColorRe.MatchString(hl) {
		return style, fmt.Errorf("樣式檔 highlightUnderlineColor 必須是 6 位十六進位色碼或空字串，目前為 %q", style.HighlightUnderlineColor)
	}
	style.HighlightUnderlineColor = hl

	switch style.Align {
	case "both", "left", "center", "right":
	default:
		return style, fmt.Errorf("樣式檔 align 必須是 both / left / center / right 其中之一，目前為 %q", style.Align)
	}
	return style, nil
}

// ResolvePath resolves rel relative to base unless rel is already absolute.
func ResolvePath(base, rel string) string {
	if rel == "" {
		return ""
	}
	if filepath.IsAbs(rel) {
		return filepath.Clean(rel)
	}
	return filepath.Clean(filepath.Join(base, rel))
}

// Darker scales an RRGGBB hex color by factor f (e.g. 0.75).
func Darker(rgb string, f float64) string {
	if len(rgb) != 6 {
		return rgb
	}
	var out strings.Builder
	for i := 0; i < 6; i += 2 {
		v, err := strconv.ParseInt(rgb[i:i+2], 16, 32)
		if err != nil {
			return rgb
		}
		scaled := int(float64(v) * f)
		if scaled < 0 {
			scaled = 0
		}
		if scaled > 255 {
			scaled = 255
		}
		fmt.Fprintf(&out, "%02X", scaled)
	}
	return out.String()
}

// CharsPerCm estimates full-width CJK characters fitting in 1 cm of vertical blank space.
func (s ManualStyle) CharsPerCm() int {
	body := s.BodySize
	if body <= 0 {
		body = 11
	}
	ls := s.LineSpacing
	if ls <= 0 {
		ls = 1.0
	}
	v := int(math.Round(float64(DefaultCharsCm) * (11.0 / body) * (11.0 / body) / ls))
	if v < 1 {
		return 1
	}
	return v
}
