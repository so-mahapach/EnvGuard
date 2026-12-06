package dotenv

import (
	"errors"
	"strings"
	"testing"
)

func parse(t *testing.T, src string) *File {
	t.Helper()
	f, err := Parse("test.env", strings.NewReader(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return f
}

func TestParseValues(t *testing.T) {
	src := "\xEF\xBB\xBF# comment\n" +
		"PLAIN=hello\n" +
		"export EXPORTED=yes\n" +
		"SPACED = padded   \n" +
		"INLINE=value # trailing comment\n" +
		"HASH=abc#def\n" +
		"EMPTY=\n" +
		`DQ="say \"hi\"\nnext"` + "\n" +
		`SQ='literal \n $HOME'` + "\n" +
		`MULTI="line one` + "\n" + `line two"` + "\n" +
		"AFTER=ok\n"

	f := parse(t, src)
	want := map[string]string{
		"PLAIN":    "hello",
		"EXPORTED": "yes",
		"SPACED":   "padded",
		"INLINE":   "value",
		"HASH":     "abc#def",
		"EMPTY":    "",
		"DQ":       "say \"hi\"\nnext",
		"SQ":       `literal \n $HOME`,
		"MULTI":    "line one\nline two",
		"AFTER":    "ok",
	}
	for k, v := range want {
		e, ok := f.Lookup(k)
		if !ok {
			t.Errorf("%s missing", k)
			continue
		}
		if e.Value != v {
			t.Errorf("%s = %q, want %q", k, e.Value, v)
		}
	}
	if e, _ := f.Lookup("AFTER"); e.Line != 12 {
		t.Errorf("AFTER line = %d, want 12 (multi-line values must advance line count)", e.Line)
	}
}

func TestParseErrors(t *testing.T) {
	cases := map[string]string{
		"no equals":       "JUST_A_WORD\n",
		"bad key":         "1BAD=x\n",
		"key with dash":   "MY-KEY=x\n",
		"unterminated dq": "A=\"open\n",
		"unterminated sq": "A='open\n",
	}
	for name, src := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := Parse("bad.env", strings.NewReader(src))
			var pe *ParseError
			if !errors.As(err, &pe) {
				t.Fatalf("want ParseError, got %v", err)
			}
			if pe.Line != 1 {
				t.Errorf("line = %d, want 1", pe.Line)
			}
		})
	}
}

func TestDuplicatesAndLookup(t *testing.T) {
	f := parse(t, "A=1\nB=2\nA=3\n")
	if e, _ := f.Lookup("A"); e.Value != "3" {
		t.Errorf("Lookup should return last value, got %q", e.Value)
	}
	d := f.Duplicates()
	if len(d) != 1 || d[0].Key != "A" || d[0].Line != 3 {
		t.Errorf("Duplicates = %+v", d)
	}
	if got := strings.Join(f.Keys(), ","); got != "A,B" {
		t.Errorf("Keys = %s", got)
	}
}
