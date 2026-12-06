package scan

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, dir, name, content string) {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestPathsFindsSecrets(t *testing.T) {
	dir := t.TempDir()
	// Fake tokens assembled at runtime so this test file itself stays clean.
	aws := "AKIA" + "IOSFODNN7EXAMPLE"
	gh := "ghp_" + strings.Repeat("a1B2", 9)
	write(t, dir, "config.env", "AWS_KEY="+aws+"\nPORT=8080\n")
	write(t, dir, "src/deploy.sh", "export TOKEN="+gh+"\n")
	write(t, dir, "db.env", "DATABASE_URL=postgres://admin:hunter2pass@db.internal:5432/app\n") // envguard:ignore
	write(t, dir, "key.pem", "-----BEGIN RSA PRIVATE KEY-----\nabc\n")                          // envguard:ignore
	write(t, dir, "app.env", "API_SECRET=Zk3pQ9vLx2Rm8TnW4yBd7HcJ1sUeAo6G\n")

	issues, err := Paths([]string{dir}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	checks := map[string]bool{}
	for _, is := range issues {
		checks[is.Check] = true
		for _, leak := range []string{aws, gh, "hunter2pass", "Zk3pQ9vLx2Rm8TnW4yBd7HcJ1sUeAo6G"} {
			if strings.Contains(is.Message, leak) {
				t.Errorf("message leaks secret: %s", is.Message)
			}
		}
	}
	for _, want := range []string{
		"secret/aws-access-key", "secret/github-token", "secret/url-credentials",
		"secret/private-key", "secret/high-entropy",
	} {
		if !checks[want] {
			t.Errorf("missing finding %s (got %v)", want, checks)
		}
	}
}

func TestPathsIgnoresSafeThings(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, ".env.example", "API_KEY=AKIA"+"IOSFODNN7EXAMPLE\n")                        // template file
	write(t, dir, "node_modules/x/leak.env", "K=AKIA"+"IOSFODNN7EXAMPLE\n")                   // skipped dir
	write(t, dir, "ok.env", "PASSWORD=${DB_PASSWORD}\nSECRET_KEY=changeme\nPORT=1\n")         // refs / short
	write(t, dir, "ign.env", "K=AKIA"+"IOSFODNN7EXAMPLE # envguard:ignore\n")                 // opt-out
	write(t, dir, "bin.dat", "AKIA"+"IOSFODNN7EXAMPLE\x00\x01\x02")                           // binary
	write(t, dir, "plain.env", "TOKEN_URL=https://example.com/oauth/token\nAUTH_MODE=oidc\n") // not secrets

	issues, err := Paths([]string{dir}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) != 0 {
		t.Fatalf("expected no findings, got %+v", issues)
	}
}

func TestEntropy(t *testing.T) {
	if Entropy("aaaaaaaa") != 0 {
		t.Error("uniform string should have zero entropy")
	}
	if Entropy("Zk3pQ9vLx2Rm8TnW4yBd") < 4 {
		t.Error("random-looking string should have high entropy")
	}
}

func TestMask(t *testing.T) {
	if got := Mask("short"); got != "****" {
		t.Errorf("got %q", got)
	}
	if got := Mask("ghp_abcdefghijklmnop"); strings.Contains(got, "abcdefgh") {
		t.Errorf("mask leaks: %q", got)
	}
}
