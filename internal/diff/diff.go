// Package diff compares a real .env file with a template such as
// .env.example and reports keys that drifted apart.
package diff

import (
	"fmt"

	"github.com/so-mahapach/envguard/internal/dotenv"
	"github.com/so-mahapach/envguard/internal/report"
)

// Compare reports keys that are in the template but missing from env
// (errors: the app will likely break) and keys in env that the template
// doesn't know about (warnings: the template is probably out of date).
func Compare(env, template *dotenv.File) []report.Issue {
	var issues []report.Issue

	for _, k := range template.Keys() {
		if _, ok := env.Lookup(k); !ok {
			t, _ := template.Lookup(k)
			issues = append(issues, report.Issue{
				Severity: report.Error, Check: "diff/missing", File: env.Path, Key: k,
				Message: fmt.Sprintf("%s is in %s (line %d) but missing from %s", k, template.Path, t.Line, env.Path),
			})
		}
	}
	for _, k := range env.Keys() {
		if _, ok := template.Lookup(k); !ok {
			e, _ := env.Lookup(k)
			issues = append(issues, report.Issue{
				Severity: report.Warning, Check: "diff/extra", File: env.Path, Line: e.Line, Key: k,
				Message: fmt.Sprintf("%s is in %s but not documented in %s", k, env.Path, template.Path),
			})
		}
	}
	report.Sort(issues)
	return issues
}
