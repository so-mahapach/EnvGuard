// Package dotenv parses .env files while keeping line numbers, so every
// problem envguard reports can point at the exact line that caused it.
package dotenv

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
)

// Entry is one KEY=VALUE assignment from a .env file.
type Entry struct {
	Key    string
	Value  string
	Line   int  // 1-based line where the assignment starts
	Quoted bool // value was wrapped in single or double quotes
}

// File is a parsed .env file. Entries keep file order; duplicate keys are
// kept too so they can be reported, and Lookup returns the last one (the
// value most loaders end up using).
type File struct {
	Path    string
	Entries []Entry
}

// ParseError points at a malformed line.
type ParseError struct {
	Path string
	Line int
	Msg  string
}

func (e *ParseError) Error() string {
	return fmt.Sprintf("%s:%d: %s", e.Path, e.Line, e.Msg)
}

// ParseFile opens and parses the file at path.
func ParseFile(path string) (*File, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return Parse(path, f)
}

// Parse reads .env syntax from r. Supported:
//
//	KEY=value             # inline comments after unquoted values
//	export KEY=value      # shell-style export prefix
//	KEY="a \"b\"\n c"     # double quotes: escapes, may span lines
//	KEY='literal $HOME'   # single quotes: taken literally
//	KEY=                  # empty value
func Parse(path string, r io.Reader) (*File, error) {
	out := &File{Path: path}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)

	lineNo := 0
	for sc.Scan() {
		lineNo++
		raw := sc.Text()
		if lineNo == 1 {
			raw = strings.TrimPrefix(raw, "\uFEFF") // UTF-8 BOM
		}
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		start := lineNo
		line = strings.TrimSpace(strings.TrimPrefix(line, "export "))

		eq := strings.IndexByte(line, '=')
		if eq < 0 {
			return nil, &ParseError{path, start, fmt.Sprintf("expected KEY=VALUE, got %q", line)}
		}
		key := strings.TrimSpace(line[:eq])
		if !validKey(key) {
			return nil, &ParseError{path, start, fmt.Sprintf("invalid key %q (use letters, digits and _, not starting with a digit)", key)}
		}
		rest := strings.TrimLeft(line[eq+1:], " \t")

		entry := Entry{Key: key, Line: start}
		switch {
		case strings.HasPrefix(rest, `"`):
			// Double-quoted values may continue over several lines.
			buf := rest[1:]
			for {
				if val, ok := closeDouble(buf); ok {
					entry.Value, entry.Quoted = val, true
					break
				}
				if !sc.Scan() {
					return nil, &ParseError{path, start, "unterminated double-quoted value"}
				}
				lineNo++
				buf += "\n" + sc.Text()
			}
		case strings.HasPrefix(rest, `'`):
			end := strings.IndexByte(rest[1:], '\'')
			if end < 0 {
				return nil, &ParseError{path, start, "unterminated single-quoted value"}
			}
			entry.Value, entry.Quoted = rest[1:1+end], true
		default:
			// Unquoted: " #" starts a comment.
			if i := strings.Index(rest, " #"); i >= 0 {
				rest = rest[:i]
			} else if i := strings.Index(rest, "\t#"); i >= 0 {
				rest = rest[:i]
			}
			entry.Value = strings.TrimSpace(rest)
		}
		out.Entries = append(out.Entries, entry)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// closeDouble looks for the closing quote in s (the text after the opening
// quote) and returns the unescaped value. ok is false if s has no closing
// quote yet.
func closeDouble(s string) (string, bool) {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '\\' && i+1 < len(s) {
			i++
			switch s[i] {
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			case 'r':
				b.WriteByte('\r')
			case '"', '\\', '$':
				b.WriteByte(s[i])
			default:
				b.WriteByte('\\')
				b.WriteByte(s[i])
			}
			continue
		}
		if c == '"' {
			return b.String(), true
		}
		b.WriteByte(c)
	}
	return "", false
}

func validKey(k string) bool {
	if k == "" {
		return false
	}
	for i, r := range k {
		switch {
		case r == '_', r >= 'A' && r <= 'Z', r >= 'a' && r <= 'z':
		case r >= '0' && r <= '9' && i > 0:
		case r == '.' && i > 0: // some tools allow dotted keys
		default:
			return false
		}
	}
	return true
}

// Lookup returns the last value assigned to key.
func (f *File) Lookup(key string) (Entry, bool) {
	for i := len(f.Entries) - 1; i >= 0; i-- {
		if f.Entries[i].Key == key {
			return f.Entries[i], true
		}
	}
	return Entry{}, false
}

// Keys returns each key once, in order of first appearance.
func (f *File) Keys() []string {
	seen := map[string]bool{}
	var keys []string
	for _, e := range f.Entries {
		if !seen[e.Key] {
			seen[e.Key] = true
			keys = append(keys, e.Key)
		}
	}
	return keys
}

// Duplicates returns entries that reassign a key already set earlier.
func (f *File) Duplicates() []Entry {
	seen := map[string]bool{}
	var dups []Entry
	for _, e := range f.Entries {
		if seen[e.Key] {
			dups = append(dups, e)
		}
		seen[e.Key] = true
	}
	return dups
}
