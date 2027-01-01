# my-first-tg-bot (VideoTool Bot)

Lightweight, zero-dependency Go Telegram bot that uses `videotool-worker` as a remote FFmpeg processing service.

## Features (Inline Keyboard)
- **Format / Container**: `MP4`, `MKV`, `WEBM`, `MOV`
- **Compress (CRF)**: Off, `23`, `28`, `32`, `36`
- **Max Bitrate**: Auto, `2M`, `1M`, `500k`, `250k` (or `128k`/`192k`/`320k` in audio mode)
- **Resize / Scale**: Original, `1080p`, `720p`, `480p`, `360p`
- **Video Codec**: Auto, `H.264`, `x265 / HEVC`, `VP9` (auto-filters incompatible codecs for `WEBM`)
- **Subtitles**: None, Soft Mux (`.srt`/`.ass`/`.vtt`), Burn In
- **Extract Audio**: `MP3`, `AAC`, `M4A`, `OPUS`, `OGG`, `FLAC`, `WAV`
- **Low-RAM toggle**: On/Off
- **Live queue/lane status & Cancel Job button**
- **Worker health check**: `/status`

## Environment Variables
- `BOT_TOKEN` (required): Telegram bot token from `@BotFather`
- `WORKER_URL` (required): Base URL of your deployed `videotool-worker` (e.g. `https://your-worker.onrender.com`)
- `WORKER_API_TOKEN` (optional): Bearer token matching `API_TOKEN` on `videotool-worker`
- `PORT` (default `8080`): Health endpoint (`GET /health`)
- `DATA_DIR` (default `./data`): Temp directory for active uploads/downloads
- `MAX_TG_FILE_MB` (default `20`): Max Telegram download size (20 MB on standard Bot API)

## Run Locally
```bash
BOT_TOKEN=xxx WORKER_URL=http://localhost:8080 WORKER_API_TOKEN=devsecret go run .
```

## Build
```bash
go build -o bot .
```
