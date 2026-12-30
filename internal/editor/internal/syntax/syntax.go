// Package syntax works out what each character of some code is, so the editor
// can colour it. It knows nothing about colours; those belong to the theme.
package syntax

import (
	"strings"
	"unicode"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
)

// Kind is what a character is part of.
type Kind uint8

const (
	Plain Kind = iota
	Keyword
	Type
	Function
	String
	Constant // numbers, true, null
	Comment
)

// maxBytes keeps typing responsive: the whole buffer is read again after every
// edit, which takes about 20 ms at this size (some 500 lines). Larger text is
// left plain.
const maxBytes = 16 << 10

// Highlight returns the kind of every rune, line by line. It returns nil for a
// language it does not know, which means everything is Plain.
//
// The language is an id as the judge knows it, such as "cpp" or "python3".
func Highlight(language, code string) [][]Kind {
	if language == "" || len(code) > maxBytes {
		return nil
	}
	lexer := lexers.Get(language)
	if lexer == nil {
		return nil
	}
	tokens, err := tokenise(lexer, code)
	if err != nil {
		return nil
	}
	if at := openString(tokens); at >= 0 {
		// Read it again as if the string were closed. The extra quote sits past
		// the end of its line, where the bounds check below drops it.
		if closed, err := tokenise(lexer, code[:at]+"\""+code[at:]); err == nil {
			tokens = closed
		}
	}

	lines := strings.Split(code, "\n")
	kinds := make([][]Kind, len(lines))
	for i, line := range lines {
		kinds[i] = make([]Kind, len([]rune(line)))
	}
	var stdTypes map[string]bool
	if lexer.Config().Name == "C++" {
		stdTypes = cppTypes
	}
	row, col := 0, 0
	for i, token := range tokens {
		kind := classify(tokens, i, stdTypes)
		for _, r := range token.Value {
			if r == '\n' {
				row, col = row+1, 0
				continue
			}
			// Some lexers add a line break at the end, so check the bounds.
			if row < len(kinds) && col < len(kinds[row]) {
				kinds[row][col] = kind
			}
			col++
		}
	}
	return kinds
}

func tokenise(lexer chroma.Lexer, code string) ([]chroma.Token, error) {
	it, err := lexer.Tokenise(&chroma.TokeniseOptions{State: "root"}, code)
	if err != nil {
		return nil, err
	}
	return it.Tokens(), nil
}

// openString finds a string that was started and never finished, and returns
// where its first line ends, or -1. Some lexers let one run to the end of the
// text, which would recolour everything below the cursor while a string is being
// typed. The next quote further down closes it by accident, so a "..." string
// that spans lines counts too. Triple-quoted strings are meant to.
func openString(tokens []chroma.Token) int {
	var str strings.Builder // the string so far, over as many tokens as it takes
	offset, lineEnd := 0, -1
	open := func() bool {
		s := str.String()
		return lineEnd >= 0 && strings.HasPrefix(s, "\"") && !strings.HasPrefix(s, "\"\"\"")
	}
	for _, token := range tokens {
		inString := token.Type.InSubCategory(chroma.LiteralString)
		if !inString {
			if open() {
				return lineEnd
			}
			str.Reset()
			lineEnd = -1
		} else {
			if at := strings.IndexByte(token.Value, '\n'); at >= 0 && lineEnd < 0 {
				lineEnd = offset + at
			}
			str.WriteString(token.Value)
		}
		offset += len(token.Value)
	}
	if open() {
		return lineEnd
	}
	return -1
}

func classify(tokens []chroma.Token, i int, stdTypes map[string]bool) Kind {
	token := tokens[i]
	switch token.Type {
	case chroma.KeywordType, chroma.NameClass:
		return Type
	case chroma.KeywordConstant:
		return Constant
	case chroma.OperatorWord, chroma.NameBuiltinPseudo, chroma.CommentPreproc:
		return Keyword // "not", "self", "#include"
	case chroma.CommentPreprocFile:
		return String
	case chroma.LiteralStringInterpol:
		return Plain // the braces in f"{x}"
	case chroma.NameFunction, chroma.NameDecorator:
		return Function
	}
	switch token.Type.Category() {
	case chroma.Keyword:
		return Keyword
	case chroma.Comment:
		return Comment
	case chroma.Name:
		return classifyName(tokens, i, stdTypes)
	case chroma.Literal:
		if token.Type.InSubCategory(chroma.LiteralNumber) {
			return Constant
		}
		return String
	}
	return Plain
}

// classifyName fills in what the lexers leave as just "a name". They read one
// word at a time and do not know what it refers to, so this goes by how it is
// written: a call is followed by "(", and types start with a capital.
func classifyName(tokens []chroma.Token, i int, stdTypes map[string]bool) Kind {
	name := tokens[i].Value
	first, _ := firstRune(name)
	switch {
	case name == "true" || name == "false" || unicode.IsDigit(first):
		return Constant
	case stdTypes[name]:
		return Type // checked before calls, for string(1, c)
	case unicode.IsUpper(first) && strings.IndexFunc(name, unicode.IsLower) >= 0 && before(tokens, i) != '.':
		return Type
	}
	if after(tokens, i) == '(' {
		return Function
	}
	if tokens[i].Type == chroma.NameBuiltin {
		return Type // int, str: a built-in that is not being called
	}
	return Plain
}

// cppTypes are the standard library types a solution is likely to use. C++
// writes them in lower case, so nothing else sets them apart from variables.
var cppTypes = map[string]bool{
	"vector": true, "string": true, "unordered_map": true, "unordered_set": true,
	"priority_queue": true, "deque": true, "pair": true, "multiset": true,
	"multimap": true, "bitset": true, "stringstream": true, "string_view": true,
	"size_t": true, "int64_t": true, "uint64_t": true, "int32_t": true, "uint32_t": true,
}

// before and after return the nearest character on that side of a token that is
// not a space, or 0.
func before(tokens []chroma.Token, i int) rune {
	for i--; i >= 0; i-- {
		if s := strings.TrimSpace(tokens[i].Value); s != "" {
			runes := []rune(s)
			return runes[len(runes)-1]
		}
	}
	return 0
}

func after(tokens []chroma.Token, i int) rune {
	for i++; i < len(tokens); i++ {
		if r, ok := firstRune(strings.TrimSpace(tokens[i].Value)); ok {
			return r
		}
	}
	return 0
}

func firstRune(s string) (rune, bool) {
	for _, r := range s {
		return r, true
	}
	return 0, false
}
