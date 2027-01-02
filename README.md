# CMDR

**A cross-platform developer CLI toolkit for common project, file, image, cryptographic, and system tasks.**

CMDR is implemented in Go and uses Cobra for command registration and help. It includes built-in commands, dynamically loaded user-defined commands, Gemini integration, asset processing, project utilities, diagnostics, and a separate C++ file inspector utility.

## Table of Contents

- [Features](#features)
- [Installation](#installation)
- [Quick Start](#quick-start)
- [Available Commands](#available-commands)
- [Usage Examples](#usage-examples)
- [Configuration](#configuration)
- [Shell Autocompletion](#shell-autocompletion)
- [Documentation](#documentation)
- [Supported Platforms](#supported-platforms)
- [Updates](#updates)
- [CMD-R Inspector](#cmd-r-inspector)
- [License](#license)

## Features

- Asset utilities for favicons, resizing, image conversion, and numbered-image PDFs.
- Markdown book projects with validation, self-contained HTML previews, and Chromium PDF publishing.
- Module settings via `cmdr config get|set`, stored in the existing user `.cmdr` directory.
- AES and password-based encryption, RSA key generation, checksums, and secure random values.
- Project bootstrapping, Go project information and templates, profile-based source annotation and comment removal.
- Git and Go shortcuts registered as built-in-style custom commands.
- Directory trees, file combination, directory cleanup, process and port management.
- Gemini ASK queries, model discovery, persistent model configuration, and configurable retries.
- Stable and pre-release updates for supported releases.
- Standard Cobra shell autocompletion for Bash, Zsh, Fish, and PowerShell.

## Installation

Download a release archive for your platform from [GitHub Releases](https://github.com/ZeroDayZ7/cmdr/releases).

```powershell
# Extract cmdr.exe and add its directory to your user or system PATH
[Environment]::GetEnvironmentVariable("Path", "User")
```

On Linux, extract `cmdr`, place it in a directory in `PATH`, and make it executable:

```bash
# Install the extracted executable
chmod +x ./cmdr
sudo install -m 0755 ./cmdr /usr/local/bin/cmdr

# Verify the installation
cmdr version
```

CMDR can also be built or installed from this repository:

```bash
# Build for the current host
make build

# Install through Go
make install

# Show command-line help
cmdr --help
```

Release artifacts currently target Windows amd64 and Linux amd64. macOS can be used for local builds, but it is not included in the release/update matrix.

## Quick Start

```bash
# Display application and build information
cmdr version

# Run an environment and updater diagnostic
cmdr doctor

# Show all command help
cmdr --help

# Show help for a command group
cmdr assets --help
cmdr book --help
cmdr config --help
cmdr crypto --help
```

## Available Commands

| Command | Description |
|---|---|
| `annotate-origins` | Insert project path annotations into source files. |
| `annotate-regions` | Wrap supported functions with `#region` and `#endregion` markers. |
| `ask` | Send prompts to Gemini; includes model discovery and configuration subcommands. |
| `assets` | Generate favicons, resize and convert images, and create PDFs. |
| `bootstrap` | Prepare configuration; currently provides `prepare-password`. |
| `book` | Create, validate, preview, and build Markdown book projects; see [book publishing](docs/book.md). |
| `checksum` | Compute SHA-256, SHA-512, or MD5 checksums. |
| `clean` | Delete directories with a specified name below the current directory. |
| `config` | Read and update shared global CMDR configuration values. |
| `completion` | Generate shell-specific Cobra completion scripts. |
| `create-service` | Create a microservice directory from the built-in template. |
| `crypto` | Generate keys/random values and encrypt or decrypt files and folders. |
| `custom` | Initialize, list, and validate user-defined commands. |
| `doctor` | Diagnose configuration, permissions, connectivity, and updater readiness. |
| `files-combine` | Combine profile-matched files into one text file. |
| `hello` | Display a greeting. |
| `help` | Display help for a command. |
| `info` | Show project structure and usage information; includes `info go`. |
| `killport` | Locate and optionally terminate the process using a port. |
| `killprocess` | Find and optionally terminate processes by name. |
| `remove-comments` | Remove comments according to a detected or selected profile. |
| `system` | Scan filesystem metadata with text or JSON reports. |
| `tree` | Display a directory tree in ASCII, JSON, CSV, or Markdown format. |
| `update` | Check for or install stable and pre-release updates. |
| `version` | Display the version and build information. |

The `g*` commands and `gexport` are user-defined examples loaded from `~/.cmdr/commands.json` during startup; they are not standard CMDR commands. If that file is missing, CMDR loads no custom commands. Running `cmdr custom init` creates the file with example definitions without overwriting an existing one. Custom commands run directly by name but are intentionally omitted from `cmdr --help`; use `cmdr custom list` to browse configured entries. The `gfc` example below is user-specific and is not included in the default configuration.

Additional aliases are implemented by many commands. Use `cmdr <command> --help` for the current flags and aliases.

## Usage Examples

### Diagnostics and Updates

```bash
# Display application version
cmdr version

# Display only the short version
cmdr version --short

# Print build information as JSON
cmdr version --json

# Check application health
cmdr doctor

# Print diagnostics as JSON
cmdr doctor --json

# Run detailed diagnostics
cmdr doctor --verbose

# Check for a stable update
cmdr update --check

# Check for a pre-release update
cmdr update --check --prerelease

# Install the latest stable update
cmdr update

# Install a specific stable version
cmdr update --version 2.1.7
```

### Asset Utilities

```bash
# Generate a favicon set
cmdr assets favicon -i ./logo.png -o ./generated

# Generate selected favicon sizes
cmdr assets favicon -i ./logo.png -o ./generated --sizes 16,32,48,192

# Resize an image to a fixed box
cmdr assets resize -i ./source.png -o ./out/resized.png -w 640 -H 480 --fit contain

# Convert an image to WebP
cmdr assets convert -i ./source.png -o ./output.webp --quality 80

# Create a PDF from numbered images
cmdr assets pdf ./pages --orientation auto

# Use a smaller AI-oriented PDF preset
cmdr assets pdf ./pages --preset ai --max-size 2MB

# Initialize asset configuration
cmdr assets config init
```

Asset behavior, supported formats, PDF presets, filename rules, and overwrite semantics are described in [Asset Utilities](./docs/assets.md).

### Cryptography

```bash
# Generate a 20-character password
cmdr crypto random -t password -l 20

# Generate a 32-byte AES key
cmdr crypto random -t aes -l 32

# Generate an RSA key pair
cmdr crypto generate-key -t rsa -s 4096 -d ./keys

# Encrypt a file with a randomly generated AES key
cmdr crypto encrypt -f ./secret.txt -o ./encrypted

# Encrypt a file with Argon2id and AES-GCM
cmdr crypto pass-encrypt -f ./secret.txt -p "MyPassword123" -o ./encrypted

# Decrypt a password-protected file
cmdr crypto pass-decrypt -f ./encrypted/secret.txt.enc -p "MyPassword123" -o ./decrypted

# Hash a file with SHA-256
cmdr checksum ./secret.txt

# Verify a direct SHA-256 hash (matching is case-insensitive)
cmdr checksum ./secret.txt --verify HASH

# Verify using a checksum file
cmdr checksum ./secret.txt --check ./secret.txt.sha256

# Verify with SHA-512
cmdr checksum ./secret.txt -a sha512 --verify HASH

# Generate a SHA-512 checksum file
cmdr checksum ./secret.txt -a sha512 -o
```

Do not pass sensitive passwords in shell history or process listings unless that is acceptable for the environment. For the password bootstrap workflow, see [Prepare Password](./docs/PREPARE-PASSWORD.md).

### Custom Git and Go Command Examples

After the matching definitions have been added to `~/.cmdr/commands.json`, invoke them directly. They remain hidden from the root help and are listed by `cmdr custom list`.

```bash
# Show the current Git branch
cmdr gbranch

# Display short working-tree status
cmdr gstatus

# Show recent commits
cmdr glog

# Export unstaged changes to roznice.patch
cmdr gdiff

# List Git remotes
cmdr gremote

# List Git stashes
cmdr gstash

# Show selected Go environment values
cmdr goenv

# Collect frontend/backend sources (only if you configure gfc)
cmdr gfc

# Run all Go tests
cmdr gtest

# Run Go static analysis
cmdr gvet
```

### Files and Projects

```bash
# Generate a directory tree
cmdr tree ./src

# Limit tree depth and use JSON output
cmdr tree ./src --depth 2 --format json

# Save a Markdown tree without copying it
cmdr tree ./src --depth 1 --format md --output tree.md

# Generate the global ignore file
cmdr tree --generate-ignore

# Combine files matching the detected project profile
cmdr files-combine

# Combine selected directories and extensions
cmdr files-combine --dir internal/profiles,pkg --extensions go,proto --name combined.txt

# Combine files from the default project-root list
cmdr files-combine -f

# Combine files from a custom project-root list with extension filtering
cmdr files-combine -f lista.txt -e go,json

# Delete all directories named logs below the current directory
cmdr clean --dir logs

# Create a named microservice template
cmdr create-service --name users

# Preview source origin annotations
cmdr annotate-origins --dir ./src --profile go --dry-run

# Preview region annotations
cmdr annotate-regions --directory ./src --profile go --dry-run

# Remove comments from one file
cmdr remove-comments --file ./main.go

# Show Go project structure recommendations
cmdr info go --tree

# Generate a Go project template
cmdr info go --template --name myservice --dir ./projects
```

### System Utilities

```bash
# Inspect a port and prompt before termination
cmdr killport --port 3000

# Terminate the process using a port without prompting
cmdr killport --port 3000 --force

# Find processes by name
cmdr killprocess --name chrome

# Terminate matching processes without prompting
cmdr killprocess --name chrome --force
```

### Gemini ASK

Set the API key through the environment or in the configuration file:

```powershell
# Set the key for the current PowerShell session
$env:GEMINI_API_KEY="YOUR_API_KEY"
```

```bash
# Set the key for the current shell session
export GEMINI_API_KEY="YOUR_API_KEY"
```

```bash
# Ask a positional or named prompt
cmdr ask "Explain this Go code"
cmdr ask -q "Review this code" -f main.go -f config.go

# Select a model for one request
cmdr ask --model gemini-3.8-flash "Review this code"

# Discover and refresh compatible models
cmdr ask models
cmdr ask models --refresh

# Inspect configuration and change the persistent model
cmdr ask config
cmdr ask config --model gemini-4-hydrogen

# Configure temporary retry behavior
cmdr ask --retries 1 "Explain this code"
cmdr ask --retries 0 "Do not retry this request"
```

CMDR retries temporary network failures and HTTP 500, 502, 503, and 504 responses. Eligible HTTP 429 responses are also retried while respecting `Retry-After`. Authentication, model-not-found, permanent quota, and malformed successful responses are not retried. The default retry count is two; the maximum is five. Retries may cause additional Gemini API usage.

### Custom Commands

```bash
# Create ~/.cmdr/commands.json if it does not exist
cmdr custom init

# List and validate configured commands
cmdr custom list
cmdr custom validate
```

Each command definition can use a separate executable and arguments:

```json
{
  "commands": {
    "gdiff": {
      "description": "Export Git diff to patch file",
      "command": "git",
      "args": ["diff"],
      "output": "roznice.patch"
    },
    "gstatus": {
      "description": "Show Git status",
      "command": "git",
      "args": ["status", "--short"]
    }
  }
}
```

A definition with `command` but no `args` is run as a shell expression:

```json
{
  "commands": {
    "gexport": {
      "description": "Export Git history",
      "command": "git log --oneline -50 > history.txt"
    }
  }
}
```

On Windows, shell expressions run through `cmd.exe /C`; on Linux and macOS they run through `/bin/sh -c`. Custom command configuration is trusted executable configuration. Direct `command` plus `args` execution is preferable where shell features are unnecessary.

Output files are written atomically and existing output files are not overwritten. Relative output paths are resolved beneath the directory where CMDR is launched.

## Configuration

CMDR uses files below the user's home directory:

| Path | Purpose |
|---|---|
| `~/.cmdr/.config.json` | Gemini API configuration and persistent model settings. |
| `~/.cmdr/commands.json` | User-defined custom commands. |
| `~/.cmdr/assets.json` | Asset utility defaults and favicon presets. |
| `~/.cmdr/.cmdrignore` | Global ignore patterns for `tree`. |
| `~/.cmdr/profiles.json` | Profile configuration, if explicitly used by the profile subsystem. |
| `~/.cmdr/models-cache.json` | Cached Gemini model discovery data. |

On Windows, `~` is the user profile, typically `%USERPROFILE%`. CMDR never prints the Gemini API key through `ask config`.

The `tree` command combines ignore rules from:

1. `~/.cmdr/.cmdrignore`.
2. `.cmdrignore` beside the CMDR executable.
3. `.cmdrignore` in the current working directory.

The asset configuration can be generated at its default location or at a custom path:

```bash
# Generate the default assets.json
cmdr assets config init

# Replace an existing asset configuration
cmdr assets config init --force

# Write to a custom path
cmdr assets config init --path ./assets.json
```

For profile fields and detection rules, see [Project Profiles](./docs/PROFILES_GUIDE.md).

## Shell Autocompletion

`completion` is a standard Cobra-generated feature with four shell subcommands. It prints a shell script or registers it with the selected shell. It does not invoke the operating system, install an OS package, or modify a user profile automatically.

Shell completion lets Tab suggest CMDR commands, subcommands, flags, and available option values. This is useful for learning command structure and reducing typing, but it is optional.

The implementation is generated by Cobra and has not been replaced with a custom parser. Supported shells are Bash, Zsh, Fish, and PowerShell. Bash and Zsh also support `--no-descriptions`.

### Bash and Git Bash

Load completion for the current Bash session:

```bash
source <(cmdr completion bash)
```

Install it once for Linux. This requires write permission to `/etc/bash_completion.d`:

```bash
cmdr completion bash | sudo tee /etc/bash_completion.d/cmdr >/dev/null
```

For a user-local Bash setup, use a completion directory supported by your Bash setup:

```bash
mkdir -p ~/.local/share/bash-completion/completions
cmdr completion bash > ~/.local/share/bash-completion/completions/cmdr
```

Git for Windows' Git Bash can source the script temporarily:

```bash
source <(cmdr completion bash)
```

Permanent Git Bash installation depends on the user's Bash completion setup. The script itself is shell-compatible, but `/etc/bash_completion.d` is not a universal Git Bash installation location.

### Zsh

Enable completion initialization once if needed:

```bash
# Add this to ~/.zshrc
autoload -U compinit; compinit
```

Load completion for the current Zsh session:

```zsh
source <(cmdr completion zsh)
```

Install it once on Linux:

```bash
cmdr completion zsh > "${fpath[1]}/_cmdr"
```

Install it once with Homebrew on macOS:

```zsh
cmdr completion zsh > "$(brew --prefix)/share/zsh/site-functions/_cmdr"
```

### Fish

Load completion for the current Fish session:

```fish
cmdr completion fish | source
```

Install it once:

```fish
mkdir -p ~/.config/fish/completions
cmdr completion fish > ~/.config/fish/completions/cmdr.fish
```

### PowerShell

Load completion for the current PowerShell session:

```powershell
cmdr completion powershell | Out-String | Invoke-Expression
```

Add the same line to a PowerShell profile for every session:

```powershell
Add-Content -Path $PROFILE -Value 'cmdr completion powershell | Out-String | Invoke-Expression'
```

The one-time setup is reusable across updates. It does not need to be regenerated merely because CMDR was updated. Regenerate and reinstall it only if commands or flags change and the current script should be refreshed.

## Documentation

| Document | Description |
|---|---|
| [Commands Reference](./docs/commands.md) | General command examples and Gemini ASK configuration. |
| [Asset Utilities](./docs/assets.md) | Complete asset, favicon, resize, conversion, and PDF reference. |
| [Project Profiles](./docs/PROFILES_GUIDE.md) | Profile detection and configuration fields. |
| [Prepare Password](./docs/PREPARE-PASSWORD.md) | JSON password preparation workflow and aliases. |
| [Tree Usage](./docs/TREE_USAGE.md) | Directory tree formats, depth, ignore rules, and examples. |
| [Updating](./docs/updating.md) | Stable/pre-release updates and platform update behavior. |
| [Releasing](./docs/releasing.md) | Build, test, package, checksum, and publish workflow. |

Run `cmdr <command> --help` for flags that are specific to the installed executable.

## Supported Platforms

| Platform | Runtime support | Release/updater support |
|---|---|---|
| Windows amd64 | Supported | Release and updater supported |
| Linux amd64 | Supported | Release and updater supported |
| macOS | Local build support in the Makefile and utilities; no release matrix | No native CMDR release/updater artifact |

The updater rejects platforms outside Windows amd64 and Linux amd64.

## Updates

CMDR provides stable and pre-release update channels.

```bash
# Check for a stable update
cmdr update --check

# Install the latest stable update
cmdr update

# Check or install a pre-release
cmdr update --check --prerelease
cmdr update --prerelease

# Allow reinstall or downgrade
cmdr update --force

# Install a specific stable version
cmdr update --version 2.1.7
```

Stable updates are the default. Pre-releases require `--prerelease`; downgrades and reinstalls require `--force`. Release details and security behavior are documented in [Updating CMDR](./docs/updating.md).

## CMD-R Inspector

`cmdr-inspector` is a separate C++ program under `cpp/`, not a subcommand of `cmdr`. It exists independently and reads basic file metadata and binary signatures.

```bash
# Display inspector help
cmdr-inspector --help

# Inspect a file
cmdr-inspector file "C:/Files/my document.pdf"
```

The inspector can report file name, size, first 16 bytes in hexadecimal, a detected format, and whether the detected format matches the file extension. Built artifacts exist in `cpp/build/` for local Windows builds, but `cmdr-inspector` is not included in the current Go release packages.

## License

See [LICENSE](./LICENSE).