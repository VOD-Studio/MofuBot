package main

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"strconv"
	"strings"
	"unicode"

	"github.com/VOD-Studio/mofubot/sdk/plugin"
)

const (
	maxExpressionBytes = 512
	maxParentheses     = 32
)

var (
	mathSymbols   = strings.NewReplacer("×", "*", "÷", "/", "−", "-", "（", "(", "）", ")", "＋", "+", "－", "-", "＊", "*", "／", "/")
	errExpression = errors.New("请写一个四则运算式，例如 /calc (2+3)*4")
	errNonFinite  = errors.New("数值超出了可计算范围")
)

type calculator struct{ rest string }

func calculateCommand(_ context.Context, args string, _ plugin.Scope) (plugin.Result, error) {
	return calculate(args)
}

func calculateTool(_ context.Context, raw json.RawMessage, _ plugin.Scope) (plugin.Result, error) {
	var input struct{ Expression string }
	if err := decodeToolArguments(raw, &input); err != nil {
		return plugin.Result{}, err
	}
	return calculate(input.Expression)
}

func calculate(input string) (plugin.Result, error) {
	if len(input) > maxExpressionBytes {
		return plugin.Result{}, errors.New("算式太长了")
	}
	p := calculator{rest: mathSymbols.Replace(input)}
	value, err := p.expression(1, 0)
	if err != nil {
		return plugin.Result{}, err
	}
	if p.rest != "" {
		return plugin.Result{}, errExpression
	}
	return plugin.Result{Text: formatNumber(value)}, nil
}

func (p *calculator) peek() byte {
	p.rest = strings.TrimLeftFunc(p.rest, unicode.IsSpace)
	if p.rest == "" {
		return 0
	}
	return p.rest[0]
}

// 右侧只接收优先级更高的运算，保证同级运算从左到右。
func (p *calculator) expression(minPrecedence, depth int) (float64, error) {
	value, err := p.operand(depth)
	if err != nil {
		return 0, err
	}
	for {
		op := p.peek()
		precedence := 0
		switch op {
		case '+', '-':
			precedence = 1
		case '*', '/':
			precedence = 2
		}
		if precedence < minPrecedence {
			return value, nil
		}
		p.rest = p.rest[1:]
		right, err := p.expression(precedence+1, depth)
		if err != nil {
			return 0, err
		}
		switch op {
		case '+':
			value += right
		case '-':
			value -= right
		case '*':
			value *= right
		case '/':
			if right == 0 {
				return 0, errors.New("不能除以零")
			}
			value /= right
		}
		if !finite(value) {
			return 0, errNonFinite
		}
	}
}

func (p *calculator) operand(depth int) (float64, error) {
	negative := false
	op := p.peek()
	for op == '+' || op == '-' {
		if op == '-' {
			negative = !negative
		}
		p.rest = p.rest[1:]
		op = p.peek()
	}

	var value float64
	if op == '(' {
		if depth >= maxParentheses {
			return 0, errors.New("括号嵌套太深了")
		}
		p.rest = p.rest[1:]
		var err error
		value, err = p.expression(1, depth+1)
		if err != nil {
			return 0, err
		}
		if p.peek() != ')' {
			return 0, errors.New("缺少右括号")
		}
		p.rest = p.rest[1:]
	} else {
		end := decimalEnd(p.rest)
		if end == 0 {
			return 0, errExpression
		}
		var err error
		value, err = parseNumber(p.rest[:end])
		if err != nil {
			return 0, err
		}
		p.rest = p.rest[end:]
	}
	if negative {
		value = -value
	}
	return value, nil
}

// decimalEnd 找出开头的十进制数，允许带符号和指数。
func decimalEnd(s string) int {
	if s == "" {
		return 0
	}
	i := 0
	if s[i] == '+' || s[i] == '-' {
		i++
	}
	start := i
	i = skipDigits(s, i)
	hasDigits := i > start
	if i < len(s) && s[i] == '.' {
		i++
		start = i
		i = skipDigits(s, i)
		hasDigits = hasDigits || i > start
	}
	if !hasDigits {
		return 0
	}
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		i++
		if i < len(s) && (s[i] == '+' || s[i] == '-') {
			i++
		}
		start = i
		i = skipDigits(s, i)
		if i == start {
			return 0
		}
	}
	return i
}

func skipDigits(s string, i int) int {
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	return i
}

func parseNumber(s string) (float64, error) {
	value, err := strconv.ParseFloat(s, 64)
	if err != nil || !finite(value) {
		return 0, errNonFinite
	}
	return value, nil
}

func finite(value float64) bool {
	return !math.IsInf(value, 0) && !math.IsNaN(value)
}

func formatNumber(value float64) string {
	if value == 0 {
		return "0"
	}
	// 大数保留足够位数，避免舍入后丢失整数精度或超出有限范围。
	if math.Abs(value) >= 1e15 {
		return strconv.FormatFloat(value, 'g', -1, 64)
	}
	return strconv.FormatFloat(value, 'g', 15, 64)
}
