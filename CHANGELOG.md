# Changelog

本檔案記錄 `writing-manuals` 從實戰專案母體腳本，歷經泛化開源（Python）、多場大型真實手冊迭代修坑，最終重構為零依賴原生 Go CLI（`wumanual`）與單次 Word COM 橋接的完整演進與架構取捨。

---

## [2.0.2] - 2026-12-14

接入 `AcaiHi/skill-ci` 衛生閘道並移除本機專屬路徑假設（#11）。

### Changed
- **接入 CI 衛生檢查**：於 `.github/workflows/ci.yml` 新增獨立 `hygiene` job，呼叫 `AcaiHi/skill-ci/.github/workflows/skill-hygiene.yml@v1`。
- **純 `PATH` 命令契約**：改寫 `SKILL.md` 移除個人目錄與執行檔路徑變數探測樣板，直接透過 `PATH` 呼叫 `wumanual`；同步更新 `README.md` 與 `README.en.md` 為標準 `PATH`／`go install` 安裝指南。
- **中立化鎖檔提示**：調整 `src/internal/wordbridge/word.go` 的 `SumatraHint` 為通用免鎖檔 PDF 閱讀器建議措辭。

---

## [2.0.1] - 2026-12-11

依據無記憶 Fresh Eval 實測回饋修補反引號內嵌等號與 `==重點==` 互動邊界，並補齊負觸發與文件殘留對齊（#9、#10）。

### Fixed
- **隔離反引號與 `==重點==` 配對（`internal/ooxml`）**：重寫 `splitInlineHighlight()`，先跳過配對反引號 `` `...` `` 區段再配對非程式碼區段的 `==...==`，徹底修正同段落多個反引號含 `==`（如 `` `status == 1` 或 `a == b` ``）時跨反引號誤高亮並殘留反引號的邊界 Bug，同步套用於 `cleanCellLine()` 並補齊回歸測試。
- **補齊負觸發邊界與文件殘留同步**：於 `SKILL.md` frontmatter `description` 明確區分 `writing-thesis`（碩士論文）、`capturing-journeys`（系統截圖）與純 `.docx` 轉 `.pdf`；清除 `reference/{pipeline,chapter-syntax,figures,workflow,writing}.md` 殘留的舊版 Python 腳本指令字眼，統一對齊 `wumanual`。

---

## [2.0.0] - 2026-12-11

**Go 核心引擎大重構（`wumanual`）與開源作品化升級**：將核心檢查、純 OOXML 組裝與空白分析重寫為零外部依賴的原生 Go 單一執行檔，並將 Windows Word COM 橋接壓縮為單次會話，同步補齊雙語文件、雙語 `actflow` 架構圖、回歸測試與 4 平台自動化 Release（#3、#4、#5、#6、#7）。

### 為什麼重構為 Go（架構切點與取捨）
- **消除多套件安裝門檻**：舊版 Python 管線需同時安裝 `python-docx`、`Pillow`、`PyMuPDF`、`pywin32`，且在 Windows 終端易遇編碼與虛擬環境摩擦；重寫後 `wumanual check` 與 `wumanual build --no-pdf` 完全只靠 Go 標準庫（`archive/zip`、`encoding/xml`、`image`），跨 Windows / macOS / Linux 零依賴毫秒級啟動。
- **反覆開關 Word COM 拖慢填頁迴圈**：舊版 `build_manual.py` 單次建置需開關 Microsoft Word 3 次（環境探測＋pass1＋pass2），填頁 4 輪即冷啟動 12 次。Go 版 `internal/wordbridge` 改採持久單一 PowerShell Word COM 會話，只啟動並關閉 Word 1 次即可完成兩階段量測與 PDF 匯出，同時完全擺脫 `pywin32` 依賴。
- **誠實劃清外部依賴邊界**：Microsoft Word 的中文斷行與分頁度量無法以 LibreOffice 或純 Go 替代，因此保留最小 Windows COM 橋接並於非 Windows 平台優雅降級；PDF 光柵化拒絕 CGo 綁定 MuPDF（避免破壞跨平台 `go build`），改由 Go 優先呼叫 `PyMuPDF`（stdin，零暫態 `.py` 檔）或 Poppler `pdftoppm`，影像空白分析與行號反查全由純 Go 實作。

### Added
- **原生 Go CLI `wumanual`（`src/`）**：
  - `wumanual build`：純 Go OOXML 組裝引擎（保留純文字外觀 Normal 樣式、`overflowPunct=0`、`snapToGrid=0`、無 `docGrid`、問答凸排、`==重點==` 粗底線、傳統與 `tableModern` 現代三線表、1 pt 灰色圖片外框、照片來源 4 pt 淡灰超連結、固定文字目錄）；Windows 單次 Word COM 會話量頁碼＋匯出 PDF；新增 `--on-locked fail|suffix` 與 `--suffix` 及 SumatraPDF 免鎖檔提示。
  - `wumanual check`：與 `build` 共用 `internal/parser`，支援 `--fix` 與 `--json`，原生支援 `capturing-journeys` `manifest.json` 與舊版 `*.boxes.json`（大小寫不敏感 `A` <-> `(a)`）。
  - `wumanual blank`：動態讀取 `manual.style.json`（不再寫死邊界與每公分字數）、**自動偵測空白頁下一頁頂端圖號並反查章節 `.md` 建議補字行號**、支援 `--verify` 自動核對目錄頁碼與 `--sample-dir` 一鍵匯出抽樣驗收頁 PNG。
  - `wumanual version`：支援 `-ldflags "-s -w -X main.version=..."` 注入版號。
- **完整 Go 回歸測試與微基準測試（#5、#6）**：新增 7 支測試檔涵蓋全部套件與解壓 `.docx` OOXML 結構斷言，`go test -race -cover ./...` 全綠（總語句覆蓋率 **73.9%**），新增 4 項真實 Go Micro-Benchmarks（`ParseBlocks` 46.8 us/op、`CheckManual` 513 us/op、`BuildDOCX` 1.68 ms/op、`AnalyzeGrayImage` 226 us/op）。
- **自動化 CI/CD 與 4 平台發佈**：`.github/workflows/ci.yml`（Ubuntu + Windows 跑 `go vet`、`go test -race`、4 平台交叉編譯與相容 Python 測試）與 `.github/workflows/release.yml`（推 tag 自動發佈 `windows/amd64`、`darwin/arm64`、`darwin/amd64`、`linux/amd64` 執行檔與 `checksums.txt`）。
- **雙語文件與架構圖（#7）**：使用 `actflow` v1.1.0（`--theme clean --strict-uml`，0 errors / 0 warnings）產出 `docs/diagrams/architecture-{zh,en}.{yaml,svg,png}`；全面同步 `SKILL.md`、`reference/`、`templates/`；撰寫對稱雙語 `README.md` 與 `README.en.md` 並更新 `evals/`。

---

## [1.1.0] - 2026-12-11

收斂 2026-10 至 2026-12 多場大型實戰手冊的視覺回饋與 4 項腳本缺陷，並補齊 MIT `LICENSE`、Python 回歸測試與雙平台 CI（#1、#2）。

### Added
- **視覺排版強化**：支援 `==重點==` 底部螢光筆厚底線（`highlightUnderlineColor` / `highlightBold`）與現代緊湊三線表（`tableModern`，去直線、表頭淡底、靠左對齊、URL `/` `-` 斷詞與內容負載平方根配寬）。
- **開源基礎建設**：新增 `MIT LICENSE`、`tests/test_python_scripts.py` 與 Ubuntu + Windows GitHub Actions CI。

### Fixed
- 修正 `check_manual.py` 的 `==` 未閉合檢查誤判反引號／引號內程式碼（如 `` `a == b` ``）之假陽性。
- 修正 `check_manual.py` 的 `annotations` 檢查：同時支援 `capturing-journeys` 的 `manifest.json` 與舊版 `*.boxes.json`，並做大小寫不敏感比對（`A` 對應 `(a)`）。
- 修正 `measure_blank.py` 硬寫死 `MARGIN_CM = 2.2` 與 `CHARS_PER_CM = 60`，改為讀取同目錄 `manual.style.json` 動態換算。
- 修正 `build_manual.py` 遺留 `pass1` 暫存目錄（改用 `TemporaryDirectory` 自動清理）並移除已廢棄的 `【...】` 舊式圖說分支。

---

## [1.0.0] - 2026-10-11

將實戰專案中的手冊建置與檢核流程泛化為獨立公開 Skill（`f4ee26d9`）。

### Added
- 拆分三層偏好架構：`manual.config.json`、`manual.style.json`、`style.md`，讓排版數值與寫作風格來源皆可跨專案覆寫。
- 建立三支通用 Python 腳本（`build_manual.py`、`check_manual.py`、`measure_blank.py`）、7 份漸進式 `reference/` 規範、5 份 `templates/` 範本與初版 `evals/evals.json`。

---

## [0.1.0] - 2026-10-08（母體起源，歷史里程碑）

於大型真實系統結案說明書撰寫過程中，歷經使用者反覆糾正與 7 輪頁面填滿實戰，定型出「純文字外觀（全 Normal 樣式、關標點溢出與貼齊格線、固定文字目錄＋Word 實測頁碼、問答凸排、1 pt 灰色圖片外框、4 pt 照片來源超連結、10% 頁面留白填頁迴圈與盲測新手試讀）」之核心方法論。
