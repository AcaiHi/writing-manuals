# 建置、設定與環境

## 目錄
- 環境需求
- 設定檔 manual.config.json
- 核心 CLI 指令（`wumanual`）
- 建置怎麼運作
- 迭代：建置、檢查、量測
- 驗收 PDF
- 常見問題

## 環境需求

| 項目 | 用途 | 沒有時 |
|---|---|---|
| `wumanual` 原生 Go 執行檔 | `check` 檢查與 `build` 純 OOXML `.docx` 組裝 | 零外部依賴；跨 Windows / macOS / Linux 直接執行（或於 `src/` 執行 `go build`） |
| Windows + Microsoft Word | 單次 Word COM 實測目錄頁碼、匯出內嵌字型 PDF（透過原生 PowerShell COM，無需 Python / `pywin32`） | 自動降級產出 `.docx`（目錄頁碼維持占位 `00`）並明確提示 |
| PyMuPDF 或 Poppler（`pdftoppm`） | `wumanual blank` 渲染 PDF 頁面量測空白與抽樣轉圖 | `pip install pymupdf` 或安裝 Poppler |
| 微軟正黑體、Arial | 預設字型 | Windows 與 Office 內建 |
| SumatraPDF（建議選裝） | Windows 改稿期預覽 PDF，**不鎖檔且自動熱重載** | 開著 Acrobat 鎖檔時改用 `--on-locked suffix` 或關閉 PDF 再建置 |

## 設定檔 manual.config.json

放在 `docs/manual/manual.config.json`，從 `templates/manual.config.json` 複製。缺少的鍵用預設值。

| 鍵 | 說明 |
|---|---|
| `title` | 書名；輸出檔名就是 `<title>.docx` 與 `<title>.pdf` |
| `subtitle` | 封面副標；留空就不印（封面位置不變） |
| `org` | 單位，印在封面 |
| `author` | docx 的作者與最後修改者（PDF 也帶這個作者） |
| `versionDate` | 版本日期，印在封面 |
| `url` | 系統網址，印在封面；沒有就留空 |
| `accentColor` | 章名的顏色（6 位十六進位，不含 `#`） |
| `chaptersDir`、`figuresDir`、`outDir` | 章節、圖、輸出資料夾，相對於 `docs/manual/` |
| `bodyFontEastAsia`、`bodyFontLatin` | 內文字型，預設微軟正黑體與 Arial |
| `terms` | 用語表：`{"錯誤用語": "正確用語"}`；值為 `null` 表示禁用此詞 |
| `figurePlan` | 圖表計畫檔路徑，空就略過相關檢查 |
| `photoCredits` | 照片來源清單檔路徑，空就略過相關檢查 |
| `annotations` | `capturing-journeys` 的 `manifest.json`（例如 `../ui-inventory/manifest.json`）或舊版標註檔 glob（`*.boxes.json`）；大小寫不敏感，空就略過 |

相對路徑都相對於設定檔所在資料夾；值為 `null` 用預設值；未知的鍵只提醒、不報錯。

書名、單位、作者、日期、網址這幾項向使用者確認後再填，不要自己編。

## 偏好檔

| 檔案 | 誰讀 | 放什麼 |
|---|---|---|
| `manual.config.json` | `wumanual` | 書名、單位、作者、日期、網址、字型、章名色、用語表、各種路徑 |
| `manual.style.json` | `wumanual` | 排版數值：字級、縮排、對齊、行距、段距、圖外框、頁邊界、現代三線表、重點底線 |
| `style.md` | Agent | 文體、敘事、內容取捨、用語、頁面標準；可寫「遵守某個 skill」 |

偏好有三種給法，隨使用者方便：口頭說（Claude 記進對應檔）、直接改檔、或在 `style.md` 指定要遵守的 skill 或文件。

## 核心 CLI 指令（`wumanual`）

一律在專案根目錄執行；`--config` 預設是 `docs/manual/manual.config.json`（`scripts/*.py` 亦保留為相容備援）：

```bash
wumanual check [--config PATH] [--fix] [--json]
wumanual build [--config PATH] [--style PATH] [--out DIR] [--chapters DIR] [--no-pdf] [--on-locked fail|suffix] [--suffix STR]
wumanual blank [PDF] [--config PATH] [--style PATH] [--threshold PCT] [--gap-cm CM] [--dpi N] [--chapters DIR] [--verify] [--sample-dir DIR] [--json]
wumanual version
```

- `--style PATH`：排版偏好檔，預設為設定檔同資料夾的 `manual.style.json`；`build` 與 `blank` 皆會自動連動讀取（不再寫死邊界與每公分字數）。
- `--out DIR`：輸出到別的資料夾（試做、比較時用），不動 `docs/manual/` 裡的正式檔。
- `--no-pdf`：不啟動 Word，純 Go 零依賴產生 DOCX（目錄頁碼為 `00`）。
- `--on-locked suffix` / `--suffix STR`：當既有 DOCX/PDF 正被 Word 或 Acrobat 鎖定時，自動輸出帶後綴的副本（如 `<書名>-draft.docx`）不中斷迭代；預設 `fail`（exit code 2，絕不強制結束任何程式）。
- `--verify`：`wumanual blank` 自動核對目錄頁碼與 PDF 實際章節起始頁是否一致，不符時回傳非零退出碼。
- `--sample-dir DIR`：`wumanual blank` 一鍵匯出封面、目錄、含圖頁、最後一頁的高解析 PNG 供視覺驗收。

## 建置怎麼運作

1. 讀 `chapters/NN-*.md`，以純 Go OOXML 引擎轉成純文字外觀 `.docx`（所有段落是 Normal 樣式，格式見 [format.md](format.md)）。
2. 第一階段：目錄頁碼先用占位數字 `00`，寫入自動清理的暫存資料夾。
3. 啟動**單一** Microsoft Word COM 會話，量測每章起始頁碼（不關閉 Word）。
4. 第二階段：Go 於數毫秒內把實測頁碼寫回目錄重新組裝正式 `.docx`。
5. 同一個 Word 會話複驗頁碼一致後匯出內嵌字型 PDF，隨後乾淨關閉 Word。

檔案被 Word 或 Acrobat 開著而無法覆寫時，預設回報並停止（附 SumatraPDF 與 `--on-locked suffix` 提示），絕不強制結束任何程式。

## 迭代：檢查、建置、量測

```text
wumanual check  ->  wumanual build  ->  wumanual blank --verify
        ^                                        |
        +---------- 依行號補說明文字 <-----------+
```

- `wumanual check`：章檔編號連續、每檔一個章標題且章號與檔號一致、節編號、表格欄數、圖說與圖號連續、圖有被引用、圖表計畫一致、照片來源格式、標註標籤（`manifest.json` 與 `*.boxes.json`）、用語、標點與 `==重點==` 閉合檢查。逐項修到 0 issues。
- `wumanual blank`：封面與目錄不算，最後一頁顯示但不計入；自動連動 `manual.style.json` 的邊界與字級，輸出每頁空白比例、頁尾空白、頁內大空白、建議補的中文字數與**建議補字的章節 `.md` 行號**。
- 補內容後頁面會重新分配，一定要重建重量。

## 驗收 PDF

- 執行 `wumanual blank --verify --sample-dir <暫存資料夾>` 自動核對目錄頁碼與 PDF 實際頁碼，並匯出封面、目錄、含圖頁、最後一頁的 PNG 實際目視檢查。
- 確認圖與圖說同頁、圖說沒有單獨落在頁首。
- 圖片外框是淡灰色，不是黑色。

## 常見問題

- **PDF 檔案被鎖定無法覆寫**：Windows 上 Word 與 Acrobat 會鎖定開啟中的檔案。改稿期間建議改用 **SumatraPDF**（不鎖檔且自動熱重載），或加上 `wumanual build --on-locked suffix` 產出帶後綴副本。
- **PDF 的字型不對**：確認本機有微軟正黑體與 Arial；PDF 由 Word 匯出，才會內嵌字型。
- **特殊符號（例如「⋮」）變成別的字型**：Word 會替換成別的字型；先小量試印確認，必要時換成其他符號。
- **多張圖跨頁時，圖說和圖分開**：圖片段落已設與下段同頁；仍分開時，檢查圖片是否過高（上限 21.5 cm）。
- **每章換頁留下大片空白**：不要用分頁；章節接續排。
- **改了章節內容但 PDF 沒變**：PDF 是 `wumanual build` 透過 Word COM 最後一步匯出的；只跑 `wumanual build --no-pdf` 不會更新 PDF。
- **相容備註**：舊版 Python 腳本仍保留於 `scripts/` 供歷史環境參考，日常建置一律優先使用零依賴 Go 執行檔 `wumanual`。
