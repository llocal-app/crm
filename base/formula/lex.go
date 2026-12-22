package formula

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// A token. kind is 'n' a number, 's' text, 'a' a name, 'o' an operator or bracket, 0 the end.
type token struct {
	kind     byte
	s        string // the operator, the name, the number as written, or the text's characters
	pos, end int    // in bytes
}

var operators = []string{"||", "&&", "==", "!=", "<>", "<=", ">=", "!", "=", "<", ">", "&", "+", "-", "*", "/", "(", ")", ",", ".", "$"}

func letter(c byte) bool { return c|0x20 >= 'a' && c|0x20 <= 'z' }
func digit(c byte) bool  { return c >= '0' && c <= '9' }

func lex(src string) ([]token, error) {
	var toks []token
	for i := 0; i < len(src); {
		c := src[i]
		start := i
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' || c == '\v':
			i++
			continue
		case strings.HasPrefix(src[i:], "/*"):
			end := strings.Index(src[i+2:], "*/")
			if end < 0 {
				return nil, errAt(src, i, "this comment has no closing */.")
			}
			i += end + 4
			continue
		case letter(c):
			for i < len(src) && (letter(src[i]) || digit(src[i]) || src[i] == '_') {
				i++
			}
			toks = append(toks, token{'a', src[start:i], start, i})
		case digit(c) || c == '.' && i+1 < len(src) && digit(src[i+1]):
			for i < len(src) && digit(src[i]) {
				i++
			}
			if i+1 < len(src) && src[i] == '.' && digit(src[i+1]) {
				for i++; i < len(src) && digit(src[i]); i++ {
				}
			}
			toks = append(toks, token{'n', src[start:i], start, i})
		case c == '"' || c == '\'':
			var b strings.Builder
			for i++; ; i++ {
				if i >= len(src) {
					return nil, errAt(src, start, "this text has no closing quote.")
				}
				if src[i] == c {
					break
				}
				if src[i] == 0 {
					return nil, errAt(src, i, "\x00 cannot be used in a formula.")
				}
				if src[i] == '\\' && i+1 < len(src) {
					if r, ok := escapes[src[i+1]]; ok {
						b.WriteByte(r)
						i++
						continue
					}
				}
				b.WriteByte(src[i])
			}
			i++
			toks = append(toks, token{'s', b.String(), start, i})
		default:
			op := ""
			for _, o := range operators {
				if strings.HasPrefix(src[i:], o) {
					op = o
					break
				}
			}
			if op == "" {
				r, _ := utf8.DecodeRuneInString(src[i:])
				return nil, errAt(src, i, fmt.Sprintf("%c cannot be used in a formula.", r))
			}
			i += len(op)
			toks = append(toks, token{'o', op, start, i})
		}
	}
	return append(toks, token{pos: len(src), end: len(src)}), nil
}

var escapes = map[byte]byte{'"': '"', '\'': '\'', '\\': '\\', 'n': '\n', 't': '\t'}

// errAt is a refusal about the character at a byte offset.
func errAt(src string, at int, text string) *Error {
	n := charAt(src, at)
	return &Error{Pos: n, Text: fmt.Sprintf("Character %d: %s", n, text)}
}

// errNear is a refusal whose sentence is about something at a byte offset, without saying where.
func errNear(src string, at int, text string) *Error { return &Error{Pos: charAt(src, at), Text: text} }

// charAt counts characters from 1 to the one at a byte offset.
func charAt(src string, at int) int { return utf8.RuneCountInString(src[:at]) + 1 }
