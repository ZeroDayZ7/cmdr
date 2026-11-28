# CMDR Binary and Build Artifact Audit

Date: 2026-11-28

> Migration status: implemented. The VS Code local-build task and command documentation now use `make build`; `make clean` no longer removes `bin/cmdr.exe`.

## 1. Executive Summary

CMDR currently has two overlapping Windows executable locations:

- `bin/cmdr.exe` is a legacy/convenience build location used by the VS Code task and command documentation.
- `bin/windows/amd64/cmdr.exe` is the native Windows release artifact produced and consumed by the release build and packaging scripts.

The two executables are not byte-identical or equivalent in build configuration. `bin/cmdr.exe` is larger, has no Windows version resource, has no injected commit/build metadata, and was likely built by the repository's simple VS Code/direct `go build` workflow. `bin/windows/amd64/cmdr.exe` is smaller, was built with `-trimpath`, `-s -w`, injected version/commit/build metadata, and Windows version-resource metadata.

`bin/local/` and `bin/linux/` do not currently exist. They are intended generated locations for future local and Linux builds, while `bin/windows/amd64/cmdr.exe` exists and is the only release binary currently present.

`bin/cmdr.exe` is genuinely redundant for the supported Makefile, native release scripts, GitHub release workflow, and packaging workflow. It is not redundant relative to developer habits or existing VS Code/documentation automation unless those references are migrated to `make build`.

## 2. Artifact Inventory

| Path | Current contents | Platform / architecture | Approximate size | Purpose | Origin / build configuration |
|---|---|---:|---:|---|---|
| `bin/cmdr.exe` | `cmdr.exe` | Windows / amd64 | 22.94 MB | Legacy direct-build convenience executable | Generated directly by `.vscode/tasks.json` and documented in `docs/commands.md`; simple `go build -o bin/cmdr.exe .`. No repository Makefile/local-build target generates this path. Runtime application version is `2.1.7-rc.2`, but Git commit and build date are unknown because build metadata was not injected. No Windows FileVersion/ProductVersion resource was detected. |
| `bin/windows/` | `amd64/` directory | Windows amd64 container | — | Native Windows release build location | Consumed by `scripts/package-release.ps1` and the Makefile packaging targets. |
| `bin/windows/amd64/cmdr.exe` | `cmdr.exe` | Windows / amd64 | 10.25 MB | Native Windows release binary | Produced by `scripts/build-windows.ps1`; also forms the Windows source for local Makefile packaging and GitHub Release packaging. Built with `-trimpath`, `-s -w`, and injected version/commit/build-date ldflags. It has Windows resource metadata: FileVersion `2.1.7`, ProductVersion `2.1.7-rc.2`, description `cmdr command-line developer tools`. Runtime Git commit is `38b85c9183e1` and build date is `2026-11-28T18:17:44Z`. |
| `bin/linux/` | Currently absent | Linux / amd64 intended | — | Native Linux release build location | `scripts/build-linux.sh` creates `bin/linux/amd64/cmdr`. It is not currently present in the working tree. |
| `bin/linux/amd64/cmdr` | Currently absent | Linux / amd64 intended | — | Native Linux release binary | Intended to be produced by `scripts/build-linux.sh amd64 <version>` or `make release-build` on Linux/WSL. It is not currently present. |
| `bin/local/` | Currently absent | Host OS / amd64 or arm64 intended | — | Local development builds | The Makefile's `make build`/`make build-local` creates `bin/local/<host-os>/<host-arch>/`. It is not currently present. |
| `bin/local/windows/amd64/cmdr.exe` | Currently absent | Windows / amd64 intended | — | Local Windows development build | Intended output of `make build` on Windows or `make build` with a matching host/output configuration. |
| `bin/local/linux/amd64/cmdr` | Currently absent | Linux / amd64 intended | — | Local Linux development build | Intended output of `make build` on Linux. |

Both existing executables report Go 1.27.0, `CGO_ENABLED=1`, amd64, and the Windows PE target. Both currently record the repository state as dirty and share the same Git revision `38b85c9183e1`. The release binary additionally records `-trimpath=true`; the direct binary does not.

## 3. Build and Usage Analysis

### VS Code and direct build

- `.vscode/tasks.json` defines the default build task `go build -o bin/cmdr.exe .`.
- `docs/commands.md` documents `go build -o bin/cmdr.exe`.
- Neither task passes `-trimpath` or ldflags for application version, commit or build date.

### Makefile local build

- `make build` and `make build-local` default to `bin/local/$(HOST_OS)/$(HOST_ARCH)/`.
- The Makefile injects version, commit and build date ldflags and uses `CGO_ENABLED=1`, `-trimpath`, `-s -w`.
- The Makefile does not consume or create `bin/cmdr.exe` for local builds.
- `make clean` removes `dist/`, `bin/local/`, `bin/linux/`, `bin/windows/`, `bin/cmdr.exe`, and temporary Windows resource files.

### Native release builds

- `make release-build` invokes `scripts/build-windows.ps1` on Windows or `scripts/build-linux.sh` on Linux.
- `scripts/build-windows.ps1` creates `bin/windows/<arch>/cmdr.exe`, generates Windows version resources, and injects version, commit and build-date ldflags.
- `scripts/build-linux.sh` creates `bin/linux/<arch>/cmdr` and injects equivalent ldflags.

### Packaging and release

- `make package` consumes `bin/windows/amd64/cmdr.exe` and `bin/linux/amd64/cmdr`.
- `scripts/package-release.ps1` reads only `bin/windows/amd64/cmdr.exe` for Windows packaging.
- The GitHub Actions release workflow does not use `bin/cmdr.exe`, `bin/local/`, `bin/windows/`, or `bin/linux/`. It builds temporary `dist/cmdr.exe` and `dist/cmdr`, uploads them as workflow artifacts, and packages copies of those binaries for the GitHub Release.
- The GitHub Actions test workflow similarly builds temporary binaries under `dist/` and does not use `bin/cmdr.exe`.

### Documentation

- `docs/releasing.md` describes `bin/local/`, `bin/windows/amd64/cmdr.exe`, and `bin/linux/amd64/cmdr` as the relevant local/release locations.
- It also lists `bin/cmdr.exe` in cleanup behavior, reflecting the VS Code/direct build convention.
- `docs/commands.md` and `.vscode/tasks.json` are the current references that keep `bin/cmdr.exe` relevant.

### Source-control handling

- `.gitignore` ignores the entire `bin/` directory, so none of the scoped binary directories or executables should be committed.
- No tests directly reference `bin/cmdr.exe`, `bin/local/`, `bin/windows/`, or `bin/linux/`.

## 4. Duplication and Obsolete Artifacts

### `bin/cmdr.exe`

`bin/cmdr.exe` is **not an identical copy** of `bin/windows/amd64/cmdr.exe`:

- The files have different hashes and sizes.
- `bin/cmdr.exe` is approximately 22.94 MB versus 10.25 MB for the release binary.
- `bin/cmdr.exe` lacks embedded Windows version information and injected Git/build metadata.
- `bin/windows/amd64/cmdr.exe` is stripped, trimmed, resource-enhanced, and built with release metadata.

Functionally, both are Windows amd64 console executables, so they overlap for manual execution on a Windows host. However, they represent two different build modes: a direct developer build versus a native release build.

`bin/cmdr.exe` is not required by Makefile builds, release scripts, packaging scripts, GitHub Actions, or tests. It is required only by the existing VS Code direct build task and direct-build documentation. It can be considered obsolete as a canonical release artifact, but it remains a convenient legacy developer output until those references are migrated.

### `bin/local/` versus `bin/windows/amd64/`

These are not duplicates in purpose:

- `bin/local/` is for host-specific development builds.
- `bin/windows/amd64/` is for supported Windows release builds and packaging.

A local Windows build could coincidentally contain the same source and build date and resemble a release build, but its purpose and location differ. The release binary adds Windows resource metadata and uses an explicit release version/build metadata workflow.

### Missing Linux/local directories

`bin/local/` and `bin/linux/` are currently absent, so no duplication exists there. Their absence is normal for a clean generated-artifact state, but it does mean the repository's documented local/release layouts are not all represented in the current working tree.

## 5. Recommendations

### Artifacts that should remain

- `bin/local/<os>/<arch>/`: canonical location for local `make build` output.
- `bin/windows/amd64/cmdr.exe`: canonical native Windows release output and packaging input.
- `bin/linux/amd64/cmdr`: canonical native Linux release output and packaging input.
- `dist/`: remains appropriate for packaging and GitHub workflow staging, but should remain generated-only.

### Artifacts that could be removed

- `bin/cmdr.exe` can be removed when developer workflow migration is complete.

Before removal, update the VS Code task and `docs/commands.md` to use `make build`, or explicitly change the direct task to `bin/local/windows/amd64/cmdr.exe`. Otherwise, existing editor and documentation users will retain an unexpected legacy location.

### Generated-only artifacts

All scoped binary directories and executables should remain ignored/generated artifacts. They should not be committed or treated as source-controlled deliverables. Rebuilding them should be deterministic enough to validate source changes, while release archives/checksums remain the actual distributable artifacts.

A clean Windows layout would therefore be:

- `bin/local/windows/amd64/cmdr.exe` for local development.
- `bin/windows/amd64/cmdr.exe` for native Windows release preparation.

A clean Linux layout would be:

- `bin/local/linux/amd64/cmdr` for local development.
- `bin/linux/amd64/cmdr` for native Linux release preparation.

## 6. Safe Cleanup Plan

No cleanup was performed.

To remove `bin/cmdr.exe` safely:

1. Update `.vscode/tasks.json` so its default build task calls `make build` or writes to `bin/local/windows/amd64/cmdr.exe`.
2. Update `docs/commands.md` to describe the Makefile/local output rather than direct `go build -o bin/cmdr.exe`.
3. Run and verify the updated local build workflow.
4. Remove `bin/cmdr.exe` only after confirming no external script or developer instruction depends on it.
5. Leave `.gitignore`, Makefile release targets, and GitHub workflows unchanged unless a broader path migration is intentionally undertaken.

The likely impact is limited to direct VS Code/documentation workflows. It does not affect release packaging, GitHub Actions, tests, or Makefile builds. If the VS Code task is migrated but `make build` is also used from Linux or another host, ensure the task uses the correct host-local output rather than assuming Windows.
