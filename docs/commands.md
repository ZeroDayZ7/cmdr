# Command reference

## Module configuration routing

The root `config` command routes dotted keys to their owning module's file in CMDR's existing `<user-home>/.cmdr` directory. For example, Book settings are stored independently in `book-config.yaml`:

```bash
cmdr config set book.browser "/usr/bin/google-chrome"
cmdr config get book.browser
cmdr config path
```

The `config path` command prints the main `.cmdr` directory; on Windows this is typically `C:\Users\<name>\.cmdr`. `book.browser` is represented as a `browser:` YAML property inside `book-config.yaml`. This routing does not move or rewrite other module configuration files. Feature-specific commands such as `cmdr ask config` retain their existing configuration formats.

## Build and test

```bash
make build
make test
make test-race
make vet
make lint
```

On Windows, `make build` generates the local executable at:

```text
bin/local/windows/amd64/cmdr.exe
```

Linux and macOS hosts generate the corresponding executable under:

```text
bin/local/<os>/<arch>/cmdr
```

## Gemini ASK

CMDR ASK uses Google's Gemini Interactions API by default:

```text
POST https://generativelanguage.googleapis.com/v1beta/interactions
```

The legacy `generateContent` API remains supported for migrated or explicitly configured setups.

### API key setup

Use the `GEMINI_API_KEY` environment variable or the `apiKey` field in `%USERPROFILE%\.cmdr\.config.json`:

```powershell
$env:GEMINI_API_KEY="YOUR_API_KEY"
```

```bash
export GEMINI_API_KEY="YOUR_API_KEY"
```

CMDR never prints the key.

### Configuration

Inspect configuration:

```bash
cmdr ask config
```

Change the persistent default model:

```bash
cmdr ask config --model gemini-4-hydrogen
```

The modern configuration structure is:

```json
{
  "gemini": {
    "baseUrl": "https://generativelanguage.googleapis.com/v1beta",
    "apiKey": "",
    "model": "gemini-4-hydrogen",
    "api": "interactions"
  }
}
```

Fresh installations default to `gemini-4-hydrogen`, a stable general-purpose model documented by Google for coding and everyday agentic tasks.

Existing `gemini.url` configurations are migrated automatically. When a legacy model can be extracted from the endpoint, CMDR preserves the API key and model and keeps `generate-content` as the configured API. If migration is not possible, CMDR reports a warning and uses the modern Interactions API defaults.

### Ask

Use positional prompt text or `-q`:

```bash
cmdr ask "Explain this Go code"
cmdr ask -q "Explain this Go code"
```

Add file contents:

```bash
cmdr ask -q "Review these files" -f main.go -f config.go
```

Override the model for one request without changing the saved default:

```bash
cmdr ask --model gemini-3.8-flash "Review this code"
```

### Model discovery

List models compatible with the configured API:

```bash
cmdr ask models
```

Refresh the 24-hour model cache:

```bash
cmdr ask models --refresh
```

Model discovery uses paginated `GET /v1beta/models` requests and filters models using `supportedGenerationMethods`. Embedding, image, video, music and other non-text-generation models are not presented as text-generation options.

## Checksum

`checksum` (aliases: `csum`, `sha`) supports SHA-256, SHA-512, and MD5.

```bash
# Compute the default SHA-256 checksum
cmdr checksum installer.msi

# Verify a hash directly
cmdr checksum installer.msi --verify HASH

# Verify against a checksum file
cmdr checksum installer.msi --check installer.msi.sha256

# Use SHA-512
cmdr checksum installer.msi -a sha512 --verify HASH

# Preserve the existing output-file modes
cmdr checksum installer.msi -o
cmdr checksum installer.msi -f installer.sha256
```

Verification matching is case-insensitive. `--verify` and `--check` cannot be combined with each other or with `--output`/`--file`. Checksum files may contain a standard `HASH  filename` entry or a single hash with no filename; multiple or empty entries are rejected.

## System scan

```text
cmdr system ignore init
cmdr system scan C:\Users\Neo
cmdr system scan C:\Users\Neo --format json
cmdr system scan C:\Users\Neo --format json --output report.json
cmdr system scan C:\ --ignore-file custom.ignore
cmdr system scan C:\ --exclude node_modules --exclude .git
```

The ignore file is `%USERPROFILE%\.cmdr\.cmdr-system.ignore`. It supports comments, directory suffixes, `*`, `?`, `**`, and relative or absolute rules. Negation is not implemented in Stage 1.

The text format prints only aggregate statistics. JSON output follows `docs/system.md`. Entries can include RFC3339Nano `created_at` and native Windows `attributes`; unavailable metadata is omitted, while explicit `false` means the attribute is known to be unset. The implementation is read-only and does not follow symlinks or reparse points.

## Windows cache scan and cleanup

```text
cmdr system sc -w
cmdr system sc -w --format json
cmdr system sd -w --dry-run
cmdr system sd -w
cmdr system sd -w --yes
```

These commands are Windows-only. `sc` scans the centralized Windows cache registry using the existing Scanner Engine. `sd` displays a fresh scan, asks before deletion unless `--yes` is supplied, rescans after confirmation, and deletes only policy-approved regular files. `--dry-run` never deletes. Logs, Package Cache, Prefetch, Minidump, `MEMORY.DMP`, Windows Installer, and WinSxS are protected. See the Windows cleanup policy in `docs/system.md` for target-specific ages and conditions.

## File change tracking

The `-f, --file` option for `cmdr fc` reads one project-relative file path per line. Without a value it uses `zmienione-pliki.txt` from the detected project root; a custom name is also resolved from that root. Relative paths are relative to the project root even when launched from a subdirectory. Empty lines and comments are ignored, `/` and `\` are separators, duplicates are removed, and traversal or symlinks outside the project are skipped with a stderr warning.