# Telegram X-Link Monitor (Go + Docker)

This service monitors selected Telegram channels via your user account (MTProto), filters only posts that contain `x.com` links, and starts burst alerts to your second account via a Telegram bot.

## Features
- MTProto monitor using `gotd/td`.
- Trigger only when a post contains at least one `x.com` URL.
- Burst alerts to one target account (`SECOND_ACCOUNT_USER_ID`).
- `/stop` command supported for immediate burst cancellation.
- Overlap policy: new matched post cancels current burst and starts a new one.
- Persistent dedup state in `STATE_PATH`.

## Requirements
- Telegram API credentials from [my.telegram.org](https://my.telegram.org).
- Bot token from [@BotFather](https://t.me/BotFather).
- Second account must open chat with bot and send `/start` once.

## Configuration
```bash
cp .env.example .env
```

Required variables:
- `API_ID`
- `API_HASH`
- `BOT_TOKEN`
- `SECOND_ACCOUNT_USER_ID`
- `SOURCE_CHANNELS`

Optional variables:
- `SESSION_DIR` (default `/data/session`)
- `STATE_PATH` (default `/data/state.json`)
- `BURST_INTERVAL_SEC` (default `1`)
- `BURST_MAX_MESSAGES` (default `120`)
- `SIGNAL_PREFIX` (default `SIGNAL`)
- `LOG_LEVEL` (default `info`)

## Run with Docker
First interactive run (for Telegram login code and optional 2FA):
```bash
docker compose run --rm monitor
```

After session is saved to `./data/session/session.json`, run in background:
```bash
docker compose up -d
```

Logs:
```bash
docker compose logs -f monitor
```

## Run locally (without Docker)
```bash
go run ./cmd/monitor
```

## Behavior details
- Filter: any `x.com` link in message entities or text.
- Unauthorized `/stop` attempts receive `unauthorized` and do not stop active burst.
- State is persisted to avoid duplicate alerts after restart.

## Tests
```bash
go test ./...
```
