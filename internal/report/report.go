// Package report holds the Issue type every check produces, plus the text
// and JSON printers the CLI uses.
package report

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
)

// Severity of an issue. Errors fail the run; warnings fail it only with
// --strict.
type Severity string

const (
	Error   Severity = "error"
	Warning Severity = "warning"
)

// Issue is one finding, tied to a file and (where known) a line.
type Issue struct {
	Severity Severity `json:"severity"`
	Check    string   `json:"check"` // e.g. "required", "type", "secret/aws-access-key"
	File     string   `json:"file"`
	Line     int      `json:"line,omitempty"`
	Key      string   `json:"key,omitempty"`
	Message  string   `json:"message"`
}

// Sort orders issues by file, line, then key so output is stable.
func Sort(issues []Issue) {
	sort.SliceStable(issues, func(i, j int) bool {
		a, b := issues[i], issues[j]
		if a.File != b.File {
			return a.File < b.File
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		return a.Key < b.Key
	})
}

// Count returns the number of errors and warnings.
func Count(issues []Issue) (errs, warns int) {
	for _, is := range issues {
		if is.Severity == Error {
			errs++
		} else {
			warns++
		}
	}
	return
}

// Failed reports whether the run should exit non-zero.
func Failed(issues []Issue, strict bool) bool {
	errs, warns := Count(issues)
	return errs > 0 || (strict && warns > 0)
}

// Text writes human-readable output. color enables ANSI colors.
func Text(w io.Writer, issues []Issue, color bool) {
	paint := func(code, s string) string {
		if !color {
			return s
		}
		return "\x1b[" + code + "m" + s + "\x1b[0m"
	}
	for _, is := range issues {
		loc := is.File
		if is.Line > 0 {
			loc = fmt.Sprintf("%s:%d", is.File, is.Line)
		}
		sev := paint("33", "warning")
		if is.Severity == Error {
			sev = paint("31", "error  ")
		}
		fmt.Fprintf(w, "%s %s %s %s\n", sev, paint("2", loc), is.Message, paint("2", "["+is.Check+"]"))
	}
	errs, warns := Count(issues)
	if errs == 0 && warns == 0 {
		fmt.Fprintln(w, paint("32", "✓ no problems found"))
		return
	}
	fmt.Fprintf(w, "\n%d error(s), %d warning(s)\n", errs, warns)
}

// GitHub writes workflow commands so issues show up as annotations on the
// pull request diff.
func GitHub(w io.Writer, issues []Issue) {
	for _, is := range issues {
		level := "warning"
		if is.Severity == Error {
			level = "error"
		}
		fmt.Fprintf(w, "::%s file=%s,line=%d,title=envguard %s::%s\n",
			level, is.File, max(is.Line, 1), is.Check, is.Message)
	}
	Text(w, issues, false)
}

// JSON writes {"issues": [...], "errors": n, "warnings": n}.
func JSON(w io.Writer, issues []Issue) error {
	if issues == nil {
		issues = []Issue{}
	}
	errs, warns := Count(issues)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(struct {
		Issues   []Issue `json:"issues"`
		Errors   int     `json:"errors"`
		Warnings int     `json:"warnings"`
	}{issues, errs, warns})
}
