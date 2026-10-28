# XMegadriveDownloader

Downloads from XMegaDrive. Built on [go-xmegadrive](https://github.com/RoyalFlyBy/go-xmegadrive) and [go-downloader](https://github.com/BRUHItsABunny/go-downloader).

## Install

Download the binary for your system from the [latest release](https://github.com/RoyalFlyBy/XMegadriveDownloader/releases). An installed copy can update itself with `xmegadrive_downloader update`.

| To | Run |
|---|---|
| Download a video | `xmegadrive_downloader <url, path, slug or id>` |
| Download a list, one per line | `xmegadrive_downloader --list urls.txt` |
| Pick a quality | `--quality uhd`, `--quality hd` or `--quality sd` (or a list like `hd,sd`) |
| See the streams of a video | `--list_formats` |
| Choose the names | `--namefmt "{uploader}/{title} [{id}]"` |
| Download faster | `--threads 4` |
| Use it from another program | `--progress json` |
| Get the latest version | `xmegadrive_downloader update`, or `update --check` to only look |

`--help` has everything. An input that starts with a dash goes after `--`.

## Flags

Besides the site's own flags below, the base provides `--output`, `--namefmt`, `--threads`, `--segment_threads`, `--retries`, `--amount`, `--offset`, `--proxy`, `--timeout`, `--cutoff`, `--progress`, `--debug`, `--ffmpeg_path`, `--ip_check`, `--list_formats`, `--update_check` and `--version`. Run `--help` for their defaults.

Site flags:

| Flag | Meaning |
|---|---|
| `--video` | video page URL, `/videos/<slug>/` path, bare slug or numeric video id |
| `--list` | text file with one video URL/slug/id per line (`#` comments allowed) |
| `--quality` | `uhd`, `hd` or `sd`, best first as `hd,sd`; default is the best stream |
| `--pid` | prepend `[<id>] ` to file names |
| `--cookies` | raw Cookie header for a logged-in session |

A numeric id has no page route of its own, so the client uses the site's embed page and follows its canonical link to the video page. The client library's cookie jar carries the cookies the page sets to the video host; any logged-in session cookies from `--cookies` are carried along too.

Compared with the earlier version of this downloader, `--quality` takes a quality name instead of a stream index, the default file name starts with the uploader, and `--threads` defaults to 1 like every other go-downloader program (pass `--threads 4` to match the old default).

### File names

The default is `<uploader> - <title><ext>`, falling back to the title or the slug when the page lacks them. `--namefmt` can use `{id}`, `{title}`, `{now}`, `{index}`, `{uploader}` and `{quality}`; a slash makes a folder. The extension is added.

### Logged-in sessions

The page is public, but a logged-in browser session can be passed as its Cookie header:

```sh
xmegadrive_downloader --video="https://www.xmegadrive.com/videos/<slug>/" --cookies="PHPSESSID=...; kt_tcookie=1"
```

## Development

```sh
gofmt -w .
go vet ./...
go test ./...
go run ./cmd/xmegadrive_downloader --help
go run ./cmd/xmegadrive_downloader version --update_check=false
```

Tests use a fake library and a local HTTP server, so they need no network. Only a run against the real site shows whether XMegaDrive still works as the client library expects.

The repo ships linting and vulnerability checks in `.golangci.yml` and `.github/workflows/checks.yml`. To run them as git hooks in a clone, enable them once (they need `golangci-lint` v2 and `govulncheck` on `PATH`):

```sh
git config core.hooksPath .githooks
```

`go-xmegadrive` and `go-browser-util` are private modules; set `GOPRIVATE=github.com/RoyalFlyBy/*` and have git credentials before building.

## Known bugs

* Stream URLs are signed and expire; a very long paused download may need to be restarted to get fresh URLs. Partial files resume.
* The capture has no listing endpoint (categories, tags, member pages), so collections are not supported yet; use `--list`.
