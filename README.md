# YouTube Transcript Summarizer (YTS) CLI

YTS is a command-line tool that fetches a YouTube video's captions and has an LLM summarize them, so you can find out what a video says without watching it.

## Features

- Fetch the transcript of any YouTube video that has captions, including auto-generated ones, in the language you choose
- Summarize it with a local LLM (LM Studio, Ollama) or a cloud one (Claude, OpenAI)
- Choose a short summary or a detailed analysis
- Ask a question about the video and get an answer drawn from its transcript
- Watch the output stream in as the model writes it, and save it to a file
- Keep API keys in your system keyring

## Quick start

1. Install YTS:

   ```bash
   # Linux/macOS
   curl -sSL https://raw.githubusercontent.com/conormkelly/yts-cli/main/install.sh | bash
   ```

   ```powershell
   # Windows
   irm https://raw.githubusercontent.com/conormkelly/yts-cli/main/install.ps1 | iex
   ```

2. Choose and set up a provider:

   ```bash
   # For local providers (free, runs on your machine):
   yts config set provider lmstudio  # or ollama
   ```

   ```bash
   # For cloud providers (requires API key):
   yts config set provider claude
   yts apikey set claude your-api-key
   ```

3. Generate your first summary:

   ```bash
   yts https://www.youtube.com/watch?v=dQw4w9WgXcQ
   ```

## Dependencies

You need at least one LLM provider.

### Local providers

These run models on your own machine and cost nothing to use.

#### LM Studio

- Download from [lmstudio.ai](https://lmstudio.ai/)
- Runs most GGUF models

#### Ollama

- Download from [ollama.ai](https://ollama.ai/)
- Runs llama2, codellama, mistral and many other models

### Cloud providers

These need an API key.

#### Claude (Anthropic)

- Get an API key from [anthropic.com/api](https://www.anthropic.com/api)

#### OpenAI

- Get an API key from [platform.openai.com](https://platform.openai.com/api-keys)

## Installation

### Option 1: prebuilt binaries (recommended)

#### Linux and macOS

```bash
curl -sSL https://raw.githubusercontent.com/conormkelly/yts-cli/main/install.sh | bash
```

#### Windows

```powershell
irm https://raw.githubusercontent.com/conormkelly/yts-cli/main/install.ps1 | iex
```

The script installs the latest release into `/usr/local/bin` and asks for your password if it needs sudo. Run it again to upgrade.

### Option 2: build from source

You need Go 1.23 or later.

```bash
# Clone the repository
git clone https://github.com/conormkelly/yts-cli
cd yts-cli

# Build the binary
make build

# Optional: Install globally
make install
```

`make install` puts `yts` in your Go bin directory (usually `~/go/bin`). If that directory comes before `/usr/local/bin` in your `PATH`, this copy hides any version installed by the script.

## Usage

### Summaries

```bash
# Basic summary (default: short)
yts https://www.youtube.com/watch?v=video_id

# Long summary
yts -l https://www.youtube.com/watch?v=video_id

# Save to file
yts https://www.youtube.com/watch?v=video_id -o summary.txt
```

### Questions about a video

```bash
# Ask a question about the video
yts https://www.youtube.com/watch?v=video_id -q "Does this video explain quantum computing?"

# Save the query result to a file
yts https://www.youtube.com/watch?v=video_id -q "What are the main points about climate change?" -o answer.txt
```

The model answers from the video's title and transcript only. That's handy for checking whether a video delivers what its title promises, or for finding one detail in a long video without scrubbing through it.

#### Example answer

```txt
Title: Understanding Climate Feedback Loops

Question: What are the three main positive feedback loops mentioned?

The three main positive feedback loops mentioned in the video are:

1. Ice-Albedo Feedback Loop: As ice melts due to warming, dark ocean water is exposed, which absorbs more heat than reflective ice, leading to further warming and more ice melt.

2. Water Vapor Feedback Loop: As temperatures rise, more water evaporates into the atmosphere. Since water vapor is a greenhouse gas, this increases warming, creating a self-reinforcing cycle.

3. Permafrost Methane Release: As permafrost thaws in Arctic regions, it releases trapped methane, which is a potent greenhouse gas that causes additional warming, leading to more permafrost thaw.

The video emphasizes that these positive feedback loops have the potential to accelerate climate change beyond current predictions if they reach tipping points.
```

### Example summaries

#### Short summary (default)

```txt
Title: Understanding Quantum Computing Basics

Core Message: Quantum computing harnesses quantum mechanical phenomena to solve 
specific problems exponentially faster than classical computers.

Key Points:
1. Qubits can exist in multiple states simultaneously through superposition
2. Quantum entanglement enables powerful parallel processing capabilities
3. Current practical limitations include decoherence and error correction
4. Most promising applications include cryptography and molecular simulation

Call to Action: Researchers encouraged to explore IBM's quantum computing cloud platform.
```

#### Detailed analysis (`-l`)

```txt
Title: Understanding Quantum Computing Basics

1. Executive Summary
Comprehensive introduction to quantum computing fundamentals, explaining how quantum 
mechanics enables new computing paradigms. The presentation covers basic principles, 
current challenges, and practical applications.

2. Key Concepts Covered
- Quantum superposition and its role in computation
- Entanglement as a computational resource
- Quantum gates and circuit model
- Error correction challenges and solutions

[... continues with more detailed analysis ...]
```

### Transcripts

`yts transcript` prints the transcript itself. By default an LLM adds capitalization and punctuation; `--raw` skips that and needs no provider.

```bash
# Display formatted transcript (default)
yts transcript https://www.youtube.com/watch?v=dQw4w9WgXcQ

# Display raw unformatted transcript
yts transcript --raw https://www.youtube.com/watch?v=dQw4w9WgXcQ

# Include timestamps in the output
yts transcript --timestamps https://www.youtube.com/watch?v=dQw4w9WgXcQ

# Combine flags (raw output with timestamps)
yts transcript --raw --timestamps https://www.youtube.com/watch?v=dQw4w9WgXcQ

# Save to file (works with any flag combination)
yts transcript -o transcript.txt https://www.youtube.com/watch?v=dQw4w9WgXcQ

# Use German captions, or English if the video has no German ones
yts transcript --raw --lang de,en https://www.youtube.com/watch?v=dQw4w9WgXcQ
```

Flags:

- `-o, --output`: save the transcript to a file
- `-r, --raw`: print the captions as they are, without LLM formatting
- `-t, --timestamps`: put each line's start time in front of it
- `--lang`: caption languages to try, in order (default `en`)

#### Caption language

YTS uses English captions unless you pass `--lang` with one or more language codes, which it tries in the order you give them. Summaries accept the flag too:

```bash
yts --lang de https://www.youtube.com/watch?v=dQw4w9WgXcQ
```

Within each language, captions the creator uploaded are used ahead of YouTube's auto-generated ones. Codes must match exactly, so `en` won't pick up a video whose only English track is `en-GB`; list both if you need to (`--lang en,en-GB`). If the video has none of the languages you asked for, YTS stops and prints the languages it does have.

#### Formatting example

Raw captions:

```txt
hey guys today were gonna talk about quantum computing its pretty cool and it uses
these things called qubits which are different from regular bits
```

Formatted:

```txt
Hey guys! Today we're gonna talk about quantum computing. It's pretty cool and it 
uses these things called qubits, which are different from regular bits.
```

## Configuration

### Provider

```bash
# Set default provider
yts config set provider lmstudio  # or: ollama, claude, openai

# Override for single command
yts -p ollama https://youtube.com/watch?v=video_id
```

### API keys

Cloud provider keys are stored in your system keyring, not in the config file.

```bash
# Store API keys in system keyring
yts apikey set claude your-api-key
yts apikey set openai your-api-key

# Remove stored keys
yts apikey delete claude
yts apikey delete openai

# Verify key status
yts config view
```

### Viewing and editing settings

```bash
# View current settings
yts config view

# Edit configuration file
yts config edit

# Set individual values
yts config set providers.claude.temperature 0.7
```

### Settings you can change

```bash
# Global
provider                           # Active provider selection
version                            # Configuration version

# Query Settings
queries.system_prompt              # Template for answering questions about videos

# LM Studio Settings
providers.lmstudio.base_url       # API endpoint
providers.lmstudio.model          # Model name

# Ollama Settings
providers.ollama.base_url         # API endpoint
providers.ollama.model            # Model name

# Claude Settings
providers.claude.model            # Model name
providers.claude.temperature      # Generation temperature (0.0-1.0)
providers.claude.max_tokens       # Maximum response tokens
providers.claude.timeout_seconds  # API timeout
providers.claude.max_retries      # Retry attempts

# OpenAI Settings
providers.openai.model           # Model name
providers.openai.temperature     # Generation temperature
providers.openai.max_tokens      # Maximum response tokens
providers.openai.timeout_seconds # API timeout
providers.openai.max_retries     # Retry attempts
providers.openai.organization_id # Optional org ID
```

### Config file location

- Linux: `~/.config/yts/config.json`
- macOS: `~/Library/Application Support/yts/config.json`
- Windows: `%AppData%\yts\config.json`

### Environment variables

Environment variables override the config file:

```bash
# Provider Selection
export YTS_PROVIDER=claude

# LM Studio
export YTS_LMSTUDIO_URL=http://localhost:1234
export YTS_LMSTUDIO_MODEL=llama-2-13b-chat

# Ollama
export YTS_OLLAMA_URL=http://localhost:11434
export YTS_OLLAMA_MODEL=mistral

# Claude
export YTS_CLAUDE_MODEL=claude-3-sonnet-20240229
export YTS_CLAUDE_TEMPERATURE=0.7
export YTS_CLAUDE_MAX_TOKENS=4096
export YTS_CLAUDE_TIMEOUT=120

# OpenAI
export YTS_OPENAI_MODEL=gpt-4
export YTS_OPENAI_TEMPERATURE=0.7
export YTS_OPENAI_MAX_TOKENS=4096
export YTS_OPENAI_TIMEOUT=120
export YTS_OPENAI_ORG_ID=org-...
```

## Troubleshooting

### No transcript found

The error lists the caption languages the video has. Pass one of them with `--lang`. YTS doesn't translate captions, so it can't give you a language the video has no track for. If the error says transcripts are disabled, the video has no captions at all.

### YouTube is blocking requests from your IP address

YouTube has rate-limited you (HTTP 429) or served a reCAPTCHA. Wait a while, or try from another network. Requests from cloud servers are blocked far more often than from home connections.

### Provider not responding

For LM Studio or Ollama, check that the app is running, that the URL and port in your config match it, and that a model is loaded. For Claude or OpenAI, check your API key, your connection and the provider's status page.

### Rate limits or quota exceeded

Check your quota with the cloud provider. For a lot of videos, a local provider avoids the limit entirely.

### Speed

Fetching a transcript usually takes 1 to 3 seconds. A summary takes 10 to 30 seconds with a cloud provider and 30 to 120 seconds with a local one, depending on your hardware. Videos over an hour take longer. There's no maximum video length.

## How it works

YTS reads the video's caption track list from YouTube, picks a track in your chosen language (creator-uploaded captions first, then auto-generated ones), and converts the caption XML to plain text. It sends that text to your LLM provider with a prompt for the summary type, query or formatting you asked for, and streams the reply to your terminal as it arrives. Cloud providers retry failed requests up to `max_retries` times. With `-o`, the result is also written to a file.

## Contributing

1. Fork the repository
2. Create a branch: `git checkout -b feature/amazing-feature`
3. Commit your changes: `git commit -am 'Add some feature'`
4. Push the branch: `git push origin feature/amazing-feature`
5. Open a pull request

## Legal notice

This tool reads publicly available YouTube captions, which I believe falls under fair use. Even so, read YouTube's Terms of Service, keep your request rate reasonable, and don't use YTS for mass data collection. For commercial use, look at YouTube's official API instead.

## License

MIT. See the [LICENSE](LICENSE) file.

## Acknowledgments

- Transcript fetching follows [youtube-transcript-api](https://github.com/jdepoix/youtube-transcript-api)
- CLI built with [Cobra](https://github.com/spf13/cobra)
- Configuration handled by [Viper](https://github.com/spf13/viper)
- API keys stored with [go-keyring](https://github.com/zalando/go-keyring)
