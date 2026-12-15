package sheet

import (
	"maps"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/xuri/efp"

	"onepage-office/internal/core/sheet/formula"
)

const maxArrayCells = 1_000_000

var dynamicFunction = regexp.MustCompile("(?i)\\b(FILTER|SORT|SORTBY|UNIQUE|SEQUENCE|LET|LAMBDA|XLOOKUP|XMATCH|TRANSPOSE|TAKE|DROP|HSTACK|VSTACK|TEXTSPLIT|CHOOSECOLS|CHOOSEROWS|TOCOL|TOROW|MAP|REDUCE|SCAN|BYROW|BYCOL|MAKEARRAY|EXPAND|WRAPROWS|WRAPCOLS|TEXTBEFORE|TEXTAFTER|ANCHORARRAY)\\s*\\(")

func hasDynamicFormula(expression string) bool {
	if dynamicFunction.MatchString(expression) || strings.HasPrefix(strings.TrimSpace(expression), "{") {
		return true
	}
	for _, ref := range formula.Refs(expression) {
		if ref.End < len(expression) && expression[ref.End] == '#' {
			return true
		}
	}
	return false
}

func replaceSpillRefs(expression string) string {
	for _, ref := range slices.Backward(formula.Refs(expression)) {
		if ref.End < len(expression) && expression[ref.End] == '#' {
			expression = expression[:ref.Start] + "ANCHORARRAY(" + ref.Text + ")" + expression[ref.End+1:]
		}
	}
	return expression
}

type arrayValue struct {
	rows, cols int
	values     []Value
	lambda     *arrayLambda
}

func scalar(v Value) arrayValue         { return arrayValue{rows: 1, cols: 1, values: []Value{v}} }
func arrayError(code string) arrayValue { return scalar(Value{Kind: Error, Str: code}) }
func arrayNumber(n float64) arrayValue  { return scalar(Value{Kind: Number, Num: n}) }
func (a arrayValue) scalar() Value {
	if len(a.values) == 0 {
		return Value{}
	}
	return a.values[0]
}

func (a arrayValue) at(r, c int) Value {
	if a.rows == 1 {
		r = 0
	}
	if a.cols == 1 {
		c = 0
	}
	if r >= a.rows || c >= a.cols {
		return Value{Kind: Error, Str: "#N/A"}
	}
	return a.values[r*a.cols+c]
}

func makeArray(rows, cols int, fn func(r, c int) Value) arrayValue {
	if rows < 1 || cols < 1 || cols > maxArrayCells/rows {
		return arrayError("#CALC!")
	}
	a := arrayValue{rows: rows, cols: cols, values: make([]Value, rows*cols)}
	for i := range a.values {
		a.values[i] = fn(i/cols, i%cols)
	}
	return a
}

type arrayNode struct {
	token efp.Token
	args  []*arrayNode
}

type arrayParser struct {
	tokens []efp.Token
	index  int
}

func parseArrayFormula(expression string) *arrayNode {
	parser := efp.ExcelParser()
	return parseArrayTokens(parser.Parse("=" + replaceSpillRefs(expression)))
}

func parseArrayTokens(tokens []efp.Token) *arrayNode {
	p := arrayParser{tokens: tokens}
	node := p.expression(1, 0)
	if p.index != len(p.tokens) {
		return nil
	}
	return node
}

func (p *arrayParser) peek() efp.Token {
	if p.index < len(p.tokens) {
		return p.tokens[p.index]
	}
	return efp.Token{}
}

func (p *arrayParser) expression(priority, depth int) *arrayNode {
	if depth > 128 {
		return nil
	}
	token := p.peek()
	if token.TType == "" {
		return nil
	}
	node := &arrayNode{token: token}
	p.index++
	switch {
	case token.TType == efp.TokenTypeOperatorPrefix:
		node.args = append(node.args, p.expression(7, depth+1))
	case token.TType == efp.TokenTypeSubexpression && token.TSubType == efp.TokenSubTypeStart:
		node = p.expression(1, depth+1)
		if p.peek().TSubType != efp.TokenSubTypeStop {
			return nil
		}
		p.index++
	case token.TType == efp.TokenTypeFunction && token.TSubType == efp.TokenSubTypeStart:
		args, ok := p.arguments(depth)
		if !ok {
			return nil
		}
		node.args = args
	case token.TType == efp.TokenTypeOperand:
	default:
		return nil
	}
	for node != nil {
		next := p.peek()
		switch {
		case next.TType == efp.TokenTypeSubexpression && next.TSubType == efp.TokenSubTypeStart:
			p.index++
			args, ok := p.arguments(depth)
			if !ok {
				return nil
			}
			node = &arrayNode{token: efp.Token{TType: "Invoke"}, args: append([]*arrayNode{node}, args...)}
		case next.TType == efp.TokenTypeOperatorPostfix:
			p.index++
			node = &arrayNode{token: next, args: []*arrayNode{node}}
		case next.TType == efp.TokenTypeOperatorInfix && arrayPriority(next.TValue) >= priority:
			p.index++
			right := p.expression(arrayPriority(next.TValue)+1, depth+1)
			node = &arrayNode{token: next, args: []*arrayNode{node, right}}
		default:
			return node
		}
	}
	return nil
}

func (p *arrayParser) arguments(depth int) ([]*arrayNode, bool) {
	var args []*arrayNode
	for p.peek().TSubType != efp.TokenSubTypeStop {
		if p.peek().TType == "" {
			return nil, false
		}
		if p.peek().TType == efp.TokenTypeArgument {
			args = append(args, nil)
		} else {
			args = append(args, p.expression(1, depth+1))
		}
		if p.peek().TType != efp.TokenTypeArgument {
			break
		}
		p.index++
		if p.peek().TSubType == efp.TokenSubTypeStop {
			args = append(args, nil)
		}
	}
	if p.peek().TSubType != efp.TokenSubTypeStop {
		return nil, false
	}
	p.index++
	return args, true
}

func arrayPriority(operator string) int {
	switch operator {
	case "=", "<>", "<", ">", "<=", ">=":
		return 1
	case "&":
		return 2
	case "+", "-":
		return 3
	case "*", "/":
		return 4
	case "^":
		return 5
	}
	return 0
}

type arrayLambda struct {
	parameters []string
	body       *arrayNode
	scope      map[string]arrayValue
}

type arrayEval struct {
	reference func(string, bool) arrayValue
	scope     map[string]arrayValue
	depth     int
}

func arrayName(name string) string {
	name = strings.ToUpper(name)
	for _, prefix := range []string{"_XLFN.", "_XLWS.", "_XLPM."} {
		name = strings.TrimPrefix(name, prefix)
	}
	return name
}

func (e arrayEval) evaluate(node *arrayNode) arrayValue {
	if e.depth > 128 {
		return arrayError("#NUM!")
	}
	if node == nil {
		return scalar(Value{})
	}
	e.depth++
	token := node.token
	switch token.TType {
	case efp.TokenTypeOperand:
		switch token.TSubType {
		case efp.TokenSubTypeText:
			return scalar(Value{Kind: String, Str: token.TValue})
		case efp.TokenSubTypeNumber:
			v, _ := strconv.ParseFloat(token.TValue, 64)
			return arrayNumber(v)
		case efp.TokenSubTypeLogical:
			return scalar(Value{Kind: Bool, Bool: strings.EqualFold(token.TValue, "TRUE")})
		case efp.TokenSubTypeError:
			return arrayError(token.TValue)
		default:
			if value, ok := e.scope[arrayName(token.TValue)]; ok {
				return value
			}
			return e.reference(token.TValue, false)
		}
	case efp.TokenTypeFunction:
		return e.call(arrayName(token.TValue), node.args)
	case "Invoke":
		return e.invoke(e.evaluate(node.args[0]).lambda, node.args[1:])
	case efp.TokenTypeOperatorInfix:
		l, r := e.evaluate(node.args[0]), e.evaluate(node.args[1])
		return makeArray(max(l.rows, r.rows), max(l.cols, r.cols), func(row, col int) Value {
			return arrayBinary(token.TValue, l.at(row, col), r.at(row, col))
		})
	case efp.TokenTypeOperatorPrefix, efp.TokenTypeOperatorPostfix:
		a := e.evaluate(node.args[0])
		return makeArray(a.rows, a.cols, func(row, col int) Value {
			v := a.at(row, col)
			if token.TValue == "-" {
				return arrayBinary("*", v, Value{Kind: Number, Num: -1})
			}
			if token.TValue == "%" {
				return arrayBinary("/", v, Value{Kind: Number, Num: 100})
			}
			return v
		})
	}
	return arrayError("#VALUE!")
}

func (e arrayEval) invoke(lambda *arrayLambda, nodes []*arrayNode) arrayValue {
	values := make([]arrayValue, len(nodes))
	for i, node := range nodes {
		values[i] = e.evaluate(node)
	}
	return e.invokeValues(lambda, values)
}

func (e arrayEval) invokeValues(lambda *arrayLambda, values []arrayValue) arrayValue {
	if lambda == nil || len(lambda.parameters) != len(values) {
		return arrayError("#VALUE!")
	}
	scope := maps.Clone(lambda.scope)
	for i, name := range lambda.parameters {
		scope[name] = values[i]
	}
	e.scope = scope
	return e.evaluate(lambda.body)
}

func (e arrayEval) call(name string, nodes []*arrayNode) arrayValue {
	switch name {
	case "LET", "LAMBDA":
		if len(nodes) == 0 || name == "LET" && (len(nodes) < 3 || len(nodes)%2 == 0) {
			return arrayError("#VALUE!")
		}
		scope := make(map[string]arrayValue, len(e.scope)+len(nodes)/2)
		maps.Copy(scope, e.scope)
		e.scope = scope
		last := len(nodes) - 1
		if name == "LAMBDA" {
			params := make([]string, last)
			for i, node := range nodes[:last] {
				if node == nil || node.token.TSubType != efp.TokenSubTypeRange {
					return arrayError("#VALUE!")
				}
				params[i] = arrayName(node.token.TValue)
			}
			return arrayValue{lambda: &arrayLambda{params, nodes[last], scope}}
		}
		for i := 0; i < last; i += 2 {
			if nodes[i] == nil || nodes[i].token.TSubType != efp.TokenSubTypeRange {
				return arrayError("#VALUE!")
			}
			name := arrayName(nodes[i].token.TValue)
			scope[name] = e.evaluate(nodes[i+1])
		}
		return e.evaluate(nodes[last])
	case "ANCHORARRAY":
		if len(nodes) != 1 || nodes[0] == nil {
			return arrayError("#REF!")
		}
		return e.reference(nodes[0].token.TValue, true)
	case "IF":
		if len(nodes) < 2 || len(nodes) > 3 {
			return arrayError("#VALUE!")
		}
		condition := e.evaluate(nodes[0])
		if condition.rows == 1 && condition.cols == 1 {
			value := condition.scalar()
			switch {
			case value.Kind == Error:
				return condition
			case arrayTruthy(value):
				return e.evaluate(nodes[1])
			case len(nodes) == 3:
				return e.evaluate(nodes[2])
			default:
				return scalar(Value{Kind: Bool})
			}
		}
	case "IFERROR", "IFNA":
		if len(nodes) == 2 {
			value := e.evaluate(nodes[0])
			if value.rows == 1 && value.cols == 1 {
				if v := value.scalar(); v.Kind == Error && (name == "IFERROR" || v.Str == "#N/A") {
					return e.evaluate(nodes[1])
				}
				return value
			}
		}
	}
	if lambda, found := e.scope[name]; found {
		return e.invoke(lambda.lambda, nodes)
	}
	args := make([]arrayValue, len(nodes))
	for i, node := range nodes {
		args[i] = e.evaluate(node)
	}
	switch name {
	case "MAP", "REDUCE", "SCAN", "BYROW", "BYCOL", "MAKEARRAY":
		return e.arrayLambdaFunction(name, args)
	}
	return arrayFunction(name, args)
}

func (e arrayEval) arrayLambdaFunction(name string, args []arrayValue) arrayValue {
	invalid := arrayError("#VALUE!")
	if len(args) < 2 {
		return invalid
	}
	lambda := args[len(args)-1].lambda
	if lambda == nil {
		return invalid
	}
	invoke := func(values ...arrayValue) Value {
		result := e.invokeValues(lambda, values)
		if result.rows != 1 || result.cols != 1 {
			return arrayError("#CALC!").scalar()
		}
		return result.scalar()
	}
	data := args[0]
	switch name {
	case "MAP":
		rows, cols := 0, 0
		source := args[:len(args)-1]
		for _, item := range source {
			rows, cols = max(rows, item.rows), max(cols, item.cols)
		}
		values := make([]arrayValue, len(source))
		return makeArray(rows, cols, func(r, c int) Value {
			for i, item := range source {
				values[i] = scalar(item.at(r, c))
			}
			return invoke(values...)
		})
	case "REDUCE", "SCAN":
		if len(args) != 3 {
			return invalid
		}
		acc, data := args[0], args[1]
		step := func(v Value) Value {
			acc = scalar(invoke(acc, scalar(v)))
			return acc.scalar()
		}
		if name == "SCAN" {
			return makeArray(data.rows, data.cols, func(r, c int) Value { return step(data.at(r, c)) })
		}
		for _, v := range data.values {
			step(v)
		}
		return acc
	case "BYROW":
		return makeArray(data.rows, 1, func(r, _ int) Value {
			return invoke(makeArray(1, data.cols, func(_, c int) Value { return data.at(r, c) }))
		})
	case "BYCOL":
		return makeArray(1, data.cols, func(_, c int) Value {
			return invoke(makeArray(data.rows, 1, func(r, _ int) Value { return data.at(r, c) }))
		})
	case "MAKEARRAY":
		if len(args) != 3 {
			return invalid
		}
		rows, rok := arrayNumeric(data.scalar())
		cols, cok := arrayNumeric(args[1].scalar())
		if !rok || !cok || rows < 1 || cols < 1 {
			return invalid
		}
		return makeArray(int(rows), int(cols), func(r, c int) Value {
			return invoke(arrayNumber(float64(r+1)), arrayNumber(float64(c+1)))
		})
	}
	return invalid
}

func arrayTruthy(v Value) bool {
	return v.Kind == Bool && v.Bool || v.Kind == Number && v.Num != 0
}

func arrayNumeric(v Value) (float64, bool) {
	switch v.Kind {
	case Number:
		return v.Num, true
	case Empty:
		return 0, true
	case Bool:
		if v.Bool {
			return 1, true
		}
		return 0, true
	case String:
		n, err := strconv.ParseFloat(v.Str, 64)
		return n, err == nil
	}
	return 0, false
}

func arrayBinary(op string, left, right Value) Value {
	if left.Kind == Error {
		return left
	}
	if right.Kind == Error {
		return right
	}
	switch op {
	case "=", "<>", "<", ">", "<=", ">=":
		if left.Kind == Empty {
			left.Kind = right.Kind
		}
		if right.Kind == Empty {
			right.Kind = left.Kind
		}
		cmp := compareValues(left, right)
		match := op == "=" && cmp == 0 || op == "<>" && cmp != 0 || op == "<" && cmp < 0 ||
			op == ">" && cmp > 0 || op == "<=" && cmp <= 0 || op == ">=" && cmp >= 0
		return Value{Kind: Bool, Bool: match}
	case "&":
		return Value{Kind: String, Str: valueText(left) + valueText(right)}
	}
	a, aok := arrayNumeric(left)
	b, bok := arrayNumeric(right)
	if !aok || !bok {
		return arrayError("#VALUE!").scalar()
	}
	var n float64
	switch op {
	case "+":
		n = a + b
	case "-":
		n = a - b
	case "*":
		n = a * b
	case "/":
		if b == 0 {
			return arrayError("#DIV/0!").scalar()
		}
		n = a / b
	case "^":
		n = math.Pow(a, b)
	}
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return arrayError("#NUM!").scalar()
	}
	return Value{Kind: Number, Num: n}
}
