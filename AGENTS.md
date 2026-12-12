# subnetCalc

CLI for IPv4/IPv6 subnet math from CIDR notation: Network details, dividing a Supernet into Subnets of a target Prefix Length, and an interactive Bubble Tea TUI for splitting and joining.

## Architecture

- CLI flow: `cmd/root.go` → `subnet.NewNetwork()` → optional `Network.Divide()` → `formatter.New()` (table, JSON, or text output).
- TUI flow (`-i`): `tui/` wraps networks in a `SubnetNode` tree for interactive split/join, undo, and JSON export.
- `internal/ui` holds the lipgloss styles and prefix-depth color palette shared by the table formatter and the TUI.

## Conventions

- Host Counts are `*big.Int` end to end, because IPv6 counts overflow fixed-width integers. `SubnetNode.HostCount()` caps at the largest `uint`, so use it only for the TUI's columns.
- JSON keys are a public output contract and keep their pre-glossary names (`maskBits`, `firstIP`, `lastIP`, `maxHosts`, `hosts`), even though the Go fields are `PrefixLength`, `FirstHostAddr`, `LastHostAddr` and `HostCount`.
- Tests use the standard `testing` package (no testify), live beside the code, call `t.Parallel()`, and are named `TestFuncName_scenario`.
- `cz bump` owns the version and `CHANGELOG.md`. CI fails a PR whose commits call for a release (`feat`, `fix`, `refactor`, `perf`, breaking) without a bump, or that has a bump when none do.

## Agent skills

### Issue tracker

GitHub Issues on JakeTRogers/subnetCalc, through `gh`. See `docs/agents/issue-tracker.md`.

### Triage labels

The five default labels, each named after its role. See `docs/agents/triage-labels.md`.

### Domain docs

Single-context. Read `GLOSSARY.md` before naming a concept in code, docs or output, and any ADR in `docs/adr/` on the area you're changing. See `docs/agents/domain.md`.
