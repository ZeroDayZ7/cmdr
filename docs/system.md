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

### Pattern semantics

- `*.log` is a base-name rule: it matches files with that name pattern in every scanned directory.
- `foo/bar` is relative to the selected scan root and matches that exact relative path.
- `/foo/bar` is also relative to the selected scan root (the leading `/` marks the root) and matches exactly `foo/bar`; it does not match `foo/bar/baz` unless a directory rule is deliberately applied another way.
- `**` is a recursive segment wildcard. For example, `cache/**/result.txt` matches `cache/result.txt` and matches the file at any intermediate depth below `cache`.
- A trailing `/` limits a rule to directories. `build/` matches directory names named `build` and skips their contents; it does not match a file named `build`.
- Backslashes and forward slashes are normalized as path separators.
- Matching is case-insensitive on Windows and case-sensitive on Unix-like platforms.

On Windows, an explicit absolute path such as `C:\temp\cache` is supported. Leading `/` is reserved for scan-root-relative rules and is not interpreted as an absolute filesystem path.

The global ignore file is loaded after built-in technical exclusions and explicit `--ignore-file` and `--exclude` rules are additive. Negation is not implemented. If the global file is absent, the scan uses only built-in technical exclusions and reports the missing file on stderr.

`cmdr system ignore init` creates a conservative commented template. It does not automatically activate broad rules for `node_modules`, `.git`, `target`, `vendor`, `dist`, or `build`; the user can explicitly enable chosen rules. Built-in technical exclusions do not hide normal system or user directories.

## JSON format

```json
{
  "schema_version": "1.2",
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
    "errors_count": 1,
    "details_limit_hit": false
  },
  "entries": [],
  "errors": []
}

```

Each entry includes `path`, `relative_path`, `name`, `type`, `size`, `modified_at`, `mode`, `is_reparse_point`, and optionally `reparse_type`. `mode` is an `os.FileMode` string representation; directories and unknown entries have size `0`.

Entry types are `file`, `directory`, `symlink`, `reparse_point`, and `unknown`. Windows junctions and unknown reparse points use `reparse_point`; known Windows symlinks use `symlink` while retaining `is_reparse_point` and `reparse_type = symlink`. Ordinary Unix symlinks use `symlink` without reparse-point flags.

## Access and reparse limits

A single inaccessible child directory is reported and skipped without stopping the complete scan. An inaccessible or invalid scan root is reported as a root-directory error.

The scanner does not follow symbolic links or Windows junction/reparse points. Reparse points are reported but never traversed. The scanner does not read file contents and does not calculate hashes.

Windows system directories and user directories are not automatically excluded. This allows future modules to correlate application remnants and system state.

`created_at` is optional and contains an RFC3339Nano UTC timestamp when the platform exposes a real creation time. It is omitted if unavailable and is never substituted with modification time. Windows creation time uses native file metadata. Unix-like hosts do not currently guarantee creation-time support.

`attributes` is optional. On Windows it contains `hidden`, `system`, `read_only`, `archive`, and `temporary`. An attribute with JSON `false` is known to be unset; an omitted `attributes` object or an omitted individual field means the metadata was unavailable or unsupported. `mode` remains the independent `os.FileMode` string representation and is not a Windows attribute substitute.

No accessed-time field is emitted. Windows access timestamps are unreliable for usage analysis because access-time updates can be disabled or delayed. The scanner does not open file contents and does not follow symlinks or reparse points when collecting metadata.
