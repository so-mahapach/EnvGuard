package schema

import (
	"strings"
	"testing"

	"github.com/so-mahapach/envguard/internal/dotenv"
	"github.com/so-mahapach/envguard/internal/report"
)

const testSchema = `
# app config
DATABASE_URL  url     required     # Postgres connection string
PORT          port    default=8080
NODE_ENV      enum:development,production,test  required
DEBUG         bool
API_KEY       string  required secret minlen=16
WORKERS       int     min=1 max=32
TIMEOUT       duration
ADMIN_EMAIL   email
ORIGINS       list    minlen=1
SLUG          string  pattern=^[a-z-]+$
`

func mustSchema(t *testing.T, src string) *Schema {
	t.Helper()
	s, err := Load("test.schema", strings.NewReader(src))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return s
}

func mustEnv(t *testing.T, src string) *dotenv.File {
	t.Helper()
	f, err := dotenv.Parse(".env", strings.NewReader(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return f
}

func TestValidConfigPasses(t *testing.T) {
	s := mustSchema(t, testSchema)
	env := mustEnv(t, `
DATABASE_URL=postgres://u:p@localhost:5432/app
NODE_ENV=production
DEBUG=false
API_KEY=sk_9f8a7b6c5d4e3f2a1b0c # envguard:ignore
WORKERS=4
TIMEOUT=30s
ADMIN_EMAIL=ops@example.com
ORIGINS=https://a.com, https://b.com
SLUG=my-app
`)
	if issues := s.Validate(env, Options{}); len(issues) != 0 {
		t.Fatalf("expected no issues, got %+v", issues)
	}
}

func TestValidateFindsProblems(t *testing.T) {
	s := mustSchema(t, testSchema)
	env := mustEnv(t, `
DATABASE_URL=
NODE_ENV=staging
DEBUG=maybe
API_KEY=short-secret
WORKERS=64
TIMEOUT=30
ADMIN_EMAIL=not-an-email
SLUG=Bad_Slug
PORT=99999
EXTRA=1
EXTRA=2
`)
	issues := s.Validate(env, Options{})

	want := map[string]string{ // key -> check
		"DATABASE_URL": "required",
		"NODE_ENV":     "type",
		"DEBUG":        "type",
		"API_KEY":      "type",
		"WORKERS":      "type",
		"TIMEOUT":      "type",
		"ADMIN_EMAIL":  "type",
		"SLUG":         "type",
		"PORT":         "type",
	}
	got := map[string][]string{}
	for _, is := range issues {
		got[is.Key] = append(got[is.Key], is.Check)
	}
	for key, check := range want {
		if !contains(got[key], check) {
			t.Errorf("%s: want %q issue, got %v", key, check, got[key])
		}
	}
	if !contains(got["EXTRA"], "unknown") || !contains(got["EXTRA"], "duplicate") {
		t.Errorf("EXTRA: want unknown+duplicate, got %v", got["EXTRA"])
	}

	// Secret values must never appear in messages.
	for _, is := range issues {
		if strings.Contains(is.Message, "short-secret") {
			t.Errorf("secret leaked in message: %s", is.Message)
		}
	}
}

func TestMissingRequiredAndDefaults(t *testing.T) {
	s := mustSchema(t, "A string required\nB int required default=3\n")
	issues := s.Validate(mustEnv(t, ""), Options{})
	if len(issues) != 1 || issues[0].Key != "A" || issues[0].Severity != report.Error {
		t.Fatalf("want one error for A (B has a default), got %+v", issues)
	}
}

func TestPlaceholderWarning(t *testing.T) {
	s := mustSchema(t, "TOKEN string required\n")
	issues := s.Validate(mustEnv(t, "TOKEN=changeme\n"), Options{})
	if len(issues) != 1 || issues[0].Check != "placeholder" || issues[0].Severity != report.Warning {
		t.Fatalf("want placeholder warning, got %+v", issues)
	}
}

func TestAllowUnknown(t *testing.T) {
	s := mustSchema(t, "A string\n")
	if issues := s.Validate(mustEnv(t, "A=1\nB=2\n"), Options{AllowUnknown: true}); len(issues) != 0 {
		t.Fatalf("got %+v", issues)
	}
}

func TestSchemaErrors(t *testing.T) {
	cases := map[string]string{
		"unknown type":   "A uuid\n",
		"unknown option": "A string loud\n",
		"bad min":        "A int min=ten\n",
		"bad pattern":    "A string pattern=[\n",
		"empty enum":     "A enum:\n",
		"duplicate key":  "A string\nA int\n",
		"bad default":    "A int default=abc\n",
		"missing type":   "A\n",
		"empty schema":   "# nothing\n",
	}
	for name, src := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Load("x.schema", strings.NewReader(src)); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}
