// Command envguard validates .env files before they break your deploy.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/so-mahapach/envguard/internal/diff"
	"github.com/so-mahapach/envguard/internal/dotenv"
	"github.com/so-mahapach/envguard/internal/report"
	"github.com/so-mahapach/envguard/internal/scan"
	"github.com/so-mahapach/envguard/internal/schema"
)

// version is set at build time: -ldflags "-X main.version=v1.0.0".
var version = "dev"

const usage = `envguard - catch broken .env files before they break your deploy

Usage:
  envguard validate [-env .env] [-schema .env.schema]   check values against a schema
  envguard diff     [-env .env] [-example .env.example] find missing / undocumented keys
  envguard scan     [paths...]                           look for committed secrets
  envguard check    [flags]                              run all of the above
  envguard version

Common flags:
  -format text|json|github   output format (default text; github emits PR annotations)
  -strict                    treat warnings as failures
  -no-color                  disable colored output

Exit codes: 0 ok, 1 problems found, 2 usage or I/O error.
`

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

type common struct {
	format  string
	strict  bool
	noColor bool
}

func (c *common) register(fs *flag.FlagSet) {
	fs.StringVar(&c.format, "format", "text", "text, json or github")
	fs.BoolVar(&c.strict, "strict", false, "fail on warnings too")
	fs.BoolVar(&c.noColor, "no-color", false, "disable colors")
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	cmd, rest := args[0], args[1:]
	switch cmd {
	case "validate", "diff", "scan", "check":
		return runChecks(cmd, rest, stdout, stderr)
	case "version", "-v", "--version":
		fmt.Fprintln(stdout, "envguard", version)
		return 0
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
		return 0
	default:
		fmt.Fprintf(stderr, "envguard: unknown command %q\n\n%s", cmd, usage)
		return 2
	}
}

func runChecks(cmd string, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(stderr)
	var c common
	c.register(fs)
	envPath := fs.String("env", ".env", "the .env file to check")
	schemaPath := fs.String("schema", ".env.schema", "schema file")
	examplePath := fs.String("example", ".env.example", "template file to compare against")
	allowUnknown := fs.Bool("allow-unknown", false, "don't warn about keys missing from the schema")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	switch c.format {
	case "text", "json", "github":
	default:
		fmt.Fprintf(stderr, "envguard: unknown -format %q\n", c.format)
		return 2
	}

	// For `check`, steps whose input files don't exist are skipped rather
	// than failing, so one command works in projects that only use some
	// of the features. An explicitly named file that's missing is still an error.
	explicit := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { explicit[f.Name] = true })

	var issues []report.Issue
	fail := func(err error) int {
		fmt.Fprintln(stderr, "envguard:", err)
		return 2
	}

	var env *dotenv.File
	needEnv := cmd == "validate" || cmd == "diff" || cmd == "check"
	if needEnv {
		var err error
		env, err = dotenv.ParseFile(*envPath)
		if err != nil {
			if cmd == "check" && os.IsNotExist(err) && !explicit["env"] {
				fmt.Fprintf(stderr, "envguard: %s not found, skipping validate and diff\n", *envPath)
			} else {
				return fail(err)
			}
		}
	}

	if env != nil && (cmd == "validate" || cmd == "check") {
		s, err := schema.LoadFile(*schemaPath)
		switch {
		case err == nil:
			issues = append(issues, s.Validate(env, schema.Options{AllowUnknown: *allowUnknown})...)
		case cmd == "check" && os.IsNotExist(err) && !explicit["schema"]:
			fmt.Fprintf(stderr, "envguard: %s not found, skipping schema validation\n", *schemaPath)
		default:
			return fail(err)
		}
	}

	if env != nil && (cmd == "diff" || cmd == "check") {
		tpl, err := dotenv.ParseFile(*examplePath)
		switch {
		case err == nil:
			issues = append(issues, diff.Compare(env, tpl)...)
		case cmd == "check" && os.IsNotExist(err) && !explicit["example"]:
			fmt.Fprintf(stderr, "envguard: %s not found, skipping diff\n", *examplePath)
		default:
			return fail(err)
		}
	}

	if cmd == "scan" || cmd == "check" {
		paths := fs.Args()
		if len(paths) == 0 {
			paths = []string{"."}
		}
		found, err := scan.Paths(paths, scan.Options{})
		if err != nil {
			return fail(err)
		}
		issues = append(issues, found...)
	}

	report.Sort(issues)
	switch c.format {
	case "json":
		if err := report.JSON(stdout, issues); err != nil {
			return fail(err)
		}
	case "github":
		report.GitHub(stdout, issues)
	default:
		color := !c.noColor && os.Getenv("NO_COLOR") == "" && isTerminal(stdout)
		report.Text(stdout, issues, color)
	}

	if report.Failed(issues, c.strict) {
		return 1
	}
	return 0
}

func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}
