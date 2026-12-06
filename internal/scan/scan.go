// Package scan looks for secrets that shouldn't be committed: well-known
// token formats, private keys, and high-entropy values in suspicious keys.
package scan

import (
	"bufio"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/so-mahapach/envguard/internal/report"
)

type pattern struct {
	name string
	re   *regexp.Regexp
}

// Token formats that are specific enough to have a very low false-positive
// rate.
var patterns = []pattern{
	{"aws-access-key", regexp.MustCompile(`\b(AKIA|ASIA)[0-9A-Z]{16}\b`)},
	{"github-token", regexp.MustCompile(`\bgh[pousr]_[A-Za-z0-9]{36,}\b`)},
	{"github-fine-grained", regexp.MustCompile(`\bgithub_pat_[A-Za-z0-9_]{50,}\b`)},
	{"slack-token", regexp.MustCompile(`\bxox[abprs]-[A-Za-z0-9-]{10,}\b`)},
	{"stripe-live-key", regexp.MustCompile(`\b[sr]k_live_[A-Za-z0-9]{16,}\b`)},
	{"google-api-key", regexp.MustCompile(`\bAIza[0-9A-Za-z_\-]{35}\b`)},
	{"openai-key", regexp.MustCompile(`\bsk-[A-Za-z0-9_\-]{32,}\b`)},
	{"private-key", regexp.MustCompile(`-----BEGIN (RSA |EC |DSA |OPENSSH |PGP )?PRIVATE KEY-----`)},
	{"jwt", regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{10,}\.eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\b`)},
	{"url-credentials", regexp.MustCompile(`\b[a-z][a-z0-9+.-]*://[^\s:/@]+:[^\s:/@]{3,}@[^\s/]+`)},
}

var (
	sensitiveKey = regexp.MustCompile(`(?i)(secret|token|passw(or)?d|passwd|api[_-]?key|private[_-]?key|credential|auth)`)
	assignRE     = regexp.MustCompile(`^\s*(?:export\s+)?([A-Za-z_][A-Za-z0-9_.]*)\s*[=:]\s*["']?([^"'\s#]+)`)
)

// skipDirs are never descended into.
var skipDirs = map[string]bool{
	".git": true, "node_modules": true, "vendor": true, ".venv": true,
	"venv": true, "dist": true, "build": true, "__pycache__": true, ".next": true,
}

// Options tune a scan.
type Options struct {
	// MaxFileSize skips files larger than this many bytes (default 1 MiB).
	MaxFileSize int64
}

// Paths scans each file, or each file under each directory, and returns
// findings. Matched values are never included in messages, only a masked
// preview.
func Paths(paths []string, opts Options) ([]report.Issue, error) {
	if opts.MaxFileSize == 0 {
		opts.MaxFileSize = 1 << 20
	}
	var issues []report.Issue
	for _, root := range paths {
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if p != root && skipDirs[d.Name()] {
					return filepath.SkipDir
				}
				return nil
			}
			if !d.Type().IsRegular() || isExample(d.Name()) {
				return nil
			}
			info, err := d.Info()
			if err != nil || info.Size() > opts.MaxFileSize {
				return nil
			}
			found, err := File(p)
			if err != nil {
				return nil // unreadable files are skipped, not fatal
			}
			issues = append(issues, found...)
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("scanning %s: %w", root, err)
		}
	}
	report.Sort(issues)
	return issues, nil
}

// isExample is true for template files that are meant to be committed.
func isExample(name string) bool {
	n := strings.ToLower(name)
	for _, s := range []string{".example", ".sample", ".template", ".dist"} {
		if strings.HasSuffix(n, s) {
			return true
		}
	}
	return false
}

// File scans a single file.
func File(path string) ([]report.Issue, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	// Skip binary files: a NUL byte in the first 512 bytes.
	head := make([]byte, 512)
	n, _ := f.Read(head)
	for _, b := range head[:n] {
		if b == 0 {
			return nil, nil
		}
	}
	if _, err := f.Seek(0, 0); err != nil {
		return nil, err
	}

	var issues []report.Issue
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	lineNo := 0
	for sc.Scan() {
		lineNo++
		line := sc.Text()
		if strings.Contains(line, "envguard:ignore") {
			continue
		}
		hit := false
		for _, p := range patterns {
			if m := p.re.FindString(line); m != "" {
				issues = append(issues, report.Issue{
					Severity: report.Error, Check: "secret/" + p.name, File: path, Line: lineNo,
					Message: fmt.Sprintf("possible %s found (%s)", strings.ReplaceAll(p.name, "-", " "), Mask(m)),
				})
				hit = true
				break
			}
		}
		if hit {
			continue
		}
		if m := assignRE.FindStringSubmatch(line); m != nil && sensitiveKey.MatchString(m[1]) {
			v := m[2]
			// URLs are covered by the url-credentials pattern; ${VAR} / $VAR are references.
			isRef := strings.HasPrefix(v, "$") || strings.Contains(v, "://")
			if len(v) >= 20 && Entropy(v) >= 3.5 && !isRef {
				issues = append(issues, report.Issue{
					Severity: report.Warning, Check: "secret/high-entropy", File: path, Line: lineNo, Key: m[1],
					Message: fmt.Sprintf("%s looks like a hard-coded secret (%s)", m[1], Mask(v)),
				})
			}
		}
	}
	return issues, sc.Err()
}

// Entropy returns the Shannon entropy of s in bits per character.
func Entropy(s string) float64 {
	if s == "" {
		return 0
	}
	counts := map[rune]float64{}
	total := 0.0
	for _, r := range s {
		counts[r]++
		total++
	}
	var h float64
	for _, c := range counts {
		p := c / total
		h -= p * math.Log2(p)
	}
	return h
}

// Mask shows only the first four characters of a secret.
func Mask(s string) string {
	r := []rune(s)
	if len(r) <= 8 {
		return "****"
	}
	return string(r[:4]) + "…" + fmt.Sprintf("(%d chars)", len(r))
}
