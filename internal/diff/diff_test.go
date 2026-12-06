package diff

import (
	"strings"
	"testing"

	"github.com/so-mahapach/envguard/internal/dotenv"
	"github.com/so-mahapach/envguard/internal/report"
)

func parse(t *testing.T, name, src string) *dotenv.File {
	t.Helper()
	f, err := dotenv.Parse(name, strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestCompare(t *testing.T) {
	env := parse(t, ".env", "A=1\nC=3\nD=4\n")
	tpl := parse(t, ".env.example", "A=\nB=\nC=\n")

	issues := Compare(env, tpl)
	if len(issues) != 2 {
		t.Fatalf("want 2 issues, got %+v", issues)
	}
	byKey := map[string]report.Issue{}
	for _, is := range issues {
		byKey[is.Key] = is
	}
	if is := byKey["B"]; is.Check != "diff/missing" || is.Severity != report.Error {
		t.Errorf("B: %+v", is)
	}
	if is := byKey["D"]; is.Check != "diff/extra" || is.Severity != report.Warning || is.Line != 3 {
		t.Errorf("D: %+v", is)
	}
}

func TestCompareInSync(t *testing.T) {
	env := parse(t, ".env", "A=1\nB=2\n")
	tpl := parse(t, ".env.example", "B=\nA=\n")
	if issues := Compare(env, tpl); len(issues) != 0 {
		t.Fatalf("got %+v", issues)
	}
}
