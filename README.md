# Nkiri Downloader (Go Port)

A high-performance, concurrent CLI tool ported from TypeScript to Go for searching and downloading movies and TV series from `thenkiri.com`.

## Features

- **Concurrent Downloads**: Download multiple episodes simultaneously with a clean, multi-line progress interface.
- **Interactive Search**: Search for content directly from the terminal with a rich selection menu.
- **Multiselect Support**: Select multiple specific episodes to download using an interactive checkbox interface.
- **Resume Support**: Automatically resume interrupted downloads using HTTP Range headers.
- **Smart Extraction**: Automatically identifies Season and Episode numbers even when not explicitly labeled on the page.
- **Folder Organization**: Automatically organizes downloads into `Series Name/SXX/` folders with professional naming (`Series.Name.S01E01.mkv`).
- **Direct Link Resolution**: Resolves obfuscated hoster links (e.g., downloadwella.com) to direct file URLs.
- **JSON Output**: Support for structured JSON output for integration with other tools.

## Installation

Ensure you have [Go](https://golang.org/doc/install) installed (version 1.21+ recommended).

```bash
cd nkiri-dl-go
go mod download
go build -o nkiri-dl
```

## Usage

### Basic Search & Download
Run the tool and enter your search query when prompted:
```bash
./nkiri-dl download
```

### Direct Search
Search directly from the command line:
```bash
./nkiri-dl download "Love Phobia"
```

### Specific Episodes
Download a specific range or set of episodes:
```bash
# Range
./nkiri-dl download "Series Name" --episodes 1-8

# Specific list
./nkiri-dl download "Series Name" --episodes 1,3,5
```

### Auto-Download New Episodes
Automatically download episodes marked as "Added" on the series page:
```bash
./nkiri-dl download "Series Name" --added
```

### Advanced Options
| Flag | Description | Default |
|------|-------------|---------|
| `-p, --parallel` | Number of concurrent downloads (max 20) | 10 |
| `-r, --resume` | Resume interrupted downloads | false |
| `--retries` | Number of retries for failed tasks | 3 |
| `--json` | Output details in JSON format and exit | false |
| `--episodes` | Specific episode range (e.g., 1-16, 1,3,5) | "" |
| `--added` | Download only newly added episodes | false |

## Technical Notes

- **Parallelism**: Uses a semaphore pattern to strictly limit concurrent network tasks.
- **UI**: Uses the `mpb` library for clean, flicker-free progress bars and `survey` for interactive prompts.
- **SSL**: Configured to ignore certificate errors common on various file hosting mirrors.
- **Link Resolution**: Implements automated POST requests to bypass "Prepare Download" pages on XFileSharing-based hosts.

## Dependencies

- [cobra](https://github.com/spf13/cobra): CLI framework.
- [goquery](https://github.com/PuerkitoBio/goquery): HTML parsing.
- [resty](https://github.com/go-resty/resty): HTTP client.
- [mpb](https://github.com/vbauerster/mpb): Multi-progress bars.
- [survey](https://github.com/AlecAivazis/survey): Interactive prompts.
