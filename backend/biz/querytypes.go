package biz

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

// 查询DSL条件结构体
// 用于简单条件拼接
// 复杂表达式用 Expr AST

type QueryCond struct {
	Field string
	Op    string
	Value string
}

// 复杂DSL表达式AST结构体
// 用于递归生成SQL

type Expr interface{}

type AndExpr struct {
	Left, Right Expr
}
type OrExpr struct {
	Left, Right Expr
}
type NotExpr struct {
	Inner Expr
}
type CondExpr struct {
	Field string
	Op    string      // =, !=, ~, IN, NOT IN, >, <, >=, <=
	Value interface{} // string or []string
}

// Token类型

// TokenType 定义
// 用于DSL分词和解析

type TokenType int

const (
	TokenEOF TokenType = iota
	TokenIdent
	TokenString
	TokenNumber
	TokenLParen // (
	TokenRParen // )
	TokenComma  // ,
	TokenAnd    // &&
	TokenOr     // ||
	TokenNot    // !
	TokenEq     // =
	TokenNeq    // !=
	TokenLike   // ~
	TokenIn     // IN
	TokenNotIn  // NOT IN
	TokenGt     // >
	TokenLt     // <
	TokenGte    // >=
	TokenLte    // <=
)

type Token struct {
	Type  TokenType
	Value string
}

// TokenType转字符串
func (tt TokenType) String() string {
	switch tt {
	case TokenEOF:
		return "EOF"
	case TokenIdent:
		return "Ident"
	case TokenString:
		return "String"
	case TokenNumber:
		return "Number"
	case TokenLParen:
		return "("
	case TokenRParen:
		return ")"
	case TokenComma:
		return ","
	case TokenAnd:
		return "&&"
	case TokenOr:
		return "||"
	case TokenNot:
		return "!"
	case TokenEq:
		return "="
	case TokenNeq:
		return "!="
	case TokenLike:
		return "~"
	case TokenIn:
		return "IN"
	case TokenNotIn:
		return "NOT IN"
	case TokenGt:
		return ">"
	case TokenLt:
		return "<"
	case TokenGte:
		return ">="
	case TokenLte:
		return "<="
	}
	return "?"
}

// ParseQueryDSL 解析DSL字符串为简单条件数组
func ParseQueryDSL(query string) ([]QueryCond, error) {
	var conds []QueryCond
	for _, part := range strings.Split(query, "&&") {
		part = strings.TrimSpace(part)
		re := regexp.MustCompile(`([\w\.]+)\s*(=|==)\s*"(.*?)"`)
		match := re.FindStringSubmatch(part)
		if len(match) == 4 {
			conds = append(conds, QueryCond{
				Field: match[1],
				Op:    match[2],
				Value: match[3],
			})
		}
	}
	return conds, nil
}

// Tokenizer 分词器
func Tokenize(input string) ([]Token, error) {
	runes := []rune(input)
	var tokens []Token
	i := 0
	skipWhitespace := func() {
		for i < len(runes) && unicode.IsSpace(runes[i]) {
			i++
		}
	}

	for i < len(runes) {
		skipWhitespace()
		if i >= len(runes) {
			break
		}
		ch := runes[i]
		// 标点
		switch ch {
		case '(':
			tokens = append(tokens, Token{TokenLParen, "("})
			i++
			continue
		case ')':
			tokens = append(tokens, Token{TokenRParen, ")"})
			i++
			continue
		case ',':
			tokens = append(tokens, Token{TokenComma, ","})
			i++
			continue
		}
		// 双字符运算符
		if i+1 < len(runes) {
			if runes[i] == '&' && runes[i+1] == '&' {
				tokens = append(tokens, Token{TokenAnd, "&&"})
				i += 2
				continue
			}
			if runes[i] == '|' && runes[i+1] == '|' {
				tokens = append(tokens, Token{TokenOr, "||"})
				i += 2
				continue
			}
			if runes[i] == '!' && runes[i+1] == '=' {
				tokens = append(tokens, Token{TokenNeq, "!="})
				i += 2
				continue
			}
			if runes[i] == '>' && runes[i+1] == '=' {
				tokens = append(tokens, Token{TokenGte, ">="})
				i += 2
				continue
			}
			if runes[i] == '<' && runes[i+1] == '=' {
				tokens = append(tokens, Token{TokenLte, "<="})
				i += 2
				continue
			}
		}
		// 单字符运算符
		if ch == '=' {
			tokens = append(tokens, Token{TokenEq, "="})
			i++
			continue
		}
		if ch == '>' {
			tokens = append(tokens, Token{TokenGt, ">"})
			i++
			continue
		}
		if ch == '<' {
			tokens = append(tokens, Token{TokenLt, "<"})
			i++
			continue
		}
		if ch == '~' {
			tokens = append(tokens, Token{TokenLike, "~"})
			i++
			continue
		}
		if ch == '!' {
			tokens = append(tokens, Token{TokenNot, "!"})
			i++
			continue
		}
		// 关键字IN/NOT IN
		if i+1 < len(runes) && (runes[i] == 'I' || runes[i] == 'i') && (runes[i+1] == 'N' || runes[i+1] == 'n') {
			j := i + 2
			if j < len(runes) && unicode.IsLetter(runes[j]) {
				// 不是IN
			} else {
				tokens = append(tokens, Token{TokenIn, "IN"})
				i += 2
				continue
			}
		}
		if i+5 < len(runes) && (string(runes[i:i+6]) == "NOT IN" || string(runes[i:i+6]) == "not in") {
			tokens = append(tokens, Token{TokenNotIn, "NOT IN"})
			i += 6
			continue
		}
		// 字符串
		if ch == '"' {
			j := i + 1
			for j < len(runes) && runes[j] != '"' {
				if runes[j] == '\\' && j+1 < len(runes) {
					j += 2
				} else {
					j++
				}
			}
			if j < len(runes) {
				val := string(runes[i+1 : j])
				tokens = append(tokens, Token{TokenString, val})
				i = j + 1
				continue
			} else {
				return nil, fmt.Errorf("unterminated string")
			}
		}
		// 标识符/字段
		if unicode.IsLetter(ch) || ch == '_' {
			j := i + 1
			for j < len(runes) && (unicode.IsLetter(runes[j]) || unicode.IsDigit(runes[j]) || runes[j] == '_' || runes[j] == '.') {
				j++
			}
			val := string(runes[i:j])
			tokens = append(tokens, Token{TokenIdent, val})
			i = j
			continue
		}
		// 数字
		if unicode.IsDigit(ch) {
			j := i + 1
			for j < len(runes) && unicode.IsDigit(runes[j]) {
				j++
			}
			val := string(runes[i:j])
			tokens = append(tokens, Token{TokenNumber, val})
			i = j
			continue
		}
		return nil, fmt.Errorf("unrecognized character: %c", ch)
	}
	tokens = append(tokens, Token{TokenEOF, ""})
	return tokens, nil
}

// Parser 递归下降表达式解析器
// 支持优先级：括号 > NOT > AND > OR
// 支持 IN, NOT IN, !=, =, ~, >, <, >=, <=
type parser struct {
	tokens []Token
	pos    int
}

func (p *parser) peek() Token {
	if p.pos < len(p.tokens) {
		return p.tokens[p.pos]
	}
	return Token{TokenEOF, ""}
}

func (p *parser) next() Token {
	tok := p.peek()
	p.pos++
	return tok
}

func (p *parser) expect(tt TokenType) Token {
	tok := p.next()
	if tok.Type != tt {
		panic("syntax error: expected " + tt.String() + ", got " + tok.Value)
	}
	return tok
}

// ParseExpr 入口
func ParseExpr(tokens []Token) (expr Expr, err error) {
	// 空查询:返回 nil 表示不加条件
	if len(tokens) == 0 || (len(tokens) == 1 && tokens[0].Type == TokenEOF) {
		return nil, nil
	}
	p := &parser{tokens: tokens}
	defer func() {
		// 语法错误必须返回错误,不能退化成「无条件」导致返回全部资产
		if r := recover(); r != nil {
			expr = nil
			err = QueryErrorf("query syntax error: %v", r)
		}
	}()
	expr = p.parseOr()
	if t := p.peek(); t.Type != TokenEOF {
		return nil, QueryErrorf("query syntax error: unexpected trailing input %q", t.Value)
	}
	return expr, nil
}

// or_expr := and_expr { '||' and_expr }
func (p *parser) parseOr() Expr {
	left := p.parseAnd()
	for p.peek().Type == TokenOr {
		p.next()
		right := p.parseAnd()
		left = &OrExpr{Left: left, Right: right}
	}
	return left
}

// and_expr := not_expr { '&&' not_expr }
func (p *parser) parseAnd() Expr {
	left := p.parseNot()
	for p.peek().Type == TokenAnd {
		p.next()
		right := p.parseNot()
		left = &AndExpr{Left: left, Right: right}
	}
	return left
}

// not_expr := [ '!' ] primary
func (p *parser) parseNot() Expr {
	if p.peek().Type == TokenNot {
		p.next()
		return &NotExpr{Inner: p.parsePrimary()}
	}
	return p.parsePrimary()
}

// primary := '(' or_expr ')' | cond_expr
func (p *parser) parsePrimary() Expr {
	tok := p.peek()
	if tok.Type == TokenLParen {
		p.next()
		expr := p.parseOr()
		p.expect(TokenRParen)
		return expr
	}
	return p.parseCond()
}

// cond_expr := ident op value | ident IN (value,...) | ident NOT IN (value,...)
func (p *parser) parseCond() Expr {
	field := p.expect(TokenIdent).Value
	tok := p.peek()
	var op string
	var val interface{}
	if tok.Type == TokenIn || tok.Type == TokenNotIn {
		op = tok.Value
		p.next()
		p.expect(TokenLParen)
		var vals []string
		for {
			vt := p.next()
			if vt.Type != TokenString && vt.Type != TokenNumber {
				panic("expected a string or number in the IN list, got: " + vt.Value)
			}
			vals = append(vals, vt.Value)
			if p.peek().Type == TokenComma {
				p.next()
				continue
			}
			break
		}
		p.expect(TokenRParen)
		val = vals
	} else {
		tok = p.next()
		switch tok.Type {
		case TokenEq:
			op = "="
		case TokenNeq:
			op = "!="
		case TokenLike:
			op = "~"
		case TokenGt:
			op = ">"
		case TokenLt:
			op = "<"
		case TokenGte:
			op = ">="
		case TokenLte:
			op = "<="
		default:
			panic("unknown operator: " + tok.Value)
		}
		// 支持字符串或数字
		valTok := p.next()
		if valTok.Type == TokenString || valTok.Type == TokenNumber {
			val = valTok.Value
		} else {
			panic("expected a value, got: " + valTok.Value)
		}
	}
	return &CondExpr{Field: field, Op: op, Value: val}
}

// assetColumns assets 表上可直接查询的列
var assetColumns = map[string]bool{
	"id": true, "ip": true, "domain": true, "status": true, "hash": true, "tags": true,
	"create_time": true, "update_time": true, "country_code": true, "province": true, "country": true,
}

// dslAliasFields DSL 中带点号的内置字段(映射到 context JSON)
var dslAliasFields = map[string]bool{"ip.port": true, "web.title": true, "web.similar_icon": true}

var contextKeyRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}$`)

// IsContextField 字段是否落在 context JSON 上(需要限制分页量)
func IsContextField(field string) bool {
	return !assetColumns[field]
}

// IsSafeQuery 校验查询字段:列名、内置别名或合法的 context 键;拒绝空条件
func IsSafeQuery(conds []QueryCond) bool {
	for _, cond := range conds {
		if cond.Field == "" {
			return false
		}
		if !assetColumns[cond.Field] && !dslAliasFields[cond.Field] && !contextKeyRe.MatchString(cond.Field) {
			return false
		}
	}
	return true
}

// 区域树结构体
// 用于资产统计和地理分布

type RegionNode struct {
	Id       string        `json:"id"`
	Name     string        `json:"name"`
	Num      int           `json:"num"`
	Icon     string        `json:"icon"`
	Children []*RegionNode `json:"children"`
}

type YearStat struct {
	Name string `json:"name"`
	Num  int64  `json:"num"`
}

type NameNumStat struct {
	Name string `json:"name"`
	Num  int64  `json:"num"`
}

type DailyStat struct {
	Date  string `json:"date"`
	Count int64  `json:"count"`
}

type MonthlyStat struct {
	Month string `json:"month"`
	Count int64  `json:"count"`
}

type YearlyStat struct {
	Year  string `json:"year"`
	Count int64  `json:"count"`
}

type CountryStat struct {
	Country     string `json:"country"`
	CountryCode string `json:"country_code"`
	Count       int64  `json:"count"`
	Icon        string `json:"icon"`
}

type ProvinceStat struct {
	Province string `json:"province"`
	Country  string `json:"country"`
	Count    int64  `json:"count"`
}

type WorldMapItem struct {
	Name  string `json:"name"`
	Value int64  `json:"value"`
	Code  string `json:"code"`
}

type PortStat struct {
	Port  string `json:"port"`
	Count int64  `json:"count"`
	Risk  string `json:"risk"`
}

type ProtocolStat struct {
	Protocol string `json:"protocol"`
	Count    int64  `json:"count"`
}

type ComponentStat struct {
	Component string `json:"component"`
	Count     int64  `json:"count"`
	Version   string `json:"version"`
}

type VulnStat struct {
	Type  string `json:"type"`
	Count int64  `json:"count"`
	Level string `json:"level"`
}

type Activity struct {
	Time   string `json:"time"`
	Action string `json:"action"`
	Asset  string `json:"asset"`
	IP     string `json:"ip"`
}

// QueryError DSL 语法/字段错误(返回 400,而不是 500)
type QueryError struct{ Msg string }

func (e *QueryError) Error() string { return e.Msg }

func QueryErrorf(format string, a ...any) error {
	return &QueryError{Msg: fmt.Sprintf(format, a...)}
}
