# envguard

Catch broken `.env` files before they break your deploy. A single, dependency-free Go binary that:

- **validates** your `.env` against a typed schema (required keys, ints, URLs, enums, ranges, patterns)
- **diffs** it against `.env.example` so the template never drifts out of date
- **scans** your repo for committed secrets (AWS keys, GitHub tokens, private keys, passwords in URLs, high-entropy values)
- runs in **CI** as a GitHub Action, with problems shown as inline annotations on the pull request

```
$ envguard validate -env .env
error   .env:1 DATABASE_URL must be a URL with a scheme (e.g. https://..., postgres://...) (got "not a url") [type]
error   .env:3 API_KEY must have at least 16 characters (got to****** (8 chars)) [type]
warning .env:6 LEGACY_FLAG is not in the schema .env.schema [unknown]

2 error(s), 1 warning(s)
```

Secret values are never printed in full: secrets are masked in every message.

## Install

```sh
go install github.com/so-mahapach/envguard/cmd/envguard@latest
```

Prebuilt binaries for Linux, macOS and Windows are attached to each [GitHub release](../../releases).

## Usage

```
envguard validate [-env .env] [-schema .env.schema]   check values against a schema
envguard diff     [-env .env] [-example .env.example] find missing / undocumented keys
envguard scan     [paths...]                           look for committed secrets
envguard check                                         all of the above
```

| Flag | Meaning |
| --- | --- |
| `-format text\|json\|github` | output format; `github` emits PR annotations |
| `-strict` | treat warnings as failures |
| `-allow-unknown` | don't warn about keys that aren't in the schema |
| `-no-color` | disable colors (also honors `NO_COLOR`) |

Exit codes: `0` clean, `1` problems found, `2` usage or I/O error.

`check` skips any step whose default input file doesn't exist (for example `.env` is usually not committed, so CI only runs the scan and nothing else). A file you name explicitly with a flag must exist.

## Schema format

One rule per line: `KEY TYPE [options] # description`

```
DATABASE_URL    url      required                          # Postgres connection string
PORT            port     default=8080
NODE_ENV        enum:development,production,test  required
API_KEY         string   required secret minlen=16
WORKERS         int      min=1 max=32 default=4
LOG_LEVEL       string   pattern=^(debug|info|warn|error)$
```

**Types:** `string` `int` `float` `bool` `port` `url` `email` `duration` `list` `enum:a,b,c`

**Options:** `required`, `secret` (mask the value in output), `default=V`, `min=N`, `max=N`, `minlen=N`, `maxlen=N`, `pattern=REGEX`

A required key with a `default` is not reported as missing. Required keys set to obvious placeholders (`changeme`, `TODO`, `your-api-key`) get a warning.

## GitHub Action

```yaml
name: envguard
on: [pull_request]

jobs:
  envguard:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: so-mahapach/envguard@v1
        with:
          command: check
          strict: "true"
```

To validate a committed environment file (for example `config/staging.env`):

```yaml
      - uses: so-mahapach/envguard@v1
        with:
          command: validate
          env-file: config/staging.env
```

## Secret scanning

Detects AWS access keys, GitHub tokens, Slack tokens, Stripe live keys, Google and OpenAI keys, private key blocks, JWTs, credentials embedded in URLs, and high-entropy values assigned to keys named like `*_SECRET`, `*_TOKEN`, `*_PASSWORD`, `*_API_KEY`.

It skips `.git`, `node_modules`, `vendor`, binary files, files over 1 MiB, and template files (`*.example`, `*.sample`, `*.template`). Add `envguard:ignore` to a line to silence a known false positive.

This is a fast first line of defense, not a replacement for a full scanner such as gitleaks. If a real secret was ever committed, rotate it, since deleting it from the file doesn't remove it from git history.

## Supported `.env` syntax

`KEY=value`, `export KEY=value`, quoted values (`"double"` with escapes and multi-line, `'single'` literal), inline `# comments`, empty values, and a UTF-8 BOM. Malformed lines are reported with their line number.

## Development

```sh
make test      # vet + race tests
make lint      # gofmt check
make build     # ./envguard
```

Layout:

```
cmd/envguard/        CLI entry point
internal/dotenv/     .env parser (keeps line numbers)
internal/schema/     schema parser + validator
internal/diff/       .env vs .env.example comparison
internal/scan/       secret scanner
internal/report/     issue type + text / JSON / GitHub output
```

## License

MIT
