# Best Archive Bot

## Language
- Respond in Korean (한국어로 응답)

## Description
Korean community best-post aggregator. Scrapes popular posts from 12 active communities (DCInside, Theqoo, Natepann, Clien, Bobaedream, MLBPark, Ppomppu, Ruliweb, Inven, Cook82, Humoruniv, Etoland, DVDPrime is kept in code but disabled: it 429s GitHub Actions' IP range) and sends to Telegram via the txid-bot-framework. Designed as run-once job.

## Where it runs
Since 2026-12-22 on the Mac: launchd `uk.txid.best-archive-bot` every 15 minutes runs `~/bin/run-best-archive-bot.sh`
(mirror in ops-scripts `mac/bin/`). It rebuilds when this checkout or `../txid-bot-framework` moved, so a commit here
is live on the next poll. Secrets: ops-scripts `secrets/best-archive.enc.env` (sops). State: `data/posts.db`
(dedup, the only copy) and `data/archive/`. Log: `~/logs/best-archive-bot.log`.
`.github/workflows/bot.yml` is disabled; see the note at its top before running it.

## Tech Stack
- **Language**: Go 1.24
- **Database**: SQLite (modernc.org/sqlite, pure Go)
- **Scraping**: goquery
- **Framework**: txid-bot-framework (`replace ../txid-bot-framework` in go.mod), runner, dedup store, Telegram notifier
- **Config**: YAML (communities), godotenv (.env)

## Project Structure
```
main.go                    # Run-once: scrape all → interleave → framework runner dispatches
config/
  communities.yaml         # Community definitions
internal/
  config/                  # Env config loader
  db/                      # Legacy SQLite, kept only because Init() creates data/posts.db (cache path coupling)
  notifyhub/               # txid notification-hub client (3-bot copy, sync siblings on change)
  persist/                 # WAL checkpoint for the one-shot GHA cache
  scraper/                 # 13 community scrapers (12 active; dvdprime disabled)
  source/                  # framework Source adapters + interleaving
run_bot.bat                # 유물 (python 시절 잔재), 사용 안 함
```

## Build & Run
```bash
go build -o best-archive-bot .
# Set env: BOT_TOKEN, CHAT_ID
./best-archive-bot          # runs once, exits
```

## Environment Variables
- `BOT_TOKEN` - **Required** Telegram bot token
- `CHAT_ID` - **Required** Telegram chat ID

## Deployment
- GitHub Actions: `.github/workflows/bot.yml`, cron `7,22,37,52 * * * *` (+ workflow_dispatch with bootstrap input), 분 오프셋 이유는 워크플로 주석 참조
- The workflow checks out `bc1qwerty/txid-bot-framework@main` as a sibling to satisfy the go.mod `replace`
- Push to main = 자동 반영 (다음 cron 틱부터)
- dedup 상태의 유일한 사본은 GHA 캐시(`data/posts.db*`), 유실 감지·부트스트랩 로직은 bot.yml 주석 참조
- Max 40 posts per run, max 3 per community per run. 커뮤니티당 3건은 아직 안 보낸 글 중 인기순으로 고르고 나머지는 다음 실행으로 넘어간다(interleave.go `IsSeen`). 실행당 40건 상한을 넘긴 분량만 발송 없이 seen 처리돼 영구 유실, main.go `maxSendPerRun` 주석 참조
- 같은 제목이 72시간 안에 나갔으면 건너뛴다(`persist.Titles`, 표 `archive_title_seen`). 같은 커뮤니티의 재등록도 거르되 이토랜드만 예외(main.go `sameTitleDistinct`)

## Status
Active. GitHub Actions scheduled execution (acer/dell cron 시절은 종료).
