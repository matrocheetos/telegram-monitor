# Telegram Monitor

🌐 **Language:** [Português](README.md) | English

High-performance, low-memory **Go (Golang)** daemon and headless JSON REST API for real-time monitoring of Telegram channels and groups via the **Telegram User API (MTProto Userbot)**, featuring lock-free in-memory multi-rule filtering, direct **ntfy** push notifications, and a complete API for the [`telegram-monitor-frontend`](https://github.com/matrocheetos/telegram-monitor-frontend) web dashboard.

---

## Objective

**Telegram Monitor** unifies and replaces fragmented scraping pipelines (such as Python/Telethon scripts chained with n8n workflows), eliminating intermediate webhook latency while improving matching and coupon extraction accuracy:

- **Web-Managed MTProto Userbot Connection**: Connects as a real Telegram user account (`gotd/td`) — not the Bot API — with a 2-step browser-driven authentication flow (OTP code + optional 2FA) managed through the frontend.
- **100% In-Memory Hot Path (Lock-Free)**: Incoming Telegram updates never execute `SELECT` queries against SQLite. Monitored channels and pre-tokenized user interests are compiled into an immutable snapshot swapped atomically via `atomic.Pointer`.
- **Per-User Multi-Rule Product Matching**:
  - User-isolated notifications sent to the logical topic `promo/user/[username]` (normalized for `ntfy`, e.g., `promo-user-[username]`).
  - Unicode NFD accent & case folding, alphanumeric boundary normalization (`rtx4060` ↔ `rtx 4060`), negative exclusion tokens (`-case`, `-cover`), unordered *bag-of-words AND* matching, synonyms/abbreviations dictionary, fuzzy matching (Levenshtein distance `<= 1` for tokens `>= 5` chars), and optional maximum price filtering (`max_price`).
- **Global Coupon Extraction (`promo/cupom`)**:
  - Admin-enabled channels are scanned to extract store name, direct offer URL, and multiple coupon codes per message.
  - Automatic **4-hour deduplication** window per store and code, publishing to `ntfy` with an interactive **"Copy Coupon"** action button.
- **Security & Automated Retention**:
  - MTProto credentials (`API_ID`, `API_HASH`) and session blob encrypted at rest using **AES-256-GCM**.
  - Web authentication with **Argon2id** password hashing, SQLite-backed sessions, double-submit **CSRF** protection, configurable CORS, IP rate limiting, and strict **RBAC** (`admin` and `user`).
  - Background retention job (every 1 hour) keeping `matched_products` and `coupons` within a 100,000-record cap and 90-day window.

---

## Tech Stack

| Layer | Technology | Details |
| :--- | :--- | :--- |
| **Language & Runtime** | **Go `1.27.3`** | Standard-library-first (`net/http`, `database/sql`, `crypto/*`, `log/slog`, `sync/atomic`) |
| **Architecture** | **Hexagonal (Ports & Adapters)** | Strict separation between `domain`, `port`, `service`, and `adapter` with manual constructor injection |
| **Telegram MTProto** | **`github.com/gotd/td`** | MTProto userbot client with background update listener and dialog sync |
| **Database** | **SQLite (`github.com/ncruces/go-sqlite3`)** | Pure-Go WASM SQLite driver (`CGO_ENABLED=0`), WAL mode, `foreign_keys = ON`, and `//go:embed` SQL migrations |
| **Cryptography** | **AES-256-GCM & Argon2id (`golang.org/x/crypto`)** | Encrypted MTProto credentials at rest and secure password hashing |
| **Text Processing** | **`golang.org/x/text`** | Unicode NFD normalization for accent and case folding |
| **Notifications** | **ntfy (HTTP JSON)** | Direct `POST {NTFY_URL}/` publishing supporting Bearer Token, Basic Auth, `click`, and `actions` |
| **API Docs** | **OpenAPI / Swagger (`swaggo/http-swagger`)** | Served at `/swagger/` in non-production environments |
| **Containerization** | **Docker & Docker Compose** | Multi-stage build (`golang:1.27-alpine` → `alpine:3.21`), non-root user (`1000:1000`), and `GOMEMLIMIT=128MiB` |

---

## Project Structure

```text
telegram-monitor/
├── cmd/telegram-monitor/main.go   # Entrypoint, flags (--debug), and manual dependency wiring
├── internal/
│   ├── domain/                    # Pure domain entities, matching engine, coupon rules, and domain errors
│   ├── port/                      # Primary (use cases) and secondary (repositories/gateways) ports
│   ├── service/                   # Application services (auth, telegram auth, channels, interests, monitor, offers)
│   └── adapter/
│       ├── primary/
│       │   ├── http/              # JSON REST API (/api/v1/*), middlewares (CORS, CSRF, Auth, FirstBoot, RBAC)
│       │   └── telegram/          # MTProto update listener feeding MessageProcessor
│       └── secondary/
│           ├── crypto/            # AES-256-GCM and Argon2id implementations
│           ├── gotd/              # MTProto client manager and SQLite-backed session storage
│           ├── ntfy/              # Direct HTTP JSON ntfy client
│           └── sqlite/            # database/sql repositories and embedded SQL migrations
├── docs/                          # Generated OpenAPI/Swagger specification
├── Dockerfile
├── compose.yaml
├── Makefile
└── .env.production.example
```

---

## Main Endpoints (`/api/v1`)

| Scope | Endpoints |
| :--- | :--- |
| **Health & Docs** | `GET /api/v1/health`, `GET /swagger/` *(disabled in production)* |
| **Setup & Auth** | `GET /api/v1/auth/session`, `POST /api/v1/setup`, `POST /api/v1/auth/login`, `POST /api/v1/auth/logout` |
| **User** | `GET /api/v1/dashboard`, `GET / POST /api/v1/interests`, `DELETE /api/v1/interests/{id}`, `GET /api/v1/offers` |
| **Admin — Telegram** | `GET /api/v1/admin/telegram`, `POST /api/v1/admin/telegram/{send-code,verify,disconnect}` |
| **Admin — Channels** | `GET /api/v1/admin/channels`, `POST /api/v1/admin/channels/sync`, `PUT /api/v1/admin/channels` |
| **Admin — Users** | `GET / POST /api/v1/admin/users`, `GET /api/v1/admin/users/{id}/interests`, `PUT /api/v1/admin/users/{id}/password`, `DELETE /api/v1/admin/users/{id}` |

---

## Environment Variables

| Variable | Default | Description |
| :--- | :--- | :--- |
| `APP_ENV` | `development` | Runtime environment (`development`/`local` or `production`). Production enforces a strong `APP_SECRET_KEY` and disables `/swagger/`. |
| `APP_SECRET_KEY` | *(dev fallback only)* | Secret key of at least **32 bytes** used for AES-256-GCM encryption. **Required in production.** |
| `HTTP_PORT` | `8080` | HTTP server port for the REST API. |
| `DB_PATH` | `./data/telegram-monitor.db` | SQLite database file path (`/app/data/telegram-monitor.db` in Docker). |
| `NTFY_URL` | `https://ntfy.sh` | Base URL of your `ntfy` server. |
| `NTFY_TOKEN` | *(empty)* | Optional Bearer token for `ntfy` authentication. |
| `NTFY_USERNAME` / `NTFY_PASSWORD` | *(empty)* | Optional Basic Auth credentials for `ntfy` (used when `NTFY_TOKEN` is unset). |
| `NTFY_TOPIC_SEPARATOR` | `-` | Separator used to replace `/` in topic names sent to `ntfy`. |
| `NTFY_TOPIC_PREFIX` | `test-` in dev / empty in prod | Optional prefix prepended to `ntfy` topic names. |
| `CORS_ALLOWED_ORIGINS` | `http://localhost:5173,http://127.0.0.1:5173` *(local)* | Comma-separated allowed origins (e.g., your production frontend domain). |
| `COOKIE_SECURE` | `false` | Forces the `Secure` cookie flag (automatically enabled when `APP_ENV=production` or `X-Forwarded-Proto: https` is present). |
| `DEBUG` | `false` | When `true` (or via `--debug`), enables `DEBUG` logs and local message diagnostics in `debug_analyzed_messages`. |
| `GOMEMLIMIT` | `128MiB` *(in Docker)* | Go runtime soft memory limit. |

---

## How to Run

### 1. Running Locally

#### Prerequisites
- **Go 1.27+** (or **Docker / Docker Compose** to run inside a container).
- **Make** *(optional, for `Makefile` shortcuts)*.

#### Step-by-Step (Direct Go Execution)

1. Clone the repository and navigate into it:
   ```bash
   git clone https://github.com/matrocheetos/telegram-monitor.git
   cd telegram-monitor
   ```

2. *(Optional)* Create a `.env` file at the project root to customize `NTFY_URL`, `HTTP_PORT`, or `CORS_ALLOWED_ORIGINS` (loaded automatically on startup; local development defaults work out of the box).

3. Start the server:
   ```bash
   go run ./cmd/telegram-monitor --debug
   ```
   Or build and run with `Makefile` (Windows users can also use `run.bat`):
   ```bash
   make build
   ./bin/telegram-monitor --debug
   ```

4. Verify the API is up:
   - Healthcheck: `http://localhost:8080/api/v1/health`
   - Swagger UI: `http://localhost:8080/swagger/`

5. Useful development checks:
   ```bash
   make test        # Run all unit/integration tests
   make test-race   # Run tests with the Go race detector
   make lint        # Run golangci-lint
   make vulncheck   # Run govulncheck
   ```

#### Step-by-Step Locally with Docker Compose

```bash
docker compose up --build
```
The API will listen on `http://localhost:8080` with SQLite data persisted under `./data`.

---

### 2. Running in Production

For production, run the backend via **Docker / Docker Compose** with a persistent volume mounted at `/app/data` behind a TLS reverse proxy (Caddy, Nginx, Traefik, or Cloudflare Tunnel).

1. Prepare a directory on your server with `compose.yaml` and copy `.env.production.example` to `.env`:
   ```bash
   cp .env.production.example .env
   ```

2. Edit `.env` with your production values:
   ```env
   APP_ENV=production
   APP_SECRET_KEY=generate-a-strong-random-key-with-at-least-32-bytes
   NTFY_URL=https://ntfy.your-domain.com
   NTFY_TOKEN=
   NTFY_USERNAME=
   NTFY_PASSWORD=
   NTFY_TOPIC_SEPARATOR=-
   NTFY_TOPIC_PREFIX=
   CORS_ALLOWED_ORIGINS=https://your-frontend.com
   HTTP_PORT=8080
   DB_PATH=/app/data/telegram-monitor.db
   GOMEMLIMIT=128MiB
   ```
   > **Important:** Generate a unique, strong `APP_SECRET_KEY` (e.g., `openssl rand -hex 32`) and keep it consistent across updates so encrypted Telegram credentials remain readable.

3. Start the container using the published GitHub Container Registry image (`ghcr.io/matrocheetos/telegram-monitor:latest`) or build locally:
   ```bash
   docker compose up -d --build
   ```
   *(To pull the pre-built GHCR image directly in `compose.yaml`, use `image: ghcr.io/matrocheetos/telegram-monitor:latest` without the `build` block.)*

4. Point your TLS reverse proxy or tunnel to `http://127.0.0.1:8080`, forwarding the `X-Forwarded-Proto: https` header (or set `COOKIE_SECURE=true` in `.env`).

5. **Initial Setup (First Boot)**:
   - Open your deployed [`telegram-monitor-frontend`](https://github.com/matrocheetos/telegram-monitor-frontend) URL.
   - Create the initial Admin account at `/setup`.
   - On `/admin/telegram`, enter your `API_ID` and `API_HASH` (from `my.telegram.org`), phone number, and confirm the OTP code (plus 2FA password if enabled) to start real-time monitoring.
