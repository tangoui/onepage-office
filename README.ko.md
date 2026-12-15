<div align="center">

# OnePage Office

**문서, 스프레드시트, 프레젠테이션, PDF를 하나로 다루는 크로스플랫폼 오픈소스 오피스**

[简体中文](README.md) · [繁體中文](README.zh-TW.md) · [English](README.en.md) · [日本語](README.ja.md) · 한국어

[![Release](https://img.shields.io/github/v/release/tangoui/onepage-office?include_prereleases&label=%EB%8B%A4%EC%9A%B4%EB%A1%9C%EB%93%9C)](https://github.com/tangoui/onepage-office/releases)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue)](LICENSE)
![Platforms](https://img.shields.io/badge/macOS%20%7C%20Windows%20%7C%20Linux-x64%20%2F%20ARM64-lightgrey)

</div>

OnePage Office는 Go로 작성되었으며, 화면은 [Tango](https://github.com/tangoui/tango)로 네이티브 렌더링합니다. 브라우저 엔진을 내장하지 않고 Microsoft Office 설치도 필요 없습니다. 하나의 앱으로 Word, Excel, PowerPoint, PDF 파일은 물론 WPS, OpenDocument, OFD 형식도 열고 편집할 수 있습니다.

> **현재 상태:** 0.1.0-rc.1 사전 릴리스입니다. 사용해 볼 수 있지만 아직 문제가 있을 수 있으니 중요한 파일은 먼저 백업하세요. [Issue](https://github.com/tangoui/onepage-office/issues)는 언제든 환영합니다.

## 기능

### 문서
- DOCX 열기·저장, DOC, WPS, ODT, RTF, TXT, HTML 읽기
- 스타일, 단락, 단, 머리글·바닥글, 페이지 번호, 워터마크, 페이지 테두리, 원고지
- 표, 그림, 텍스트 상자, WordArt, 수식(LaTeX 지원), 바코드와 QR 코드, SmartArt
- 목차, 각주·미주, 캡션, 상호 참조, 책갈피, 하이퍼링크
- 메모, 변경 내용 추적, 문서 비교, 편집 제한
- 편지 병합, 맞춤법 검사, 중국어 간체·번체 변환, 윗주 등 동아시아 레이아웃, 소리 내어 읽기

### 스프레드시트
- XLSX 열기·저장, XLS, ET, ODS, CSV 읽기
- 주요 함수와 수식 계산, 참조되는 셀 추적, 오류 검사, 단계별 수식 계산
- 정렬, 필터, 고급 필터, 조건부 서식, 데이터 유효성 검사, 드롭다운 목록
- 피벗 테이블, 차트, 스파크라인, 슬라이서, 부분합, 윤곽
- 텍스트 나누기, 중복 항목 제거, 데이터 비교, 통합, 목표값 찾기, 해 찾기, 데이터 표
- 텍스트 파일과 MySQL, PostgreSQL, SQLite 데이터베이스에서 가져오기
- 틀 고정, 시트·통합 문서 보호, 인쇄 제목과 배율

### 프레젠테이션
- PPTX 열기·저장, PPT, DPS, ODP 읽기
- 레이아웃, 테마, 배경, 마스터, 슬라이드 크기
- 도형, 차트, 표, SmartArt, 오디오와 비디오
- 애니메이션(애니메이션 창과 타이밍 포함), 화면 전환
- 슬라이드 쇼, 발표자 보기, 재구성한 쇼, 잉크
- 화면 녹화, 비디오로 내보내기

### PDF
- 읽기, 검색, 미리 보기, 책갈피와 개요
- 텍스트와 이미지 편집, 주석, 형광펜, 손글씨 서명, 도장
- 양식 작성과 편집
- 병합, 분할, 압축, 페이지 관리, 암호화와 권한
- Word, Excel, PowerPoint, 이미지로 변환
- OCR로 스캔 문서를 검색·복사 가능하게(인식 모델은 처음 사용할 때 다운로드)
- OFD 문서 보기

### 기타
- **AI에 넘기기:** PDF, Word, Excel, PowerPoint를 대규모 언어 모델이 읽기 쉬운 Markdown으로 변환
- **AI 도우미(개발 중):** 직접 설정한 서비스(Ollama, LM Studio 또는 OpenAI 호환 API)에만 연결합니다. 현재 설정 화면에서 서비스를 추가하고 연결을 테스트할 수 있으며, 문서 안의 AI 기능은 개발 중입니다
- **매크로:** 자주 쓰는 VBA 구문과 JavaScript 매크로, 매크로 보안 설정 지원
- **추가 기능:** 순서도(.gflow)와 마인드맵(.gmind)
- **로컬 템플릿:** 템플릿이 앱에 포함되어 있어 네트워크가 필요 없습니다
- **인터페이스:** 중국어 간체, 중국어 번체, 영어, 일본어, 한국어. 라이트·다크 테마 지원

## 지원 형식

| 종류 | 열기 | 저장 |
| --- | --- | --- |
| 문서 | DOCX, DOCM, DOC, WPS, ODT, RTF, TXT, HTML | DOCX, DOCM, DOC, ODT, RTF, TXT, HTML, PDF |
| 스프레드시트 | XLSX, XLSM, XLS, ET, ODS, CSV | XLSX, XLSM, XLS, ODS, CSV, PDF |
| 프레젠테이션 | PPTX, PPT, DPS, ODP | PPTX, ODP, PDF, MP4 비디오 |
| 고정 레이아웃 | PDF, OFD | PDF |
| 추가 기능 | GFLOW, GMIND | 같은 형식 |

## 설치

[Releases](https://github.com/tangoui/onepage-office/releases)에서 사용하는 플랫폼의 설치 파일을 내려받으세요.

| 운영체제 | 파일 |
| --- | --- |
| macOS(Intel / Apple 실리콘) | `.dmg` |
| Windows(x64 / ARM64) | `-setup.exe` |
| Linux(x64 / ARM64) | `.AppImage` 또는 `.deb` |

사전 릴리스는 아직 코드 서명이 되어 있지 않습니다.

- **macOS:** 처음 열 때 "응용 프로그램"에서 OnePage Office를 마우스 오른쪽 버튼으로 클릭하고 "열기"를 선택하세요.
- **Windows:** SmartScreen이 나타나면 "추가 정보" → "실행"을 클릭하세요.

설치 후에는 GitHub Releases에서 업데이트를 확인하며, 업데이트 패키지는 서명을 검증합니다.

## 개인정보

OnePage Office는 로컬 소프트웨어로, 문서는 사용자의 컴퓨터에서만 처리됩니다. 다음 경우에만 네트워크에 연결합니다.

- 업데이트 확인 및 다운로드(GitHub Releases)
- OCR을 처음 사용할 때 인식 모델 다운로드
- 사용자가 직접 설정한 번역 서비스와 AI 서비스 연결. AI 서비스의 API 키는 시스템 키체인에 저장됩니다. 서비스가 로컬 컴퓨터에 있지 않으면 문서 내용을 처음 보내기 전에 확인을 요청합니다.

관리자는 정책으로 AI 기능을 끌 수 있습니다.

## 소스에서 빌드

Go 1.27 이상이 필요합니다.

```sh
git clone https://github.com/tangoui/onepage-office.git
cd onepage-office

# 개발 모드로 실행
CGO_ENABLED=0 go run github.com/tangoui/tango/cmd/tan@v0.8.3 dev

# 포맷, 정적 검사, 전체 테스트(Windows·Linux 교차 vet 포함)
scripts/check.sh

# 설치 파일 만들기
go run github.com/tangoui/tango/cmd/tan@v0.8.3 package
```

기타 스크립트:

- `scripts/perf/run.sh`: 성능 측정. 설명은 [scripts/perf/README.md](scripts/perf/README.md) 참고
- `scripts/shots/app-shots.sh`: 헤드리스 모드로 화면 스크린샷 캡처
- `scripts/proto/ribbon-golden.sh`: 프로토타입 리본이 바뀐 뒤 헤드리스 Edge로 비교 데이터를 다시 내보내기

## 프로젝트 구조

```text
internal/core/   파일 형식, 계산, 변환, 저장 등(UI에 의존하지 않음)
  ooxml/ sheet/ pdf/ ofd/ odf/ legacydoc/ legacyppt/   형식별 읽기·쓰기
  ai/ translate/ speech/ spelling/ macro/              AI, 번역, 읽기, 맞춤법, 매크로
internal/ui/     인터페이스
  shell/          메인 창, 리본 명령, 대화 상자
  ribbon/         리본 정의
  docview/ sheetview/ slideview/ pdfview/              문서 보기
scripts/         검사, 성능, 스크린샷, 릴리스 스크립트
```

## 기여하기

Issue와 Pull Request를 환영합니다. 제출하기 전에 `scripts/check.sh`를 실행해 통과하는지 확인해 주세요. 화면 문구는 `internal/core/i18n/locales/`에 있으며, 새 문구를 추가할 때는 5개 언어 모두에 추가해 주세요.

## 라이선스

OnePage Office는 [Apache License 2.0](LICENSE)으로 배포됩니다.

서드파티 라이선스는 앱의 "설정 → 정보 → 타사 구성 요소"에서 확인할 수 있습니다. FFmpeg와 libmpv는 LGPL-2.1-or-later 라이선스이며, LGPL 모드로 빌드해 동적 라이브러리로 함께 제공합니다. 해당 소스 코드는 각 릴리스에 함께 게시됩니다(`onepage-office-media-source.tar.gz`).
