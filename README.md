<div align="center">

# 一页办公 · OnePage Office

**一个安装包搞定文字、表格、演示和 PDF 的跨平台开源办公软件**

简体中文 · [繁體中文](README.zh-TW.md) · [English](README.en.md) · [日本語](README.ja.md) · [한국어](README.ko.md)

[![Release](https://img.shields.io/github/v/release/tangoui/onepage-office?include_prereleases&label=%E4%B8%8B%E8%BD%BD)](https://github.com/tangoui/onepage-office/releases)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue)](LICENSE)
![Platforms](https://img.shields.io/badge/macOS%20%7C%20Windows%20%7C%20Linux-x64%20%2F%20ARM64-lightgrey)

</div>

一页办公用 Go 编写，界面由 [Tango](https://github.com/tangoui/tango) 原生自绘，不依赖浏览器内核，也不依赖本机安装的 Office。一个程序就能打开和编辑 Word、Excel、PowerPoint、PDF 文件，以及 WPS、OpenDocument 和 OFD 格式。

> **当前状态：** 0.1.0-rc.1 预发布，可以试用，但可能还有问题，重要文件请先备份。欢迎提交 [Issue](https://github.com/tangoui/onepage-office/issues)。

## 功能

### 文字
- 打开和保存 DOCX，也能读 DOC、WPS、ODT、RTF、TXT、HTML
- 样式、段落、分栏、页眉页脚、页码、水印、页面边框、稿纸
- 表格、图片、文本框、艺术字、公式（支持 LaTeX）、条形码和二维码、智能图形
- 目录、脚注和尾注、题注、交叉引用、书签、超链接
- 批注、修订、比较文档、限制编辑
- 邮件合并、拼写检查、繁简转换、拼音指南等中文版式、朗读

### 表格
- 打开和保存 XLSX，也能读 XLS、ET、ODS、CSV
- 常用函数和公式求值，可以追踪引用、检查错误、逐步求值公式
- 排序、筛选、高级筛选、条件格式、数据有效性、下拉列表
- 数据透视表、图表、迷你图、切片器、分类汇总、分级显示
- 分列、删除重复项、数据对比、合并计算、单变量求解、规划求解、模拟运算表
- 从文本文件以及 MySQL、PostgreSQL、SQLite 数据库导入数据
- 冻结窗格、保护工作表和工作簿、打印标题和缩放

### 演示
- 打开和保存 PPTX，也能读 PPT、DPS、ODP
- 版式、主题、背景、母版、幻灯片大小
- 形状、图表、表格、智能图形、音频和视频
- 动画（含动画窗格和计时）、切换效果
- 放映、演讲者视图、自定义放映、墨迹批注
- 屏幕录制，导出为视频

### PDF
- 阅读、搜索、缩略图、书签和目录
- 编辑文字和图片，批注、高亮、手写签名、印章
- 填写和编辑表单
- 合并、拆分、压缩、页面管理、加密和权限
- 转换为 Word、Excel、PPT 和图片
- OCR：让扫描件可以搜索和复制（识别模型在第一次使用时下载）
- 查看 OFD 版式文档

### 其他
- **转给 AI：** 把 PDF、Word、Excel、PPT 转成 Markdown，方便交给大模型阅读
- **AI 助手（开发中）：** 只连接你自己配置的服务（Ollama、LM Studio 或任意 OpenAI 兼容接口）。目前设置页已经可以添加服务、测试连接，文档内的 AI 功能正在开发
- **宏：** 支持常用的 VBA 语法和 JavaScript 宏，带宏安全设置
- **扩展：** 流程图（.gflow）和脑图（.gmind）
- **本机模板：** 模板随程序附带，不需要联网
- **界面：** 简体中文、繁體中文、English、日本語、한국어，支持浅色和深色主题

## 支持的格式

| 类型 | 打开 | 保存 |
| --- | --- | --- |
| 文字 | DOCX、DOCM、DOC、WPS、ODT、RTF、TXT、HTML | DOCX、DOCM、DOC、ODT、RTF、TXT、HTML、PDF |
| 表格 | XLSX、XLSM、XLS、ET、ODS、CSV | XLSX、XLSM、XLS、ODS、CSV、PDF |
| 演示 | PPTX、PPT、DPS、ODP | PPTX、ODP、PDF、MP4 视频 |
| 版式 | PDF、OFD | PDF |
| 扩展 | GFLOW、GMIND | 同格式 |

## 下载安装

到 [Releases](https://github.com/tangoui/onepage-office/releases) 下载对应平台的安装包：

| 系统 | 文件 |
| --- | --- |
| macOS（Intel / Apple 芯片） | `.dmg` |
| Windows（x64 / ARM64） | `-setup.exe` |
| Linux（x64 / ARM64） | `.AppImage` 或 `.deb` |

预发布版本还没有代码签名：

- **macOS：** 第一次打开时在「应用程序」里右键点一页办公，选「打开」。
- **Windows：** 如果出现 SmartScreen 提示，点「更多信息」→「仍要运行」。

安装后，程序会通过 GitHub Releases 检查更新，更新包带签名校验。

## 隐私

一页办公是本地软件，文档只在你的电脑上处理。程序只在以下情况联网：

- 检查和下载更新（GitHub Releases）；
- 第一次使用 OCR 时下载识别模型；
- 你自己配置的翻译服务和 AI 服务。AI 服务的 API Key 保存在系统钥匙串中。如果服务不在本机，第一次发送文档内容前会先提示你。

管理员可以通过策略关闭 AI 功能。

## 从源码构建

需要 Go 1.27 或更高版本。

```sh
git clone https://github.com/tangoui/onepage-office.git
cd onepage-office

# 开发模式运行
CGO_ENABLED=0 go run github.com/tangoui/tango/cmd/tan@v0.8.3 dev

# 格式、静态检查和全部测试（含 Windows、Linux 交叉 vet）
scripts/check.sh

# 打安装包
go run github.com/tangoui/tango/cmd/tan@v0.8.3 package
```

其他脚本：

- `scripts/perf/run.sh`：性能测量，说明见 [scripts/perf/README.md](scripts/perf/README.md)
- `scripts/shots/app-shots.sh`：用无头模式截取界面截图
- `scripts/proto/ribbon-golden.sh`：原型功能区更新后，用 Edge 无头模式重新导出对照数据

## 项目结构

```text
internal/core/   文件格式、计算、转换、存储等，不依赖界面
  ooxml/ sheet/ pdf/ ofd/ odf/ legacydoc/ legacyppt/   各种格式读写
  ai/ translate/ speech/ spelling/ macro/              AI、翻译、朗读、拼写、宏
internal/ui/     界面
  shell/          主窗口、功能区命令、对话框
  ribbon/         功能区定义
  docview/ sheetview/ slideview/ pdfview/              各类文档视图
scripts/         检查、性能、截图、发版脚本
```

## 参与贡献

欢迎提交 Issue 和 Pull Request。提交代码前请运行 `scripts/check.sh` 并确保通过。界面文字在 `internal/core/i18n/locales/`，新增词条请同时补齐五种语言。

## 许可证

一页办公以 [Apache License 2.0](LICENSE) 发布。

第三方组件的许可证见应用内「设置 → 关于 → 第三方组件」。其中 FFmpeg 和 libmpv 以 LGPL-2.1-or-later 授权，按 LGPL 方式编译并以动态库形式附带。它们的源码随每个 Release 一并发布（`onepage-office-media-source.tar.gz`）。
