# LAN File Sharing Server

A simple CLI tool to share files over LAN. Start it in any directory and others on the same network can browse and download files via browser or scan the QR code.

## Quick Start

```bash
# Build
go build -o fileserver

# Start (auto-detects LAN IP, shows QR code)
./fileserver

# Start with options
./fileserver -p 9090 -l -f .pdf,.txt
```

## Options

| Flag | Shorthand | Default | Description |
|------|-----------|---------|-------------|
| `--port` | `-p` | `8000` | Server port |
| `--ip` | `-i` | auto | IP address for QR code / URL (auto-detect if empty) |
| `--log` | `-l` | `false` | Enable access logging to `server.log` |
| `--max-conn` | `-m` | `0` | Max concurrent connections (0 = unlimited) |
| `--filter` | `-f` | `""` | Allowed file extensions, comma-separated (e.g. `.pdf,.txt`) |
| `--no-qr` | | `false` | Disable QR code output |

## Examples

```bash
# Only serve PDF and EPUB files
./fileserver -f .pdf,.epub

# Limit to 10 concurrent connections with logging
./fileserver -m 10 -l

# Use a different port, no QR code
./fileserver -p 3000 --no-qr

# Override detected IP
./fileserver -i 192.168.1.100
```
