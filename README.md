# Versify

[![Go Version](https://img.shields.io/badge/Go-1.21+-blue.svg)](https://golang.org)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](https://opensource.org/licenses/MIT)

Versify is a simple, yet powerful tool that automates semantic versioning based on your commit messages. Spend less time tagging and more time coding.

## Features

- **Conventional Commits:** Determines version bumps from [Conventional Commits](https://www.conventionalcommits.org/), including `!` and `BREAKING CHANGE:` footers.
- **Strict SemVer:** Validates tags as `MAJOR.MINOR.PATCH`, ignores prerelease tags when resolving the last release, and skips tags that already exist.
- **Git-Powered:** Works with your existing Git workflow. No extra configuration needed.
- **GitHub Action & CLI:** Single static binary for CI, plus a Docker Action with structured outputs and grouped Markdown release notes.
- **Flexible:** Optional `.versify.yaml` for custom bump mappings, commit ignores, path scoping, prereleases, and build metadata.

## Installation

Download the archive for your OS and architecture from the [**latest release page**](https://github.com/OpScaleHub/versify/releases/latest), or use the commands below.

### Linux

```bash
ARCH=$(uname -m)
if [ "$ARCH" = "x86_64" ]; then ARCH="amd64"; elif [ "$ARCH" = "aarch64" ]; then ARCH="arm64"; fi

curl -L "https://github.com/OpScaleHub/versify/releases/latest/download/versify-linux-${ARCH}.tar.gz" -o versify.tar.gz
tar -xzf versify.tar.gz
chmod +x "versify-linux-${ARCH}"
sudo mv "versify-linux-${ARCH}" /usr/local/bin/versify
rm versify.tar.gz
```

### macOS

```bash
ARCH=$(uname -m)
if [ "$ARCH" = "arm64" ]; then ARCH="arm64"; else ARCH="amd64"; fi

curl -L "https://github.com/OpScaleHub/versify/releases/latest/download/versify-darwin-${ARCH}.tar.gz" -o versify.tar.gz
tar -xzf versify.tar.gz
chmod +x "versify-darwin-${ARCH}"
sudo mv "versify-darwin-${ARCH}" /usr/local/bin/versify
rm versify.tar.gz
```

### Windows (PowerShell)

```powershell
$ARCH = if ($env:PROCESSOR_ARCHITECTURE -eq "ARM64") { "arm64" } else { "amd64" }
$url = "https://github.com/OpScaleHub/versify/releases/latest/download/versify-windows-$ARCH.zip"
Invoke-WebRequest -Uri $url -OutFile versify.zip
Expand-Archive -Path versify.zip -DestinationPath .
Move-Item -Path ".\versify-windows-$ARCH.exe" -Destination "C:\Windows\System32\versify.exe" # Requires admin rights
Remove-Item versify.zip
```

## Usage

Inside a Git repository, run:

```bash
versify [flags]
```

Versify prints the computed version (including prefix and suffix) to **stdout** and logs its progress to **stderr**. It always prints a version string; use `--json` or `should_bump` to detect whether a release is needed. Errors are reported on stderr with a non-zero exit code.

### Command-Line Flags

| Flag | Description | Default |
| ---- | ----------- | ------- |
| `--prefix` | Prefix for the version tag (e.g. `v`, `k8s-`). | `v` |
| `--baseline` | SemVer version (with or without prefix) or Git ref to use instead of the latest tag. Determines both the starting version and the commit range. | `(empty)` |
| `--add-suffix` | Always add a suffix derived from the short commit hash or UTC datetime. | `false` |
| `--suffix-format` | Suffix format when `--add-suffix` is set: `short-hash` or `datetime`. | `short-hash` |
| `--prerelease` | SemVer prerelease identifier (e.g. `rc` or `rc.1`). | `(empty)` |
| `--build-metadata` | SemVer build metadata (e.g. `build.1`). | `(empty)` |
| `--initial-version` | Version to start from when no release tag exists. | `0.0.0` |
| `--path` | Only analyze commits touching this path. | `(empty)` |
| `--config` | Path to a configuration file (auto-discovers `./.versify.yaml`). | `(empty)` |
| `--no-config` | Ignore any configuration file. | `false` |
| `--dir` | Directory of the Git repository to analyze. | `.` |
| `--json` | Print the full result as JSON instead of the version string. | `false` |
| `--github-output` | Write step outputs to the file in `$GITHUB_OUTPUT`. | `false` |
| `--verbose` | Log every analyzed commit and its parsed bump to stderr. | `false` |

### Examples

```bash
# Next version with a 'v' prefix
versify
# v0.2.0

# Custom prefix, prerelease and build metadata
versify --prefix "k8s-" --prerelease rc --add-suffix --build-metadata ci.1
# k8s-0.2.0-rc.a1b2c3d+ci.1

# Machine-readable output
versify --json
```

Example stderr:

```
--- SemVer Version Bumper (Conventional Commits) ---
Last released version: v0.1.2
Analyzing commits since v0.1.2...

Determined BUMP: MINOR (Found 'feat:' commit)
```

### How It Works

- `feat:` → **minor** bump (e.g. `v1.1.0` → `v1.2.0`).
- `fix:` → **patch** bump (e.g. `v1.1.0` → `v1.1.1`).
- `BREAKING CHANGE:` / `BREAKING-CHANGE:` footer in the body, or `!` after the type/scope (e.g. `feat!:`) → **major** bump. Merely mentioning the phrase in a description does not trigger a major bump.
- Other types (`docs:`, `chore:`, `style:`, etc.), non-conventional commits, and `Merge ...` commits do not trigger a bump.
- The highest bump since the last release wins. Prerelease tags are excluded from baseline resolution so a suffixed build never becomes the starting point for the next release.
- `should_bump` is `true` only when a new, untagged version was produced (a bump occurred, or a prerelease/suffix/build metadata was added).

### Optional Configuration

Place a `.versify.yaml` in the repository root (or pass `--config`). Explicit CLI flags override file values. The `types` block extends or overrides the default bump mapping; `ignore` entries are regular expressions applied to commit messages, in addition to the default merge-commit ignore.

```yaml
prefix: v
initial-version: 0.0.0
path: ""
add-suffix: false
suffix-format: short-hash
prerelease: ""
build-metadata: ""
types:
  feat: minor
  fix: patch
  perf: patch
  refactor: none
ignore:
  - '^chore\(deps\):'
```

## CI/CD Integration

### Usage as a GitHub Action

The action computes the version and writes `new_version`, `should_bump`, `bump`, `current_version`, `previous_version` and `release_notes` as step outputs.

| Input | Description | Default |
| ----- | ----------- | ------- |
| `prefix`, `baseline`, `add-suffix`, `suffix-format`, `prerelease`, `build-metadata`, `initial-version`, `path`, `config`, `no-config`, `working-directory`, `verbose` | Same as the corresponding CLI flags. | See CLI defaults |

```yaml
name: Create Release

on:
  push:
    branches:
      - main

permissions:
  contents: write

jobs:
  release:
    runs-on: ubuntu-latest
    steps:
      - name: Checkout Code
        uses: actions/checkout@v4
        with:
          fetch-depth: 0
          fetch-tags: true

      - name: Get Next Version
        id: get_version
        uses: OpScaleHub/versify@v0.6.0 # Or './' to run from a local clone

      - name: Create GitHub Release
        if: steps.get_version.outputs.should_bump == 'true'
        uses: softprops/action-gh-release@v2
        with:
          tag_name: ${{ steps.get_version.outputs.new_version }}
          name: Release ${{ steps.get_version.outputs.new_version }}
          body: ${{ steps.get_version.outputs.release_notes }}
```

### Manual CI/CD Integration

Use the binary directly on any CI platform with `--github-output` (GitHub Actions) or `--json` (any platform):

```yaml
name: Create Release

on:
  push:
    branches:
      - main

jobs:
  release:
    runs-on: ubuntu-latest
    permissions:
      contents: write
    steps:
      - uses: actions/checkout@v4
        with:
          fetch-depth: 0
          fetch-tags: true

      - name: Download and Install Versify
        run: |
          curl -L "https://github.com/OpScaleHub/versify/releases/latest/download/versify-linux-amd64.tar.gz" -o versify.tar.gz
          tar -xzf versify.tar.gz
          chmod +x versify-linux-amd64
          sudo mv versify-linux-amd64 /usr/local/bin/versify
          rm versify.tar.gz

      - name: Get Next Version
        id: get_version
        run: versify --verbose --github-output

      - name: Create GitHub Release
        if: steps.get_version.outputs.should_bump == 'true'
        uses: softprops/action-gh-release@v2
        with:
          tag_name: ${{ steps.get_version.outputs.new_version }}
          name: Release ${{ steps.get_version.outputs.new_version }}
          body: ${{ steps.get_version.outputs.release_notes }}
```

## Contributing

Contributions are welcome! Run `go test ./...` and `go vet ./...` before opening an issue or pull request.

## License

This project is licensed under the MIT License. See [LICENSE](LICENSE) for details.
