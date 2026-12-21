package signals

import (
	"fmt"
	"strconv"
	"strings"
)

// A `where:` expression is a straight-line computation over finished captures.
// The language is closed: a fixed set of total functions, no definitions, no
// loops (dok §8). Anything outside it is a parse error.
//
//	expr    := or
//	or      := and ('or' and)*
//	and     := not ('and' not)*
//	not     := 'not' not | cmp
//	cmp     := sum (('==' | '!=' | '<' | '<=' | '>' | '>=') sum)?
//	sum     := term (('+' | '-') term)*
//	term    := number | 'string' | "string" | $capture | name | name '(' args ')' | '[' args ']' | '(' expr ')'
//
// A bare `name` is a field of the element the `where:` sits on (`level` of a
// message, `status` of a response) when it is one, and otherwise a bare-word
// string (`level == error`).

// Expr is a parsed `where:`.
type Expr struct {
	Pos  Pos
	Raw  string
	Root *ExprNode
	// Caps lists the captures the expression reads, in order of appearance.
	Caps []string
}

// ExprKind is the shape of an expression node.
type ExprKind string

const (
	XStr  ExprKind = "str"
	XNum  ExprKind = "num"
	XCap  ExprKind = "cap"
	XWord ExprKind = "word" // a bare name: a field or a bare-word string, decided on resolution
	XCall ExprKind = "call"
	XList ExprKind = "list"
	XBin  ExprKind = "bin"
	XNot  ExprKind = "not"
)

// ExprNode is one node of an expression.
type ExprNode struct {
	Kind ExprKind
	Text string // str/word value, cap name, call name, bin operator
	Num  float64
	Args []*ExprNode // call args, list items, bin operands (2), not operand (1)
}

// Scalar and list built-ins, with their arity. Every one is total. `contains`
// reads its first argument as a list (membership) when it is one, and as a
// string (substring) otherwise.
var (
	scalarFuncs = map[string]int{"trim": 1, "lower": 1, "len": 1, "contains": 2}
	listFuncs   = map[string]int{"seq": 2, "set": 2, "count": 1, "sorted_by": 2, "before": 3, "same_relative_order": 2, "first": 1, "disjoint": 2}
)

func funcNames() []string {
	var ns []string
	for n := range scalarFuncs {
		ns = append(ns, n)
	}
	for n := range listFuncs {
		ns = append(ns, n)
	}
	return ns
}

type token struct {
	kind string // num str cap name op ( ) [ ] , eof
	text string
	pos  int
}

func lex(s string) ([]token, error) {
	var out []token
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			i++
		case c == '(' || c == ')' || c == '[' || c == ']' || c == ',':
			out = append(out, token{kind: string(c), pos: i})
			i++
		case c == '+' || (c == '-' && !(i+1 < len(s) && s[i+1] >= '0' && s[i+1] <= '9' && !endsValue(out))):
			// `-` before a digit is a negative number only where a value can
			// start: after a value (`$n -1`, `$n-1`) it is subtraction.
			out = append(out, token{kind: "arith", text: string(c), pos: i})
			i++
		case c == '=' || c == '!' || c == '<' || c == '>':
			j := i + 1
			if j < len(s) && s[j] == '=' {
				j++
			}
			op := s[i:j]
			switch op {
			case "==", "!=", "<", "<=", ">", ">=":
			case "=":
				return nil, fmt.Errorf("position %d: `=` is not an operator; write `==`", i)
			default:
				return nil, fmt.Errorf("position %d: unknown operator %q", i, op)
			}
			out = append(out, token{kind: "op", text: op, pos: i})
			i = j
		case c == '\'' || c == '"':
			j := i + 1
			var b strings.Builder
			for j < len(s) && s[j] != c {
				if s[j] == '\\' && j+1 < len(s) {
					j++
				}
				b.WriteByte(s[j])
				j++
			}
			if j >= len(s) {
				return nil, fmt.Errorf("position %d: unterminated string", i)
			}
			out = append(out, token{kind: "str", text: b.String(), pos: i})
			i = j + 1
		case c == '$':
			j := i + 1
			for j < len(s) && isIdentByte(s[j]) {
				j++
			}
			if j == i+1 {
				return nil, fmt.Errorf("position %d: `$` needs a capture name", i)
			}
			out = append(out, token{kind: "cap", text: s[i+1 : j], pos: i})
			i = j
		case c >= '0' && c <= '9' || (c == '-' && i+1 < len(s) && s[i+1] >= '0' && s[i+1] <= '9'):
			j := i + 1
			for j < len(s) && (s[j] >= '0' && s[j] <= '9' || s[j] == '.') {
				j++
			}
			out = append(out, token{kind: "num", text: s[i:j], pos: i})
			i = j
		case isIdentByte(c):
			j := i
			for j < len(s) && isIdentByte(s[j]) {
				j++
			}
			out = append(out, token{kind: "name", text: s[i:j], pos: i})
			i = j
		default:
			return nil, fmt.Errorf("position %d: unexpected %q", i, string(c))
		}
	}
	return append(out, token{kind: "eof", pos: len(s)}), nil
}

// endsValue says whether the tokens so far end in a value, so that a `-` after
// them is an operator.
func endsValue(toks []token) bool {
	if len(toks) == 0 {
		return false
	}
	last := toks[len(toks)-1]
	switch last.kind {
	case "name":
		// `and`, `or` and `not` are lexed as names but take a value after them.
		return last.text != "and" && last.text != "or" && last.text != "not"
	case "num", "str", "cap", ")", "]":
		return true
	}
	return false
}

func isIdentByte(c byte) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

type exprParser struct {
	toks []token
	i    int
	caps []string
	seen map[string]bool
}

func (e *exprParser) peek() token { return e.toks[e.i] }
func (e *exprParser) next() token { t := e.toks[e.i]; e.i++; return t }
func (e *exprParser) isWord(w string) bool {
	t := e.peek()
	return t.kind == "name" && t.text == w
}

func (p *parser) expr(raw string, pos Pos) *Expr {
	toks, err := lex(raw)
	if err != nil {
		p.sink.errorf(pos, "expr.parse", "bad `where:` %q: %v", strings.TrimSpace(raw), err)
		return nil
	}
	ep := &exprParser{toks: toks, seen: map[string]bool{}}
	root, err := ep.or()
	if err == nil && ep.peek().kind != "eof" {
		err = fmt.Errorf("position %d: unexpected %s", ep.peek().pos, ep.describe())
	}
	if err != nil {
		p.sink.errorf(pos, "expr.parse", "bad `where:` %q: %v", strings.Join(strings.Fields(raw), " "), err)
		return nil
	}
	ex := &Expr{Pos: pos, Raw: strings.Join(strings.Fields(raw), " "), Root: root, Caps: ep.caps}
	p.checkCalls(root, ex)
	return ex
}

func (e *exprParser) describe() string {
	t := e.peek()
	if t.kind == "eof" {
		return "end of expression"
	}
	if t.text != "" {
		return fmt.Sprintf("%q", t.text)
	}
	return fmt.Sprintf("%q", t.kind)
}

func (e *exprParser) or() (*ExprNode, error) {
	l, err := e.and()
	for err == nil && e.isWord("or") {
		e.next()
		var r *ExprNode
		if r, err = e.and(); err == nil {
			l = &ExprNode{Kind: XBin, Text: "or", Args: []*ExprNode{l, r}}
		}
	}
	return l, err
}

func (e *exprParser) and() (*ExprNode, error) {
	l, err := e.not()
	for err == nil && e.isWord("and") {
		e.next()
		var r *ExprNode
		if r, err = e.not(); err == nil {
			l = &ExprNode{Kind: XBin, Text: "and", Args: []*ExprNode{l, r}}
		}
	}
	return l, err
}

func (e *exprParser) not() (*ExprNode, error) {
	if e.isWord("not") {
		e.next()
		x, err := e.not()
		if err != nil {
			return nil, err
		}
		return &ExprNode{Kind: XNot, Args: []*ExprNode{x}}, nil
	}
	return e.cmp()
}

func (e *exprParser) cmp() (*ExprNode, error) {
	l, err := e.sum()
	if err != nil {
		return nil, err
	}
	if t := e.peek(); t.kind == "op" {
		e.next()
		r, err := e.sum()
		if err != nil {
			return nil, err
		}
		l = &ExprNode{Kind: XBin, Text: t.text, Args: []*ExprNode{l, r}}
		if e.peek().kind == "op" {
			return nil, fmt.Errorf("position %d: comparisons don't chain; join them with `and`", e.peek().pos)
		}
	}
	return l, nil
}

// sum is left-associative: `$a - $b + 1` is `($a - $b) + 1`.
func (e *exprParser) sum() (*ExprNode, error) {
	l, err := e.term()
	for err == nil && e.peek().kind == "arith" {
		op := e.next().text
		var r *ExprNode
		if r, err = e.term(); err == nil {
			l = &ExprNode{Kind: XBin, Text: op, Args: []*ExprNode{l, r}}
		}
	}
	return l, err
}

func (e *exprParser) term() (*ExprNode, error) {
	t := e.next()
	switch t.kind {
	case "num":
		f, err := strconv.ParseFloat(t.text, 64)
		if err != nil {
			return nil, fmt.Errorf("position %d: bad number %q", t.pos, t.text)
		}
		return &ExprNode{Kind: XNum, Num: f, Text: t.text}, nil
	case "str":
		return &ExprNode{Kind: XStr, Text: t.text}, nil
	case "cap":
		if !e.seen[t.text] {
			e.seen[t.text] = true
			e.caps = append(e.caps, t.text)
		}
		return &ExprNode{Kind: XCap, Text: t.text}, nil
	case "name":
		if e.peek().kind == "(" {
			e.next()
			args, err := e.args(")")
			if err != nil {
				return nil, err
			}
			return &ExprNode{Kind: XCall, Text: t.text, Args: args}, nil
		}
		if t.text == "and" || t.text == "or" || t.text == "not" {
			return nil, fmt.Errorf("position %d: `%s` is missing an operand", t.pos, t.text)
		}
		return &ExprNode{Kind: XWord, Text: t.text}, nil
	case "[":
		args, err := e.args("]")
		if err != nil {
			return nil, err
		}
		return &ExprNode{Kind: XList, Args: args}, nil
	case "(":
		x, err := e.or()
		if err != nil {
			return nil, err
		}
		if c := e.next(); c.kind != ")" {
			return nil, fmt.Errorf("position %d: expected `)`", c.pos)
		}
		return x, nil
	}
	e.i--
	return nil, fmt.Errorf("position %d: expected a value, found %s", t.pos, e.describe())
}

func (e *exprParser) args(closer string) ([]*ExprNode, error) {
	var out []*ExprNode
	if e.peek().kind == closer {
		e.next()
		return out, nil
	}
	for {
		x, err := e.or()
		if err != nil {
			return nil, err
		}
		out = append(out, x)
		t := e.next()
		if t.kind == closer {
			return out, nil
		}
		if t.kind != "," {
			return nil, fmt.Errorf("position %d: expected `,` or `%s`", t.pos, closer)
		}
	}
}

// checkCalls rejects calls to anything outside the built-in set and calls with
// the wrong number of arguments.
func (p *parser) checkCalls(n *ExprNode, ex *Expr) {
	if n == nil {
		return
	}
	if n.Kind == XCall {
		want, ok := scalarFuncs[n.Text]
		if !ok {
			want, ok = listFuncs[n.Text]
		}
		switch {
		case !ok:
			p.sink.hinted(ex.Pos, "expr.function", hintFor(n.Text, funcNames()), "unknown function %q in `where:` (the built-ins are a fixed set; nothing is user-defined)", n.Text)
		case len(n.Args) != want:
			p.sink.errorf(ex.Pos, "expr.arity", "%s() takes %d argument(s), found %d", n.Text, want, len(n.Args))
		}
	}
	for _, a := range n.Args {
		p.checkCalls(a, ex)
	}
}
