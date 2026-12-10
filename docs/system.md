# `cmdr system`

`cmdr system` provides read-only filesystem diagnostics for Windows and other supported Go hosts. It does not delete files, modify permissions, change the registry, stop services, or execute discovered programs.

## Scan

```text
cmdr system scan C:\Users\Neo
cmdr system scan C:\
cmdr system scan C:\Users\Neo --format json
cmdr system scan C:\Users\Neo --format json --output report.json
cmdr system scan C:\ --ignore-file custom.ignore
cmdr system scan C:\ --exclude node_modules --exclude .git
```

The default output is a summary. JSON output goes to stdout or to `--output` and contains individual entries plus aggregate statistics and local scan errors.

Pressing Ctrl+C cancels the scan through `context.Context`. Partial text and JSON output is not guaranteed to contain a complete filesystem view after cancellation.

## Ignore file

Initialize the global ignore file:

```text
cmdr system ignore init
```

The file is stored at `~/.cmdr/.cmdr-system.ignore`. It is independent of the existing `.cmdrignore` used by `cmdr tree`.

### Supported syntax

- Empty lines are ignored.
- Lines beginning with `#` are comments.
- `name/` matches a directory name.
- `*.tmp` matches filenames with the suffix pattern.
- `?` matches one character in a segment.
- `*` matches characters inside one path segment.
- `**` matches across directory segments.
- Leading `/` makes a rule relative to the scan root.
- Paths containing `/` are matched relative to the scan root.
- Negation with `!` is not implemented in Stage 1.
- Explicit absolute Windows paths are supported by the parser.

Rules are evaluated before entering an excluded directory. `cmdr system` does not scan the contents of an excluded directory.

If the global file does not exist, scanning continues with built-in technical exclusions and prints a diagnostic to stderr. An explicit `--ignore-file` must exist.

## JSON format

```json
{
  "schema_version": "1.1",
  "generated_at": "2026-12-10T12:00:00Z",
  "platform": "windows/amd64",
  "scan": {
    "root": "C:\\",
    "started_at": "2026-12-10T12:00:00Z",
    "finished_at": "2026-12-10T12:00:01Z",
    "duration": "1s"
  },
  "summary": {
    "directories_scanned": 10,
    "files_scanned": 25,
    "total_size": 1024,
    "skipped_entries": 2,
    "errors_count": 1
  },
  "entries": [],
  "errors": []
}

```

Each entry includes `path`, `relative_path`, `name`, `type`, `size`, `modified_at`, `attributes`, `is_reparse_point`, and optionally `reparse_type`.

Entry types are `file`, `directory`, `symlink`, `reparse_point`, and `unknown`.

## Access and reparse limits

A single inaccessible child directory is reported and skipped without stopping the complete scan. An inaccessible or invalid scan root is reported as a root-directory error.

The scanner does not follow symbolic links or Windows junction/reparse points. Reparse points are reported but never traversed. The scanner does not read file contents and does not calculate hashes.

Windows system directories and user directories are not automatically excluded. This allows future modules to correlate application remnants and system state.
