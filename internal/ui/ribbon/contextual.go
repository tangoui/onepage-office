package ribbon

import (
	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
)

var contextual = i18n.ByLocale(func() map[kind.Kind][]Tab {
	return map[kind.Kind][]Tab{
		kind.DOC: {
			{Name: "ribbon.tab.pictureTools", Items: []Item{
				B(i18n.T("ribbon.toolbar.inLineWithText"), "doc-inline-image", "dimg:wrap:inline", Item{Pressed: "dimg:wrap:inline"}),
				B(i18n.T("ribbon.toolbar.square"), "layout", "dimg:wrap:left", Item{Pressed: "dimg:wrap:left"}),
				B(i18n.T("ribbon.toolbar.topAndBottom"), "page1", "dimg:wrap:block", Item{Pressed: "dimg:wrap:block"}),
				Sep(),
				S(
					I(i18n.T("ribbon.toolbar.alignLeft"), "al", "dimg:al:left"),
					I(i18n.T("ribbon.toolbar.center"), "alc", "dimg:al:center"),
					I(i18n.T("ribbon.toolbar.alignRight"), "ar", "dimg:al:right"),
				),
				Sep(),
				B(i18n.T("ribbon.toolbar.size"), "doc-image-size", "", Item{Dropdown: true}),
				B(i18n.T("ribbon.toolbar.border"), "border", "dimg:border", Item{Pressed: "dimg:border"}),
				B(i18n.T("ribbon.toolbar.crop"), "crop", "dimg:crop"),
				Sep(),
				B(i18n.T("ribbon.toolbar.changePicture"), "image", "dimg:replace"),
				B(i18n.T("ribbon.toolbar.delete"), "trash", "dimg:del"),
			}},
			{Name: "ribbon.tab.tableTools", Items: []Item{
				GAL([]GalleryItem{
					{Label: i18n.T("ribbon.toolbar.normal"), Value: "st-plain", Preview: "<b style='font-size:.7rem'>▦</b>"},
					{Label: i18n.T("ribbon.toolbar.grid"), Value: "st-grid", Preview: "<b style='font-size:.7rem'>▦</b>"},
					{Label: i18n.T("ribbon.toolbar.light"), Value: "st-light", Preview: "<b style='font-size:.7rem;color:#64748b'>▤</b>"},
					{Label: i18n.T("ribbon.toolbar.blue"), Value: "st-blue", Preview: "<b style='font-size:.7rem;color:#2b6cf0'>▤</b>"},
					{Label: i18n.T("ribbon.toolbar.green"), Value: "st-green", Preview: "<b style='font-size:.7rem;color:#1f9d55'>▤</b>"},
				}, "dt"),
				Sep(),
				S(
					I(i18n.T("ribbon.toolbar.headerRow"), "doc-table-header", "dt:hdr", Item{Pressed: "dt:hdr"}),
					I(i18n.T("ribbon.toolbar.bandedRows"), "doc-table-bands", "dt:band", Item{Pressed: "dt:band"}),
				),
				Sep(),
				S(
					I(i18n.T("ribbon.toolbar.insertAbove"), "insrow", "dt:above"),
					I(i18n.T("ribbon.toolbar.insertBelow"), "doc-insert-row-below", "dt:below"),
				),
				S(
					I(i18n.T("ribbon.toolbar.insertLeft"), "doc-insert-column-left", "dt:left"),
					I(i18n.T("ribbon.toolbar.insertRight"), "doc-insert-column-right", "dt:right"),
				),
				B(i18n.T("ribbon.toolbar.delete"), "delrow", "", Item{Dropdown: true}),
				Sep(),
				B(i18n.T("ribbon.toolbar.mergeCells"), "merge", "dt:merge"),
				B(i18n.T("ribbon.toolbar.splitCells"), "split", "dt:split"),
				Sep(),
				S(
					I(i18n.T("ribbon.toolbar.distributeColumns"), "doc-distribute-columns", "dt:even"),
					I(i18n.T("ribbon.toolbar.autofitContents"), "fit", "dt:fit"),
				),
				B(i18n.T("ribbon.toolbar.shading"), "fill", "", Item{Dropdown: true}),
			}},
		},
		kind.PPT: {
			{Name: "ribbon.tab.drawingTools", Items: []Item{
				B(i18n.T("ribbon.toolbar.shapeFill"), "fill", "p:fill", Item{Dropdown: true}),
				B(i18n.T("ribbon.toolbar.shapeOutline"), "pen", "p:line", Item{Dropdown: true}),
				B(i18n.T("ribbon.toolbar.shapeEffects"), "shape", "", Item{Dropdown: true}),
				Sep(),
				S(
					I(i18n.T("ribbon.toolbar.bringForward"), "up", "p:z:1"),
					I(i18n.T("ribbon.toolbar.sendBackward"), "down", "p:z:-1"),
				),
				S(
					I(i18n.T("ribbon.toolbar.bringToFront"), "up", "p:z:top"),
					I(i18n.T("ribbon.toolbar.sendToBack"), "down", "p:z:bottom"),
				),
				B(i18n.T("ribbon.toolbar.align"), "layout", "", Item{Dropdown: true}),
				B(i18n.T("ribbon.toolbar.rotate"), "rotate", "", Item{Dropdown: true}),
				Sep(),
				B(i18n.T("ribbon.toolbar.sizeAndPosition"), "crop", "p:size2"),
				B(i18n.T("ribbon.toolbar.copy"), "dup", "p:dup"),
				B(i18n.T("ribbon.toolbar.delete"), "trash", "p:del"),
			}},
			{Name: "ribbon.tab.textTools", Items: []Item{
				S(
					R(
						SEL("p-font2", 96, []string{"微软雅黑", "黑体", "宋体", "楷体", "Arial"}, "p:font", i18n.T("ribbon.toolbar.font")),
						SEL("p-size2", 48, []string{"24", "12", "14", "16", "18", "20", "28", "32", "36", "40", "48", "60"}, "p:size", i18n.T("ribbon.toolbar.fontSize")),
					),
					R(
						T("bold", i18n.T("ribbon.toolbar.bold"), "p:b", Item{Pressed: "p:b"}),
						T("italic", i18n.T("ribbon.toolbar.italic"), "p:i", Item{Pressed: "p:i"}),
						T("ul", i18n.T("ribbon.toolbar.underline"), "p:u", Item{Pressed: "p:u"}),
						T("fcolor", i18n.T("ribbon.toolbar.fontColor"), "p:color", Item{Dropdown: true}),
					),
				),
				Sep(),
				S(
					R(
						T("al", i18n.T("ribbon.toolbar.alignLeft"), "p:al:left", Item{Pressed: "p:al:left"}),
						T("alc", i18n.T("ribbon.toolbar.center"), "p:al:center", Item{Pressed: "p:al:center"}),
						T("ar", i18n.T("ribbon.toolbar.alignRight"), "p:al:right", Item{Pressed: "p:al:right"}),
					),
					R(
						T("list", i18n.T("ribbon.toolbar.bullets"), "p:list"),
						T("olist", i18n.T("ribbon.toolbar.numbering"), "p:olist"),
					),
				),
				Sep(),
				B(i18n.T("ribbon.toolbar.textAlignment"), "al", "", Item{Dropdown: true}),
				B(i18n.T("ribbon.toolbar.textDirection"), "text", "", Item{Dropdown: true}),
				B(i18n.T("ribbon.toolbar.wordartStyles"), "text", "", Item{Dropdown: true}),
			}},
		},
	}
})
