package analyzer

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestTablesCoverAPI fails when an exported function or method of the root
// package takes a field or relation pointer and is in none of the tables. It
// walks docs/api.txt rather than the code, so an API added without an entry is
// caught here instead of at run time, where only the call that misses a probe
// fails.
//
// A method of a receiver antvet does not follow is left out too: the ModelBuilder
// ones are judged by the key and relation rules where a model's Configure is
// read, and an Expr or Window names no model a call could disagree with. A few
// functions take one without any table judging it, and are listed below so a new
// one still has to be seen.
func TestTablesCoverAPI(t *testing.T) {
	file := filepath.Join("..", "..", "..", "docs", "api.txt")

	handle, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer handle.Close()

	scanner := bufio.NewScanner(handle)

	for scanner.Scan() {
		line := scanner.Text()

		if !strings.HasPrefix(line, "ant: func ") {
			continue
		}

		sig := parseSignature(strings.TrimPrefix(line, "ant: "))

		if sig.name == "" || !takesPointer(sig.kinds) || inTable(sig) || unjudged[sig.name] {
			continue
		}

		if sig.receiver != "" && !judged(sig.receiver) {
			continue
		}

		t.Errorf(
			"func %s%s takes a field or relation pointer but is in no table",
			sig.receiver+" ",
			sig.name,
		)
	}

	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
}

// inTable reports whether the call the signature describes is in a table, by
// the name it goes under there. aggregates is no table of its own: a function
// of it still takes its field pointer from its entry in fieldFuncs.
func inTable(sig signature) bool {
	if sig.name == "" {
		return false
	}

	if sig.receiver != "" {
		_, ok := fieldMethods[sig.name]

		return ok
	}

	_, ok := fieldFuncs[sig.name]

	return ok
}

// judged reports whether antvet judges a method of the receiver at all. Those
// of a ModelBuilder are left to the key and relation rules, which judge them
// where a model's Configure is read, and an Expr or Window names no model a call
// could disagree with. Every function of the package is judged through the
// tables, so it has no receiver here.
func judged(receiver string) bool {
	switch {
	case strings.HasPrefix(receiver, "*Query["), strings.HasPrefix(receiver, "*Table["):
		return true
	case strings.HasPrefix(receiver, "*Join2["),
		strings.HasPrefix(receiver, "*Join3["),
		strings.HasPrefix(receiver, "*Join4["):
		return true
	}

	return false
}

// signature is one entry of docs/api.txt, split into its name and parameter
// types, the receiver left out.
type signature struct {
	name     string
	receiver string
	// kinds are the parameter types; variadic ones keep their "..." so they
	// can be told from a slice parameter.
	kinds []string
}

// parseSignature reads "recv) Name[T any](params) Result" into a signature.
func parseSignature(line string) signature {
	// A function of the package has no receiver, so the parenthesis that
	// follows its name opens its parameters; a method's name follows its
	// receiver's, which comes first.
	line = strings.TrimPrefix(line, "func ")
	rest, recv := line, ""

	if strings.HasPrefix(line, "(") {
		received := closingParen(line, 0)
		if received < 0 {
			return signature{}
		}

		recv = strings.TrimSpace(line[1:received])
		rest = strings.TrimSpace(line[received+1:])
	}

	open := strings.IndexByte(rest, '(')
	if open <= 0 {
		return signature{}
	}

	name := rest[:open]
	if cut := strings.IndexByte(name, '['); cut >= 0 {
		name = name[:cut]
	}

	closeAt := closingParen(rest, open)
	if closeAt < 0 {
		return signature{}
	}

	recv = strings.TrimSpace(recv)

	return signature{
		name:     name,
		receiver: typeOf(recv),
		kinds:    parameterTypes(rest[open+1 : closeAt]),
	}
}

// closingParen returns the index of the parenthesis that closes the one at
// open, counting nested ones.
func closingParen(line string, open int) int {
	depth := 0

	for i := open; i < len(line); i++ {
		switch line[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i
			}
		}
	}

	return -1
}

// parameterTypes splits a parameter list on its top-level commas, the ones
// outside parentheses, brackets and braces, and returns each parameter's type:
// the names before it dropped.
func parameterTypes(params string) []string {
	var (
		types []string
		start int
		depth int
	)

	for i := 0; i < len(params); i++ {
		switch params[i] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case ',':
			if depth == 0 {
				types = append(types, typeOf(params[start:i]))
				start = i + 1
			}
		}
	}

	return append(types, typeOf(params[start:]))
}

// typeOf returns the type of a single parameter, whose name before it dropped.
func typeOf(param string) string {
	param = strings.TrimSpace(param)
	if space := strings.IndexByte(param, ' '); space >= 0 {
		param = strings.TrimSpace(param[space+1:])
	}

	return param
}

// fieldKinds lists the parameter types that hold a field pointer and
// relationKinds those that hold a relation pointer, as ant's signatures spell
// them.
var (
	fieldKinds    = map[string]bool{"*V": true, "...*V": true}
	relationKinds = map[string]bool{
		"*[]R": true,
		"*[]T": true,
		"**R":  true,
		"**T":  true,
		"**C":  true,
	}
)

// takesPointer reports whether any of kinds is one of the two above.
func takesPointer(kinds []string) bool {
	for _, kind := range kinds {
		if fieldKinds[kind] || relationKinds[kind] {
			return true
		}
	}

	return false
}

// unjudged lists the functions that take a field pointer with no table judging
// it.
var unjudged = map[string]bool{
	"Coalesce":      true, // the value above the pointer is constant
	"CountDistinct": true,
	"DatePart":      true,
	"Lag":           true,
	"Lead":          true,
	"GenerateKey":   true, // only read at run time, from a copy of the field too
}
