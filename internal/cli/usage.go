package cli

// Usage returns the help text printed by f2s --help.
func Usage() string {
	return `f2s — stream a torrent to mpv/vlc while it downloads

Usage:
  f2s [flags]                     interactive: search -> pick -> play
  f2s [flags] search <query...>   search an indexer and pick a result
  f2s [flags] <source>            play a magnet link, .torrent URL, or .torrent file

Flags:
  -d                  download only, do not launch a player
      --player NAME   player to use: mpv (default) or vlc
      --vlc           shorthand for --player=vlc
  -q, --quality Q     preferred quality (e.g. 1080p)
  -s, --season N      preferred season number
  -e, --episode N     preferred episode number
      --keep          keep spooled torrent data after exit
      --seed          keep seeding after playback ends
      --no-upload     never upload chunks to peers
      --source LIST   comma-separated indexers: nyaa (default), piratebay, yts
      --list-sources  list available indexers and exit
      --resolver URL  metadata resolver fallback URL
  -h, --help          show this help
      --version       show version

Config:
  ~/.config/f2s/config  (or $XDG_CONFIG_HOME/f2s/config), one "key = value"
  per line; lines starting with # or ; are comments. Defaults:
      source = nyaa
      no_upload = false

  Flags override config values; the default source is nyaa when neither is set.

Flags may appear before or after positional arguments; use -- to stop flag
parsing (for example, a search query starting with a dash).
`
}
