# musicc

TG bot for downloading music from YouTube. Basically this is a yt-dlp wrapper.

## Configuration

Copy `config.example.json` to `config.json` and set `allowedUserIDs` — list of Telegram user IDs allowed to use the bot
(or `ALLOWED_USER_IDS=1,2,3` env variable).

Secrets live in `.env` (see `.env.example`):

```
BOT_TOKEN=your-telegram-bot-token
REDIS_PASSWORD=change-me-to-a-strong-password
```

Optional settings (`maxConcurrentDownloads`, `downloadTimeoutSeconds`, `cache.*`, `redis.address`, `tempStoragePath`) can also be overridden via environment variables:
`ENV`, `TEMP_STORAGE_PATH`, `REDIS_ADDRESS`, `MAX_CONCURRENT_DOWNLOADS`, `DOWNLOAD_TIMEOUT_SECONDS`, `MEMORY_CACHE_TTL_SECONDS`, `REDIS_CACHE_TTL_SECONDS`, `CONFIG_PATH`.

## Running with Docker

Fill `.env` (see above), then run:

```
make up
```

Stop:

```
make down
```

`config.json` is mounted into the container at runtime (not baked into the image), `.env` is never copied into the image.

## Running locally

Requires Go, `ffmpeg` and `yt-dlp` in `PATH` and a running Redis instance. `.env` is loaded automatically from the working directory.

```
go run ./cmd
```
