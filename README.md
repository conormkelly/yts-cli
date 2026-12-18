# YTS: YouTube transcripts for the command line

YTS prints a YouTube video's captions as plain text, so you can pipe them into an LLM and find out what a video says without watching it. It also counts the watch time that saves you.

```bash
yts 'https://youtu.be/VIDEO_ID' | claude -p "summarize this in 5 bullet points"
yts 'https://youtu.be/VIDEO_ID' | ollama run llama3.2 "does this video explain how to tune the PID loop?"
yts 'https://youtu.be/VIDEO_ID' | llm "what's the one thing I should take away?"
```

YTS doesn't call any model itself. The examples use [Claude Code](https://claude.com/claude-code), [Ollama](https://ollama.com) and [llm](https://llm.datasette.io), but anything that reads stdin works.

Quote the URL in zsh: an unquoted `?` is a glob and the shell refuses the command.

## Installation

### Prebuilt binaries

Linux and macOS:

```bash
curl -fsSL https://raw.githubusercontent.com/conormkelly/yts-cli/main/install.sh | bash
```

Windows:

```powershell
irm https://raw.githubusercontent.com/conormkelly/yts-cli/main/install.ps1 | iex
```

The script checks the download against the release's checksums and installs `yts` into `~/.local/bin`, which needs no sudo. If that directory isn't on your PATH yet, it prints the line to add. Run it again to upgrade.

To install somewhere else, set `YTS_INSTALL_DIR`. For a directory you can't write to, such as `/usr/local/bin`, run it from a terminal so sudo can ask for your password:

```bash
curl -fsSL https://raw.githubusercontent.com/conormkelly/yts-cli/main/install.sh | YTS_INSTALL_DIR=/usr/local/bin bash
```

Release archives also carry a signed build provenance attestation, which you can check with the GitHub CLI: `gh attestation verify yts_darwin_arm64.tar.gz --repo conormkelly/yts-cli`.

### From source

You need Go 1.26 or later.

```bash
git clone https://github.com/conormkelly/yts-cli
cd yts-cli
make build    # writes bin/yts
make install  # optional: installs into your Go bin directory
```

The Go bin directory is usually `~/go/bin`. If it comes before the script's install directory (`~/.local/bin` by default) in your `PATH`, this copy hides any version the script installed.

## Usage

```bash
# Print the title and transcript
yts 'https://www.youtube.com/watch?v=VIDEO_ID'

# Put each line's start time in front of it, e.g. to ask an LLM where something is said
yts -t 'https://youtu.be/VIDEO_ID'

# Save to a file
yts 'https://youtu.be/VIDEO_ID' > transcript.txt

# German captions, or English if the video has none
yts --lang de,en 'https://youtu.be/VIDEO_ID'
```

Output starts with `Title: <video title>` and a blank line, then one caption per line. The title lets a model check whether the video delivers what it promises.

### Caption language

YTS uses English captions unless you pass `--lang` with one or more language codes, which it tries in order. Within a language, captions the creator uploaded win over YouTube's auto-generated ones. Codes must match exactly, so `en` won't pick up a video whose only English track is `en-GB`; list both if you need to (`--lang en,en-GB`). If the video has none of the languages you asked for, YTS stops and prints the languages it does have.

## Time saved

Each fetch counts as a video you didn't have to watch. `yts stats` shows the totals:

```txt
$ yts stats
                videos   time saved
last 7 days          4       1h 12m
last 30 days        19       5h 47m
all time            63      21h 03m
```

Time saved is each video's full length, without subtracting the time you spent reading about it. A video fetched more than once counts once, on the day of its first fetch.

The history is `history.jsonl`, one JSON line per fetch:

- Linux: `~/.config/yts/history.jsonl`
- macOS: `~/Library/Application Support/yts/history.jsonl`
- Windows: `%AppData%\yts\history.jsonl`

Delete it to start counting again. If YTS can't write to it, the transcript still prints and a warning goes to stderr.

## Upgrading from 0.x

1.0 is a breaking release: YTS no longer summarizes, it prints the transcript for you to pipe. The [v1.0.0 release notes](https://github.com/conormkelly/yts-cli/releases/tag/v1.0.0) list what was removed and how to clear out the API keys the old version stored.

## Troubleshooting

### No transcript found

The error lists the caption languages the video has. Pass one of them with `--lang`. YTS doesn't translate captions, so it can't give you a language the video has no track for. If the error says transcripts are disabled, the video has no captions at all.

### YouTube is limiting requests from this connection

YouTube has answered with HTTP 429 or a CAPTCHA page. Wait a while and try again.

## How it works

YTS asks YouTube for the video's caption tracks and length, picks a track as described under caption language, converts the caption XML to plain text and prints it. Then it appends the video's ID, title and length to the history.

## Contributing

Issues and pull requests are welcome.

## Intended use

YTS is for one person reading about a video they'd otherwise watch. It fetches one video per run and has no batch or playlist mode, by design.

Please don't use it to collect transcripts in bulk or to republish them. The people who make these videos, many of them small creators, put real work into them and earn from people watching. Taking their words wholesale skips past them. Check YouTube's Terms of Service, and for commercial use, look at YouTube's official API instead.

## License

MIT. See the [LICENSE](LICENSE) file.

## Acknowledgments

- Transcript fetching follows [youtube-transcript-api](https://github.com/jdepoix/youtube-transcript-api)
- CLI built with [Cobra](https://github.com/spf13/cobra)
