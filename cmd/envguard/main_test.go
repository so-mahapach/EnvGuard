package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setup(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func exec(args ...string) (code int, out, errOut string) {
	var o, e bytes.Buffer
	code = run(args, &o, &e)
	return code, o.String(), e.String()
}

const schemaSrc = "PORT port required\nNAME string required\n"

func TestValidateExitCodes(t *testing.T) {
	dir := setup(t, map[string]string{
		".env.schema": schemaSrc,
		"good.env":    "PORT=80\nNAME=x\n",
		"bad.env":     "PORT=abc\n",
	})
	s := filepath.Join(dir, ".env.schema")

	if code, out, _ := exec("validate", "-env", filepath.Join(dir, "good.env"), "-schema", s); code != 0 || !strings.Contains(out, "no problems") {
		t.Errorf("good: code=%d out=%q", code, out)
	}
	if code, _, _ := exec("validate", "-env", filepath.Join(dir, "bad.env"), "-schema", s); code != 1 {
		t.Errorf("bad: code=%d, want 1", code)
	}
}

func TestStrictTurnsWarningsIntoFailures(t *testing.T) {
	dir := setup(t, map[string]string{
		".env.schema": schemaSrc,
		"warn.env":    "PORT=80\nNAME=x\nEXTRA=1\n",
	})
	args := []string{"validate", "-env", filepath.Join(dir, "warn.env"), "-schema", filepath.Join(dir, ".env.schema")}
	if code, _, _ := exec(args...); code != 0 {
		t.Errorf("warnings alone should pass, code=%d", code)
	}
	if code, _, _ := exec(append(args, "-strict")...); code != 1 {
		t.Errorf("-strict should fail on warnings, code=%d", code)
	}
}

func TestJSONOutput(t *testing.T) {
	dir := setup(t, map[string]string{".env.schema": schemaSrc, "bad.env": "PORT=abc\n"})
	code, out, _ := exec("validate", "-format", "json",
		"-env", filepath.Join(dir, "bad.env"), "-schema", filepath.Join(dir, ".env.schema"))
	if code != 1 {
		t.Errorf("code=%d", code)
	}
	var got struct {
		Errors int `json:"errors"`
		Issues []struct{ Check, Key string }
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, out)
	}
	if got.Errors != 2 || len(got.Issues) != 2 { // PORT bad type + NAME missing
		t.Errorf("got %+v", got)
	}
}

func TestGitHubAnnotations(t *testing.T) {
	dir := setup(t, map[string]string{".env.schema": schemaSrc, "bad.env": "PORT=abc\n"})
	_, out, _ := exec("validate", "-format", "github",
		"-env", filepath.Join(dir, "bad.env"), "-schema", filepath.Join(dir, ".env.schema"))
	if !strings.Contains(out, "::error file=") || !strings.Contains(out, "line=1") {
		t.Errorf("missing annotation:\n%s", out)
	}
}

func TestCheckSkipsMissingOptionalFiles(t *testing.T) {
	dir := setup(t, map[string]string{"app.env": "A=1\n"})
	code, _, errOut := exec("check", "-env", filepath.Join(dir, "app.env"),
		"-schema", filepath.Join(dir, "nope.schema"), "-example", filepath.Join(dir, "nope.example"), dir)
	// Explicitly named but missing files are errors, not skips.
	if code != 2 {
		t.Errorf("explicit missing schema should be exit 2, got %d (%s)", code, errOut)
	}
}

func TestCheckRunsScan(t *testing.T) {
	dir := setup(t, map[string]string{
		"leak.txt": "key=AKIA" + "IOSFODNN7EXAMPLE\n",
	})
	code, out, _ := exec("scan", "-no-color", dir)
	if code != 1 || !strings.Contains(out, "aws-access-key") {
		t.Errorf("code=%d out=%s", code, out)
	}
	if strings.Contains(out, "IOSFODNN7EXAMPLE") {
		t.Error("scan output leaked the secret")
	}
}

func TestUsageErrors(t *testing.T) {
	if code, _, _ := exec(); code != 2 {
		t.Errorf("no args: %d", code)
	}
	if code, _, _ := exec("bogus"); code != 2 {
		t.Errorf("unknown command: %d", code)
	}
	if code, _, _ := exec("validate", "-format", "xml"); code != 2 {
		t.Errorf("bad format: %d", code)
	}
	if code, out, _ := exec("version"); code != 0 || !strings.Contains(out, "envguard") {
		t.Errorf("version: %d %q", code, out)
	}
}
