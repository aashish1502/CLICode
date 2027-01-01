package data

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strings"
	"testing"
)

type param struct{ Name, Type string }

// signature says how to call a solution: a function, or a class when it has to
// remember things between calls. Go and C++ write its names in camelCase.
type signature struct {
	Name    string
	Params  []param
	Returns string

	Class   string
	Methods []signature
}

type problem struct {
	ID          int
	Title       string
	Difficulty  string
	Platform    string
	Tags        []string
	Description string
	Examples    []struct{ Input, Output, Explanation string }
	Constraints []string
	TestCases   []struct{ Input, ExpectedOutput string }
	CodeStubs   map[string]string
	Signature   signature
}

func read(t *testing.T, name string, into any) string {
	t.Helper()
	raw, err := fs.ReadFile(Problems(), name)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, into); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return string(raw)
}

func forEachProblem(t *testing.T, check func(t *testing.T, listed, p problem, raw string)) {
	t.Helper()
	var list []problem
	read(t, "problems_list.json", &list)
	files, _ := fs.Glob(Problems(), "*.json")
	if len(files) != len(list)+1 {
		t.Errorf("%d files for %d listed problems", len(files)-1, len(list))
	}
	for _, listed := range list {
		t.Run(fmt.Sprint(listed.ID), func(t *testing.T) {
			var p problem
			raw := read(t, fmt.Sprintf("%d.json", listed.ID), &p)
			check(t, listed, p, raw)
		})
	}
}

func TestBuiltInProblemsAreComplete(t *testing.T) {
	forEachProblem(t, func(t *testing.T, listed, p problem, _ string) {
		if p.ID != listed.ID || p.Title != listed.Title || p.Difficulty != listed.Difficulty || !slices.Equal(p.Tags, listed.Tags) {
			t.Errorf("the list has %+v, the file %d %q %s %v", listed, p.ID, p.Title, p.Difficulty, p.Tags)
		}
		if p.Description == "" || len(p.Examples) == 0 || len(p.Constraints) == 0 || len(p.TestCases) == 0 {
			t.Error("something is missing")
		}
		for _, language := range []string{"python", "cpp", "go"} {
			if p.CodeStubs[language] == "" {
				t.Errorf("no starter code for %s", language)
			}
		}
	})
}

// The problems ship inside the app, so their text has to be our own.
func TestBuiltInProblemsNameNoOtherSite(t *testing.T) {
	other := regexp.MustCompile(`(?i)leetcode|codeforces|hackerrank|https?://`)
	forEachProblem(t, func(t *testing.T, _, _ problem, raw string) {
		if found := other.FindString(raw); found != "" {
			t.Errorf("mentions %q", found)
		}
	})
}

func camel(name string) string {
	parts := strings.Split(name, "_")
	for i, p := range parts[1:] {
		parts[i+1] = strings.ToUpper(p[:1]) + p[1:]
	}
	return strings.Join(parts, "")
}

func TestSignaturesMatchTheStarterCode(t *testing.T) {
	forEachProblem(t, func(t *testing.T, _, p problem, _ string) {
		s := p.Signature
		want := map[string]string{"python": "def " + s.Name + "(", "cpp": " " + camel(s.Name) + "(", "go": "func " + camel(s.Name) + "("}
		if s.Class != "" {
			want = map[string]string{"python": "class " + s.Class + ":", "cpp": "class " + s.Class + " {", "go": "func New" + s.Class + "("}
		}
		params := slices.Clone(s.Params)
		for _, m := range s.Methods {
			params = append(params, m.Params...)
			if !strings.Contains(p.CodeStubs["python"], "def "+m.Name+"(self") {
				t.Errorf("python: no method %s", m.Name)
			}
		}
		for language, text := range want {
			code := p.CodeStubs[language]
			if !strings.Contains(code, text) {
				t.Errorf("%s: no %q", language, text)
			}
			for _, param := range params {
				if !strings.Contains(code, param.Name) {
					t.Errorf("%s: no parameter %s", language, param.Name)
				}
			}
		}
	})
}

// fits reports whether a JSON value is of one of the types a signature can use.
func fits(kind string, v any) bool {
	if item, ok := strings.CutSuffix(kind, "[]"); ok {
		list, ok := v.([]any)
		return ok && !slices.ContainsFunc(list, func(x any) bool { return !fits(item, x) })
	}
	switch kind {
	case "int":
		n, ok := v.(float64)
		return ok && n == float64(int32(n))
	case "bool":
		_, ok := v.(bool)
		return ok
	case "string":
		_, ok := v.(string)
		return ok
	case "char":
		s, ok := v.(string)
		return ok && len(s) == 1
	case "tree":
		list, ok := v.([]any)
		return ok && !slices.ContainsFunc(list, func(x any) bool { return x != nil && !fits("int", x) })
	case "void":
		return v == nil
	}
	return false
}

func TestTestCasesMatchTheSignature(t *testing.T) {
	forEachProblem(t, func(t *testing.T, _, p problem, _ string) {
		for i, tc := range p.TestCases {
			var in []any
			for _, line := range strings.Split(tc.Input, "\n") {
				var v any
				if err := json.Unmarshal([]byte(line), &v); err != nil {
					t.Fatalf("test %d: input %q: %v", i+1, line, err)
				}
				in = append(in, v)
			}
			var out any
			if err := json.Unmarshal([]byte(tc.ExpectedOutput), &out); err != nil {
				t.Fatalf("test %d: output %q: %v", i+1, tc.ExpectedOutput, err)
			}

			s := p.Signature
			check := func(what string, params []param, values []any) {
				if len(values) != len(params) {
					t.Fatalf("test %d: %s has %d values, want %d", i+1, what, len(values), len(params))
				}
				for j, param := range params {
					if !fits(param.Type, values[j]) {
						t.Errorf("test %d: %s: %v is not %s", i+1, what, values[j], param.Type)
					}
				}
			}
			if s.Class == "" {
				check("the input", s.Params, in)
				check("the output", []param{{Type: s.Returns}}, []any{out})
				continue
			}

			// A class: what to create it with, and then the calls to make.
			check("the input", s.Params, in[:len(in)-1])
			calls, results := in[len(in)-1].([]any), out.([]any)
			if len(calls) != len(results) {
				t.Fatalf("test %d: %d calls and %d results", i+1, len(calls), len(results))
			}
			for c, call := range calls {
				call := call.([]any)
				m := slices.IndexFunc(s.Methods, func(m signature) bool { return m.Name == call[0] })
				if m < 0 {
					t.Fatalf("test %d: no method %v", i+1, call[0])
				}
				check(fmt.Sprint(call), s.Methods[m].Params, call[1:])
				check(fmt.Sprint(call, " result"), []param{{Type: s.Methods[m].Returns}}, []any{results[c]})
			}
		}
	})
}
