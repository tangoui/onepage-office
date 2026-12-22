package shell

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"strconv"
	"strings"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/sys/dialog"
	"github.com/tangoui/tango/sys/securestore"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/ui/widget"
)

type xlsExternalServices struct {
	pick     func(string) (string, error)
	password func(string) (string, error)
	save     func(string, string) error
	remove   func(string) error
}

func (s *Shell) bindXLSExternalData(app *tango.App, surface *tango.Surface) {
	s.xlsExternal = xlsExternalServices{
		pick: func(title string) (string, error) {
			paths, err := dialog.Open(app, dialog.FileOptions{Parent: surface, Title: title})
			if err != nil || len(paths) == 0 {
				return "", err
			}
			return paths[0], nil
		},
		password: func(id string) (string, error) {
			return securestore.GetString(app, "sheet-query-"+id)
		},
		save: func(id, password string) error {
			return securestore.SetString(app, "sheet-query-"+id, password)
		},
		remove: func(id string) error {
			return securestore.Delete(app, "sheet-query-"+id)
		},
	}
}

type xlsExternalData struct {
	previewing                        bool
	action, worksheet, target         string
	path                              *ui.Signal[string]
	mode, encoding, delimiter, widths string
	preview                           [][]sheet.Cell
	formats                           []*ui.Signal[string]
	connection                        *ui.Signal[sheet.QueryConnection]
	query                             string
	bindings                          []sheet.QueryBinding
	form                              *ui.Signal[xlsExternalDataFormValues]
}

type xlsExternalDataFormValues struct {
	open     bool
	password string
}

func (d *xlsExternalData) openSignal() *ui.Signal[bool] {
	return ui.Field(formSignal(&d.form), func(v *xlsExternalDataFormValues) *bool { return &v.open })
}

func (d *xlsExternalData) passwordSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.form), func(v *xlsExternalDataFormValues) *string { return &v.password })
}

func (s *Shell) xlsExternalMenu(x *xlsDocument) []widget.MenuItem {
	start := func(action string) {
		_, err := x.runXLSExternalData(action)
		xlsToast(err)
	}
	return []widget.MenuItem{
		{Label: i18n.T("sheet.m6.textImport"), Icon: "open", Run: func() { start("x:text-import") }},
		{Label: i18n.T("sheet.dropdown.fromDatabase"), Icon: "table", Sub: func() []widget.MenuItem {
			var entries []widget.MenuItem
			for _, server := range [][2]string{{"MySQL", sheet.QueryMySQL}, {"PostgreSQL", sheet.QueryPostgreSQL}, {"SQLite", sheet.QuerySQLite}} {
				entries = append(entries, widget.MenuItem{Label: server[0], Run: func() {
					start("x:query")
					ui.Field(x.advanced.external.connection, func(v *sheet.QueryConnection) *string { return &v.Driver }).Set(server[1])
				}})
			}
			return entries
		}},
		{Separator: true},
		{Label: i18n.T("sheet.m6.databaseQuery"), Icon: "find", Run: func() { start("x:query") }},
		{Label: i18n.T("sheet.parity.dataManager"), Icon: "table", Run: func() { start("x:data-manager") }},
	}
}

func (x *xlsDocument) runXLSExternalData(action string) (bool, error) {
	switch action {
	case "x:text-import", "x:query", "x:query-refresh", "x:data-manager":
	default:
		return false, nil
	}
	ws, view := x.current()
	d := xlsExternalData{action: action, worksheet: ws.Name(), target: sheet.FormatRef(view.Active()), mode: "delimited", encoding: "auto", delimiter: "auto", connection: ui.NewSignal(sheet.QueryConnection{Driver: sheet.QuerySQLite, TLS: true}), form: ui.NewSignal(xlsExternalDataFormValues{open: true})}
	if action == "x:query-refresh" || action == "x:data-manager" {
		if action == "x:data-manager" {
			d.bindings = x.book.Queries("")
		} else {
			d.bindings = x.book.Queries(ws.Name())
		}
		if action == "x:query-refresh" && len(d.bindings) == 0 {
			return true, i18n.Error("sheet.m6.noQueries")
		}
		d.query = "0"
	}
	x.advanced.external = d
	return true, nil
}

func (s *Shell) drawXLSExternalData(c *ui.Context, x *xlsDocument) {
	d := &x.advanced.external
	if !d.openSignal().Peek() {
		d.passwordSignal().Set("")
		return
	}
	titles := map[string]string{"x:text-import": i18n.T("sheet.m6.textImport"),
		"x:query": i18n.T("sheet.m6.databaseQuery"), "x:query-refresh": i18n.T("sheet.m6.refreshQuery"),
		"x:data-manager": i18n.T("sheet.parity.dataManager")}
	xlsAdvancedModal(c, d.openSignal(), titles[d.action], 660, func() {
		ui.Column(c, func() {
			switch d.action {
			case "x:text-import":
				s.drawXLSTextImport(c, x, d, titles[d.action])
			case "x:query":
				s.drawXLSQuery(c, d, titles[d.action])
			case "x:query-refresh", "x:data-manager":
				var options []ui.Option
				for i, binding := range d.bindings {
					at := binding.At
					at.Sheet = binding.Sheet
					title := sheet.FormatRef(at)
					if conn, err := sheet.LoadQueryConnection(s.st.DataDir(), binding.ID); err == nil {
						title += " · " + conn.Driver
					}
					options = append(options, ui.Option{Label: title, Value: strconv.Itoa(i)})
				}
				if len(options) > 0 {
					s.xlsFieldValue(c, i18n.T("sheet.m6.databaseQuery"), func() string { return d.query }, func(next string) { d.query = next }, options)
				} else {
					label(c, i18n.T("sheet.parity.noQueries"), 12, s.palette().Ink2)
				}
			}
		}, layout.Pad(16), layout.Gap(8))
	}, func() error { return s.applyXLSExternalData(x, d) })
}

func (s *Shell) xlsImportFile(c *ui.Context, value *ui.Signal[string], title, label string) {
	ui.Row(c, func() {
		ui.Input(c, value).A11yLabel(label).Placeholder(label).Layout(layout.Grow(1), layout.MinW(0)).Changed()
		if s.xlsExternal.pick != nil && s.xlsDialogButton(c, i18n.T("sheet.m6.browse"), false, false) {
			filename, err := s.xlsExternal.pick(title)
			if err != nil && !errors.Is(err, dialog.ErrCanceled) {
				xlsToast(err)
			}
			if filename != "" {
				value.Set(filename)
			}
		}
	}, layout.Gap(7), layout.Middle())
}

func (s *Shell) drawXLSTextImport(c *ui.Context, x *xlsDocument, d *xlsExternalData, title string) {
	s.xlsImportFile(c, formSignal(&d.path), title, i18n.T("sheet.m6.textFile"))
	s.xlsFieldValue(c, i18n.T("sheet.m6.importMode"), func() string { return d.mode }, func(next string) { d.mode = next }, xlsOptions(
		[]string{i18n.T("sheet.m6.delimited"), i18n.T("sheet.m6.fixedWidth")}, []string{"delimited", "fixed"}))
	s.xlsFieldValue(c, i18n.T("sheet.m6.encoding"), func() string { return d.encoding }, func(next string) { d.encoding = next }, append(
		[]ui.Option{{Label: i18n.T("sheet.m6.autoDetect"), Value: "auto"}},
		ui.Opts("UTF-8", "UTF-16LE", "UTF-16BE", "GB18030", "Big5", "Shift_JIS", "EUC-KR", "Windows-1252")...))
	if d.mode == "fixed" {
		s.xlsFieldValue(c, i18n.T("sheet.m6.widths"), func() string { return d.widths }, func(next string) { d.widths = next }, nil)
	} else {
		s.xlsFieldValue(c, i18n.T("sheet.m6.delimiter"), func() string { return d.delimiter }, func(next string) { d.delimiter = next }, xlsOptions(
			[]string{i18n.T("sheet.m6.autoDetect"), i18n.T("sheet.m6.comma"), i18n.T("sheet.m6.semicolon"),
				i18n.T("sheet.m6.tab"), i18n.T("sheet.m6.pipe"), i18n.T("sheet.m6.space")},
			[]string{"auto", ",", ";", "\t", "|", " "}))
	}
	s.xlsFieldValue(c, i18n.T("sheet.advanced.startingCell"), func() string { return d.target }, func(next string) { d.target = next }, nil)
	if s.xlsDialogButton(c, i18n.T("sheet.m6.preview"), false, d.previewing || strings.TrimSpace(formSignal(&d.path).Peek()) == "") {
		xlsToast(s.previewXLSText(x, d))
	}
	if len(d.preview) > 0 {
		s.drawXLSTextFormats(c, d)
	}
}

func (s *Shell) drawXLSTextFormats(c *ui.Context, d *xlsExternalData) {
	options := xlsOptions([]string{i18n.T("ribbon.toolbar.general"), i18n.T("ribbon.toolbar.text"),
		i18n.T("ribbon.toolbar.number"), i18n.T("ribbon.toolbar.date"), i18n.T("sheet.m6.skipColumn")},
		[]string{string(sheet.TextColumnGeneral), string(sheet.TextColumnText), string(sheet.TextColumnNumber),
			string(sheet.TextColumnDate), string(sheet.TextColumnSkip)})
	ui.Scroll(c, func() {
		for col := range d.formats {
			ui.Key(c, col, func() {
				var samples []string
				for _, row := range d.preview {
					if col < len(row) {
						samples = append(samples, xlsCellText(row[col].Value))
					}
				}
				title := strings.TrimSuffix(sheet.FormatRef(sheet.Ref{Col: col}), "1")
				ui.Row(c, func() {
					label(c, title, 12, s.palette().Ink2).Layout(layout.W(26))
					ui.Select(c, d.formats[col], options).A11yLabel(i18n.T("sheet.m6.columnFormat", "column", title)).Layout(layout.W(106)).Changed()
					label(c, strings.Join(samples, " · "), 12, s.palette().Ink).Layout(layout.Grow(1), layout.MinW(0))
				}, layout.Gap(7), layout.Middle())
			})
		}
	}, layout.H(min(145, 34*float32(len(d.formats))+8)), layout.Pad(4), layout.Gap(4)).Border(1, s.palette().Line).Radius(5)
}

func (d *xlsExternalData) textOptions() (sheet.TextImportOptions, error) {
	options := sheet.TextImportOptions{Encoding: d.encoding}
	if d.mode == "fixed" {
		for _, term := range strings.Split(d.widths, ",") {
			width, err := strconv.Atoi(strings.TrimSpace(term))
			if err != nil || width < 1 {
				return options, i18n.Error("sheet.m6.invalidWidths")
			}
			options.Widths = append(options.Widths, width)
		}
	} else if d.delimiter != "auto" {
		values := []rune(d.delimiter)
		if len(values) == 1 {
			options.Delimiter = values[0]
		}
	}
	for _, format := range d.formats {
		options.Columns = append(options.Columns, sheet.TextColumnFormat(format.Peek()))
	}
	return options, nil
}

func xlsReadText(ctx context.Context, filename string, options sheet.TextImportOptions, limit int) ([][]sheet.Cell, error) {
	file, err := os.Open(strings.TrimSpace(filename))
	if err != nil {
		return nil, i18n.Error("sheet.m6.textOpenFailed")
	}
	defer file.Close()
	return sheet.ReadTextTable(ctx, file, options, limit)
}

func (s *Shell) previewXLSText(x *xlsDocument, d *xlsExternalData) error {
	options, err := d.textOptions()
	if err != nil {
		return err
	}
	options.Columns = nil
	filename := formSignal(&d.path).Peek()
	d.previewing = true
	run := func() {
		rows, err := xlsReadText(context.Background(), filename, options, 6)
		finish := func() {
			d.previewing = false
			if x.book == nil || !d.openSignal().Peek() || d.action != "x:text-import" || formSignal(&d.path).Peek() != filename {
				return
			}
			if err != nil {
				xlsToast(err)
				return
			}
			d.preview = rows
			width := 0
			for _, row := range rows {
				width = max(width, len(row))
			}
			previous := d.formats
			d.formats = make([]*ui.Signal[string], width)
			copied := copy(d.formats, previous)
			for i := copied; i < width; i++ {
				d.formats[i] = ui.NewSignal(string(sheet.TextColumnGeneral))
			}
		}
		if x.calcPost == nil {
			finish()
		} else {
			x.calcPost(finish)
		}
	}
	if x.calcPost == nil {
		run()
	} else {
		go run()
	}
	return nil
}

func (s *Shell) drawXLSQuery(c *ui.Context, d *xlsExternalData, title string) {
	conn := d.connection
	s.xlsSignalField(c, i18n.T("sheet.m6.databaseType"), ui.Field(conn, func(v *sheet.QueryConnection) *string { return &v.Driver }), xlsOptions(
		[]string{"SQLite", "MySQL", "PostgreSQL"}, []string{sheet.QuerySQLite, sheet.QueryMySQL, sheet.QueryPostgreSQL}))
	if conn.Peek().Driver == sheet.QuerySQLite {
		s.xlsImportFile(c, ui.Field(conn, func(v *sheet.QueryConnection) *string { return &v.Database }), title, i18n.T("sheet.m6.databaseFile"))
	} else {
		s.xlsSignalField(c, i18n.T("sheet.m6.server"), ui.Field(conn, func(v *sheet.QueryConnection) *string { return &v.Server }), nil)
		s.xlsSignalField(c, i18n.T("sheet.m6.port"), ui.Field(conn, func(v *sheet.QueryConnection) *string { return &v.Port }), nil)
		s.xlsSignalField(c, i18n.T("sheet.m6.database"), ui.Field(conn, func(v *sheet.QueryConnection) *string { return &v.Database }), nil)
		s.xlsSignalField(c, i18n.T("sheet.m6.user"), ui.Field(conn, func(v *sheet.QueryConnection) *string { return &v.User }), nil)
		ui.Input(c, d.passwordSignal()).Password().Placeholder(i18n.T("sheet.m6.password")).A11yLabel(i18n.T("sheet.m6.password")).Changed()
		ui.Checkbox(c, i18n.T("sheet.m6.tls"), ui.Field(conn, func(v *sheet.QueryConnection) *bool { return &v.TLS })).Changed()
	}
	sql := i18n.T("sheet.m6.sql")
	ui.TextArea(c, ui.Field(conn, func(v *sheet.QueryConnection) *string { return &v.Statement })).Placeholder(sql).A11yLabel(sql).Layout(layout.H(86)).Changed()
	s.xlsFieldValue(c, i18n.T("sheet.advanced.startingCell"), func() string { return d.target }, func(next string) { d.target = next }, nil)
}

func (s *Shell) applyXLSExternalData(x *xlsDocument, d *xlsExternalData) error {
	if x.calculating {
		return i18n.Error("sheet.recalculatingTryAgainInAMoment")
	}
	if d.action == "x:query-refresh" || d.action == "x:data-manager" {
		if d.action == "x:data-manager" && len(d.bindings) == 0 {
			return nil
		}
		index, err := strconv.Atoi(d.query)
		if err != nil || index < 0 || index >= len(d.bindings) {
			return i18n.Error("sheet.m6.noQueries")
		}
		return s.refreshXLSQueries(x, []sheet.QueryBinding{d.bindings[index]})
	}
	ws := x.book.Sheet(d.worksheet)
	if ws == nil || ws.Protected() {
		return i18n.Error("sheet.m6.protected")
	}
	at, atErr := sheet.ParseRef(strings.TrimSpace(d.target))
	valid := atErr == nil && (at.Sheet == "" || strings.EqualFold(at.Sheet, ws.Name()))
	if d.action == "x:text-import" {
		opts, err := d.textOptions()
		if err != nil {
			return err
		}
		if !valid {
			return i18n.Error("sheet.m6.invalidRange")
		}
		filename, target := formSignal(&d.path).Peek(), ws.Name()
		return x.runXLSSheetWork(func(ctx context.Context) ([]sheet.Op, error) {
			rows, err := xlsReadText(ctx, filename, opts, 0)
			if err != nil || len(rows) == 0 {
				return nil, err
			}
			ops := []sheet.Op{sheet.SetCells{Sheet: target, At: at, Cells: rows}}
			column := at.Col
			for _, format := range opts.Columns {
				if format == sheet.TextColumnSkip {
					continue
				}
				if format == sheet.TextColumnDate {
					region := xlsRange(at.Row, column, at.Row+len(rows)-1, column)
					ops = append(ops, sheet.SetStyle{Sheet: target, Rng: region,
						Patch: sheet.StylePatch{NumFmt: xlsPtr("yyyy-mm-dd")}})
				}
				column++
			}
			return ops, nil
		})
	}
	conn, password, workbook := d.connection.Peek(), d.passwordSignal().Peek(), ws.Name()
	d.passwordSignal().Set("")
	storeDir := s.st.DataDir()
	if !valid {
		return i18n.Error("sheet.m6.invalidRange")
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return i18n.Error("sheet.m6.queryStoreFailed")
	}
	binding := sheet.QueryBinding{ID: hex.EncodeToString(random[:]), At: at}
	return x.runXLSSheetWork(func(ctx context.Context) ([]sheet.Op, error) {
		rows, err := conn.Query(ctx, password)
		if err != nil {
			return nil, err
		}
		if password != "" && conn.Driver != sheet.QuerySQLite {
			if s.xlsExternal.save == nil || s.xlsExternal.save(binding.ID, password) != nil {
				return nil, i18n.Error("sheet.m6.keychainFailed")
			}
		}
		if err := sheet.SaveQueryConnection(storeDir, binding.ID, conn); err != nil {
			if s.xlsExternal.remove != nil && password != "" && conn.Driver != sheet.QuerySQLite {
				_ = s.xlsExternal.remove(binding.ID)
			}
			return nil, err
		}
		return []sheet.Op{sheet.WriteQuery{Sheet: workbook, Binding: binding, Rows: rows}}, nil
	})
}

func (s *Shell) refreshXLSQueries(x *xlsDocument, bindings []sheet.QueryBinding) error {
	if x.calculating {
		return i18n.Error("sheet.recalculatingTryAgainInAMoment")
	}
	dir := s.st.DataDir()
	return x.runXLSSheetWork(func(ctx context.Context) ([]sheet.Op, error) {
		ops := make([]sheet.Op, 0, len(bindings))
		for _, binding := range bindings {
			conn, err := sheet.LoadQueryConnection(dir, binding.ID)
			if err != nil {
				return nil, err
			}
			password := ""
			if conn.Driver != sheet.QuerySQLite && s.xlsExternal.password != nil {
				password, err = s.xlsExternal.password(binding.ID)
				if err != nil && !errors.Is(err, securestore.ErrNotFound) {
					return nil, i18n.Error("sheet.m6.keychainFailed")
				}
			}
			rows, err := conn.Query(ctx, password)
			if err != nil {
				return nil, err
			}
			ops = append(ops, sheet.WriteQuery{Sheet: binding.Sheet, Binding: binding, Rows: rows})
		}
		return ops, nil
	})
}
