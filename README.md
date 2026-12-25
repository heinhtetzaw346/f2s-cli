# f2s — free → stream

`f2s` is a small command-line tool that searches a torrent indexer (or takes a
magnet link / `.torrent` source), lets you pick a result, and starts playback in
`mpv` (or `vlc`) while the torrent downloads sequentially on demand. Pieces are
spooled to an ephemeral temp directory that is removed after playback.

> **Alpha software.** Expect rough edges and breaking changes between
> pre-releases. The first alpha targets **Linux** and **Termux (Android)**.

## Features

- Search and pick from built-in sources: `nyaa` (RSS, default), `piratebay`
  (apibay JSON), `yts` (API v2).
- Direct playback from a magnet link, a `.torrent` URL, or a local `.torrent`
  file.
- Streams over a localhost HTTP Range server to `mpv` (default) or `vlc`;
  seeking re-prioritizes pieces around the new playhead.
- Live progress line (percentage, speed, peers, seeds, buffered-ahead) and a
  JSON `/stats` endpoint on the local stream server.
- Optional `fzf` picker with a numbered fallback prompt.
- Download-only mode, keep spool data, keep seeding, and `--no-upload`.
- Config file at `~/.config/f2s/config` (or `$XDG_CONFIG_HOME/f2s/config`).

## Requirements

- **Linux:** `mpv` (or `vlc`), optional `fzf`; the binary is static
  (`CGO_ENABLED=0`).
- **Termux:** install `mpv` and optional `fzf` with
  `pkg install mpv fzf`. `mpv` is recommended; VLC availability depends on your
  Termux repository.
- **Building / `go install`:** Go **1.26.12 or newer** (the module's `go`
  directive requires it).

## Installation (alpha)

### Prebuilt binaries

Alpha releases are published on the
[GitHub Releases page](https://github.com/heinhtetzaw346/f2s-cli/releases).
Assets are named:

```
f2s-v0.1.0-alpha.1-linux-amd64.tar.gz
f2s-v0.1.0-alpha.1-linux-arm64.tar.gz   # Termux on aarch64
f2s-v0.1.0-alpha.1-linux-armv7.tar.gz   # Termux on armv7l
f2s-v0.1.0-alpha.1-linux-386.tar.gz
SHA256SUMS
```

Each tarball contains the `f2s` binary and `LICENSE`.

**Linux (x86_64):**

```sh
VERSION=v0.1.0-alpha.1
tmp=$(mktemp -d)
curl -fL -o "$tmp/f2s.tar.gz" \
  "https://github.com/heinhtetzaw346/f2s-cli/releases/download/${VERSION}/f2s-${VERSION}-linux-amd64.tar.gz"
tar -xzf "$tmp/f2s.tar.gz" -C "$tmp"
mkdir -p "$HOME/.local/bin"
install -m 755 "$tmp/f2s" "$HOME/.local/bin/f2s"
rm -rf "$tmp"
f2s --version
```

Make sure `$HOME/.local/bin` is on your `PATH`.

**Termux:**

Pick the asset matching `uname -m` (`aarch64` → `linux-arm64`,
`armv7l` → `linux-armv7`, `x86_64` → `linux-amd64`, `i686` → `linux-386`):

```sh
pkg update
pkg install mpv fzf
VERSION=v0.1.0-alpha.1
ARCH=linux-arm64   # change to linux-armv7 for 32-bit ARM devices
tmp=$(mktemp -d)
curl -fL -o "$tmp/f2s.tar.gz" \
  "https://github.com/heinhtetzaw346/f2s-cli/releases/download/${VERSION}/f2s-${VERSION}-${ARCH}.tar.gz"
tar -xzf "$tmp/f2s.tar.gz" -C "$tmp"
install -m 755 "$tmp/f2s" "$PREFIX/bin/f2s"
rm -rf "$tmp"
f2s --version
```

### `go install`

With Go 1.26.12+ on your `PATH`:

```sh
# latest release/tag
go install github.com/heinhtetzaw346/f2s-cli/cmd/f2s@latest

# or a specific alpha tag
go install github.com/heinhtetzaw346/f2s-cli/cmd/f2s@v0.1.0-alpha.1
```

The binary is installed to `$(go env GOPATH)/bin` (or `$GOBIN`); add that
directory to your `PATH`.

On Termux, if the packaged Go is older than 1.26.12, let Go fetch a newer
toolchain automatically:

```sh
GOTOOLCHAIN=auto go install github.com/heinhtetzaw346/f2s-cli/cmd/f2s@v0.1.0-alpha.1
```

Or build from a checkout:

```sh
git clone https://github.com/heinhtetzaw346/f2s-cli.git
cd f2s-cli
go install ./cmd/f2s
```

For a local build instead of installing:

```sh
go build -o f2s ./cmd/f2s
./f2s --version
```

## Usage

```text
f2s [flags]                     interactive: search -> pick -> play
f2s [flags] search <query...>   search an indexer and pick a result
f2s [flags] <source>            play a magnet link, .torrent URL, or .torrent file
```

Examples:

```sh
# Interactive prompt -> source search -> fzf/numbered picker -> mpv
f2s

# Search Nyaa (default) and filter by quality
f2s search "one piece" -q 1080p

# Search multiple sources at once
f2s search "matrix" --source nyaa,piratebay,yts

# Direct playback
f2s "magnet:?xt=urn:btih:..."
f2s ./some-release.torrent
f2s https://example.com/release.torrent

# Download only (keeps the data and prints its path)
f2s -d "magnet:?xt=urn:btih:..."

# VLC instead of mpv
f2s --vlc "magnet:?xt=urn:btih:..."

# Never upload chunks to peers
f2s --no-upload "magnet:?xt=urn:btih:..."

# Keep spooled data or keep seeding after playback
f2s --keep "magnet:?xt=urn:btih:..."
f2s --seed "magnet:?xt=urn:btih:..."
```

Key flags:

| Flag | Description |
|---|---|
| `-d` | Download only, no player |
| `--player NAME` / `--vlc` | Use `mpv` (default) or `vlc` |
| `-q, --quality Q` | Filter by quality (e.g. `1080p`) |
| `-s, --season N`, `-e, --episode N` | Filter by season/episode |
| `--source LIST` | Comma-separated indexers (`nyaa`, `piratebay`, `yts`) |
| `--list-sources` | List available indexers and exit |
| `--keep` | Keep spooled torrent data after exit (path is printed) |
| `--seed` | Keep seeding after playback until Ctrl-C |
| `--no-upload` | Never upload chunks to peers (conflicts with `--seed`) |
| `-h, --help`, `--version` | Help / version |

`--no-upload` is also reflected in the run output (`[no-upload]` on the
streaming/download lines, `no-upload` on the live progress line, and
`"no_upload": true` in `/stats`).

## Configuration

Create `~/.config/f2s/config` (or `$XDG_CONFIG_HOME/f2s/config`). The file is
line-based `key = value`; blank lines and lines starting with `#` or `;` are
ignored; values may be quoted.

```ini
# f2s config
source = nyaa, piratebay, yts
no_upload = false
```

- `source` (alias `sources`): comma-separated default indexers. Defaults to
  `nyaa` when unset.
- `no_upload`: `true`/`false`, disables uploads by default.

Precedence: **CLI flags > config file > built-in defaults**. For example,
`--no-upload=false` overrides `no_upload = true` in the config.

## Scraper sources

- `nyaa` — Nyaa.si RSS search (anime).
- `piratebay` — The Pirate Bay through the apibay.org JSON API.
- `yts` — YTS API v2 movie torrents.

Sources live in `internal/scraper/` behind the `scraper.Source` interface and
register themselves in `init()`; `--source` picks one or more, and results are
deduplicated and sorted by seeders.

## Platform support

- **Linux / Termux:** supported for the first alpha and built in the release
  pipeline as static Linux binaries (`amd64`, `arm64`, `armv7`, `386`).
  Termux uses the `linux-arm64` (aarch64) or `linux-armv7` (armv7l) assets.
- **Windows / macOS:** not officially supported yet, but cross-compilation is
  verified (`windows/amd64`, `darwin/amd64`, `darwin/arm64` with
  `CGO_ENABLED=0`). The code is pure Go and the runtime pieces exist for both
  platforms (`mpv`/VLC, `fzf`); `fzf` is optional because of the numbered
  fallback. Remaining work before shipping assets:
  - verify mpv/VLC argument behavior and PATH discovery on Windows/macOS
    (`mpv.exe` must be on `PATH`; VLC on Windows may not add itself to `PATH`),
  - verify terminal progress/escape handling outside Unix terminals,
  - verify cleanup/deletion of the spool directory (Windows file locking) and
    signal handling,
  - note the config path uses the OS user config dir: `%AppData%\f2s\config`
    on Windows and `~/Library/Application Support/f2s/config` on macOS,
  - add Windows/macOS release assets to the pipeline and test them.

## Alpha release pipeline

`.github/workflows/release.yml` runs on semver tag pushes matching `v*.*.*`
and validates the tag strictly (`vMAJOR.MINOR.PATCH[-PRERELEASE][+BUILD]`, for
example `v0.1.0-alpha.1`). It:

1. runs the full CI workflow (format, vet, build, race tests, govulncheck,
   gosec, module verification) and only continues if tests pass,
2. cross-compiles static Linux binaries for `amd64`, `arm64`, `armv7`, `386`
   with the tag injected as `main.version`,
3. packages each binary with `LICENSE` into a `.tar.gz`,
4. generates `SHA256SUMS`,
5. creates the GitHub Release and uploads the tarballs + checksums, marked as
   a pre-release when the tag's version has a prerelease suffix.

To cut an alpha release:

```sh
git tag -a v0.1.0-alpha.1 -m "f2s v0.1.0-alpha.1"
git push origin v0.1.0-alpha.1
```

## Development

```sh
go test ./...
go test -race ./...
go vet ./...
gofmt -l .
go run golang.org/x/vuln/cmd/govulncheck@latest ./...
go run github.com/securego/gosec/v2/cmd/gosec@latest -quiet -fmt=text ./...
```

## License

GPL-3.0 — see [LICENSE](LICENSE).
