# writing-manuals：把截圖與使用故事寫成一份交得出去的手冊

[![CI](https://github.com/AcaiHi/writing-manuals/actions/workflows/ci.yml/badge.svg)](https://github.com/AcaiHi/writing-manuals/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/AcaiHi/writing-manuals)](https://github.com/AcaiHi/writing-manuals/releases)
[![Go](https://img.shields.io/badge/Go-1.24-00ADD8?logo=go&logoColor=white)](src/go.mod)
[![License: MIT](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)

**繁體中文** | [English](README.en.md)

系統做完了，合約上還有一項「結案手冊」。內容其實不難寫，難的是 **Word 排版**：標題樣式套來套去還是不一致，自動目錄的頁碼一改就跑掉，圖說有人寫「圖一」有人寫「圖 1-1」，圖片被擠到下一頁，前一頁留下一大片空白；最後改了一個字，整本又重排一次。

這個專案同時是一個**零依賴原生 Go CLI 工具（`wumanual`）**與 **Agent Skill**，讓 AI 把你的截圖和使用故事寫成一份使用說明書，自動排好版、檢查圖號與標註、量測每頁留白，最後交給你 Word 與 PDF 兩個檔。你專心看內容對不對，排版的雜事交給它。

**目錄**：[它能幫你做什麼](#它能幫你做什麼) · [它怎麼運作](#它怎麼運作) · [一個例子：排班系統](#一個例子排班系統) · [實戰演化與實測數據](#實戰演化與實測數據) · [偏好很好改](#偏好很好改) · [進階：自己跑 CLI](#進階自己跑-cli) · [安裝](#安裝) · [常見問題](#常見問題) · [版本演進](CHANGELOG.md)

---

## 它能幫你做什麼

| 你想做的事 | 直接這樣跟 Agent 說 |
|---|---|
| 寫一份完整的結案手冊 | 「截圖都拍好了，幫我寫成 Word 使用說明書，結案要交的」 |
| 讓手冊看起來像乾淨純文字 | 「不要用 Word 標題樣式跟自動目錄，內文要左右對齊、首行縮排 2 字元」 |
| 幫關鍵防呆規則加上重點底線 | 「把不能漏填的規定加上暖琥珀黃的底部螢光筆線，表格換成現代三線表」 |
| 補齊頁尾大片空白 | 「手冊有幾頁下半部空空的，幫我量一下空白並補上說明文字」 |
| 驗收目錄頁碼與畫面 | 「幫我核對目錄頁碼跟 PDF 實際頁碼一不一致，抽幾頁轉圖確認」 |
| 局部改版同步內文 | 「按鈕改名並重拍截圖了，幫我把全書提到的地方同步更新並重排」 |

不用記任何指令，用平常講話的方式說就好。Agent 會自動展開進度清單，規劃章節與圖表計畫給你點頭再動筆；寫完還會請一位「從沒用過這個系統的讀者」只看手冊試讀抓盲點。

這份手冊刻意做成**純文字外觀**：所有段落都是 `Normal` 樣式，沒有標題樣式、大綱階層、自動目錄或段落框線，收到文件的人自己微調字句也不容易把整本版面弄亂。

---

## 它怎麼運作

v2.0.0 起，底層核心全面改寫為**零外部依賴的原生 Go 執行檔（`wumanual`）**，跨平台只需單一二進位檔即可完成語法檢核與純 OOXML `.docx` 組裝；在 Windows 上則透過**單次 Microsoft Word COM 會話**量測真實目錄頁碼並匯出內嵌字型 PDF（無需安裝 Python 或 `pywin32`）：

![writing-manuals 端對端建置與驗收架構](docs/diagrams/architecture-zh.png)

> 本架構流程圖由原生 Go 繪圖工具 `actflow` 依宣告式 YAML 編譯產生（[查看純向量 SVG](docs/diagrams/architecture-zh.svg) · [YAML 流程定義](docs/diagrams/architecture-zh.yaml)）。

### 材料從哪裡來

兩條路都可以，沒有哪一條是必要前提：

- **接著 [capturing-journeys](https://github.com/AcaiHi/capturing-journeys) 往下做**：如果你已經用它沿著使用故事拍完整套截圖，它的 `manifest.json`、使用故事、標註框（大寫 `A`、`B` 自動對應內文 `(a)`、`(b)`）都可以直接無縫接進 `wumanual check` 與撰寫流程。
- **完全自己給**：手邊現成的系統截圖、既有操作筆記，甚至口頭描述都可以。缺什麼 Agent 會問你，需要時也會直接讀程式碼確認真實行為，不憑印象編造。

---

## 一個例子：排班系統

假設你做了一個護理排班系統，手邊有八張截圖，加上一句話：「內科病房護理長登入後，建立三月份班表，看過休假申請，按下『開始求解』，得到排好的班表。」你只要說「幫我寫結案手冊」。

它先依這句話把截圖排成四章並列出圖表計畫給你確認；點頭之後才動筆，寫完交出 Word 與 PDF。接著派一位沒用過系統的試讀讀者檢查，抓出「建好班表後不知道去哪裡看休假申請」這種盲點補齊。最後 `wumanual blank --verify` 量出哪幾頁留白過多、直接告訴你「是哪一章第幾行把圖擠到下一頁」，補上對照過程式碼的說明文字重建，直到除封面、目錄與末頁外每頁留白都不超過 10%，目錄頁碼 100% 核對無誤。

---

## 實戰演化與實測數據

這個工具歷經多份 60–90 頁真實系統說明書與交接手冊的實戰打磨，每一次改版都來自真實現場踩過的坑（完整脈絡見 [CHANGELOG.md](CHANGELOG.md)）：

| 實戰痛點 | v1.x 舊版狀態 | v2.0 Go 核心改進 |
|---|---|---|
| 重複開啟 Word 拖慢填頁迴圈 | 單次建置開關 Word COM 3 次，4 輪填頁開關 12 次 | **合併為單次 Word COM 會話**（開關 1 次完成實測＋回填＋匯出 PDF） |
| 改稿期開著 PDF 被鎖檔中斷 | 只能 exit 2 停機要求手動關閉 | 新增 `--on-locked suffix` 自動輸出副本，並整合 **SumatraPDF 免鎖檔熱重載**指引 |
| 視覺重點不夠醒目、表格單調 | 僅傳統細線格網、不支援重點底線 | 新增 `==重點==` 底部螢光筆厚底線（`highlightUnderlineColor`）與 `tableModern` 現代緊湊三線表 |
| 上下游標註與程式碼反引號誤報 | 不認 `manifest.json`、沒做大小寫對應、`` `a == b` `` 誤報 | 原生支援 `capturing-journeys` `manifest.json`（`A` <-> `(a)`）且排除引號／反引號 |
| 填頁人工反查圖前段落與驗收 | 僅報頁碼，須人眼翻 PDF 找圖再找 `.md` | `wumanual blank --verify` **直接反查下頁圖號對應章節 `.md` 行號**並自動核對目錄頁碼 |
| 多套件安裝門檻 | 需安裝 Python + `python-docx` + `Pillow` + `pywin32` | **純 Go 單一二進位檔**，跨平台零 Python 依賴即可 `check` 與組裝純 OOXML `.docx` |

### 效能基準測試（Go Micro-Benchmarks）

實測環境：Intel Core i7-14700F、Go 1.24、`windows/amd64`（`go test -run=NONE -bench=Benchmark -benchmem -count=3 ./internal/...`）：

| 基準測試項目 | 場景說明 | 平均耗時 | 記憶體配置 |
|---|---|---:|---:|
| `BenchmarkParseBlocks` | 40 段內文 ＋ 40 張 Markdown 表格解析 | **46.8 us/op** | 37.3 KB / 928 allocs |
| `BenchmarkCheckManual` | 多章語法、標點、`==重點==`、圖片與引用全檢 | **513 us/op**（0.51 ms） | 108.5 KB / 1,039 allocs |
| `BenchmarkBuildDOCX` | 5 章 ＋ 4 張 PNG ＋ 現代三線表 ＋ 純 OOXML ZIP 打包 | **1.68 ms/op** | 441 KB / 1,555 allocs |
| `BenchmarkAnalyzeGrayImage` | 50 DPI A4 灰階影像垂直空白列與內部斷層掃描 | **226 us/op** | 624 B / 4 allocs |

全套件通過 `go test -race -cover ./...`（Ubuntu + Windows 雙平台 CI 綠燈，整體語句覆蓋率 **73.9%**；核心 `parser` 94.4%、`checker` 86.7%、`config` 85.3%、`ooxml` 82.4%）。

---

## 偏好很好改

所有偏好拆成三份專案檔案，改檔重跑即可，不用動引擎程式碼：

- **`manual.config.json`**：書名、副標、單位、作者、日期、網址、主色、字型、用語表與選用檢查路徑。
- **`manual.style.json`**：字級、縮排、行距、頁邊界、圖外框顏色、`highlightUnderlineColor`（如 `"F4B400"` 暖琥珀黃底部螢光筆線）、`tableModern`（去直線現代三線表）。
- **`style.md`**：文體、敘事與內容取捨（不寫開發部署細節、是否出現人名等）；你可以直接貼上自己的 prompt、指定寫作 skill 或丟一份舊手冊給它模仿。

---

## 進階：自己跑 CLI

不透過 Agent 也可以直接在專案根目錄執行 `wumanual`：

```bash
# 1. 檢查章節、圖號、標註（支援 manifest.json）與標點；--fix 自動修圖片路徑與全形括號
wumanual check --fix

# 2. 組裝 DOCX 並經單次 Word COM 量測頁碼與匯出 PDF（非 Windows 自動降級只出 DOCX）
wumanual build

# 3. 改稿期 PDF 開著不想關時，遇到鎖檔自動輸出帶後綴副本（如 書名-draft.pdf）
wumanual build --on-locked suffix

# 4. 僅以純 Go 產出 DOCX（零外部依賴，跨平台皆可跑）
wumanual build --no-pdf

# 5. 量測每頁空白、反查建議補字的章節 .md 行號、核對目錄頁碼並匯出抽樣驗收頁 PNG
wumanual blank --verify --sample-dir ./tmp-samples

# 6. 查看版本
wumanual version
```

---

## 安裝

### 方式一：下載預編譯執行檔並加入 `PATH`（推薦，免裝 Go 或 Python）

1. 從 [GitHub Releases](https://github.com/AcaiHi/writing-manuals/releases) 下載對應平台執行檔（Windows / macOS / Linux），重新命名為 `wumanual`（Windows 為 `wumanual.exe`）並放進系統 `PATH` 目錄（例如 `~/.local/bin`、`/usr/local/bin` 或 Windows 自訂 `bin` 目錄）。
2. 將本倉庫放到你的 Agent Skills 目錄：
   - **Claude Code**：`~/.claude/skills/writing-manuals/`
   - **Antigravity / 通用**：`<workspace>/.agents/skills/writing-manuals/` 或全域 skills 目錄
3. 確認 `wumanual version` 可直接執行，接著**開一個新的 session**，對 Agent 說「幫我寫使用手冊」即可開始。

### 方式二：從原始碼安裝至 `PATH`（需要 Go 1.24+）

```bash
git clone https://github.com/AcaiHi/writing-manuals.git ~/.claude/skills/writing-manuals
cd ~/.claude/skills/writing-manuals/src
go install -ldflags "-s -w" .
```

> 若 `$GOPATH/bin`（通常為 `~/go/bin`）已在系統 `PATH` 中，執行後即可於任意目錄直接呼叫 `wumanual`；亦可改用 `go build -ldflags "-s -w" -o <PATH目錄>/wumanual .`。

> 跨平台與相依性備註：`wumanual check` 與 `wumanual build --no-pdf` **零外部依賴**。要量測真實目錄頁碼與匯出內嵌字型 PDF 需於 Windows 安裝 Microsoft Word（免裝 Python / `pywin32`）；`wumanual blank` 另需 PyMuPDF（`pip install pymupdf`）或 Poppler（`pdftoppm`）。原版 `scripts/*.py` 亦保留作相容參考。

---

## 常見問題

**Q：一定要先用 `capturing-journeys` 拍圖嗎？**
不用。有它的 `manifest.json` 與截圖會最省事，但你自備截圖、操作筆記或口頭描述都可以當起點。

**Q：改稿時開著 PDF 看，重建一直說檔案被鎖住怎麼辦？**
Windows 上 Adobe Acrobat 與 Word 會鎖定檔案。改稿期間強烈推薦用 **SumatraPDF** 檢視 PDF（不鎖檔且檔案更新時自動熱重載）；或是在指令加上 `wumanual build --on-locked suffix`，遇鎖檔自動存成 `<書名>-draft.pdf` 不卡流程。

**Q：手冊交出去之後，別人改得動嗎？**
可以。所有段落都是純 `Normal` 樣式，改字不會牽動整份版面；目錄頁碼改完請 `wumanual build` 重排一次即可自動回填。

**Q：沒有 Windows / Microsoft Word 的環境能用嗎？**
可以。`wumanual check` 與 `wumanual build --no-pdf` 完全跨平台零依賴，可在 Linux / macOS 直接產出合規 `.docx`（目錄頁碼為占位 `00`），最後再交給 Windows 跑一次 `wumanual build` 補實頁與匯出 PDF 即可。
