package sheet

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	_ "github.com/lib/pq"
	_ "github.com/ncruces/go-sqlite3/driver"
	_ "github.com/ncruces/go-sqlite3/embed"
	"github.com/xuri/excelize/v2"

	"onepage-office/internal/core/i18n"
)

const (
	QuerySQLite     = "sqlite3"
	QueryMySQL      = "mysql"
	QueryPostgreSQL = "postgres"
	queryProperty   = "OnePage Office.Query."
)

type QueryConnection struct {
	Driver, Server, Port, Database, User, Statement string
	TLS                                             bool
}

func (c QueryConnection) Query(ctx context.Context, password string) ([][]Cell, error) {
	dsn, err := c.dataSource(password)
	if err != nil || strings.TrimSpace(c.Statement) == "" {
		return nil, i18n.Error("sheet.m6.invalidQuery")
	}
	db, err := sql.Open(c.Driver, dsn)
	if err != nil {
		return nil, i18n.Error("sheet.m6.queryFailed")
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, i18n.Error("sheet.m6.queryConnectFailed")
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, c.Statement)
	if err != nil {
		return nil, i18n.Error("sheet.m6.queryFailed")
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil || len(names) == 0 || len(names) > MaxCols {
		return nil, i18n.Error("sheet.m6.queryFailed")
	}
	header := make([]Cell, len(names))
	for i, name := range names {
		header[i].Value = Value{Kind: String, Str: name}
	}
	out := [][]Cell{header}
	fields, destinations := make([]any, len(names)), make([]any, len(names))
	for i := range fields {
		destinations[i] = &fields[i]
	}
	for rows.Next() {
		if len(out) >= min(MaxRows, maxArrayCells/len(names)) {
			return nil, i18n.Error("sheet.m6.importTooLarge")
		}
		if err := rows.Scan(destinations...); err != nil {
			return nil, i18n.Error("sheet.m6.queryFailed")
		}
		row := make([]Cell, len(names))
		for i, value := range fields {
			row[i].Value = queryValue(value)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, i18n.Error("sheet.m6.queryFailed")
	}
	return out, nil
}

func (c QueryConnection) dataSource(password string) (string, error) {
	if c.Driver == QuerySQLite {
		filename, err := filepath.Abs(strings.TrimSpace(c.Database))
		if err != nil || strings.TrimSpace(c.Database) == "" {
			return "", i18n.Error("sheet.m6.invalidQuery")
		}
		path := filepath.ToSlash(filename)
		prefix := "file:"
		if strings.HasPrefix(path, "/") {
			prefix = "file://"
		}
		// The driver keeps a slash in front of a Windows drive letter and
		// then cannot open the file.
		return prefix + (&url.URL{Path: path}).EscapedPath() + "?mode=ro", nil
	}
	if c.Driver != QueryMySQL && c.Driver != QueryPostgreSQL || c.Server == "" || c.Database == "" || c.User == "" {
		return "", i18n.Error("sheet.m6.invalidQuery")
	}
	port := strings.TrimSpace(c.Port)
	if port == "" {
		port = "5432"
		if c.Driver == QueryMySQL {
			port = "3306"
		}
	}
	if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
		return "", i18n.Error("sheet.m6.invalidQuery")
	}
	host := net.JoinHostPort(strings.Trim(c.Server, "[]"), port)
	if c.Driver == QueryMySQL {
		config := mysql.NewConfig()
		config.User, config.Passwd, config.Net, config.Addr, config.DBName = c.User, password, "tcp", host, c.Database
		config.ParseTime, config.Timeout = true, 10*time.Second
		config.ReadTimeout, config.WriteTimeout = 30*time.Second, 30*time.Second
		if c.TLS {
			config.TLSConfig = "true"
		}
		return config.FormatDSN(), nil
	}
	mode := "disable"
	if c.TLS {
		mode = "verify-full"
	}
	u := url.URL{Scheme: "postgres", Host: host, Path: "/" + c.Database, User: url.UserPassword(c.User, password),
		RawQuery: url.Values{"sslmode": {mode}, "connect_timeout": {"10"}}.Encode()}
	return u.String(), nil
}

func queryValue(raw any) Value {
	switch v := raw.(type) {
	case int64:
		if v >= -999_999_999_999_999 && v <= 999_999_999_999_999 {
			return Value{Kind: Number, Num: float64(v)}
		}
		return Value{Kind: String, Str: strconv.FormatInt(v, 10)}
	case float64:
		if finite(v) {
			return Value{Kind: Number, Num: v}
		}
		return Value{Kind: String, Str: strconv.FormatFloat(v, 'g', -1, 64)}
	case bool:
		return Value{Kind: Bool, Bool: v}
	case time.Time:
		return Value{Kind: String, Str: v.Format(time.RFC3339Nano)}
	case []byte:
		return Value{Kind: String, Str: strings.ToValidUTF8(string(v), "\uFFFD")}
	case string:
		return Value{Kind: String, Str: v}
	default:
		return Value{}
	}
}

type QueryBinding struct {
	ID            string
	Sheet         string
	At            Ref
	Height, Width int
}

var queryID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,80}$`)

func SaveQueryConnection(dir, id string, connection QueryConnection) error {
	if !queryID.MatchString(id) {
		return i18n.Error("sheet.m6.invalidQuery")
	}
	dir = filepath.Join(dir, "sheet-queries")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return i18n.Error("sheet.m6.queryStoreFailed")
	}
	file, err := os.CreateTemp(dir, ".query-*")
	if err != nil {
		return i18n.Error("sheet.m6.queryStoreFailed")
	}
	defer os.Remove(file.Name())
	writeErr := json.NewEncoder(file).Encode(connection)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return i18n.Error("sheet.m6.queryStoreFailed")
	}
	if err := os.Rename(file.Name(), filepath.Join(dir, id+".json")); err != nil {
		return i18n.Error("sheet.m6.queryStoreFailed")
	}
	return nil
}

func LoadQueryConnection(dir, id string) (QueryConnection, error) {
	var connection QueryConnection
	if !queryID.MatchString(id) {
		return connection, i18n.Error("sheet.m6.invalidQuery")
	}
	file, err := os.Open(filepath.Join(dir, "sheet-queries", id+".json"))
	if err != nil {
		return connection, i18n.Error("sheet.m6.queryStoreFailed")
	}
	defer file.Close()
	if json.NewDecoder(file).Decode(&connection) != nil {
		return connection, i18n.Error("sheet.m6.queryStoreFailed")
	}
	return connection, nil
}

// Queries returns the bindings on a worksheet, or all workbook bindings for an empty name.
func (w *Workbook) Queries(worksheet string) []QueryBinding {
	props, _ := w.file.GetCustomProps()
	var bindings []QueryBinding
	for _, prop := range props {
		id, ok := strings.CutPrefix(prop.Name, queryProperty)
		value, valid := prop.Value.(string)
		var binding QueryBinding
		if ok && valid && queryID.MatchString(id) && json.Unmarshal([]byte(value), &binding) == nil &&
			binding.ID == id && (worksheet == "" || strings.EqualFold(binding.Sheet, worksheet)) &&
			w.Sheet(binding.Sheet) != nil && binding.At.Valid() &&
			binding.Height > 0 && binding.Height <= MaxRows-binding.At.Row &&
			binding.Width > 0 && binding.Width <= MaxCols-binding.At.Col &&
			binding.Width <= maxArrayCells/binding.Height {
			bindings = append(bindings, binding)
		}
	}
	return bindings
}

type WriteQuery struct {
	Sheet   string
	Binding QueryBinding
	Rows    [][]Cell
}

func (op WriteQuery) Apply(w *Workbook) (Op, error) {
	ws, err := w.requireSheet(op.Sheet)
	if err != nil {
		return nil, err
	}
	at := op.Binding.At
	height := len(op.Rows)
	if height == 0 || !at.Valid() || !validScenarioRef(ws, at) || !queryID.MatchString(op.Binding.ID) || height > MaxRows-at.Row {
		return nil, i18n.Error("sheet.m6.invalidQuery")
	}
	width := len(op.Rows[0])
	if width < 1 || width > MaxCols-at.Col || width > maxArrayCells/height || ws.Protected() {
		return nil, i18n.Error("sheet.m6.invalidQuery")
	}
	var previous QueryBinding
	for _, found := range w.Queries(ws.name) {
		if found.ID == op.Binding.ID && depKey(found.At, "") == depKey(at, "") {
			previous = found
			break
		}
	}
	edits := cellEdits{sheet: ws.name}
	for r := range max(height, previous.Height) {
		for c := range max(width, previous.Width) {
			old := ws.Cell(at.Row+r, at.Col+c)
			if r < height && c < width {
				if len(op.Rows[r]) != width {
					return nil, i18n.Error("sheet.m6.invalidQuery")
				}
				if (r >= previous.Height || c >= previous.Width) && (old.Formula != "" || old.Value.Kind != Empty) {
					return nil, i18n.Error("sheet.m6.queryOverlap")
				}
				cell := op.Rows[r][c]
				cell.StyleID = old.StyleID
				edits.edits = append(edits.edits, cellEdit{at.Row + r, at.Col + c, cell})
			} else if r < previous.Height && c < previous.Width {
				edits.edits = append(edits.edits, cellEdit{at.Row + r, at.Col + c, Cell{StyleID: old.StyleID}})
			}
		}
	}
	binding := QueryBinding{ID: op.Binding.ID, Sheet: ws.name, At: depKey(at, ""), Height: height, Width: width}
	value, err := json.Marshal(binding)
	if err != nil {
		return nil, err
	}
	return (queryEdit{id: binding.ID, value: string(value), edits: edits}).Apply(w)
}

type queryEdit struct {
	id    string
	value any
	edits Op
}

func (op queryEdit) Apply(w *Workbook) (Op, error) {
	name := queryProperty + op.id
	props, err := w.file.GetCustomProps()
	if err != nil {
		return nil, err
	}
	var previous any
	for _, prop := range props {
		if prop.Name == name {
			previous = prop.Value
			break
		}
	}
	if err := w.file.SetCustomProps(excelize.CustomProperty{Name: name, Value: op.value}); err != nil {
		return nil, err
	}
	var inverse Op
	if op.edits != nil {
		inverse, err = op.edits.Apply(w)
		if err != nil {
			return nil, errors.Join(err, w.file.SetCustomProps(excelize.CustomProperty{Name: name, Value: previous}))
		}
	}
	return queryEdit{id: op.id, value: previous, edits: inverse}, nil
}
