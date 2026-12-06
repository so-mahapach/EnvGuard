package report

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

var sample = []Issue{
	{Severity: Warning, Check: "unknown", File: "b.env", Line: 2, Key: "Z", Message: "z unknown"},
	{Severity: Error, Check: "required", File: "a.env", Line: 5, Key: "A", Message: "a missing"},
}

func TestSortCountFailed(t *testing.T) {
	issues := append([]Issue(nil), sample...)
	Sort(issues)
	if issues[0].File != "a.env" {
		t.Errorf("not sorted by file: %+v", issues)
	}
	if e, w := Count(issues); e != 1 || w != 1 {
		t.Errorf("Count = %d,%d", e, w)
	}
	if !Failed(issues, false) {
		t.Error("an error must fail the run")
	}
	if Failed(sample[:1], false) || !Failed(sample[:1], true) {
		t.Error("warnings fail only in strict mode")
	}
}

func TestPrinters(t *testing.T) {
	var b bytes.Buffer
	Text(&b, sample, false)
	if !strings.Contains(b.String(), "a.env:5") || !strings.Contains(b.String(), "1 error(s), 1 warning(s)") {
		t.Errorf("text:\n%s", b.String())
	}

	b.Reset()
	GitHub(&b, sample)
	if !strings.Contains(b.String(), "::error file=a.env,line=5,title=envguard required::a missing") {
		t.Errorf("github:\n%s", b.String())
	}

	b.Reset()
	if err := JSON(&b, nil); err != nil {
		t.Fatal(err)
	}
	var out struct{ Issues []Issue }
	if err := json.Unmarshal(b.Bytes(), &out); err != nil || out.Issues == nil {
		t.Errorf("empty JSON must have [] not null: %v\n%s", err, b.String())
	}
}
