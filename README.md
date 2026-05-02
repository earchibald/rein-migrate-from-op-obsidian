# rein-migrate-from-op-obsidian

One-shot CLI that reads an `op-obsidian` vault and writes equivalent starter `rein` state into a canonical instance directory.

## Current scope

- discovers `Projects/*/STATUS.md` notes and project issue notes under `ISSUES/` and `RESOLVED ISSUES/`
- writes `rein` project + issue records into the target `rein.db`
- writes an import manifest at `imports/op-obsidian-manifest.json`
- supports `--reset` so a failed import can be discarded and retried cleanly

This tool is intentionally standalone and discardable after a successful migration.

## Usage

```bash
rein-migrate-from-op-obsidian \
  --vault /path/to/Agent-Vault \
  --instance live \
  --state-home "$HOME/.local/state" \
  --reset
```

Optional flags:

- `--project <slug>` — repeat to limit the import to specific vault projects
- `--dry-run` — print what would be imported without writing any files

## Notes

- The tool uses `github.com/earchibald/rein/instance` and `github.com/earchibald/rein/sqlite`, so it does not need to duplicate the canonical `rein` state layout or SQLite schema logic.
- Initial bootstrap migrates projects and issues. Tasks, docs, and workflow-module notes stay in the vault for now.
