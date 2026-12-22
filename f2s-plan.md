# f2s — Project Plan

> **f2s** (free → stream; repo `f2s-cli`). CLI to search/pick a torrent (ani-cli style)
> and stream it through `mpv` or `vlc` while it downloads, using an ephemeral on-disk buffer.

## 1. Summary

| Decision        | Choice                                                       |
|-----------------|--------------------------------------------------------------|
| Language        | Go — single static binary                                    |
| Torrent engine  | `github.com/anacrolix/torrent`                               |
| Torrent source  | Scrape indexer (Nyaa for anime) + paste magnet/torrent URL   |
| Player          | `mpv` default, `vlc` optional                                |
| Caching         | Ephemeral buffer (temp dir, deleted after playback)          |
| UX              | ani-cli-like: search → fuzzy pick → play                     |

**Goal:** search an indexer or paste a magnet, pick a title, and start playback
immediately while the torrent downloads sequentially and seeks on demand.

**Non-goals (v1):** persistent offline library, web UI, cross-torrent ratio management,
Windows/macOS first-class support.

## 2. Core mechanism — stream while downloading

1. **Resolve metadata.** `client.AddMagnet()` / `AddTorrent()` → wait on
   `<-t.GotInfo()` with a timeout. Fall back to a torrent-cache resolver
   (e.g. itorrents/btcache) when DHT stalls.
2. **Select file.** `t.Files()` → pick by index, or auto-pick the largest video file
   (filtering common video extensions).
3. **Sequential, seek-aware read.** `file.NewReader()` returns a `torrent.Reader`
   implementing `io.Reader`, `io.Seeker`, `io.ReaderAt`. Call
   `file.SetPriority(torrent.PiecePriorityReadahead)` so pieces download ahead of the
   playhead.
4. **Serve over HTTP with Range support.**
   `http.ServeContent(w, r, name, time.Time{}, reader)` — because the reader is
   seekable, player `Range` requests on seek re-prioritize pieces at the new offset.
5. **Launch player.**
   `mpv --force-seekable=yes --cache=yes http://127.0.0.1:<port>/stream`
   (VLC via `--player=vlc`).

This HTTP-Range + reader approach is the whole "stream while downloading" trick:
the player behaves like it's reading a normal HTTP video file, while the torrent
engine pulls pieces on demand.

## 3. Ephemeral caching

- Spool pieces to a temp dir (`os.MkdirTemp("", "f2s-")`) used as the torrent
  client `DataDir`. This allows fast backward seek and re-read without filling the
  user's library.
- Read-ahead is bounded by piece priority + player back-pressure; memory stays flat.
- On player exit, remove the spool dir.
- Flags: `--keep` (leave data on disk), `--seed` (keep the client alive seeding after
  playback).

## 4. CLI surface

```
f2s                          # interactive: scrape → fzf pick → play
f2s search "title"           # scrape indexer, pick season → episode → quality
f2s <magnet-or-.torrent>     # direct play, skip scrape
f2s -d <magnet-or-.torrent>  # download only, no player
f2s --vlc                    # use vlc instead of mpv
f2s -q <quality> -s <season> -e <episode>
```

### Picker / progress UI

- Shell out to `fzf` when available; otherwise fall back to a numbered stdin list.
- Live status on stderr (or control API): % downloaded, buffered-ahead seconds,
  speed, peer/seed counts.

## 5. Scraper layer

- **Anime:** Nyaa.si RSS search, filtered by fansub / quality (ani-cli analog).
- **Generic fallback:** any magnet link or `.torrent` URL is always accepted.
- **Optional second indexer:** movie-oriented source via `goquery` HTML scraping.
- Parsing in Go with `encoding/xml` for RSS and `goquery` (or `colly`) for HTML.

## 6. Package layout

```
cmd/f2s/main.go
internal/torrent/     # engine wrapper: resolve, file select, stats, priority
internal/httpstream/  # Range server + control API (/stats JSON)
internal/scraper/     # nyaa RSS + generic + fallback resolver
internal/player/      # mpv / vlc spawn + argument templating
internal/ui/          # fzf picker + live progress line
```

## 7. Milestones

### M0 — Direct play (spike)
- `f2s <magnet>` → resolve → stream over HTTP → `mpv`.
- Proves the full torrent → HTTP → player loop end to end.

### M1 — Stream polish
- Seek re-prioritization verified.
- stderr progress line (%, buffered, peers, speed).
- `--vlc`, `-d` download-only, `--keep`, `--seed`.

### M2 — Scrape + pick
- Nyaa search, fzf pick, season/episode/quality resolution.
- Paste-magnet fallback path.

### M3 — UX + release
- Single `go build` binary, player title/metadata, config file
  (default player, quality, temp dir), `--resolver` fallback.

## 8. Risks & mitigations

| Risk | Mitigation |
|------|------------|
| Low seed count → buffering | Visible %/speed/peers; warn before play; picker shows seed count if available |
| Magnet metadata stalls on DHT | Timeout + torrent-cache resolver fallback |
| No incoming connections (no port forward) | Downloads still work on outgoing peers; optional listen port + UPnP later |
| Player seeking quirks | Default to mpv (`--force-seekable=yes`); VLC behind `--player=vlc` |
| Temp disk usage | Ephemeral dir removed on exit; optional `--max-buffer` cap |

## 9. Open questions

- Repo/package name: binary is `f2s`; bare `f2s` is taken on npm (v1.5.0), so use `f2s-cli` for the repo and any published package (`f2s-cli` is free on npm/PyPI/crates with zero GitHub repos).
- Which second indexer (if any) for non-anime content.
- Progress UI: plain stderr line vs. full TUI (bubbletea) vs. mpv OSD only.
- Default resume/seed policy after playback ends.
