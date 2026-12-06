// Package schema reads envguard's schema format and validates .env files
// against it.
//
// A schema has one rule per line: KEY TYPE [options...] [# description]
//
//	DATABASE_URL  url     required          # Postgres connection string
//	PORT          port    default=8080
//	NODE_ENV      enum:development,production,test  required
//	API_KEY       string  required secret minlen=32
//	LOG_LEVEL     string  pattern=^(debug|info|warn|error)$
//
// Types: string, int, float, bool, url, email, port, duration, list, enum:a,b,c
// Options: required, secret, default=V, min=N, max=N, minlen=N, maxlen=N, pattern=RE
package schema

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// Rule describes one variable.
type Rule struct {
	Key         string
	Type        string
	Enum        []string
	Required    bool
	Secret      bool
	Default     *string
	Min, Max    *float64
	MinLen      *int
	MaxLen      *int
	Pattern     *regexp.Regexp
	Description string
	Line        int
}

// Schema is an ordered list of rules.
type Schema struct {
	Path  string
	Rules []*Rule
	byKey map[string]*Rule
}

// Rule returns the rule for key, or nil.
func (s *Schema) Rule(key string) *Rule { return s.byKey[key] }

var knownTypes = map[string]bool{
	"string": true, "int": true, "float": true, "bool": true, "url": true,
	"email": true, "port": true, "duration": true, "list": true,
}

// LoadFile reads a schema from disk.
func LoadFile(path string) (*Schema, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return Load(path, f)
}

// Load reads a schema from r.
func Load(path string, r io.Reader) (*Schema, error) {
	s := &Schema{Path: path, byKey: map[string]*Rule{}}
	sc := bufio.NewScanner(r)
	lineNo := 0
	for sc.Scan() {
		lineNo++
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		errf := func(format string, a ...any) error {
			return fmt.Errorf("%s:%d: %s", path, lineNo, fmt.Sprintf(format, a...))
		}

		rule := &Rule{Line: lineNo}
		if i := strings.Index(line, " #"); i >= 0 {
			rule.Description = strings.TrimSpace(line[i+2:])
			line = strings.TrimSpace(line[:i])
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			return nil, errf("expected `KEY TYPE [options]`, got %q", line)
		}
		rule.Key = fields[0]
		if s.byKey[rule.Key] != nil {
			return nil, errf("%s is defined twice (first on line %d)", rule.Key, s.byKey[rule.Key].Line)
		}

		typ := fields[1]
		if strings.HasPrefix(typ, "enum:") {
			rule.Type = "enum"
			for _, v := range strings.Split(strings.TrimPrefix(typ, "enum:"), ",") {
				if v = strings.TrimSpace(v); v != "" {
					rule.Enum = append(rule.Enum, v)
				}
			}
			if len(rule.Enum) == 0 {
				return nil, errf("enum for %s has no values", rule.Key)
			}
		} else if knownTypes[typ] {
			rule.Type = typ
		} else {
			return nil, errf("unknown type %q for %s", typ, rule.Key)
		}

		for _, opt := range fields[2:] {
			name, val, hasVal := strings.Cut(opt, "=")
			switch {
			case name == "required" && !hasVal:
				rule.Required = true
			case name == "optional" && !hasVal:
				rule.Required = false
			case name == "secret" && !hasVal:
				rule.Secret = true
			case name == "default" && hasVal:
				v := val
				rule.Default = &v
			case (name == "min" || name == "max") && hasVal:
				n, err := strconv.ParseFloat(val, 64)
				if err != nil {
					return nil, errf("%s=%q is not a number", name, val)
				}
				if name == "min" {
					rule.Min = &n
				} else {
					rule.Max = &n
				}
			case (name == "minlen" || name == "maxlen") && hasVal:
				n, err := strconv.Atoi(val)
				if err != nil || n < 0 {
					return nil, errf("%s=%q is not a non-negative integer", name, val)
				}
				if name == "minlen" {
					rule.MinLen = &n
				} else {
					rule.MaxLen = &n
				}
			case name == "pattern" && hasVal:
				re, err := regexp.Compile(val)
				if err != nil {
					return nil, errf("bad pattern for %s: %v", rule.Key, err)
				}
				rule.Pattern = re
			default:
				return nil, errf("unknown option %q for %s", opt, rule.Key)
			}
		}
		if rule.Default != nil {
			if msg := checkValue(rule, *rule.Default); msg != "" {
				return nil, errf("default for %s is invalid: %s", rule.Key, msg)
			}
		}
		s.Rules = append(s.Rules, rule)
		s.byKey[rule.Key] = rule
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if len(s.Rules) == 0 {
		return nil, fmt.Errorf("%s: schema has no rules", path)
	}
	return s, nil
}
