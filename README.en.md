<div align="center">

# OnePage Office

**One cross-platform, open-source app for documents, spreadsheets, presentations and PDFs**

[简体中文](README.md) · [繁體中文](README.zh-TW.md) · English · [日本語](README.ja.md) · [한국어](README.ko.md)

[![Release](https://img.shields.io/github/v/release/tangoui/onepage-office?include_prereleases&label=download)](https://github.com/tangoui/onepage-office/releases)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue)](LICENSE)
![Platforms](https://img.shields.io/badge/macOS%20%7C%20Windows%20%7C%20Linux-x64%20%2F%20ARM64-lightgrey)

</div>

OnePage Office is written in Go. Its interface is drawn natively by [Tango](https://github.com/tangoui/tango): it embeds no browser engine and doesn't need Microsoft Office installed. A single app opens and edits Word, Excel, PowerPoint and PDF files, plus WPS, OpenDocument and OFD formats.

> **Status:** 0.1.0-rc.1 pre-release. It is ready to try but may still have bugs, so back up important files first. [Issues](https://github.com/tangoui/onepage-office/issues) are welcome.

## Features

### Documents
- Open and save DOCX; also reads DOC, WPS, ODT, RTF, TXT and HTML
- Styles, paragraphs, columns, headers and footers, page numbers, watermarks, page borders, manuscript grids
- Tables, pictures, text boxes, WordArt, equations (including LaTeX), barcodes and QR codes, SmartArt
- Tables of contents, footnotes and endnotes, captions, cross-references, bookmarks, hyperlinks
- Comments, track changes, document compare, editing restrictions
- Mail merge, spell check, Simplified/Traditional Chinese conversion, phonetic guide and other East Asian layout, read aloud

### Spreadsheets
- Open and save XLSX; also reads XLS, ET, ODS and CSV
- Common functions and formula evaluation, with precedent tracing, error checking and step-by-step evaluation
- Sort, filter, advanced filter, conditional formatting, data validation, drop-down lists
- PivotTables, charts, sparklines, slicers, subtotals, outlines
- Text to columns, remove duplicates, data compare, consolidate, Goal Seek, Solver, data tables
- Import from text files and from MySQL, PostgreSQL and SQLite databases
- Freeze panes, sheet and workbook protection, print titles and scaling

### Presentations
- Open and save PPTX; also reads PPT, DPS and ODP
- Layouts, themes, backgrounds, masters, slide size
- Shapes, charts, tables, SmartArt, audio and video
- Animations (with animation pane and timing) and transitions
- Slide show, presenter view, custom shows, ink
- Screen recording and export to video

### PDF
- Read, search, thumbnails, bookmarks and outlines
- Edit text and images; annotate, highlight, handwritten signatures, stamps
- Fill in and edit forms
- Merge, split, compress, manage pages, encryption and permissions
- Convert to Word, Excel, PowerPoint and images
- OCR to make scans searchable and copyable (recognition models download on first use)
- View OFD fixed-layout documents

### More
- **Send to AI:** turn PDF, Word, Excel and PowerPoint files into Markdown that large language models can read
- **AI assistant (in development):** connects only to services you configure yourself (Ollama, LM Studio or any OpenAI-compatible API). Settings can already add services and test connections; in-document AI features are in progress
- **Macros:** common VBA syntax and JavaScript macros, with macro security settings
- **Add-ons:** flowcharts (.gflow) and mind maps (.gmind)
- **Local templates:** templates ship with the app, no network needed
- **Interface:** Simplified Chinese, Traditional Chinese, English, Japanese and Korean, with light and dark themes

## Supported formats

| Type | Open | Save |
| --- | --- | --- |
| Documents | DOCX, DOCM, DOC, WPS, ODT, RTF, TXT, HTML | DOCX, DOCM, DOC, ODT, RTF, TXT, HTML, PDF |
| Spreadsheets | XLSX, XLSM, XLS, ET, ODS, CSV | XLSX, XLSM, XLS, ODS, CSV, PDF |
| Presentations | PPTX, PPT, DPS, ODP | PPTX, ODP, PDF, MP4 video |
| Fixed layout | PDF, OFD | PDF |
| Add-ons | GFLOW, GMIND | Same format |

## Install

Download the installer for your platform from [Releases](https://github.com/tangoui/onepage-office/releases):

| System | File |
| --- | --- |
| macOS (Intel / Apple silicon) | `.dmg` |
| Windows (x64 / ARM64) | `-setup.exe` |
| Linux (x64 / ARM64) | `.AppImage` or `.deb` |

Pre-releases are not code-signed yet:

- **macOS:** the first time, right-click OnePage Office in Applications and choose **Open**.
- **Windows:** if SmartScreen appears, click **More info** → **Run anyway**.

Once installed, the app checks GitHub Releases for updates. Update packages are signature-verified.

## Privacy

OnePage Office is local software: your documents are processed on your computer. It only goes online to:

- check for and download updates (GitHub Releases);
- download OCR recognition models the first time you use OCR;
- reach translation and AI services that you configure yourself. AI service API keys are kept in the system keychain. If a service isn't on your own machine, the app asks before sending document content to it for the first time.

Administrators can turn AI features off by policy.

## Build from source

Requires Go 1.27 or later.

```sh
git clone https://github.com/tangoui/onepage-office.git
cd onepage-office

# Run in development mode
CGO_ENABLED=0 go run github.com/tangoui/tango/cmd/tan@v0.8.3 dev

# Formatting, static checks and all tests (including Windows and Linux cross vet)
scripts/check.sh

# Build installers
go run github.com/tangoui/tango/cmd/tan@v0.8.3 package
```

Other scripts:

- `scripts/perf/run.sh`: performance measurement; see [scripts/perf/README.md](scripts/perf/README.md)
- `scripts/shots/app-shots.sh`: capture interface screenshots headlessly
- `scripts/proto/ribbon-golden.sh`: re-export ribbon reference data with headless Edge after the prototype changes

## Project layout

```text
internal/core/   File formats, calculation, conversion, storage; no UI dependency
  ooxml/ sheet/ pdf/ ofd/ odf/ legacydoc/ legacyppt/   Format readers and writers
  ai/ translate/ speech/ spelling/ macro/              AI, translation, read aloud, spelling, macros
internal/ui/     Interface
  shell/          Main window, ribbon commands, dialogs
  ribbon/         Ribbon definitions
  docview/ sheetview/ slideview/ pdfview/              Document views
scripts/         Check, performance, screenshot and release scripts
```

## Contributing

Issues and pull requests are welcome. Please run `scripts/check.sh` and make sure it passes before submitting. Interface strings live in `internal/core/i18n/locales/`; when you add one, add it for all five languages.

## License

OnePage Office is released under the [Apache License 2.0](LICENSE).

Third-party licenses are listed in the app under **Settings → About → Third-Party Components**. FFmpeg and libmpv are licensed under LGPL-2.1-or-later; they are built in LGPL mode and shipped as dynamic libraries. Their source code is published with every release (`onepage-office-media-source.tar.gz`).
