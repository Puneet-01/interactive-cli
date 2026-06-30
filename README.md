# CLI Auth System

A small Go CLI for user authentication — register, login, sessions, TOTP 2FA, and account lockout. Everything runs in Docker so you don't need Go or Postgres installed locally.

## What it does

- Register users with bcrypt-hashed passwords
- Login with session management (UUID tokens, configurable expiry)
- TOTP 2FA (works with Google Authenticator)
- Lock accounts after too many failed login attempts
- Persist everything in PostgreSQL
- Interactive prompt with command history, tab-completion, and a `clear` command
- Clear `Error:` / `Success:` feedback on every action

## Interactive prompt

The CLI uses [readline](https://github.com/chzyer/readline) for the main command loop:

- **Tab completion** — press Tab to autocomplete commands (`register`, `login`, `whoami`, etc.). Suggestions update based on whether you're logged in.
- **Command history** — up/down arrows to recall previous commands.
- **clear** — type `clear` to wipe the terminal screen.

Works in Docker too, as long as you start with `docker compose run --rm app` (needs a real terminal).

## Error and success messages

Every operation gives explicit feedback — no silent failures:

```
Error: invalid username or password — 3 attempt(s) remaining before lockout.
Error: account is locked due to too many failed login attempts (try again in 14m58s)
Error: you must be logged in — use 'login' first
Error: passwords do not match
Error: unknown command 'foo'. Type 'help' for available commands.

Success: account 'puneet' created — you can now log in
Success: two-factor authentication enabled
Success: logged out
```

Wrong password during login? It re-prompts and tells you how many attempts you have left before lockout.

## Requirements

Just Docker.

```bash
docker --version
docker compose version
```

[Docker Desktop](https://docs.docker.com/get-docker/) on Mac/Windows, or Docker Engine + Compose on Linux.

## Getting started

```bash
git clone <repo-url>
cd cli

docker compose build
docker compose up -d db
docker compose run --rm app
```

You should land on an `auth>` prompt. Type `help` to see what's available.

**Heads up:** use `docker compose run --rm app`, not `docker compose up`. Compose attaches stdin to all services when you `up`, so your keyboard input never reaches the CLI. `--rm` just cleans up the container when you exit — optional but nice.

When you're done:

```bash
docker compose down        # stop, keep data
docker compose down -v     # stop and wipe the database
```

## Commands

**Before login:** `register`, `login`, `help`, `clear`, `exit`

**After login:** `whoami`, `enable-2fa`, `disable-2fa`, `logout`, `help`, `clear`, `exit`

## Example session

```
auth> register
Username: puneet
Password:
Confirm password:
Success: Account 'puneet' created. You can now log in.

auth> login
Username: puneet
Password:
--- User Details ---
  Username:            puneet
  Registration date:   2026-06-30T12:00:00Z
  MFA status:          disabled
  Session expires:     2026-06-30T12:30:00Z
  Last login:          2026-06-30T12:00:00Z
--------------------

puneet> enable-2fa
Scan this secret into Google Authenticator (or compatible app):
  Secret: JBSWY3DPEHPK3PXP
  URI:    otpauth://totp/CLI-Auth:puneet?secret=...
Enter the 6-digit code from your authenticator to confirm:
TOTP code: 123456
Success: Two-factor authentication enabled.

puneet> logout
Success: Logged out.
```

## Checking the database

The DB runs inside Docker and isn't exposed on localhost by default. To poke around:

```bash
docker compose exec db psql -U authuser -d authdb
```

A few useful queries once you're in:

```sql
SELECT id, username, totp_enabled, created_at FROM users;
SELECT * FROM sessions WHERE expires_at > NOW();
```

Or skip the shell entirely:

```bash
docker compose exec db psql -U authuser -d authdb \
  -c "SELECT id, username, totp_enabled, created_at FROM users;"
```

Default credentials: `authuser` / `authpass`, database `authdb`. These come from `.env.example` and can be changed via a `.env` file.

## Configuration

Defaults work fine without any setup. If you want to tweak things:

```bash
cp .env.example .env
```

Compose picks up `.env` automatically. Main knobs:

| Variable | Default | What it does |
|---|---|---|
| `POSTGRES_USER` / `POSTGRES_PASSWORD` / `POSTGRES_DB` | authuser / authpass / authdb | Database credentials |
| `SESSION_TIMEOUT` | 30m | How long a login session lasts |
| `MAX_FAILED_ATTEMPTS` | 5 | Wrong passwords before lockout |
| `LOCKOUT_DURATION` | 15m | How long the lockout lasts |
| `BCRYPT_COST` | 12 | Hashing cost (higher = slower, more secure) |

The app builds `DATABASE_URL` from the Postgres vars inside Docker — you don't need to set it manually unless you're running the app locally with `go run`.

## Running tests

Needs Go 1.24+ installed:

```bash
go test ./...
```

## Local development

If you want to run the app outside Docker (faster iteration on code changes):

```bash
docker compose up db -d

# expose the db port first — add "5434:5432" under db.ports in docker-compose.yml
export DATABASE_URL="postgres://authuser:authpass@localhost:5434/authdb?sslmode=disable"
go run ./cmd/cli
```

## Project layout

```
cmd/cli/          entry point
internal/
  auth/           login, register, TOTP, sessions
  cli/            interactive prompt and commands
  config/         env var loading
  db/             postgres layer + migrations
  models/         User, Session structs
Dockerfile
docker-compose.yml
.env.example
```

Migrations in `internal/db/migrations/001_init.sql` run automatically on startup. Two tables: `users` (accounts, password hash, TOTP config, lockout state) and `sessions` (token, user_id, expiry).

## Notes for reviewers

1. Only Docker is required to run this — no Go, no local Postgres
2. First build takes a few minutes (pulls images, downloads deps)
3. Use `docker compose run --rm app` for the interactive CLI
4. Data persists across restarts in a Docker volume; `docker compose down -v` wipes it
5. Tab-completion, history, and `clear` work in any real terminal (including Docker via `docker compose run --rm app`)
