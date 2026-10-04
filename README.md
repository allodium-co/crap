# crap

The CRAP gate for Go modules: `CRAP = CC² × (1 − coverage)³ + CC`. It flags
functions that are both complex and untested, and exits non-zero when any
scores above the threshold. It is a single binary that you run directly in
CI or a pre-commit hook, with no wrapper script, and agents can run it too.

The idea and formula come from crap4j and
[unclebob/crap4go](https://github.com/unclebob/crap4go). This is a fresh
implementation that adds what our `scripts/crap.sh` wrappers had to bolt on.

## Changes from crap4go

| | crap4go | crap |
|---|---|---|
| Threshold and exit code | none (always exits 0) | `-max` (default 8); exits 1 on failure, 2 on error |
| Identify a function | function name and package name only | import path, `file:line` |
| Skip code | not supported | `-exclude` globs, `//crap:ignore`, generated files skipped |
| Existing backlog | n/a | `-baseline`: gate only new or worsened functions |
| Pre-commit speed | full `go test ./...` | `-changed HEAD`: tests only the changed packages |
| Output | text table | text, Markdown (`$GITHUB_STEP_SUMMARY`), JSON; a fix hint per failing row |
| Coverage attribution | by line, with duplicate blocks double-counted | by line and column, with `-coverpkg` duplicates merged |
| Complexity | counts `default:` | McCabe: `default` doesn't add a path |

## Usage

```bash
go run github.com/allodium-co/crap/cmd/crap@latest -h
```

To pin the version in a repo, add it as a tool dependency
(`go get -tool github.com/allodium-co/crap/cmd/crap`) and run it as
`go tool crap`. The repo is private, so set
`GOPRIVATE=github.com/allodium-co/*`.

```bash
crap                                   # full gate at 8
crap -changed HEAD                     # pre-commit: only what you touched
crap -baseline crap-baseline.json      # CI with a backlog
crap -max 8 -write-baseline crap-baseline.json   # record the backlog once
crap -config ci/crap.json              # settings from a file; flags override
crap -format json                      # for tools and agents
```

A `-config` file holds the same settings as the flags:

```json
{
  "max": 8,
  "exclude": ["cmd/devtenant", "cmd/keycloak-role-sweep", "**/*test"],
  "baseline": "crap-baseline.json",
  "testFlags": ""
}
```

`baseline` is resolved relative to the config file.

## For agents

[SKILL.md](SKILL.md) is a Claude Code skill. It covers how to run the tool,
read each status, decide between adding tests and refactoring, and what not
to do (don't grow the baseline or add ignores to get a pass). Copy it into a
repo's `.claude/skills/crap/SKILL.md`.

## Development

```bash
go test ./...
go run ./cmd/crap        # the tool gates itself at 8
```
