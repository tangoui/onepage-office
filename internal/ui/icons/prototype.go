// Geometry from the P and D tables of the OnePage Office M0 prototype.
package icons

var prototypeIcons = map[string][]layer{
	"doc-edit-marks": {
		{text: "¶", x: 8, y: 12.1, size: 11, font: "bold"},
	},
	"doc-replace": {
		{text: "a", x: 4, y: 9, size: 6, font: "bold"},
		{text: "b", x: 12, y: 12, size: 6, font: "bold"},
		{path: "M7 4h4l-1.5-1.5M11 4 9.5 5.5M8 12H4l1.5-1.5M4 12l1.5 1.5", stroke: 1.2},
	},
	"doc-insert-document": {
		{path: "M4 2.2h6l3 3v8.5H4zM10 2.2v3h3M6 7.5h5M6 10h3", stroke: 1.2},
		{path: "M1.5 12h5m-2-2 2 2-2 2", stroke: 1.2},
	},
	"doc-word-art": {
		{text: "A", x: 7.5, y: 13, size: 13, font: "italic"},
		{path: "M11.3 4.7h3.4M13 3v3.4", stroke: 1.2},
	},
	"doc-drop-cap": {
		{path: "M2.2 10 5.2 3l3 7M3.3 7.7h3.8M10.4 4h3.4m-3.4 3h3.4m-3.4 3h3.4M2.2 13h11.6", stroke: 1.2},
	},
	"doc-insert-object": {
		{path: "M2 3h8v8H2zM6 6.5 10.5 4l4.5 2.5v5L10.5 14 6 11.5zM6 6.5l4.5 2.5L15 6.5M10.5 9v5", stroke: 1.2},
	},
	"doc-attachment": {
		{path: "M6 9.5 10.4 5a1.5 1.5 0 0 1 2.1 2.1l-6 6A2.5 2.5 0 0 1 3 9.6l6-6a3.4 3.4 0 0 1 4.8 4.8l-5.4 5.4", stroke: 1.2},
	},
	"doc-update-contents": {
		{path: "M2.5 3.5h8m-8 3h6m-6 3h3.5m-3.5 3h3.5M10 8a3 3 0 1 0 3.8 1.4M13.8 7v2.7h-2.7", stroke: 1.2},
	},
	"doc-endnote": {
		{path: "M3 2.5h10V13.5H3zM5.5 5h5M5.5 7.5h5", stroke: 1.2},
		{text: "i", x: 10.5, y: 12.2, size: 5, font: "italic"},
	},
	"doc-prev-endnote": {
		{path: "M3.4 12V3m-2 2 2-2 2 2M8 4h5m-5 2.8h5", stroke: 1.2},
		{text: "i", x: 11.5, y: 12.5, size: 5.8, font: "italic"},
	},
	"doc-next-endnote": {
		{path: "M3.4 3v9m-2-2 2 2 2-2M8 4h5m-5 2.8h5", stroke: 1.2},
		{text: "i", x: 11.5, y: 12.5, size: 5.8, font: "italic"},
	},
	"doc-note-separator": {
		{path: "M2.5 3.5h10m-10 2.5h7m-7 6h5m1.6-4h5.4m-7.2 0H5m-1.8 0h-.7", stroke: 1.2},
	},
	"doc-figure-table": {
		{path: "M2.5 3h7v5h-7zM3.5 7l2-2 2 2 1-1M11 4h2.5M11 7h2.5M2.5 10.5h11m-11 2.3h11", stroke: 1.2},
	},
	"doc-index-mark": {
		{path: "M3 2.5h7.5l2.5 2.5v8.5H3zM6 4.5v6l2-1.4 2 1.4v-6", stroke: 1.2},
	},
	"doc-index": {
		{path: "M3 2.5h10v11H3zM5 11l2-5 2 5M5.8 9.4h2.4M10.4 6.5h1m-1 2h1m-1 2h1", stroke: 1.2},
	},
	"doc-update-index": {
		{text: "A", x: 4.8, y: 10.7, size: 8, font: "bold"},
		{path: "M9 5.2a4 4 0 1 1-.9 6.4M8 4.5v3h3", stroke: 1.2},
	},
	"doc-mail-merge": {
		{path: "M2 4h12v8H2zM2.5 4.5 8 8.8l5.5-4.3M2.5 11.5l3.7-3m7.3 3-3.7-3", stroke: 1.2},
	},
	"doc-spelling": {
		{text: "Ab", x: 7.8, y: 8.3, size: 7.5, font: "bold"},
		{path: "M5.8 11.2l2 2 4.4-4", stroke: 1.2},
	},
	"doc-prev-comment": {
		{path: "M2.7 4h10.6v7.2H8.5l-3 2.1v-2.1H2.7zM8 9V5.7m-1.5 1.5L8 5.7l1.5 1.5", stroke: 1.2},
	},
	"doc-next-comment": {
		{path: "M2.7 4h10.6v7.2H8.5l-3 2.1v-2.1H2.7zM8 5.7V9m-1.5-1.5L8 9l1.5-1.5", stroke: 1.2},
	},
	"doc-show-markup": {
		{path: "M3 3h7.5M3 6h4.5M3 9h4.5M3 12h7.5M9 7.7c2-2.3 4-2.3 6 0-2 2.3-4 2.3-6 0zM12 7.7h.1", stroke: 1.2},
	},
	"doc-translation": {
		{text: "A", x: 4, y: 9.3, size: 7, font: "bold"},
		{path: "M8 4h5l-1.5-1.5M13 4l-1.5 1.5M10 8.3h4M12 8.3V7M10.5 8.5c.3 2 1.5 3.5 3.5 4.5m-.5-4.5c-.3 2-1.5 3.5-3.5 4.5", stroke: 1.2},
	},
	"doc-web-layout": {
		{path: "M2 3h12v10H2zM2 5.5h12M4 4.3h.1M4 8h8M4 10.5h5", stroke: 1.2},
	},
	"doc-table-guides": {
		{path: "M2.5 2.8h11v10.5h-11zM2.5 8h11M8 2.8v10.5", stroke: 1.15, dash: []float32{1.6, 1.5}},
	},
	"doc-actual-size": {
		{text: "1:1", x: 8, y: 10.2, size: 8, font: "bold"},
		{path: "M2 5V3h2m8 0h2v2M2 11v2h2m8 0h2v-2", stroke: 1.2},
	},
	"doc-one-page": {
		{path: "M4.5 2.8h7v10.4h-7zM2 4V2h2m8 0h2v2M2 12v2h2m8 0h2v-2", stroke: 1.2},
	},
	"doc-page-width": {
		{path: "M5 2.5h6v11H5zM1.4 8h3.1m-1.6-1.5L1.4 8l1.5 1.5M11.5 8h3.1m-1.5-1.5L14.6 8l-1.5 1.5", stroke: 1.2},
	},
	"doc-two-pages": {
		{path: "M2 3h5.2v10H2zm6.8 0H14v10H8.8zM3.7 6h1.8m-1.8 2.5h1.8m5-2.5h1.8m-1.8 2.5h1.8", stroke: 1.2},
	},
	"doc-arrange-windows": {
		{path: "M2 3h12v10H2zM2 5.5h12M8 5.5V13M4 4.3h.2", stroke: 1.2},
	},
	"doc-new-window": {
		{path: "M8.3 3H2.5v10h11V8.5M2.5 5.5H7M10 5h4m-2-2v4", stroke: 1.2},
	},
	"doc-reset-position": {
		{path: "M4.6 4.3a5.3 5.3 0 1 1-1.5 6.2M3.1 3.1v3.6h3.5M8 6.3v4m2-2H6", stroke: 1.2},
	},
	"doc-inline-image": {
		{path: "M2.4 3h11.2m-11.2 10h11.2M2.4 8h2.3m6.6 0h2.3M5.4 5.6h5.2v4.8H5.4zM6.4 9.1l1.2-1.3 1.2 1 1-.7", stroke: 1.2},
	},
	"doc-image-size": {
		{path: "M4.8 4.8h6.4v6.4H4.8zM2.2 5V2.2H5M11 2.2h2.8V5m0 6v2.8H11M5 13.8H2.2V11M6.2 9.6 8 7.8l1.8 1.8", stroke: 1.2},
	},
	"doc-table-header": {
		{path: "M2.5 3.2h11v3.3h-11z", tint: true},
		{path: "M2.5 3.2h11v9.6h-11zM2.5 6.5h11m-11 3.1h11M8 3.2v9.6", stroke: 1.2},
	},
	"doc-table-bands": {
		{path: "M2.5 3h11v2.5h-11zm0 5h11v2.5h-11z", tint: true},
		{path: "M2.5 3h11v10h-11zM2.5 5.5h11m-11 2.5h11m-11 2.5h11", stroke: 1.2},
	},
	"doc-insert-row-below": {
		{path: "M2 3.5h12v6H2zM2 6.5h12M6.5 3.5v6M8 10.8v3.5m-1.8-1.8h3.6", stroke: 1.2},
	},
	"doc-insert-column-left": {
		{path: "M6.2 3h7.6v10H6.2zM10 3v10M6.2 8h7.6M3 6v4M1 8h4", stroke: 1.2},
	},
	"doc-insert-column-right": {
		{path: "M2.2 3h7.6v10H2.2zM6 3v10M2.2 8h7.6M13 6v4m-2-2h4", stroke: 1.2},
	},
	"doc-distribute-columns": {
		{path: "M2.5 3v3m5.5-3v3m5.5-3v3M2.5 10v3m5.5-3v3m5.5-3v3M3 8h10m-8-2L3 8l2 2m6-4 2 2-2 2", stroke: 1.2},
	},
	"xls-cell": {
		{path: "M2 4h12v8H2zM6 4v8m4-8v8M2 8h12", stroke: 1.2},
	},
	"xls-chart-gallery": {
		{path: "M2.5 2.5h11v11h-11zM5 10.7V7m3 3.7V5m3 5.7V8.5", stroke: 1.2},
	},
	"xls-sparkline": {
		{path: "M2 4h12v8H2zM4 9.5l2.5-2.4 2.2 1.2L12 6", stroke: 1.2},
	},
	"xls-insert-page-break": {
		{path: "M4 6V2.5h8V6M4 10v3.5h8V10M2 8h2m1.5 0h2m1.5 0h2m1.5 0h1.5", stroke: 1.2},
	},
	"xls-define-name": {
		{path: "M2.5 4h6l5 4-5 4h-6zM5.3 7.8v.4", stroke: 1.2},
	},
	"xls-create-names": {
		{path: "M2 4h12v8H2zM2 7h12M6 7v5M10 7v5M4 5.5h.5m3.5 0h.5m3.5 0h.5", stroke: 1.2},
	},
	"xls-formula-evaluate": {
		{path: "M4 2.5h8v11H4zM6 5h4M6 8.5h.1m3.8 0h.1M6 11h.1m3.8 0h.1", stroke: 1.2},
	},
	"xls-error-check": {
		{path: "M8 2.5 14 13H2zM8 6v3m0 1.8v.2", stroke: 1.2},
	},
	"xls-filter-reapply": {
		{path: "M2 3h11L9 7M2 3l3.8 4v5l1.8-1m2.1-.4a2.2 2.2 0 1 1 1.2 2.9m-1.5-4.2V11h1.6", stroke: 1.2},
	},
	"xls-data-validity": {
		{path: "M2.5 3.5h11v9h-11zM2.5 6h11M5.5 9l1.6 1.5L10.5 8", stroke: 1.2},
	},
	"xls-record-form": {
		{path: "M3 2.5h10v11H3zM5.5 5.5h1m2 0h2m-5 2.5h1m2 0h2m-5 2.5h1m2 0h2", stroke: 1.2},
	},
	"xls-consolidate": {
		{path: "M2 3h4v3H2zm8 0h4v3h-4zM4 6v2h8V6M8 8v2m-1.5-1L8 10l1.5-1M5.5 11h5v2.7h-5z", stroke: 1.2},
	},
	"xls-dropdown-list": {
		{path: "M2.5 3h11v4h-11zM9.5 3v4M10.7 4.6l.8 1 .8-1M4 8.8h8v4.2H4zM6 10.8h4", stroke: 1.2},
	},
	"xls-subtotal": {
		{path: "M2 3.5h3m-3 3h3m-3 3h3m-3 3h3m2-9h5.5L9 8l3.5 4.5H7", stroke: 1.2},
	},
	"xls-ungroup": {
		{path: "M4.8 3H2.5v10h2.3m6.4-10h2.3v10h-2.3M6.5 5.5l3 5m0-5-3 5", stroke: 1.2},
	},
	"xls-outline-expand": {
		{path: "M2.5 2.5v11h11M5.5 3.5H13v7.5H5.5zM7.5 7.25H11M9.25 5.5V9", stroke: 1.2},
	},
	"xls-outline-collapse": {
		{path: "M2.5 2.5v11h11M5.5 3.5H13v7.5H5.5zM7.5 7.25H11", stroke: 1.2},
	},
	"xls-what-if": {
		{path: "M11.5 3.8A5.6 5.6 0 1 0 12 12m-2.5-6.1A3 3 0 1 0 10 10.2M8 8l5.5-5.5m-2.5 0h2.5V5", stroke: 1.2},
	},
	"xls-ai-analysis": {
		{path: "M2.5 3v10.5h11M5.5 11V8.5m2.8 2.5V6.5m2.8 4.5V8m1.2-5.5v4.4m-2.2-2.2h4.4", stroke: 1.2},
	},
	"xls-show-comments": {
		{path: "M2.5 3.5h8v5h-4l-2 2v-2h-2zM11.8 6h1.7v5h-2v2l-2-2H7.8", stroke: 1.2},
	},
	"xls-protect-sheet": {
		{path: "M2.5 3h11v3h-11zm0 3v7h4M6 3v6M8.5 10H14v4H8.5zM9.5 10V9a1.75 1.75 0 0 1 3.5 0v1", stroke: 1.2},
	},
	"xls-protect-workbook": {
		{path: "M2.5 3h3l1 1h7v2M2.5 3v10h4M8.5 10H14v4H8.5zM9.5 10V9a1.75 1.75 0 0 1 3.5 0v1", stroke: 1.2},
	},
	"xls-gridlines": {
		{path: "M2.5 2.5h11v11h-11zM6.2 3v1m0 1.5v1m0 1.5v1m0 1.5v1m3.6-8.5v1m0 1.5v1m0 1.5v1m0 1.5v1M3.2 8h9.6", stroke: 1.2},
	},
	"xls-unhide-sheet": {
		{path: "M3 3h10v10H3zM5 8c1.6-2.5 4.4-2.5 6 0-1.6 2.5-4.4 2.5-6 0zm3-.1v.2", stroke: 1.2},
	},
	"calendar": {
		{path: "M2.5 4h11v9H2.5z", tint: true},
		{path: "M2.5 4h11v9H2.5zM2.5 7h11M5 2.5v3m6-3v3M5 9.5h1m2 0h1m2 0h.5", stroke: 1.3},
	},
	"ppt-text-direction": {
		{path: "M3 3h7M6.5 3v9M4.5 12h4M12.5 5v7m-2-2 2 2 2-2", stroke: 1.3},
	},
	"ppt-record-screen": {
		{path: "M2 3.5h12v8H2z", tint: true},
		{path: "M2 3.5h12v8H2zM8 11.5v2m-3 0h6", stroke: 1.3},
		{path: "M9.8 7.5a1.8 1.8 0 1 1-3.6 0 1.8 1.8 0 1 1 3.6 0z"},
	},
	"ppt-auto-advance": {
		{path: "M2.5 8a5.5 5.5 0 1 0 1.6-3.9M2.5 2v3.5H6M8 5v3l2 1.5", stroke: 1.3},
	},
	"ppt-macro": {
		{path: "M5.2 4.5 2 8l3.2 3.5m5.6-7L14 8l-3.2 3.5M9.5 3l-3 10", stroke: 1.3},
	},
	"xls-valign-top": {
		{path: "M2 3h12M8 13V5m-3 3 3-3 3 3", stroke: 1.3},
	},
	"xls-valign-center": {
		{path: "M2 8h12M8 2v4M6 4l2 2 2-2m0 8-2-2-2 2m2-2v4", stroke: 1.3},
	},
	"xls-valign-bottom": {
		{path: "M2 13h12M8 3v8m-3-3 3 3 3-3", stroke: 1.3},
	},
	"xls-chart-line": {
		{path: "M3 2v11h11M4.5 10l3-4 2.5 2 4-5", stroke: 1.3},
	},
	"xls-paper-scale": {
		{path: "M2.5 2.5h11v11h-11zM5 11l6-6M8 5h3v3", stroke: 1.3},
	},
	"xls-headings": {
		{path: "M2.5 3h11v10h-11zM6 3v10M2.5 6h11", stroke: 1.3},
	},
	"xls-precedents": {
		{path: "M2 3h4v4H2zm8 6h4v4h-4zM10 11H5a1 1 0 0 1-1-1V8m-2 2 2-2 2 2", stroke: 1.3},
	},
	"xls-dependents": {
		{path: "M2 3h4v4H2zm8 6h4v4h-4zM4 7v3a1 1 0 0 0 1 1h4m-2-2 2 2-2 2", stroke: 1.3},
	},
	"xls-filter-clear": {
		{path: "M2 3h12l-4 5M2 3l4 5v5l2-1m2-2 4 4m0-4-4 4", stroke: 1.3},
	},
	"select": {
		{path: "M3 2l9 5-4 1.2L6.5 13z", tint: true},
		{path: "M3 2l9 5-4 1.2L6.5 13z", stroke: 1.3},
	},
	"hand": {
		{path: "M5 8V3.5a1 1 0 012 0V7m0-4a1 1 0 012 0v4m0-3a1 1 0 012 0v4m0-2a1 1 0 012 0v3.5A4.5 4.5 0 018.5 14 4.5 4.5 0 014 11L2.6 8.6a1 1 0 011.6-1.2L5 8.5", stroke: 1.3},
	},
	"hl": {
		{path: "M10 2l3.5 3.5-6 6H4V8z", tint: true},
		{path: "M10 2l3.5 3.5-6 6H4V8z", stroke: 1.3},
		{path: "M2 14.3h12", stroke: 2.2, color: paintColor(0xf5c400, 255)},
	},
	"ul": {
		{path: "M4.5 2.5v5a3.5 3.5 0 007 0v-5M3 14h10", stroke: 1.3},
	},
	"note": {
		{path: "M3 3h10v7.5L10.5 13H3z", tint: true},
		{path: "M3 3h10v7.5L10.5 13H3z", stroke: 1.3},
		{path: "M10.5 13v-2.5H13M5.5 6h5M5.5 8.5h3", stroke: 1.3},
	},
	"text": {
		{path: "M3 4V2.8h10V4M8 2.8V13M6 13h4", stroke: 1.3},
	},
	"pdf-add-text": {
		{path: "M2 4V2.8h8V4M6 2.8V13M4 13h4M12 8v5M9.5 10.5h5", stroke: 1.3},
	},
	"pen": {
		{path: "M2.5 13.5c2-1 3-4 5-4s1 3 3 3 2.5-2 3-3", stroke: 1.3},
	},
	"sign": {
		{path: "M2 11.5c1.5-3 2.5-6 3.5-6s-.5 5 .5 5 2-3 3-3-.5 2.5.5 2.5 1.5-1 2.5-1M2 14h12", stroke: 1.3},
	},
	"stamp": {
		{path: "M3 7H13V10H3z", tint: true},
		{path: "M6 2.5h4l-.6 4.5h2.6a1 1 0 011 1V10H3V8a1 1 0 011-1h2.6zM3 12.5h10", stroke: 1.3},
	},
	"find": {
		{path: "M11.2 7A4.2 4.2 0 1 1 2.8 7A4.2 4.2 0 1 1 11.2 7z", tint: true},
		{path: "M11.2 7A4.2 4.2 0 1 1 2.8 7A4.2 4.2 0 1 1 11.2 7z", stroke: 1.3},
		{path: "M10.2 10.2L13.5 13.5", stroke: 1.3},
	},
	"side": {
		{path: "M3.5 3H12.5A1.5 1.5 0 0 1 14 4.5V11.5A1.5 1.5 0 0 1 12.5 13H3.5A1.5 1.5 0 0 1 2 11.5V4.5A1.5 1.5 0 0 1 3.5 3z", stroke: 1.3},
		{path: "M6 3v10", stroke: 1.3},
	},
	"sideR": {
		{path: "M3.5 3H12.5A1.5 1.5 0 0 1 14 4.5V11.5A1.5 1.5 0 0 1 12.5 13H3.5A1.5 1.5 0 0 1 2 11.5V4.5A1.5 1.5 0 0 1 3.5 3z", stroke: 1.3},
		{path: "M10 3v10", stroke: 1.3},
	},
	"ai": {
		{path: "M8 1.8l1.4 3.4 3.4 1.4-3.4 1.4L8 11.4 6.6 8 3.2 6.6l3.4-1.4zM12.5 10.5l.6 1.4 1.4.6-1.4.6-.6 1.4-.6-1.4-1.4-.6 1.4-.6z"},
	},
	"merge": {
		{path: "M3 3h4v4H3zM9 9h4v4H9z", tint: true},
		{path: "M3 3h4v4H3zM9 9h4v4H9zM7 5h2.5a1.5 1.5 0 011.5 1.5V9", stroke: 1.3},
	},
	"split": {
		{path: "M4 2.5v11M12 2.5v11M6.5 6L5 8l1.5 2M9.5 6L11 8l-1.5 2", stroke: 1.3},
	},
	"zip": {
		{path: "M4 2h6l3 3v9H4z", tint: true},
		{path: "M4 2h6l3 3v9H4zM8 2v2M8 5v2M8 8v2", stroke: 1.3},
		{path: "M7.3 10H8.7A0.5 0.5 0 0 1 9.2 10.5V11.9A0.5 0.5 0 0 1 8.7 12.4H7.3A0.5 0.5 0 0 1 6.8 11.9V10.5A0.5 0.5 0 0 1 7.3 10z"},
	},
	"conv": {
		{path: "M3 5.5h9l-2.5-2.5M13 10.5H4l2.5 2.5", stroke: 1.3},
	},
	"ocr": {
		{path: "M2.5 5V2.5H5M11 2.5h2.5V5M13.5 11v2.5H11M5 13.5H2.5V11M5.5 6h5M5.5 8h5M5.5 10h3", stroke: 1.3},
	},
	"lock": {
		{path: "M4.8 7H11.2A1.3 1.3 0 0 1 12.5 8.3V12.2A1.3 1.3 0 0 1 11.2 13.5H4.8A1.3 1.3 0 0 1 3.5 12.2V8.3A1.3 1.3 0 0 1 4.8 7z", tint: true},
		{path: "M4.8 7H11.2A1.3 1.3 0 0 1 12.5 8.3V12.2A1.3 1.3 0 0 1 11.2 13.5H4.8A1.3 1.3 0 0 1 3.5 12.2V8.3A1.3 1.3 0 0 1 4.8 7z", stroke: 1.3},
		{path: "M5.5 7V5a2.5 2.5 0 015 0v2", stroke: 1.3},
	},
	"water": {
		{path: "M8 2s4 4.3 4 7.2A4 4 0 018 13a4 4 0 01-4-3.8C4 6.3 8 2 8 2z", tint: true},
		{path: "M8 2s4 4.3 4 7.2A4 4 0 018 13a4 4 0 01-4-3.8C4 6.3 8 2 8 2z", stroke: 1.3},
	},
	"play": {
		{path: "M5 3.5v9l7-4.5z"},
		{path: "M5 3.5v9l7-4.5z", stroke: 1.3},
	},
	"video": {
		{path: "M3 4.5h7a1 1 0 011 1v5a1 1 0 01-1 1H3a1 1 0 01-1-1v-5a1 1 0 011-1zM11 7l3-2v6l-3-2", stroke: 1.3},
	},
	"bold": {
		{path: "M4.5 2.5H9a2.75 2.75 0 010 5.5H4.5zM4.5 8h5a2.75 2.75 0 010 5.5h-5z", stroke: 1.6},
	},
	"italic": {
		{path: "M7 2.5h5M4 13.5h5M9.5 2.5l-3 11", stroke: 1.3},
	},
	"strike": {
		{path: "M2.5 8h11M11 4.5C10.5 3 9.3 2.5 8 2.5c-2 0-3 1-3 2.3M5 11.3c.5 1.5 1.7 2.2 3 2.2 2 0 3.2-1 3.2-2.4", stroke: 1.3},
	},
	"sup": {
		{path: "M2.5 6.5l5 6.5M7.5 6.5l-5 6.5M10 3.6c.3-.9 2.6-1 2.6.4 0 1-2.6 1.6-2.6 2.8h2.9", stroke: 1.3},
	},
	"sub": {
		{path: "M2.5 3.5l5 6.5M7.5 3.5l-5 6.5M10 10.6c.3-.9 2.6-1 2.6.4 0 1-2.6 1.6-2.6 2.8h2.9", stroke: 1.3},
	},
	"grow": {
		{path: "M2 13L5.5 4l3.5 9M3.3 10h4.4", stroke: 1.3},
		{path: "M10.8 6.8L12.8 4.4l2 2.4", stroke: 1.3},
	},
	"shrink": {
		{path: "M2 13L5.5 4l3.5 9M3.3 10h4.4", stroke: 1.3},
		{path: "M10.8 4.4l2 2.4 2-2.4", stroke: 1.3},
	},
	"clear": {
		{path: "M2 13L5.5 4l3.5 9M3.3 10h4.4", stroke: 1.3},
		{path: "M10.5 9.5l3.5 3.5M14 9.5L10.5 13", stroke: 1.3},
	},
	"cur": {
		{path: "M4.5 2.8L8 7.5l3.5-4.7M8 7.5v6M5 8.5h6M5 11h6", stroke: 1.3},
	},
	"thou": {
		{text: "000", x: 8, y: 11.6, size: 6.6, font: "bold"},
	},
	"decup": {
		{path: "M3.4 12A0.8 0.8 0 1 1 1.8 12A0.8 0.8 0 1 1 3.4 12z"},
		{path: "M6 9H6A1.5 1.5 0 0 1 7.5 10.5V12.5A1.5 1.5 0 0 1 6 14H6A1.5 1.5 0 0 1 4.5 12.5V10.5A1.5 1.5 0 0 1 6 9z", stroke: 1.3},
		{path: "M11 9H11A1.5 1.5 0 0 1 12.5 10.5V12.5A1.5 1.5 0 0 1 11 14H11A1.5 1.5 0 0 1 9.5 12.5V10.5A1.5 1.5 0 0 1 11 9z", stroke: 1.3},
		{path: "M12 5H5.5M7.3 3.2L5.5 5l1.8 1.8", stroke: 1.3},
	},
	"decdn": {
		{path: "M3.4 12A0.8 0.8 0 1 1 1.8 12A0.8 0.8 0 1 1 3.4 12z"},
		{path: "M6 9H6A1.5 1.5 0 0 1 7.5 10.5V12.5A1.5 1.5 0 0 1 6 14H6A1.5 1.5 0 0 1 4.5 12.5V10.5A1.5 1.5 0 0 1 6 9z", stroke: 1.3},
		{path: "M5.5 5H12M10.2 3.2L12 5l-1.8 1.8", stroke: 1.3},
	},
	"count": {
		{text: "123", x: 8, y: 11.6, size: 6.5, font: "bold"},
	},
	"symbol": {
		{text: "Ω", x: 8, y: 11.6, size: 10, font: "bold"},
	},
	"eq": {
		{text: "π", x: 8, y: 11.6, size: 10, font: "bold"},
	},
	"first": {
		{path: "M4 4v8M11.5 4L7.5 8l4 4", stroke: 1.3},
	},
	"last": {
		{path: "M12 4v8M4.5 4l4 4-4 4", stroke: 1.3},
	},
	"prev": {
		{path: "M10 4L6 8l4 4", stroke: 1.3},
	},
	"next": {
		{path: "M6 4l4 4-4 4", stroke: 1.3},
	},
	"fx": {
		{text: "fx", x: 8, y: 12, size: 10, font: "italic"},
	},
	"fcolor": {
		{path: "M4.5 10.5L8 2.5l3.5 8M5.6 8h4.8", stroke: 1.3},
		{path: "M2.9 12.3H13.1A0.4 0.4 0 0 1 13.5 12.7V14.1A0.4 0.4 0 0 1 13.1 14.5H2.9A0.4 0.4 0 0 1 2.5 14.1V12.7A0.4 0.4 0 0 1 2.9 12.3z", useLastColor: true, color: paintColor(0xe5484d, 255)},
	},
	"hilite": {
		{path: "M9.5 2l3.5 3.5-5 5H4.5V7z", stroke: 1.3},
		{path: "M2.9 12.3H13.1A0.4 0.4 0 0 1 13.5 12.7V14.1A0.4 0.4 0 0 1 13.1 14.5H2.9A0.4 0.4 0 0 1 2.5 14.1V12.7A0.4 0.4 0 0 1 2.9 12.3z", useLastColor: true, color: paintColor(0xf5c400, 255)},
	},
	"fill": {
		{path: "M3 8.5l5-5 4 4-5 5z", stroke: 1.3},
		{path: "M13 9.5s1.2 1.4 1.2 2.2a1.2 1.2 0 01-2.4 0c0-.8 1.2-2.2 1.2-2.2z"},
		{path: "M13 9.5s1.2 1.4 1.2 2.2a1.2 1.2 0 01-2.4 0c0-.8 1.2-2.2 1.2-2.2z", stroke: 1.3},
		{path: "M2.4 13.3H10.6A0.4 0.4 0 0 1 11 13.7V14.5A0.4 0.4 0 0 1 10.6 14.9H2.4A0.4 0.4 0 0 1 2 14.5V13.7A0.4 0.4 0 0 1 2.4 13.3z", useLastColor: true, color: paintColor(0xf5c400, 255)},
	},
	"al": {
		{path: "M2.5 4h11M2.5 8h7M2.5 12h9", stroke: 1.3},
	},
	"alc": {
		{path: "M2.5 4h11M4.5 8h7M3.5 12h9", stroke: 1.3},
	},
	"ar": {
		{path: "M2.5 4h11M6.5 8h7M4.5 12h9", stroke: 1.3},
	},
	"aj": {
		{path: "M2.5 4h11M2.5 8h11M2.5 12h11", stroke: 1.3},
	},
	"list": {
		{path: "M4.4 4.5A0.9 0.9 0 1 1 2.6 4.5A0.9 0.9 0 1 1 4.4 4.5z"},
		{path: "M4.4 8A0.9 0.9 0 1 1 2.6 8A0.9 0.9 0 1 1 4.4 8z"},
		{path: "M4.4 11.5A0.9 0.9 0 1 1 2.6 11.5A0.9 0.9 0 1 1 4.4 11.5z"},
		{path: "M6.5 4.5h7M6.5 8h7M6.5 11.5h7", stroke: 1.3},
	},
	"olist": {
		{path: "M6.5 4.5h7M6.5 8h7M6.5 11.5h7M2.8 3.2l1-.5v3M2.4 8.6c.3-.6 1.7-.7 1.7.3 0 .7-1.7 1.3-1.7 2.1h1.9", stroke: 1.3},
	},
	"indent": {
		{path: "M2.5 3.5h11M7 6.5h6.5M7 9.5h6.5M2.5 12.5h11M2.5 6l2 2-2 2", stroke: 1.3},
	},
	"outdent": {
		{path: "M2.5 3.5h11M7 6.5h6.5M7 9.5h6.5M2.5 12.5h11M4.5 6l-2 2 2 2", stroke: 1.3},
	},
	"spacing": {
		{path: "M7 4h6.5M7 8h6.5M7 12h6.5M3.5 3v10M2 4.5l1.5-1.5L5 4.5M2 11.5L3.5 13 5 11.5", stroke: 1.3},
	},
	"border": {
		{path: "M3 2.5H13A0.5 0.5 0 0 1 13.5 3V13A0.5 0.5 0 0 1 13 13.5H3A0.5 0.5 0 0 1 2.5 13V3A0.5 0.5 0 0 1 3 2.5z", stroke: 1.3},
		{path: "M2.5 8h11M8 2.5v11", stroke: 1.3, dash: []float32{2.1, 2.1}},
	},
	"mergec": {
		{path: "M3 3.5H13A1 1 0 0 1 14 4.5V11.5A1 1 0 0 1 13 12.5H3A1 1 0 0 1 2 11.5V4.5A1 1 0 0 1 3 3.5z", tint: true},
		{path: "M3 3.5H13A1 1 0 0 1 14 4.5V11.5A1 1 0 0 1 13 12.5H3A1 1 0 0 1 2 11.5V4.5A1 1 0 0 1 3 3.5z", stroke: 1.3},
		{path: "M5 8h6M6.5 6.5L5 8l1.5 1.5M9.5 6.5L11 8l-1.5 1.5", stroke: 1.3},
	},
	"wrap": {
		{path: "M2.5 4h11M2.5 8h9a2 2 0 010 4H8M9.5 10.5L8 12l1.5 1.5M2.5 12h3", stroke: 1.3},
	},
	"pct": {
		{path: "M6.1 4.5A1.6 1.6 0 1 1 2.9 4.5A1.6 1.6 0 1 1 6.1 4.5z", stroke: 1.3},
		{path: "M13.1 11.5A1.6 1.6 0 1 1 9.9 11.5A1.6 1.6 0 1 1 13.1 11.5z", stroke: 1.3},
		{path: "M12 3.5L4 12.5", stroke: 1.3},
	},
	"cond": {
		{path: "M3.5 2.5H12.5A1 1 0 0 1 13.5 3.5V12.5A1 1 0 0 1 12.5 13.5H3.5A1 1 0 0 1 2.5 12.5V3.5A1 1 0 0 1 3.5 2.5z", stroke: 1.3},
		{path: "M4 3.8H12V5.4H4z", color: paintColor(0x1f9d55, 255)},
		{path: "M4 7.2H10V8.8H4z", color: paintColor(0x1f9d55, 255)},
		{path: "M4 10.6H7.5V12.2H4z", color: paintColor(0x1f9d55, 255)},
	},
	"tstyle": {
		{path: "M2.5 2.5H13.5V6H2.5z", color: paintColor(0x5d87ff, 140)},
		{path: "M3.5 2.5H12.5A1 1 0 0 1 13.5 3.5V12.5A1 1 0 0 1 12.5 13.5H3.5A1 1 0 0 1 2.5 12.5V3.5A1 1 0 0 1 3.5 2.5z", stroke: 1.3},
		{path: "M2.5 6h11M2.5 9.5h11M6.5 6v7.5", stroke: 1.3},
	},
	"insrow": {
		{path: "M2.5 4h11M2.5 12h11M8 6v4M6 8h4", stroke: 1.3},
	},
	"delrow": {
		{path: "M2.5 4h11M2.5 12h11M6 8h4", stroke: 1.3},
	},
	"sort": {
		{path: "M4.5 3v10M2.5 11l2 2 2-2M9 4h4.5M9 8h3.5M9 12h2", stroke: 1.3},
	},
	"filter": {
		{path: "M2.5 3h11l-4.2 5v4.5l-2.6 1.3V8z", tint: true},
		{path: "M2.5 3h11l-4.2 5v4.5l-2.6 1.3V8z", stroke: 1.3},
	},
	"sum": {
		{path: "M12 3H4l4.5 5L4 13h8", stroke: 1.3},
	},
	"freeze": {
		{path: "M2.5 2.5H6V6H2.5z", tint: true},
		{path: "M3.5 2.5H12.5A1 1 0 0 1 13.5 3.5V12.5A1 1 0 0 1 12.5 13.5H3.5A1 1 0 0 1 2.5 12.5V3.5A1 1 0 0 1 3.5 2.5z", stroke: 1.3},
		{path: "M2.5 6h11M6 2.5v11", stroke: 1.8},
	},
	"chart": {
		{path: "M3 13V8M6.5 13V4M10 13V9.5M13.5 13V6", stroke: 1.8},
	},
	"pie": {
		{path: "M7.5 3A5 5 0 1013 8.5H7.5z", stroke: 1.3},
		{path: "M9.5 1.5A4.5 4.5 0 0114.5 6.5H9.5z", stroke: 1.3},
	},
	"pivot": {
		{path: "M2.5 2.5H13.5V6H2.5z", tint: true},
		{path: "M3.5 2.5H12.5A1 1 0 0 1 13.5 3.5V12.5A1 1 0 0 1 12.5 13.5H3.5A1 1 0 0 1 2.5 12.5V3.5A1 1 0 0 1 3.5 2.5z", stroke: 1.3},
		{path: "M2.5 6h11M6 2.5v11M8.5 9h3M10 7.5l1.5 1.5L10 10.5", stroke: 1.3},
	},
	"table": {
		{path: "M2.5 3H13.5V6.5H2.5z", tint: true},
		{path: "M3.5 3H12.5A1 1 0 0 1 13.5 4V12A1 1 0 0 1 12.5 13H3.5A1 1 0 0 1 2.5 12V4A1 1 0 0 1 3.5 3z", stroke: 1.3},
		{path: "M2.5 6.5h11M2.5 10h11M6.2 3v10M9.8 3v10", stroke: 1.3},
	},
	"image": {
		{path: "M3.5 3H12.5A1 1 0 0 1 13.5 4V12A1 1 0 0 1 12.5 13H3.5A1 1 0 0 1 2.5 12V4A1 1 0 0 1 3.5 3z", tint: true},
		{path: "M3.5 3H12.5A1 1 0 0 1 13.5 4V12A1 1 0 0 1 12.5 13H3.5A1 1 0 0 1 2.5 12V4A1 1 0 0 1 3.5 3z", stroke: 1.3},
		{path: "M7.2 6.5A1.2 1.2 0 1 1 4.8 6.5A1.2 1.2 0 1 1 7.2 6.5z", stroke: 1.3},
		{path: "M2.5 11.5l3.5-3 3 2.5 1.8-1.5 2.7 2.3", stroke: 1.3},
	},
	"shape": {
		{path: "M8.5 6A3 3 0 1 1 2.5 6A3 3 0 1 1 8.5 6z", tint: true},
		{path: "M7.5 7.5H13.5V13.5H7.5z", tint: true},
		{path: "M8.5 6A3 3 0 1 1 2.5 6A3 3 0 1 1 8.5 6z", stroke: 1.3},
		{path: "M8 7.5H13A0.5 0.5 0 0 1 13.5 8V13A0.5 0.5 0 0 1 13 13.5H8A0.5 0.5 0 0 1 7.5 13V8A0.5 0.5 0 0 1 8 7.5z", stroke: 1.3},
	},
	"textbox": {
		{path: "M3.5 3H12.5A1 1 0 0 1 13.5 4V12A1 1 0 0 1 12.5 13H3.5A1 1 0 0 1 2.5 12V4A1 1 0 0 1 3.5 3z", tint: true},
		{path: "M3.5 3H12.5A1 1 0 0 1 13.5 4V12A1 1 0 0 1 12.5 13H3.5A1 1 0 0 1 2.5 12V4A1 1 0 0 1 3.5 3z", stroke: 1.3, dash: []float32{3, 2.25}},
		{path: "M5.5 6h5M8 6v4.5", stroke: 1.3},
	},
	"link": {
		{path: "M7 9a2.5 2.5 0 003.5 0l2-2a2.5 2.5 0 00-3.5-3.5L8 4.5M9 7a2.5 2.5 0 00-3.5 0l-2 2A2.5 2.5 0 007 12.5l1-1", stroke: 1.3},
	},
	"header": {
		{path: "M3 2H13V6H3z", tint: true},
		{path: "M4 2H12A1 1 0 0 1 13 3V13A1 1 0 0 1 12 14H4A1 1 0 0 1 3 13V3A1 1 0 0 1 4 2z", stroke: 1.3},
		{path: "M5 4.5h6", stroke: 2},
		{path: "M5 8h6M5 10.5h4", stroke: 1.3},
	},
	"pagenum": {
		{path: "M4 2H12A1 1 0 0 1 13 3V13A1 1 0 0 1 12 14H4A1 1 0 0 1 3 13V3A1 1 0 0 1 4 2z", tint: true},
		{path: "M4 2H12A1 1 0 0 1 13 3V13A1 1 0 0 1 12 14H4A1 1 0 0 1 3 13V3A1 1 0 0 1 4 2z", stroke: 1.3},
		{path: "M5 5h6M5 7.5h6", stroke: 1.3},
		{text: "1", x: 8, y: 12.6, size: 4.6, font: ""},
	},
	"margin": {
		{path: "M5 4H11V12H5z", tint: true},
		{path: "M4 2H12A1 1 0 0 1 13 3V13A1 1 0 0 1 12 14H4A1 1 0 0 1 3 13V3A1 1 0 0 1 4 2z", stroke: 1.3},
		{path: "M5 4H11V12H5z", stroke: 1.3, dash: []float32{2.25, 1.5}},
	},
	"orient": {
		{path: "M3 5H10A1 1 0 0 1 11 6V11A1 1 0 0 1 10 12H3A1 1 0 0 1 2 11V6A1 1 0 0 1 3 5z", tint: true},
		{path: "M3 5H10A1 1 0 0 1 11 6V11A1 1 0 0 1 10 12H3A1 1 0 0 1 2 11V6A1 1 0 0 1 3 5z", stroke: 1.3},
		{path: "M7 2H12A1 1 0 0 1 13 3V10A1 1 0 0 1 12 11H7A1 1 0 0 1 6 10V3A1 1 0 0 1 7 2z", stroke: 1.3, dash: []float32{2.25, 1.5}},
	},
	"paper": {
		{path: "M5 2H11A1 1 0 0 1 12 3V13A1 1 0 0 1 11 14H5A1 1 0 0 1 4 13V3A1 1 0 0 1 5 2z", tint: true},
		{path: "M5 2H11A1 1 0 0 1 12 3V13A1 1 0 0 1 11 14H5A1 1 0 0 1 4 13V3A1 1 0 0 1 5 2z", stroke: 1.3},
		{path: "M2 4v8M14 4v8", stroke: 1.3},
	},
	"cols": {
		{path: "M2.5 3.5h4.5M2.5 6.5h4.5M2.5 9.5h4.5M2.5 12.5h4.5M9 3.5h4.5M9 6.5h4.5M9 9.5h4.5M9 12.5h4.5", stroke: 1.3},
	},
	"toc": {
		{path: "M3 2.5H13A1 1 0 0 1 14 3.5V12.5A1 1 0 0 1 13 13.5H3A1 1 0 0 1 2 12.5V3.5A1 1 0 0 1 3 2.5z", tint: true},
		{path: "M2.5 3.5h8M4.5 6.5h7M4.5 9.5h7M2.5 12.5h8", stroke: 1.3},
		{path: "M13 3.5h.5M13 6.5h.5M13 9.5h.5M13 12.5h.5", stroke: 1.8},
	},
	"foot": {
		{path: "M2.5 3.5h11M2.5 6.5h11M2.5 9.5h6M2.5 12.5h4", stroke: 1.3},
		{text: "1", x: 12, y: 13.5, size: 5, font: ""},
	},
	"track": {
		{path: "M3 13l1-3.5L11 2.5l2.5 2.5L6.5 12z", tint: true},
		{path: "M3 13l1-3.5L11 2.5l2.5 2.5L6.5 12zM9.5 4l2.5 2.5", stroke: 1.3},
	},
	"check": {
		{path: "M3 8.5l3 3 7-7", stroke: 1.3},
	},
	"x": {
		{path: "M4.5 4.5l7 7M11.5 4.5l-7 7", stroke: 1.3},
	},
	"compare": {
		{path: "M10 3H13A1 1 0 0 1 14 4V12A1 1 0 0 1 13 13H10A1 1 0 0 1 9 12V4A1 1 0 0 1 10 3z", tint: true},
		{path: "M3 3H6A1 1 0 0 1 7 4V12A1 1 0 0 1 6 13H3A1 1 0 0 1 2 12V4A1 1 0 0 1 3 3z", stroke: 1.3},
		{path: "M10 3H13A1 1 0 0 1 14 4V12A1 1 0 0 1 13 13H10A1 1 0 0 1 9 12V4A1 1 0 0 1 10 3z", stroke: 1.3},
		{path: "M3.5 6h2M3.5 8.5h2M10.5 6h2M10.5 8.5h2", stroke: 1.3},
	},
	"comment": {
		{path: "M2.5 3.5h11v7h-6l-3 2.5v-2.5h-2z", tint: true},
		{path: "M2.5 3.5h11v7h-6l-3 2.5v-2.5h-2z", stroke: 1.3},
	},
	"newslide": {
		{path: "M2.5 3H10.5A1 1 0 0 1 11.5 4V9.5A1 1 0 0 1 10.5 10.5H2.5A1 1 0 0 1 1.5 9.5V4A1 1 0 0 1 2.5 3z", tint: true},
		{path: "M2.5 3H10.5A1 1 0 0 1 11.5 4V9.5A1 1 0 0 1 10.5 10.5H2.5A1 1 0 0 1 1.5 9.5V4A1 1 0 0 1 2.5 3z", stroke: 1.3},
		{path: "M12.5 9.5v5M10 12h5", stroke: 1.3},
	},
	"layout": {
		{path: "M2 3H14V6H2z", tint: true},
		{path: "M3 3H13A1 1 0 0 1 14 4V12A1 1 0 0 1 13 13H3A1 1 0 0 1 2 12V4A1 1 0 0 1 3 3z", stroke: 1.3},
		{path: "M2 6h12M7 6v7", stroke: 1.3},
	},
	"trans": {
		{path: "M3 4H8A1 1 0 0 1 9 5V11A1 1 0 0 1 8 12H3A1 1 0 0 1 2 11V5A1 1 0 0 1 3 4z", stroke: 1.3},
		{path: "M8 4H13A1 1 0 0 1 14 5V11A1 1 0 0 1 13 12H8A1 1 0 0 1 7 11V5A1 1 0 0 1 8 4z"},
	},
	"anim": {
		{path: "M3.5 12c2-6 4-8 9.5-9M10 2.5l3 .5-.5 3", stroke: 1.3},
		{path: "M5 12A1.5 1.5 0 1 1 2 12A1.5 1.5 0 1 1 5 12z", stroke: 1.3},
	},
	"speaker": {
		{path: "M3 3H13A1 1 0 0 1 14 4V10A1 1 0 0 1 13 11H3A1 1 0 0 1 2 10V4A1 1 0 0 1 3 3z", tint: true},
		{path: "M3 3H13A1 1 0 0 1 14 4V10A1 1 0 0 1 13 11H3A1 1 0 0 1 2 10V4A1 1 0 0 1 3 3z", stroke: 1.3},
		{path: "M6 14h4M8 11v3", stroke: 1.3},
	},
	"timer": {
		{path: "M13 9A5 5 0 1 1 3 9A5 5 0 1 1 13 9z", tint: true},
		{path: "M13 9A5 5 0 1 1 3 9A5 5 0 1 1 13 9z", stroke: 1.3},
		{path: "M8 6.5V9l1.8 1.2M6.5 2h3", stroke: 1.3},
	},
	"save": {
		{path: "M3 3h8l2 2v8H3z", stroke: 1.3},
		{path: "M5.5 3v3h5V3M5.5 13V9.5h5V13", stroke: 1.3},
	},
	"undo": {
		{path: "M5.5 4L2.5 7l3 3M2.5 7H10a3.5 3.5 0 010 7H8", stroke: 1.3},
	},
	"redo": {
		{path: "M10.5 4l3 3-3 3M13.5 7H6a3.5 3.5 0 000 7h2", stroke: 1.3},
	},
	"print": {
		{path: "M4.5 6V2.5h7V6M4.5 11.5H3a1 1 0 01-1-1V7a1 1 0 011-1h10a1 1 0 011 1v3.5a1 1 0 01-1 1h-1.5", stroke: 1.3},
		{path: "M4.5 9.5H11.5V14H4.5z", stroke: 1.3},
	},
	"rotate": {
		{path: "M12.5 8A4.5 4.5 0 114 5.5M4 2v3.5h3.5", stroke: 1.3},
	},
	"crop": {
		{path: "M4.5 4.5H11.5V11.5H4.5z", tint: true},
		{path: "M4.5 1.5v10h10M1.5 4.5h10v10", stroke: 1.3},
	},
	"pdf-correction-fluid": {
		{path: "M2.4 8.9l6.4-6.4a1.3 1.3 0 0 1 1.8 0l3 3a1.3 1.3 0 0 1 0 1.8L7.4 13.5H5l-2.6-2.8a1.3 1.3 0 0 1 0-1.8z", tint: true},
		{path: "M2.4 8.9l6.4-6.4a1.3 1.3 0 0 1 1.8 0l3 3a1.3 1.3 0 0 1 0 1.8L7.4 13.5H5l-2.6-2.8a1.3 1.3 0 0 1 0-1.8zM5.4 5.9l4.7 4.9M7.4 13.5h6.8", stroke: 1.3},
	},
	"extract": {
		{path: "M3.5 2H8.5A1 1 0 0 1 9.5 3V10A1 1 0 0 1 8.5 11H3.5A1 1 0 0 1 2.5 10V3A1 1 0 0 1 3.5 2z", tint: true},
		{path: "M3.5 2H8.5A1 1 0 0 1 9.5 3V10A1 1 0 0 1 8.5 11H3.5A1 1 0 0 1 2.5 10V3A1 1 0 0 1 3.5 2z", stroke: 1.3},
		{path: "M8 14h5.5V8.5M9.5 12.5l4-4", stroke: 1.3},
	},
	"inspage": {
		{path: "M4.5 2H11.5A1 1 0 0 1 12.5 3V13A1 1 0 0 1 11.5 14H4.5A1 1 0 0 1 3.5 13V3A1 1 0 0 1 4.5 2z", tint: true},
		{path: "M4.5 2H11.5A1 1 0 0 1 12.5 3V13A1 1 0 0 1 11.5 14H4.5A1 1 0 0 1 3.5 13V3A1 1 0 0 1 4.5 2z", stroke: 1.3},
		{path: "M8 6v4M6 8h4", stroke: 1.3},
	},
	"delpage": {
		{path: "M4.5 2H11.5A1 1 0 0 1 12.5 3V13A1 1 0 0 1 11.5 14H4.5A1 1 0 0 1 3.5 13V3A1 1 0 0 1 4.5 2z", tint: true},
		{path: "M4.5 2H11.5A1 1 0 0 1 12.5 3V13A1 1 0 0 1 11.5 14H4.5A1 1 0 0 1 3.5 13V3A1 1 0 0 1 4.5 2z", stroke: 1.3},
		{path: "M6 8h4", stroke: 1.3},
	},
	"trash": {
		{path: "M4.5 4.5l.7 9h5.6l.7-9z", tint: true},
		{path: "M3 4.5h10M6 4.5V3h4v1.5M4.5 4.5l.7 9h5.6l.7-9", stroke: 1.3},
	},
	"eye": {
		{path: "M10 8A2 2 0 1 1 6 8A2 2 0 1 1 10 8z", tint: true},
		{path: "M1.5 8s2.5-4.5 6.5-4.5S14.5 8 14.5 8 12 12.5 8 12.5 1.5 8 1.5 8z", stroke: 1.3},
		{path: "M10 8A2 2 0 1 1 6 8A2 2 0 1 1 10 8z", stroke: 1.3},
	},
	"grid": {
		{path: "M2.5 2.5H13.5V6.2H2.5z", tint: true},
		{path: "M3.5 2.5H12.5A1 1 0 0 1 13.5 3.5V12.5A1 1 0 0 1 12.5 13.5H3.5A1 1 0 0 1 2.5 12.5V3.5A1 1 0 0 1 3.5 2.5z", stroke: 1.3},
		{path: "M2.5 6.2h11M2.5 9.8h11M6.2 2.5v11M9.8 2.5v11", stroke: 1.3},
	},
	"read": {
		{path: "M8 4c-1.5-1-3.5-1.5-5.5-1.5v9.5c2 0 4 .5 5.5 1.5z", tint: true},
		{path: "M8 4c-1.5-1-3.5-1.5-5.5-1.5v9.5c2 0 4 .5 5.5 1.5 1.5-1 3.5-1.5 5.5-1.5V2.5C11.5 2.5 9.5 3 8 4zM8 4v9.5", stroke: 1.3},
	},
	"page1": {
		{path: "M5 2H11A1 1 0 0 1 12 3V13A1 1 0 0 1 11 14H5A1 1 0 0 1 4 13V3A1 1 0 0 1 5 2z", tint: true},
		{path: "M5 2H11A1 1 0 0 1 12 3V13A1 1 0 0 1 11 14H5A1 1 0 0 1 4 13V3A1 1 0 0 1 5 2z", stroke: 1.3},
		{path: "M6 5h4M6 7.5h4M6 10h2.5", stroke: 1.3},
	},
	"fit": {
		{path: "M2.5 5.5v-3h3M10.5 2.5h3v3M13.5 10.5v3h-3M5.5 13.5h-3v-3", stroke: 1.3},
	},
	"paste": {
		{path: "M8.8 7H12.7A0.8 0.8 0 0 1 13.5 7.8V13.2A0.8 0.8 0 0 1 12.7 14H8.8A0.8 0.8 0 0 1 8 13.2V7.8A0.8 0.8 0 0 1 8.8 7z", tint: true},
		{path: "M5.5 3H4a1 1 0 00-1 1v9a1 1 0 001 1h3M10.5 3H12a1 1 0 011 1v2", stroke: 1.3},
		{path: "M6.5 2H9.5A0.5 0.5 0 0 1 10 2.5V3.7A0.5 0.5 0 0 1 9.5 4.2H6.5A0.5 0.5 0 0 1 6 3.7V2.5A0.5 0.5 0 0 1 6.5 2z", stroke: 1.3},
		{path: "M8.8 7H12.7A0.8 0.8 0 0 1 13.5 7.8V13.2A0.8 0.8 0 0 1 12.7 14H8.8A0.8 0.8 0 0 1 8 13.2V7.8A0.8 0.8 0 0 1 8.8 7z", stroke: 1.3},
	},
	"cut": {
		{path: "M6.3 11.5A1.8 1.8 0 1 1 2.7 11.5A1.8 1.8 0 1 1 6.3 11.5z", stroke: 1.3},
		{path: "M13.3 11.5A1.8 1.8 0 1 1 9.7 11.5A1.8 1.8 0 1 1 13.3 11.5z", stroke: 1.3},
		{path: "M5.8 10.2L11 2.5M10.2 10.2L5 2.5", stroke: 1.3},
	},
	"copy": {
		{path: "M6.8 5.5H12.2A1.3 1.3 0 0 1 13.5 6.8V12.2A1.3 1.3 0 0 1 12.2 13.5H6.8A1.3 1.3 0 0 1 5.5 12.2V6.8A1.3 1.3 0 0 1 6.8 5.5z", tint: true},
		{path: "M6.8 5.5H12.2A1.3 1.3 0 0 1 13.5 6.8V12.2A1.3 1.3 0 0 1 12.2 13.5H6.8A1.3 1.3 0 0 1 5.5 12.2V6.8A1.3 1.3 0 0 1 6.8 5.5z", stroke: 1.3},
		{path: "M10.5 5.5V3.8A1.3 1.3 0 009.2 2.5H3.8a1.3 1.3 0 00-1.3 1.3v5.4a1.3 1.3 0 001.3 1.3h1.7", stroke: 1.3},
	},
	"brush": {
		{path: "M3.3 2.5H10.7A0.8 0.8 0 0 1 11.5 3.3V5.2A0.8 0.8 0 0 1 10.7 6H3.3A0.8 0.8 0 0 1 2.5 5.2V3.3A0.8 0.8 0 0 1 3.3 2.5z", tint: true},
		{path: "M3.3 2.5H10.7A0.8 0.8 0 0 1 11.5 3.3V5.2A0.8 0.8 0 0 1 10.7 6H3.3A0.8 0.8 0 0 1 2.5 5.2V3.3A0.8 0.8 0 0 1 3.3 2.5z", stroke: 1.3},
		{path: "M11.5 4.2h1.8v3.6H8v2", stroke: 1.3},
		{path: "M7.5 9.8H8.5A0.5 0.5 0 0 1 9 10.3V13.5A0.5 0.5 0 0 1 8.5 14H7.5A0.5 0.5 0 0 1 7 13.5V10.3A0.5 0.5 0 0 1 7.5 9.8z", stroke: 1.3},
	},
	"filld": {
		{path: "M8 2.5v8M5 7.5l3 3 3-3M3 13.5h10", stroke: 1.3},
	},
	"dup": {
		{path: "M7.5 6.5H12.5A1 1 0 0 1 13.5 7.5V12.5A1 1 0 0 1 12.5 13.5H7.5A1 1 0 0 1 6.5 12.5V7.5A1 1 0 0 1 7.5 6.5z", tint: true},
		{path: "M3.5 2.5H8.5A1 1 0 0 1 9.5 3.5V8.5A1 1 0 0 1 8.5 9.5H3.5A1 1 0 0 1 2.5 8.5V3.5A1 1 0 0 1 3.5 2.5z", stroke: 1.3},
		{path: "M7.5 6.5H12.5A1 1 0 0 1 13.5 7.5V12.5A1 1 0 0 1 12.5 13.5H7.5A1 1 0 0 1 6.5 12.5V7.5A1 1 0 0 1 7.5 6.5z", stroke: 1.3},
	},
	"valid": {
		{path: "M8 2l5 2v4c0 3-2.2 5-5 6-2.8-1-5-3-5-6V4z", tint: true},
		{path: "M8 2l5 2v4c0 3-2.2 5-5 6-2.8-1-5-3-5-6V4z", stroke: 1.3},
		{path: "M5.8 8.2l1.6 1.6 3-3", stroke: 1.3},
	},
	"group": {
		{path: "M5 2.5H3.5v11H5M11 2.5h1.5v11H11M7 5.5h2M7 8h2M7 10.5h2", stroke: 1.3},
	},
	"up": {
		{path: "M8 12.5V3.5M4.5 7L8 3.5 11.5 7", stroke: 1.3},
	},
	"down": {
		{path: "M8 3.5v9M4.5 9L8 12.5 11.5 9", stroke: 1.3},
	},
	"moon": {
		{path: "M13 9.5A5.5 5.5 0 016.5 3 5.5 5.5 0 1013 9.5z", stroke: 1.3},
	},
	"gear": {
		{path: "M10.2 8A2.2 2.2 0 1 1 5.8 8A2.2 2.2 0 1 1 10.2 8z", stroke: 1.3},
		{path: "M8 1.8v1.8M8 12.4v1.8M1.8 8h1.8M12.4 8h1.8M3.6 3.6l1.3 1.3M11.1 11.1l1.3 1.3M3.6 12.4l1.3-1.3M11.1 4.9l1.3-1.3", stroke: 1.3},
	},
	"clock": {
		{path: "M13.5 8A5.5 5.5 0 1 1 2.5 8A5.5 5.5 0 1 1 13.5 8z", stroke: 1.3},
		{path: "M8 5v3.2l2 1.3", stroke: 1.3},
	},
	"star": {
		{path: "M8 2l1.8 3.8 4.2.5-3.1 2.9.8 4.1L8 11.3 4.3 13.3l.8-4.1L2 6.3l4.2-.5z", stroke: 1.3},
	},
	"starf": {
		{path: "M8 2l1.8 3.8 4.2.5-3.1 2.9.8 4.1L8 11.3 4.3 13.3l.8-4.1L2 6.3l4.2-.5z"},
		{path: "M8 2l1.8 3.8 4.2.5-3.1 2.9.8 4.1L8 11.3 4.3 13.3l.8-4.1L2 6.3l4.2-.5z", stroke: 1.3},
	},
	"folder": {
		{path: "M2 4.5V12a1 1 0 001 1h10a1 1 0 001-1V6a1 1 0 00-1-1H8L6.5 3.5H3A1 1 0 002 4.5z", stroke: 1.3},
	},
	"box": {
		{path: "M3 5H13A1 1 0 0 1 14 6V12A1 1 0 0 1 13 13H3A1 1 0 0 1 2 12V6A1 1 0 0 1 3 5z", tint: true},
		{path: "M3 5H13A1 1 0 0 1 14 6V12A1 1 0 0 1 13 13H3A1 1 0 0 1 2 12V6A1 1 0 0 1 3 5z", stroke: 1.3},
		{path: "M6 5V3.5h4V5M2 8.5h12", stroke: 1.3},
	},
	"home": {
		{path: "M2.5 7.5L8 3l5.5 4.5V13h-3.5V9.5h-4V13H2.5z", stroke: 1.3},
	},
	"menu": {
		{path: "M2.5 4h11M2.5 8h11M2.5 12h11", stroke: 1.3},
	},
	"share": {
		{path: "M8 2v8M5 4.5L8 2l3 2.5M3.5 8v5h9V8", stroke: 1.3},
	},
	"open": {
		{path: "M2 4.5V12a1 1 0 001 1h10a1 1 0 001-1V6a1 1 0 00-1-1H8L6.5 3.5H3A1 1 0 002 4.5z", tint: true},
		{path: "M2 4.5V12a1 1 0 001 1h10a1 1 0 001-1V6a1 1 0 00-1-1H8L6.5 3.5H3A1 1 0 002 4.5z", stroke: 1.3},
		{path: "M8 7v4M6 9l2-2 2 2", stroke: 1.3},
	},
	"new": {
		{path: "M4 2h5l3 3v9H4z", stroke: 1.3},
		{path: "M8 7v4M6 9h4", stroke: 1.3},
	},
	"saveas": {
		{path: "M3 3h8l2 2v4M3 3v10h5", stroke: 1.3},
		{path: "M5.5 3v3h5V3M11 10v4M9 12h4", stroke: 1.3},
	},
	"info": {
		{path: "M13.5 8A5.5 5.5 0 1 1 2.5 8A5.5 5.5 0 1 1 13.5 8z", stroke: 1.3},
		{path: "M8 7.2V11M8 5.2v.1", stroke: 1.3},
	},
	"close": {
		{path: "M4 2.5H12A1.5 1.5 0 0 1 13.5 4V12A1.5 1.5 0 0 1 12 13.5H4A1.5 1.5 0 0 1 2.5 12V4A1.5 1.5 0 0 1 4 2.5z", stroke: 1.3},
		{path: "M6 6l4 4M10 6l-4 4", stroke: 1.3},
	},
	"pagebreak": {
		{path: "M3 2.5v4h10v-4M3 13.5v-4h10v4M1.5 8h2M5.5 8h2M9.5 8h2M13.5 8h1", stroke: 1.3},
	},
	"cmd": {
		{path: "M6 6V4.5A1.5 1.5 0 104.5 6H6zm0 0h4m-4 0v4m4-4V4.5A1.5 1.5 0 1111.5 6H10zm0 0v4m0 0h1.5a1.5 1.5 0 11-1.5 1.5V10zm0 0H6m0 0v1.5A1.5 1.5 0 114.5 10H6z", stroke: 1.1},
	},
	"minus2": {
		{path: "M3.5 8h9", stroke: 1.6},
	},
	"plus2": {
		{path: "M3.5 8h9M8 3.5v9", stroke: 1.6},
	},
	"dot": {
		{path: "M10 8A2 2 0 1 1 6 8A2 2 0 1 1 10 8z"},
		{path: "M10 8A2 2 0 1 1 6 8A2 2 0 1 1 10 8z", stroke: 1.3},
	},
}
