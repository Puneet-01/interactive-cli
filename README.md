# CLI Auth System

A secure command-line authentication system built with Go, featuring user registration, bcrypt password hashing, optional TOTP-based two-factor authentication, account lockout, and session management. Data is persisted in PostgreSQL running in Docker.

## Features

- **User registration** with username and password validation
- **Secure login** with bcrypt password hashing
- **TOTP 2FA** compatible with Google Authenticator
- **Account lockout** after configurable failed login attempts
- **Session management** with configurable timeout
- **Interactive CLI** with command history and tab completion
- **Dockerized** app and database with persistent storage

## Prerequisites

- [Docker](https://docs.docker.com/get-docker/) and Docker Compose
- (Optional) Go 1.24+ for local development

## Quick Start

1. **Clone and enter the project directory:**

   ```bash
   cd cli
   ```

2. **Start the application:**

   ```bash
   docker compose up app --build
   ```

   This starts PostgreSQL and attaches you to the interactive CLI. Use `docker compose up app` (not plain `docker compose up`) so keyboard input reaches the app.

3. **Use the CLI** — you should see the `auth>` prompt:

   ```
   Welcome to CLI Auth System
   Type 'help' for available commands.
   auth>
   ```

## Commands

### Before Login

| Command    | Description                          |
|------------|--------------------------------------|
| `register` | Create a new user account            |
| `login`    | Log in with username and password    |
| `help`     | Show available commands              |
| `exit`     | Quit the program                     |

### After Login

| Command       | Description                              |
|---------------|------------------------------------------|
| `whoami`      | Show current user details                |
| `enable-2fa`  | Enable TOTP-based two-factor auth        |
| `disable-2fa` | Disable two-factor auth (requires password) |
| `logout`      | End the current session                  |
| `help`        | Show available commands                  |
| `exit`        | Quit the program                         |

After a successful login, user details are displayed automatically:

- Username
- Registration date
- MFA status (enabled/disabled)
- Session expiration time
- Last login time

## Usage Example

```
auth> register
Username: alice
Password:
Confirm password:
Success: Account 'alice' created. You can now log in.

auth> login
Username: alice
Password:
--- User Details ---
  Username:            alice
  Registration date:   2026-06-30T12:00:00Z
  MFA status:          disabled
  Session expires:     2026-06-30T12:30:00Z
  Last login:          2026-06-30T12:00:00Z
--------------------

alice> enable-2fa
Scan this secret into Google Authenticator (or compatible app):
  Secret: JBSWY3DPEHPK3PXP
  URI:    otpauth://totp/CLI-Auth:alice?secret=...
Enter the 6-digit code from your authenticator to confirm:
TOTP code: 123456
Success: Two-factor authentication enabled.

alice> logout
Success: Logged out.
```

## Configuration

Environment variables (set in `docker-compose.yml` or locally):

| Variable              | Default                                              | Description                        |
|-----------------------|------------------------------------------------------|------------------------------------|
| `DATABASE_URL`        | `postgres://authuser:authpass@db:5432/authdb?sslmode=disable` | PostgreSQL connection string |
| `SESSION_TIMEOUT`     | `30m`                                                | Session duration                   |
| `MAX_FAILED_ATTEMPTS` | `5`                                                  | Failed attempts before lockout     |
| `LOCKOUT_DURATION`    | `15m`                                                | Account lockout duration           |
| `BCRYPT_COST`         | `12`                                                 | bcrypt hashing cost factor         |

## Local Development

```bash
# Start only the database
docker compose up db -d

# Set environment and run locally
export DATABASE_URL="postgres://authuser:authpass@localhost:5432/authdb?sslmode=disable"
go run ./cmd/cli

# Run tests
go test ./...
```

## Project Structure

```
.
├── cmd/cli/              # Application entry point
├── internal/
│   ├── auth/             # Authentication logic (password, TOTP, sessions)
│   ├── cli/              # Interactive command-line interface
│   ├── config/           # Environment configuration
│   ├── db/               # Database layer and migrations
│   │   └── migrations/   # SQL schema migrations
│   └── models/           # Data models
├── Dockerfile
├── docker-compose.yml
└── README.md
```

## Database Schema

Migrations run automatically on startup. See `internal/db/migrations/001_init.sql`:

- **users** — accounts with password hash, TOTP settings, lockout state
- **sessions** — active sessions with expiration timestamps

## Security

- Passwords hashed with **bcrypt** (cost factor 12 by default)
- Passwords never stored or logged in plaintext
- **Account lockout** after repeated failed login or TOTP attempts
- **Session tokens** are UUIDs with server-side expiration
- TOTP secrets generated with cryptographically secure random bytes
- Password input hidden during entry

## Stopping

```bash
docker compose down
```

Data in the `postgres_data` volume is preserved. To remove all data:

```bash
docker compose down -v
```

## License

MIT
