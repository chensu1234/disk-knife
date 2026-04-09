# disk-knife 🔪

> Smart disk usage analyzer and cleanup assistant

[![License: MIT](https://img.shields.io/badge/License-MIT-green.svg)](https://opensource.org/licenses/MIT)
[![Go Version](https://img.shields.io/badge/Go-1.21+-00ADD8.svg)](https://golang.org/)
[![Platform](https://img.shields.io/badge/Platform-macOS%20|%20Linux-blue.svg)](https://github.com/chensu1234/disk-knife)

`disk-knife` is a fast, powerful disk usage analyzer that scans directories, identifies where your disk space is being used, finds duplicate files, and provides actionable cleanup suggestions.

## ✨ Features

- 🚀 **Blazing fast** — Written in Go, scans millions of files in seconds
- 📊 **Comprehensive analysis** — Shows largest files, largest directories, and top-level breakdown
- 🔁 **Duplicate detection** — Finds duplicate files using MD5 hashing
- 📄 **Multiple output formats** — Text, JSON, and tree views
- 👁️ **Watch mode** — Continuously monitor disk usage changes over time
- 🧹 **Cleanup suggestions** — Actionable recommendations for reclaiming space
- 🎯 **Flexible filtering** — Exclude patterns, minimum file size, depth control
- 📁 **Structured reports** — Save scan results to JSON for later analysis

## 🏃 Quick Start

### Installation

```bash
# Clone the repository
git clone https://github.com/chensu1234/disk-knife.git
cd disk-knife

# Build the binary
go build -o bin/disk-knife ./cmd/disk-knife

# Add to PATH (optional)
export PATH="$PATH:$(pwd)/bin"
```

### Basic Usage

```bash
# Scan current directory
./bin/disk-knife .

# Scan a specific path
./bin/disk-knife /Users/you/Documents

# Scan with custom top N
./bin/disk-knife ~ --top 30

# Find duplicate files
./bin/disk-knife . --duplicates

# Watch mode (re-scan every 60 seconds)
./bin/disk-knife . --watch --interval 60

# Save report to file
./bin/disk-knife /path/to/scan -r reports/scan.json
```

### Command-line Options

| Short | Long | Description | Default |
|-------|------|-------------|---------|
| `-n` | `--top N` | Show top N largest files/directories | `20` |
| `-d` | `--depth N` | Max directory depth to scan | `999` |
| `-f` | `--format` | Output format: `text`, `json`, `tree` | `text` |
| `-a` | `--all` | Include hidden files and directories | `false` |
| `-e` | `--exclude` | Exclude patterns (can be repeated) | - |
| `-m` | `--min-size N` | Minimum file size to report (bytes) | `0` |
| `-r` | `--report PATH` | Save JSON report to file | - |
| - | `--duplicates` | Find duplicate files (slower) | `false` |
| `-w` | `--watch` | Watch mode: re-scan periodically | `false` |
| `-i` | `--interval N` | Watch interval in seconds | `60` |
| `-h` | `--help` | Show help information | - |
| `-v` | `--version` | Show version information | - |

### Output Format Examples

**Text (default):**
```
🔍 disk-knife v1.0.0 - Scanning: /Users/you/Documents

✅ Scan complete in 2.3s — 12,847 files, 1,203 dirs, 48.6 GB total

📁 Directory                                         Size
──────────────────────────────────────── ───────────────
📂 Projects                                       15.2 GB
📂 Downloads                                       12.8 GB
📄 Library                                         8.4 GB
...

🗂️  Largest Directories (top 20 by size)
SIZE       FILES      PATH
────────── ────────── ──────────────────────────────────────────────────
15.2 GB    3,421     Projects/my-app
12.8 GB    128       Downloads
8.4 GB     2,104     Library
...

📄 Largest Files (top 20 by size)
SIZE         MODIFIED             PATH
──────────── ──────────────────── ──────────────────────────────────────────────────
4.2 GB       2026-01-15           Projects/vm-disk.vmdk
2.1 GB       2025-11-20           Downloads/macos-installer.dmg
...
```

**JSON:**
```bash
disk-knife . --format json | jq '.total_size'
```

**Tree:**
```bash
disk-knife . --format tree
```

## ⚙️ Configuration

Create a config file at `config/default.conf`:

```bash
# Default scan settings
depth=10
top=20
min-size=1048576

# Exclude patterns
exclude=node_modules
exclude=vendor
exclude=.git
exclude=__pycache__
exclude=.cache

# Output format
format=text

# Duplicate detection (slower)
duplicates=true

# Watch mode
watch=true
interval=300

# Report output path
report=reports/scan-$(date +%Y%m%d-%H%M%S).json
```

## 📁 Project Structure

```
disk-knife/
├── bin/
│   ├── disk-knife              # Compiled binary
│   └── disk-knife.sh           # Shell wrapper script
├── cmd/
│   └── disk-knife/
│       └── main.go             # Application entry point
├── config/
│   └── default.conf            # Default configuration
├── log/                        # Log files directory
│   └── .gitkeep
├── reports/                    # Saved scan reports
│   └── .gitkeep
├── README.md
├── CHANGELOG.md
├── LICENSE
├── go.mod
└── go.sum
```

## 📝 CHANGELOG

### v1.0.0 (2026-04-09)

- 🎉 Initial release
- Directory scanning with size calculation
- Largest files and directories reporting
- Multiple output formats (text, JSON, tree)
- Duplicate file detection via MD5
- Watch mode for continuous monitoring
- Exclusion patterns support
- Configurable depth and minimum file size
- Actionable cleanup suggestions
- JSON report export

## 🔧 Development

```bash
# Run tests
go test ./...

# Build for current platform
go build -o bin/disk-knife ./cmd/disk-knife

# Build for multiple platforms
GOOS=linux GOARCH=amd64 go build -o bin/disk-knife-linux ./cmd/disk-knife
GOOS=darwin GOARCH=amd64 go build -o bin/disk-knife-macos ./cmd/disk-knife
```

## 📄 License

MIT License - see [LICENSE](LICENSE) file for details.

## 👤 Author

Chen Su

## 🤝 Contributing

Contributions, issues, and feature requests are welcome!
Feel free to submit a Pull Request.
