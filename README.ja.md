<div align="center">

# OnePage Office

**文書・表計算・プレゼンテーション・PDF をひとつで扱える、クロスプラットフォームのオープンソース オフィスソフト**

[简体中文](README.md) · [繁體中文](README.zh-TW.md) · [English](README.en.md) · 日本語 · [한국어](README.ko.md)

[![Release](https://img.shields.io/github/v/release/tangoui/onepage-office?include_prereleases&label=%E3%83%80%E3%82%A6%E3%83%B3%E3%83%AD%E3%83%BC%E3%83%89)](https://github.com/tangoui/onepage-office/releases)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue)](LICENSE)
![Platforms](https://img.shields.io/badge/macOS%20%7C%20Windows%20%7C%20Linux-x64%20%2F%20ARM64-lightgrey)

</div>

OnePage Office は Go で書かれ、画面は [Tango](https://github.com/tangoui/tango) によるネイティブ描画です。ブラウザーエンジンを内蔵せず、Microsoft Office のインストールも不要です。ひとつのアプリで Word、Excel、PowerPoint、PDF のほか、WPS、OpenDocument、OFD 形式のファイルを開いて編集できます。

> **現在の状態：** 0.1.0-rc.1 プレリリースです。試用できますが、不具合が残っている可能性があるため、重要なファイルは事前にバックアップしてください。[Issue](https://github.com/tangoui/onepage-office/issues) を歓迎します。

## 機能

### 文書
- DOCX の読み書きに加え、DOC、WPS、ODT、RTF、TXT、HTML を読み込み可能
- スタイル、段落、段組み、ヘッダー・フッター、ページ番号、透かし、ページ罫線、原稿用紙
- 表、画像、テキストボックス、ワードアート、数式（LaTeX 対応）、バーコードと QR コード、SmartArt
- 目次、脚注・文末脚注、図表番号、相互参照、ブックマーク、ハイパーリンク
- コメント、変更履歴、文書の比較、編集の制限
- 差し込み印刷、スペルチェック、簡体字・繁体字変換、ルビなどの東アジア向けレイアウト、読み上げ

### 表計算
- XLSX の読み書きに加え、XLS、ET、ODS、CSV を読み込み可能
- 主要な関数と数式の計算。参照元のトレース、エラーチェック、数式の検証に対応
- 並べ替え、フィルター、詳細設定フィルター、条件付き書式、データの入力規則、ドロップダウンリスト
- ピボットテーブル、グラフ、スパークライン、スライサー、小計、アウトライン
- 区切り位置、重複の削除、データ比較、統合、ゴールシーク、ソルバー、データテーブル
- テキストファイルおよび MySQL、PostgreSQL、SQLite データベースからのインポート
- ウィンドウ枠の固定、シートとブックの保護、印刷タイトルと拡大縮小

### プレゼンテーション
- PPTX の読み書きに加え、PPT、DPS、ODP を読み込み可能
- レイアウト、テーマ、背景、マスター、スライドのサイズ
- 図形、グラフ、表、SmartArt、オーディオとビデオ
- アニメーション（アニメーションウィンドウとタイミング付き）、画面切り替え
- スライドショー、発表者ツール、目的別スライドショー、インク
- 画面録画、ビデオへのエクスポート

### PDF
- 閲覧、検索、サムネイル、しおりとアウトライン
- テキストと画像の編集、注釈、ハイライト、手書き署名、スタンプ
- フォームの入力と編集
- 結合、分割、圧縮、ページ管理、暗号化と権限設定
- Word、Excel、PowerPoint、画像への変換
- OCR でスキャン文書を検索・コピー可能に（認識モデルは初回使用時にダウンロード）
- OFD 文書の閲覧

### その他
- **AI に渡す：** PDF、Word、Excel、PowerPoint を、大規模言語モデルが読みやすい Markdown に変換
- **AI アシスタント（開発中）：** 自分で設定したサービス（Ollama、LM Studio、または OpenAI 互換 API）にのみ接続します。現在は設定画面でサービスの追加と接続テストができ、文書内の AI 機能は開発中です
- **マクロ：** よく使われる VBA 構文と JavaScript マクロに対応し、マクロのセキュリティ設定を備えています
- **アドオン：** フローチャート（.gflow）とマインドマップ（.gmind）
- **ローカルテンプレート：** テンプレートはアプリに同梱され、ネットワーク接続は不要です
- **インターフェイス：** 簡体字中国語、繁体字中国語、英語、日本語、韓国語。ライトテーマとダークテーマに対応

## 対応形式

| 種類 | 開く | 保存 |
| --- | --- | --- |
| 文書 | DOCX、DOCM、DOC、WPS、ODT、RTF、TXT、HTML | DOCX、DOCM、DOC、ODT、RTF、TXT、HTML、PDF |
| 表計算 | XLSX、XLSM、XLS、ET、ODS、CSV | XLSX、XLSM、XLS、ODS、CSV、PDF |
| プレゼンテーション | PPTX、PPT、DPS、ODP | PPTX、ODP、PDF、MP4 ビデオ |
| 固定レイアウト | PDF、OFD | PDF |
| アドオン | GFLOW、GMIND | 同じ形式 |

## インストール

[Releases](https://github.com/tangoui/onepage-office/releases) からお使いのプラットフォーム用のインストーラーをダウンロードしてください。

| OS | ファイル |
| --- | --- |
| macOS（Intel / Apple シリコン） | `.dmg` |
| Windows（x64 / ARM64） | `-setup.exe` |
| Linux（x64 / ARM64） | `.AppImage` または `.deb` |

プレリリース版はまだコード署名されていません。

- **macOS：** 初回は「アプリケーション」フォルダーで OnePage Office を右クリックし、「開く」を選んでください。
- **Windows：** SmartScreen が表示された場合は「詳細情報」→「実行」をクリックしてください。

インストール後は GitHub Releases で更新を確認します。更新パッケージは署名検証されます。

## プライバシー

OnePage Office はローカルで動作するソフトウェアで、文書はお使いのコンピューター上で処理されます。ネットワークに接続するのは次の場合だけです。

- 更新の確認とダウンロード（GitHub Releases）
- OCR を初めて使うときの認識モデルのダウンロード
- 自分で設定した翻訳サービスと AI サービスへの接続。AI サービスの API キーはシステムのキーチェーンに保存されます。サービスがローカル以外にある場合は、初めて文書の内容を送信する前に確認します。

管理者はポリシーで AI 機能を無効にできます。

## ソースからのビルド

Go 1.27 以降が必要です。

```sh
git clone https://github.com/tangoui/onepage-office.git
cd onepage-office

# 開発モードで実行
CGO_ENABLED=0 go run github.com/tangoui/tango/cmd/tan@v0.8.3 dev

# フォーマット、静的チェック、全テスト（Windows・Linux のクロス vet を含む）
scripts/check.sh

# インストーラーを作成
go run github.com/tangoui/tango/cmd/tan@v0.8.3 package
```

その他のスクリプト：

- `scripts/perf/run.sh`：性能測定。説明は [scripts/perf/README.md](scripts/perf/README.md) を参照
- `scripts/shots/app-shots.sh`：ヘッドレスで画面のスクリーンショットを取得
- `scripts/proto/ribbon-golden.sh`：プロトタイプのリボン更新後、ヘッドレス Edge で比較データを再出力

## プロジェクト構成

```text
internal/core/   ファイル形式、計算、変換、保存など（UI に依存しない）
  ooxml/ sheet/ pdf/ ofd/ odf/ legacydoc/ legacyppt/   各形式の読み書き
  ai/ translate/ speech/ spelling/ macro/              AI、翻訳、読み上げ、スペルチェック、マクロ
internal/ui/     インターフェイス
  shell/          メインウィンドウ、リボンのコマンド、ダイアログ
  ribbon/         リボンの定義
  docview/ sheetview/ slideview/ pdfview/              各種文書ビュー
scripts/         チェック、性能測定、スクリーンショット、リリース用スクリプト
```

## コントリビュート

Issue と Pull Request を歓迎します。送信前に `scripts/check.sh` を実行し、成功することを確認してください。画面の文言は `internal/core/i18n/locales/` にあります。追加する場合は 5 言語すべてに追加してください。

## ライセンス

OnePage Office は [Apache License 2.0](LICENSE) で公開されています。

サードパーティのライセンスはアプリの「設定 → バージョン情報 → サードパーティ コンポーネント」で確認できます。FFmpeg と libmpv は LGPL-2.1-or-later でライセンスされており、LGPL モードでビルドして動的ライブラリとして同梱しています。それらのソースコードは各リリースに添付しています（`onepage-office-media-source.tar.gz`）。
