package markdown

import (
	"context"
	"maps"

	"onepage-office/internal/core/ooxml/docx"
)

// SnapshotWordSections captures the current body for asynchronous Markdown
// conversion. The returned function can run while the editor is being edited.
func SnapshotWordSections(d *docx.Document, opt Options) func(context.Context) ([]string, error) {
	numbering := &docx.Numbering{Overrides: make(map[int]map[int]docx.NumberLevel)}
	snapshot := &docx.Document{Body: snapshotWordBlocks(d.Body, d.Numbering, numbering), Numbering: numbering}
	return func(ctx context.Context) ([]string, error) {
		return WordSections(ctx, snapshot, opt)
	}
}

func snapshotWordBlocks(blocks []docx.Block, original, numbering *docx.Numbering) []docx.Block {
	result := make([]docx.Block, 0, len(blocks))
	for _, block := range blocks {
		switch b := block.(type) {
		case *docx.Paragraph:
			props := docx.ParaProps{
				StyleID: b.Props.StyleID, NumID: b.Props.NumID,
				NumLevel: b.Props.NumLevel, PageBreakBefore: b.Props.PageBreakBefore,
			}
			if props.NumID > 0 {
				levels := numbering.Overrides[props.NumID]
				if levels == nil {
					levels = make(map[int]docx.NumberLevel)
					numbering.Overrides[props.NumID] = levels
				}
				levels[props.NumLevel] = docx.NumberLevel{Format: original.Level(props.NumID, props.NumLevel).Format}
			}
			result = append(result, &docx.Paragraph{Props: props, Inlines: snapshotWordInlines(nil, b.Inlines)})
		case *docx.Table:
			table := &docx.Table{Rows: make([]docx.Row, len(b.Rows))}
			for i, row := range b.Rows {
				table.Rows[i].Cells = make([]docx.TableCell, len(row.Cells))
				for j, cell := range row.Cells {
					table.Rows[i].Cells[j] = docx.TableCell{
						GridSpan: cell.GridSpan, Blocks: snapshotWordBlocks(cell.Blocks, original, numbering),
					}
				}
			}
			result = append(result, table)
		case *docx.SDT:
			result = append(result, &docx.SDT{Blocks: snapshotWordBlocks(b.Blocks, original, numbering)})
		}
	}
	return result
}

func snapshotWordInlines(result, items []docx.Inline) []docx.Inline {
	for _, item := range items {
		switch v := item.(type) {
		case *docx.Run:
			result = append(result, &docx.Run{
				Text: v.Text, Tab: v.Tab, Break: v.Break, BreakTypes: maps.Clone(v.BreakTypes),
				Props: docx.RunProps{Bold: v.Props.Bold, Italic: v.Props.Italic},
			})
		case *docx.Image:
			result = append(result, &docx.Image{RelID: v.RelID})
		case *docx.Field:
			result = snapshotWordInlines(result, v.Inlines)
		case *docx.Hyperlink:
			result = snapshotWordInlines(result, v.Inlines)
		case *docx.Ins:
			result = snapshotWordInlines(result, v.Inlines)
		}
	}
	return result
}
