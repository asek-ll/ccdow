# Claude Code Downloader

A Go program to download the latest Claude Code CLI binary with SOCKS5 proxy support.

## Features

- SOCKS5 proxy support with authentication
- Automatic platform detection (macOS, Linux, Windows)
- Architecture detection (x64, ARM64)
- Download progress indicator
- Environment variable proxy configuration
- Custom version selection

## Installation

```bash
go build -o claude-downloader
```

## Usage

### Basic Usage

Download the latest version without proxy:
```bash
./claude-downloader
```

### With SOCKS5 Proxy

Using command-line flag:
```bash
./claude-downloader -proxy socks5://localhost:1080
```

With authentication:
```bash
./claude-downloader -proxy socks5://username:password@localhost:1080
```

### Using Environment Variables

Set proxy in environment:
```bash
export ALL_PROXY=socks5://localhost:1080
./claude-downloader
```

### Specific Version

Download a specific version:
```bash
./claude-downloader -version v2.1.5
```

### Custom Output Path

Specify output location:
```bash
./claude-downloader -output /usr/local/bin/claude
```

### All Options

```bash
./claude-downloader \
  -proxy socks5://localhost:1080 \
  -version v2.1.5 \
  -output ./claude \
  -repo anthropics/claude-code
```

## Command-Line Flags

| Flag | Description | Default |
|------|-------------|---------|
| `-proxy` | SOCKS5 proxy URL | (from environment) |
| `-version` | Claude Code version | `latest` |
| `-output` | Output file path | `./claude` or `./claude.exe` |
| `-repo` | GitHub repository | `anthropics/claude-code` |
| `-v` | Show downloader version | - |

## Proxy Support

The downloader supports:
- SOCKS5 proxies (with or without authentication)
- HTTP/HTTPS proxies
- Environment variables: `ALL_PROXY`, `HTTPS_PROXY`, `HTTP_PROXY`

## Examples

### Example 1: Download via SOCKS5 proxy
```bash
./claude-downloader -proxy socks5://127.0.0.1:1080
```

### Example 2: Download specific version to custom location
```bash
./claude-downloader -version v2.1.5 -output ~/bin/claude
```

### Example 3: Use environment proxy
```bash
export ALL_PROXY=socks5://proxy.example.com:1080
./claude-downloader
```

## Platform Support

Automatically detects and downloads the correct binary for:
- macOS (Intel and Apple Silicon)
- Linux (x64 and ARM64)
- Windows (x64 and ARM64)

## Notes

- The program automatically makes the downloaded binary executable on Unix-like systems
- Download URLs follow GitHub releases pattern
- Large files may take time to download depending on network speed

## Troubleshooting

**Error: "bad status: 404 Not Found"**
- The version or platform combination might not exist
- Check available releases at: https://github.com/anthropics/claude-code/releases

**Proxy connection failed**
- Verify proxy is running and accessible
- Check authentication credentials
- Test proxy with: `curl --proxy socks5://localhost:1080 https://github.com`

## Sources

- [Claude Code GitHub Repository](https://github.com/anthropics/claude-code)
- [Claude Code Releases](https://github.com/anthropics/claude-code/releases)
- [Claude Code Documentation](https://code.claude.com/docs)

## License

This downloader tool is provided as-is for convenience in downloading Claude Code.
