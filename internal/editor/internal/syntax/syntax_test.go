package syntax

import (
	"fmt"
	"strings"
	"testing"
)

// kindOf returns the kind of the first place word appears, checking that the
// whole word has it.
func kindOf(t *testing.T, language, code, word string) Kind {
	t.Helper()
	kinds := Highlight(language, code)
	for row, line := range strings.Split(code, "\n") {
		at := strings.Index(line, word)
		if at < 0 {
			continue
		}
		at = len([]rune(line[:at]))
		kind := kinds[row][at]
		for _, k := range kinds[row][at : at+len([]rune(word))] {
			if k != kind {
				t.Errorf("%s: %q is not all one kind", language, word)
			}
		}
		return kind
	}
	t.Fatalf("%q is not in the code", word)
	return Plain
}

func TestHighlight(t *testing.T) {
	code := map[string]string{
		"python": "class Solution:\n    def twoSum(self, nums: List[int]):\n        \"\"\"first\n        second\"\"\"\n        for i in enumerate(nums): # memo\n            seen = {}\n            return not ListNode(42, None, \"text\").next",
		"cpp":    "#include <map>\nclass Solution {\n    vector<int> twoSum(string s) {\n        int count = nums.size(); // note\n        /* first\n second */\n        return {nullptr, true, 1.5, \"text\"};",
		"java":   "class Solution {\n    public int[] twoSum(int[] nums) {\n        Map<Integer, Boolean> seen = new HashMap<>();\n        seen.put(42, \"text\"); // note\n        return null;",
		"go":     "func twoSum(nums []int, t *ListNode) {\n\tx := math.MaxInt\n\tfmt.Println(`first\nsecond`, nil, 42) // note\n\treturn",
	}
	tests := []struct {
		language, word string
		want           Kind
	}{
		{"python", "class", Keyword}, {"python", "Solution", Type}, {"python", "twoSum", Function},
		{"python", "self", Keyword}, {"python", "nums", Plain}, {"python", "List", Type}, {"python", "int", Type},
		{"python", "first", String}, {"python", "second", String}, {"python", "enumerate", Function},
		{"python", "# memo", Comment}, {"python", "not", Keyword}, {"python", "ListNode", Type},
		{"python", "42", Constant}, {"python", "None", Constant}, {"python", "\"text\"", String}, {"python", "next", Plain},

		{"cpp", "#include", Keyword}, {"cpp", "<map>", String}, {"cpp", "vector", Type}, {"cpp", "string", Type},
		{"cpp", "twoSum", Function}, {"cpp", "count", Plain}, {"cpp", "size", Function}, {"cpp", "// note", Comment},
		{"cpp", "second", Comment}, {"cpp", "true", Constant}, {"cpp", "1.5", Constant},

		{"java", "public", Keyword}, {"java", "twoSum", Function}, {"java", "Integer", Type}, {"java", "seen", Plain},
		{"java", "HashMap", Type}, {"java", "put", Function}, {"java", "42", Constant}, {"java", "null", Constant},

		{"go", "func", Keyword}, {"go", "twoSum", Function}, {"go", "ListNode", Type}, {"go", "MaxInt", Plain},
		{"go", "Println", Function}, {"go", "second", String}, {"go", "nil", Constant}, {"go", "return", Keyword},
	}
	for _, tt := range tests {
		if got := kindOf(t, tt.language, code[tt.language], tt.word); got != tt.want {
			t.Errorf("%s: %q is kind %d, want %d", tt.language, tt.word, got, tt.want)
		}
	}
}

// A string is unfinished for as long as it takes to type it. The lines below
// must not change colour meanwhile.
func TestAnUnfinishedStringStopsAtItsLine(t *testing.T) {
	for language, code := range map[string]string{
		"python": "x = \"abc\nreturn 1", "cpp": "x = \"abc\nreturn 1;",
		"java": "x = \"abc\nreturn 1;", "go": "x := \"abc\nreturn 1",
		"swift": "x = \"abc\nreturn 1", "rust": "x = \"abc\nreturn 1;",
		"kotlin": "x = \"abc\nreturn 1", "ruby": "x = \"abc\nreturn 1",
	} {
		if got := kindOf(t, language, code+"\ny = \"d\"", "return"); got != Keyword {
			t.Errorf("%s: with another string below, return is kind %d, want Keyword", language, got)
		}
		if got := kindOf(t, language, code, "return"); got != Keyword {
			t.Errorf("%s: return is kind %d, want Keyword", language, got)
		}
	}
}

// The result is indexed by row and column, so its shape must match any text.
func TestTheResultMatchesTheText(t *testing.T) {
	for _, language := range []string{"python", "python3", "cpp", "java", "go", "rust", "kotlin", "javascript"} {
		for _, code := range []string{"", "\n", "\n\n", "x", "x\n", "\"é日本\" // 日\n\tx", "'''", "/*", "\"", "a\x00\xffb", "\\"} {
			kinds := Highlight(language, code)
			lines := strings.Split(code, "\n")
			if len(kinds) != len(lines) {
				t.Errorf("%s %q: %d lines, want %d", language, code, len(kinds), len(lines))
				continue
			}
			for i := range lines {
				if len(kinds[i]) != len([]rune(lines[i])) {
					t.Errorf("%s %q: line %d has %d kinds", language, code, i, len(kinds[i]))
				}
			}
		}
	}
}

func TestUnknownLanguagesAndHugeTextArePlain(t *testing.T) {
	if Highlight("nobody-has-heard-of-this", "return 1") != nil || Highlight("", "return 1") != nil {
		t.Error("an unknown language was coloured")
	}
	if Highlight("python", strings.Repeat("return 1\n", 10000)) != nil {
		t.Error("text this large should be left plain")
	}
}

func BenchmarkHighlight(b *testing.B) {
	const solution = "    def longest(self, s: str) -> int:\n        seen = {}  # last index\n        best = left = 0\n" +
		"        for right, c in enumerate(s):\n            if c in seen and seen[c] >= left:\n                left = seen[c] + 1\n" +
		"            seen[c] = right\n            best = max(best, right - left + 1)\n        return best\n\n"
	for _, lines := range []int{50, 200, 500} {
		code := "class Solution:\n" + strings.Repeat(solution, lines/10)
		b.Run(fmt.Sprintf("%d_lines_%d_bytes", lines, len(code)), func(b *testing.B) {
			for b.Loop() {
				Highlight("python", code)
			}
		})
	}
}
