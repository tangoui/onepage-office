package markdown

import (
	"onepage-office/internal/core/ooxml/docx"
	"path/filepath"
	"strings"
	"testing"
)

func TestConvertFixtures(t *testing.T) {
	for _, tc := range []struct {
		file string
		want []string
	}{
		{"pdf/testdata/annots.pdf", []string{"<!-- 第 1 页 -->", "GoOffice PDF fixture", "> 批注", "Existing highlight"}},
		{"sheet/testdata/basic.xlsx", []string{"## ", "| --- |"}},
		{"ooxml/testdata/basic.docx", []string{"# Heading", "***Formatted***", "![图片]", "| --- |"}},
		{"ooxml/testdata/basic.pptx", []string{"## 幻灯片 1", "> Speaker notes for slide 1", "## 幻灯片 3"}},
	} {
		t.Run(tc.file, func(t *testing.T) {
			output, err := Convert(t.Context(), filepath.Join("../..", tc.file), Options{IncludeAnnots: true, PageMarkers: true})
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range tc.want {
				if !strings.Contains(output, want) {
					t.Errorf("output lacks %q\n%s", want, output)
				}
			}
		})
	}
}

func TestSheetRowLimit(t *testing.T) {
	output, err := Convert(t.Context(), "../../sheet/testdata/big.xlsx", Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output, "已截断") || strings.Count(output, "\n|") > 1001 {
		t.Fatal("worksheet did not apply the 1000 row limit")
	}
}

func TestWordSectionsManualPageBreaks(t *testing.T) {
	d := docx.New()
	d.InsertParagraph(0, &docx.Paragraph{Inlines: []docx.Inline{
		&docx.Run{Text: "first\nsecond", Props: docx.RunProps{Bold: true}, BreakTypes: map[int]string{5: "page"}},
	}})
	got, err := WordSections(t.Context(), d, Options{})
	if err != nil || len(got) != 2 || got[0] != "**first**" || got[1] != "**second**" {
		t.Fatalf("sections = %q, err = %v", got, err)
	}
}

func TestSnapshotWordSectionsKeepsCapturedDocument(t *testing.T) {
	d := docx.New()
	d.Numbering = &docx.Numbering{Overrides: map[int]map[int]docx.NumberLevel{1: {0: {Format: "decimal"}}}}
	run := &docx.Run{Text: "first\nsecond", Props: docx.RunProps{Bold: true}, BreakTypes: map[int]string{5: "page"}}
	d.InsertParagraph(0, &docx.Paragraph{Props: docx.ParaProps{NumID: 1}, Inlines: []docx.Inline{
		&docx.Field{Inlines: []docx.Inline{run}},
	}})
	load := SnapshotWordSections(d, Options{})
	run.Text = "edited"
	delete(run.BreakTypes, 5)
	d.Numbering.Overrides[1][0] = docx.NumberLevel{Format: "bullet"}
	got, err := load(t.Context())
	if err != nil || len(got) != 2 || got[0] != "1. **first**" || got[1] != "1. **second**" {
		t.Fatalf("snapshot sections = %q, err = %v", got, err)
	}
}
