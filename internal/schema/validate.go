package schema

import (
	"fmt"
	"net/mail"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/so-mahapach/envguard/internal/dotenv"
	"github.com/so-mahapach/envguard/internal/report"
)

// Options tune validation.
type Options struct {
	// AllowUnknown suppresses warnings for keys that are not in the schema.
	AllowUnknown bool
}

// Validate checks env against the schema.
func (s *Schema) Validate(env *dotenv.File, opts Options) []report.Issue {
	var issues []report.Issue
	add := func(sev report.Severity, check string, line int, key, format string, a ...any) {
		issues = append(issues, report.Issue{
			Severity: sev, Check: check, File: env.Path, Line: line, Key: key,
			Message: fmt.Sprintf(format, a...),
		})
	}

	for _, d := range env.Duplicates() {
		first, _ := firstEntry(env, d.Key)
		add(report.Warning, "duplicate", d.Line, d.Key,
			"%s is set again (first set on line %d); the last value wins", d.Key, first.Line)
	}

	for _, rule := range s.Rules {
		e, ok := env.Lookup(rule.Key)
		if !ok || e.Value == "" {
			if rule.Required && rule.Default == nil {
				what := "is missing"
				if ok {
					what = "is empty"
				}
				add(report.Error, "required", e.Line, rule.Key, "%s %s%s", rule.Key, what, describe(rule))
			}
			continue
		}
		if msg := checkValue(rule, e.Value); msg != "" {
			add(report.Error, "type", e.Line, rule.Key, "%s %s (got %s)", rule.Key, msg, show(rule, e.Value))
			continue
		}
		if rule.Required && looksLikePlaceholder(e.Value) {
			add(report.Warning, "placeholder", e.Line, rule.Key,
				"%s looks like a placeholder (%s); set a real value", rule.Key, show(rule, e.Value))
		}
	}

	if !opts.AllowUnknown {
		for _, k := range env.Keys() {
			if s.Rule(k) == nil {
				e, _ := env.Lookup(k)
				add(report.Warning, "unknown", e.Line, k, "%s is not in the schema %s", k, s.Path)
			}
		}
	}
	report.Sort(issues)
	return issues
}

// checkValue returns "" if v satisfies the rule, or a short reason it
// doesn't ("must be an integer").
func checkValue(r *Rule, v string) string {
	var num *float64
	switch r.Type {
	case "string", "list":
		// any text
	case "int":
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return "must be an integer"
		}
		f := float64(n)
		num = &f
	case "float":
		f, err := strconv.ParseFloat(v, 64)
		if err != nil {
			return "must be a number"
		}
		num = &f
	case "port":
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 65535 {
			return "must be a port number (1-65535)"
		}
		f := float64(n)
		num = &f
	case "bool":
		switch strings.ToLower(v) {
		case "true", "false", "1", "0", "yes", "no", "on", "off":
		default:
			return "must be a boolean (true/false, 1/0, yes/no, on/off)"
		}
	case "url":
		u, err := url.Parse(v)
		if err != nil || u.Scheme == "" || (u.Host == "" && u.Opaque == "" && u.Path == "") {
			return "must be a URL with a scheme (e.g. https://..., postgres://...)"
		}
	case "email":
		a, err := mail.ParseAddress(v)
		if err != nil || a.Address != v {
			return "must be an email address"
		}
	case "duration":
		if _, err := time.ParseDuration(v); err != nil {
			return "must be a duration like 30s, 5m or 1h30m"
		}
	case "enum":
		for _, ok := range r.Enum {
			if v == ok {
				return ""
			}
		}
		return "must be one of " + strings.Join(r.Enum, ", ")
	}

	if num != nil {
		if r.Min != nil && *num < *r.Min {
			return fmt.Sprintf("must be at least %v", *r.Min)
		}
		if r.Max != nil && *num > *r.Max {
			return fmt.Sprintf("must be at most %v", *r.Max)
		}
	}
	length := len([]rune(v))
	if r.Type == "list" {
		length = len(splitList(v))
	}
	unit := "characters"
	if r.Type == "list" {
		unit = "items"
	}
	if r.MinLen != nil && length < *r.MinLen {
		return fmt.Sprintf("must have at least %d %s", *r.MinLen, unit)
	}
	if r.MaxLen != nil && length > *r.MaxLen {
		return fmt.Sprintf("must have at most %d %s", *r.MaxLen, unit)
	}
	if r.Pattern != nil && !r.Pattern.MatchString(v) {
		return "must match /" + r.Pattern.String() + "/"
	}
	return ""
}

func splitList(v string) []string {
	var out []string
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

var placeholderRE = regexp.MustCompile(`(?i)^(changeme|change_me|todo|tbd|fixme|xxx+|placeholder|example|secret|password|your[_-].*|<.*>|\.\.\.)$`)

func looksLikePlaceholder(v string) bool {
	return placeholderRE.MatchString(strings.TrimSpace(v))
}

// show renders a value for messages, masking secrets.
func show(r *Rule, v string) string {
	if r.Secret {
		return mask(v)
	}
	if len(v) > 60 {
		v = v[:57] + "..."
	}
	return strconv.Quote(v)
}

func mask(v string) string {
	n := len([]rune(v))
	if n <= 4 {
		return "****"
	}
	return string([]rune(v)[:2]) + strings.Repeat("*", min(n-2, 8)) + fmt.Sprintf(" (%d chars)", n)
}

func describe(r *Rule) string {
	if r.Description == "" {
		return ""
	}
	return " — " + r.Description
}

func firstEntry(f *dotenv.File, key string) (dotenv.Entry, bool) {
	for _, e := range f.Entries {
		if e.Key == key {
			return e, true
		}
	}
	return dotenv.Entry{}, false
}
