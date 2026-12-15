<div align="center">

# 一頁辦公 · OnePage Office

**一個安裝檔搞定文書、試算表、簡報和 PDF 的跨平台開源辦公軟體**

[简体中文](README.md) · 繁體中文 · [English](README.en.md) · [日本語](README.ja.md) · [한국어](README.ko.md)

[![Release](https://img.shields.io/github/v/release/tangoui/onepage-office?include_prereleases&label=%E4%B8%8B%E8%BC%89)](https://github.com/tangoui/onepage-office/releases)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue)](LICENSE)
![Platforms](https://img.shields.io/badge/macOS%20%7C%20Windows%20%7C%20Linux-x64%20%2F%20ARM64-lightgrey)

</div>

一頁辦公以 Go 撰寫，介面由 [Tango](https://github.com/tangoui/tango) 原生自繪，不依賴瀏覽器核心，也不需要電腦上安裝 Office。單一程式即可開啟和編輯 Word、Excel、PowerPoint、PDF 檔案，以及 WPS、OpenDocument 和 OFD 格式。

> **目前狀態：** 0.1.0-rc.1 預先發行版，可以試用，但可能仍有問題，重要檔案請先備份。歡迎提交 [Issue](https://github.com/tangoui/onepage-office/issues)。

## 功能

### 文書
- 開啟和儲存 DOCX，也能讀取 DOC、WPS、ODT、RTF、TXT、HTML
- 樣式、段落、分欄、頁首頁尾、頁碼、浮水印、頁面框線、稿紙
- 表格、圖片、文字方塊、文字藝術師、方程式（支援 LaTeX）、條碼和 QR Code、SmartArt
- 目錄、註腳和章節附註、標號、交互參照、書籤、超連結
- 註解、追蹤修訂、比較文件、限制編輯
- 合併列印、拼字檢查、繁簡轉換、注音標示等中文版面配置、朗讀

### 試算表
- 開啟和儲存 XLSX，也能讀取 XLS、ET、ODS、CSV
- 常用函數和公式計算，可追蹤前導參照、檢查錯誤、逐步評估公式
- 排序、篩選、進階篩選、設定格式化的條件、資料驗證、下拉式清單
- 樞紐分析表、圖表、走勢圖、交叉分析篩選器、小計、大綱
- 資料剖析、移除重複項、資料比對、合併彙算、目標搜尋、規劃求解、運算列表
- 從文字檔以及 MySQL、PostgreSQL、SQLite 資料庫匯入資料
- 凍結窗格、保護工作表和活頁簿、列印標題和縮放

### 簡報
- 開啟和儲存 PPTX，也能讀取 PPT、DPS、ODP
- 版面配置、佈景主題、背景、母片、投影片大小
- 圖案、圖表、表格、SmartArt、音訊和視訊
- 動畫（含動畫窗格和計時）、轉場效果
- 放映、簡報者檢視畫面、自訂放映、筆跡
- 螢幕錄製，匯出為視訊

### PDF
- 閱讀、搜尋、縮圖、書籤和大綱
- 編輯文字和圖片，註解、醒目提示、手寫簽名、印章
- 填寫和編輯表單
- 合併、分割、壓縮、頁面管理、加密和權限
- 轉換為 Word、Excel、PowerPoint 和圖片
- OCR：讓掃描檔可以搜尋和複製（辨識模型在第一次使用時下載）
- 檢視 OFD 版式文件

### 其他
- **轉給 AI：** 把 PDF、Word、Excel、PowerPoint 轉成 Markdown，方便交給大型語言模型閱讀
- **AI 助理（開發中）：** 只連接你自己設定的服務（Ollama、LM Studio 或任何 OpenAI 相容介面）。目前設定頁已可新增服務、測試連線，文件內的 AI 功能正在開發
- **巨集：** 支援常用的 VBA 語法和 JavaScript 巨集，附巨集安全性設定
- **擴充：** 流程圖（.gflow）和心智圖（.gmind）
- **本機範本：** 範本隨程式附帶，不需要連網
- **介面：** 简体中文、繁體中文、English、日本語、한국어，支援淺色和深色主題

## 支援的格式

| 類型 | 開啟 | 儲存 |
| --- | --- | --- |
| 文書 | DOCX、DOCM、DOC、WPS、ODT、RTF、TXT、HTML | DOCX、DOCM、DOC、ODT、RTF、TXT、HTML、PDF |
| 試算表 | XLSX、XLSM、XLS、ET、ODS、CSV | XLSX、XLSM、XLS、ODS、CSV、PDF |
| 簡報 | PPTX、PPT、DPS、ODP | PPTX、ODP、PDF、MP4 視訊 |
| 版式 | PDF、OFD | PDF |
| 擴充 | GFLOW、GMIND | 相同格式 |

## 下載安裝

到 [Releases](https://github.com/tangoui/onepage-office/releases) 下載對應平台的安裝檔：

| 系統 | 檔案 |
| --- | --- |
| macOS（Intel / Apple 晶片） | `.dmg` |
| Windows（x64 / ARM64） | `-setup.exe` |
| Linux（x64 / ARM64） | `.AppImage` 或 `.deb` |

預先發行版尚未進行程式碼簽署：

- **macOS：** 第一次開啟時，在「應用程式」中右鍵點選一頁辦公，選擇「打開」。
- **Windows：** 若出現 SmartScreen 提示，點選「其他資訊」→「仍要執行」。

安裝後，程式會透過 GitHub Releases 檢查更新，更新套件會進行簽章驗證。

## 隱私

一頁辦公是本機軟體，文件只在你的電腦上處理。程式只在下列情況連網：

- 檢查和下載更新（GitHub Releases）；
- 第一次使用 OCR 時下載辨識模型；
- 你自己設定的翻譯服務和 AI 服務。AI 服務的 API Key 儲存在系統鑰匙圈中。若服務不在本機，第一次傳送文件內容前會先提示你。

管理員可以透過原則關閉 AI 功能。

## 從原始碼建置

需要 Go 1.27 或更新版本。

```sh
git clone https://github.com/tangoui/onepage-office.git
cd onepage-office

# 以開發模式執行
CGO_ENABLED=0 go run github.com/tangoui/tango/cmd/tan@v0.8.3 dev

# 格式、靜態檢查和全部測試（含 Windows、Linux 交叉 vet）
scripts/check.sh

# 產生安裝檔
go run github.com/tangoui/tango/cmd/tan@v0.8.3 package
```

其他指令碼：

- `scripts/perf/run.sh`：效能量測，說明見 [scripts/perf/README.md](scripts/perf/README.md)
- `scripts/shots/app-shots.sh`：以無頭模式擷取介面截圖
- `scripts/proto/ribbon-golden.sh`：原型功能區更新後，以 Edge 無頭模式重新匯出對照資料

## 專案結構

```text
internal/core/   檔案格式、計算、轉換、儲存等，不依賴介面
  ooxml/ sheet/ pdf/ ofd/ odf/ legacydoc/ legacyppt/   各種格式讀寫
  ai/ translate/ speech/ spelling/ macro/              AI、翻譯、朗讀、拼字、巨集
internal/ui/     介面
  shell/          主視窗、功能區命令、對話方塊
  ribbon/         功能區定義
  docview/ sheetview/ slideview/ pdfview/              各類文件檢視
scripts/         檢查、效能、截圖、發行指令碼
```

## 參與貢獻

歡迎提交 Issue 和 Pull Request。提交程式碼前請執行 `scripts/check.sh` 並確認通過。介面文字位於 `internal/core/i18n/locales/`，新增字串時請同時補齊五種語言。

## 授權條款

一頁辦公以 [Apache License 2.0](LICENSE) 發布。

第三方元件的授權條款見程式內「設定 → 關於 → 第三方元件」。其中 FFmpeg 和 libmpv 以 LGPL-2.1-or-later 授權，以 LGPL 方式編譯並以動態函式庫形式隨附，其原始碼隨每個 Release 一併發布（`onepage-office-media-source.tar.gz`）。
