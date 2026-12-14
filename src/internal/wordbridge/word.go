package wordbridge

import (
	"bufio"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// ErrUnavailable indicates Microsoft Word COM automation is unavailable on this host.
var ErrUnavailable = errors.New("word automation unavailable")

// SumatraHint is shown whenever output files are locked by Word/Acrobat.
const SumatraHint = "提示：改稿期間可改用免鎖檔 PDF 閱讀器（例如 SumatraPDF，不鎖檔且支援自動重載），或加上 --on-locked suffix 自動輸出帶後綴的副本。"

// Session wraps a single persistent Microsoft Word COM process (opened once, closed once).
type Session struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout *bufio.Scanner
	closed bool
}

const psWorkerScript = `
[Console]::InputEncoding = [System.Text.Encoding]::UTF8
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8
$ErrorActionPreference = 'Stop'

function Emit($obj) {
  $json = $obj | ConvertTo-Json -Compress -Depth 6
  [Console]::Out.WriteLine($json)
  [Console]::Out.Flush()
}

function Measure-Pages($doc, [string[]]$titles) {
  $doc.Repaginate()
  $wanted = New-Object 'System.Collections.Generic.HashSet[string]'
  foreach ($t in $titles) { [void]$wanted.Add($t) }
  $pages = @{}
  foreach ($para in $doc.Paragraphs) {
    $txt = $para.Range.Text.Replace([string][char]12, '').Trim([char]13, [char]7, ' ')
    if ($wanted.Contains($txt) -and -not $pages.ContainsKey($txt)) {
      if ($para.Range.Information(12)) { continue }
      $r = $para.Range
      $r.SetRange($r.End - 1, $r.End - 1)
      $pages[$txt] = [int]$r.Information(1)
    }
  }
  return $pages
}

$word = $null
try {
  $word = New-Object -ComObject Word.Application
  $word.Visible = $false
  $word.DisplayAlerts = 0
  Emit @{ ok = $true; event = 'ready' }
} catch {
  Emit @{ ok = $false; error = $_.Exception.Message }
  exit 0
}

try {
  while ($null -ne ($line = [Console]::In.ReadLine())) {
    if ([string]::IsNullOrWhiteSpace($line)) { continue }
    $req = $line | ConvertFrom-Json
    if ($req.op -eq 'quit') { break }
    if ($req.op -eq 'measure') {
      $doc = $null
      try {
        $doc = $word.Documents.Open($req.docx, $false, $true)
        $pages = Measure-Pages $doc $req.titles
        Emit @{ ok = $true; pages = $pages }
      } catch {
        Emit @{ ok = $false; error = $_.Exception.Message }
      } finally {
        if ($null -ne $doc) { $doc.Close($false) }
      }
    } elseif ($req.op -eq 'export') {
      $doc = $null
      try {
        $doc = $word.Documents.Open($req.docx, $false, $true)
        $pages = Measure-Pages $doc $req.titles
        $doc.ExportAsFixedFormat($req.pdf, 17, $false, 0, 0, 1, 1, 0, $true, $true, 1, $true, $true, $false)
        $total = [int]$doc.ComputeStatistics(2)
        Emit @{ ok = $true; pages = $pages; totalPages = $total }
      } catch {
        Emit @{ ok = $false; error = $_.Exception.Message }
      } finally {
        if ($null -ne $doc) { $doc.Close($false) }
      }
    }
  }
} finally {
  if ($null -ne $word) {
    try { $word.Quit() } catch {}
  }
}
`

// OpenSession starts a single hidden Word.Application COM instance on Windows.
func OpenSession() (*Session, error) {
	if runtime.GOOS != "windows" {
		return nil, fmt.Errorf("%w: 僅 Windows + Microsoft Word 支援自動量測頁碼與匯出 PDF（目前平台：%s）", ErrUnavailable, runtime.GOOS)
	}
	psExe, err := exec.LookPath("powershell")
	if err != nil {
		psExe, err = exec.LookPath("pwsh")
		if err != nil {
			return nil, fmt.Errorf("%w: 找不到 PowerShell 執行檔", ErrUnavailable)
		}
	}
	encoded := encodeUTF16LEBase64(psWorkerScript)
	cmd := exec.Command(psExe, "-NoProfile", "-NonInteractive", "-EncodedCommand", encoded)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("%w: 無法啟動 PowerShell：%v", ErrUnavailable, err)
	}

	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	if !sc.Scan() {
		_ = stdin.Close()
		_ = cmd.Wait()
		return nil, fmt.Errorf("%w: 無法啟動 Microsoft Word", ErrUnavailable)
	}
	var ready struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal([]byte(sc.Text()), &ready); err != nil || !ready.OK {
		_ = stdin.Close()
		_ = cmd.Wait()
		msg := ready.Error
		if msg == "" && err != nil {
			msg = err.Error()
		}
		return nil, fmt.Errorf("%w: 無法啟動 Microsoft Word（%s）", ErrUnavailable, msg)
	}
	return &Session{cmd: cmd, stdin: stdin, stdout: sc}, nil
}

func encodeUTF16LEBase64(s string) string {
	runes := []rune(s)
	buf := make([]byte, 0, len(runes)*2)
	for _, r := range runes {
		if r > 0xFFFF {
			r -= 0x10000
			hi := 0xD800 + (r >> 10)
			lo := 0xDC00 + (r & 0x3FF)
			buf = append(buf, byte(hi), byte(hi>>8), byte(lo), byte(lo>>8))
		} else {
			buf = append(buf, byte(r), byte(r>>8))
		}
	}
	return base64.StdEncoding.EncodeToString(buf)
}

type workerReq struct {
	Op     string   `json:"op"`
	Docx   string   `json:"docx,omitempty"`
	PDF    string   `json:"pdf,omitempty"`
	Titles []string `json:"titles,omitempty"`
}

type workerResp struct {
	OK         bool           `json:"ok"`
	Error      string         `json:"error"`
	Pages      map[string]int `json:"pages"`
	TotalPages int            `json:"totalPages"`
}

func (s *Session) call(req workerReq) (workerResp, error) {
	var resp workerResp
	raw, err := json.Marshal(req)
	if err != nil {
		return resp, err
	}
	if _, err := s.stdin.Write(append(raw, '\n')); err != nil {
		return resp, err
	}
	if !s.stdout.Scan() {
		if err := s.stdout.Err(); err != nil {
			return resp, err
		}
		return resp, fmt.Errorf("Word COM 橋接行程提前結束")
	}
	if err := json.Unmarshal([]byte(s.stdout.Text()), &resp); err != nil {
		return resp, fmt.Errorf("無法解析 Word COM 回應：%w", err)
	}
	if !resp.OK {
		return resp, fmt.Errorf("Word COM 執行失敗：%s", resp.Error)
	}
	return resp, nil
}

// MeasurePages measures each chapter title's 1-based printed page number in docxPath.
func (s *Session) MeasurePages(docxPath string, titles []string) (map[string]int, error) {
	abs, err := filepath.Abs(docxPath)
	if err != nil {
		return nil, err
	}
	resp, err := s.call(workerReq{Op: "measure", Docx: abs, Titles: titles})
	if err != nil {
		return nil, err
	}
	var missing []string
	for _, t := range titles {
		if _, ok := resp.Pages[t]; !ok {
			missing = append(missing, t)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("Word 中找不到這些章標題：%s", strings.Join(missing, "、"))
	}
	return resp.Pages, nil
}

// VerifyAndExportPDF re-measures pages on the final DOCX and exports an embedded-font PDF
// using the exact same Word COM session.
func (s *Session) VerifyAndExportPDF(docxPath, pdfPath string, titles []string, expected map[string]int) (int, error) {
	absDocx, err := filepath.Abs(docxPath)
	if err != nil {
		return 0, err
	}
	absPDF, err := filepath.Abs(pdfPath)
	if err != nil {
		return 0, err
	}
	resp, err := s.call(workerReq{Op: "export", Docx: absDocx, PDF: absPDF, Titles: titles})
	if err != nil {
		return 0, err
	}
	for _, t := range titles {
		if resp.Pages[t] != expected[t] {
			return 0, fmt.Errorf("兩階段之間頁碼變動：%s（%d vs %d）", t, expected[t], resp.Pages[t])
		}
	}
	return resp.TotalPages, nil
}

// Close terminates the Word COM session cleanly.
func (s *Session) Close() error {
	if s == nil || s.closed {
		return nil
	}
	s.closed = true
	_, _ = s.stdin.Write([]byte("{\"op\":\"quit\"}\n"))
	_ = s.stdin.Close()
	return s.cmd.Wait()
}

// IsLocked reports whether path exists and cannot be opened for read/write (e.g. held by Word/Acrobat).
func IsLocked(path string) bool {
	if _, err := os.Stat(path); err != nil {
		return false
	}
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return true
	}
	_ = f.Close()
	return false
}

// ResolveOutputPaths picks output DOCX/PDF paths respecting --suffix and --on-locked (fail|suffix).
// Returns (docxPath, pdfPath, lockedFiles, switchedByLock).
func ResolveOutputPaths(outDir, title, onLocked, suffix string, lockCheck func(string) bool) (string, string, []string, bool) {
	if lockCheck == nil {
		lockCheck = IsLocked
	}
	makePair := func(suf string) (string, string) {
		stem := title
		if suf != "" {
			stem = title + "-" + suf
		}
		return filepath.Join(outDir, stem+".docx"), filepath.Join(outDir, stem+".pdf")
	}

	docx, pdf := makePair(suffix)
	var busy []string
	if lockCheck(docx) {
		busy = append(busy, docx)
	}
	if lockCheck(pdf) {
		busy = append(busy, pdf)
	}
	if len(busy) == 0 || onLocked != "suffix" {
		return docx, pdf, busy, false
	}

	baseSuf := suffix
	if baseSuf == "" {
		baseSuf = "draft"
	}
	for i := 1; i <= 99; i++ {
		cand := baseSuf
		if i > 1 {
			cand = fmt.Sprintf("%s-%d", baseSuf, i)
		}
		d, p := makePair(cand)
		if !lockCheck(d) && !lockCheck(p) {
			return d, p, nil, true
		}
	}
	return docx, pdf, busy, false
}
