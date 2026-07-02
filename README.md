# LeadLine — Contractor Lead Recovery

A lead tracking and follow-up system for local contractors. Capture quote
requests from a public form, track every lead through your pipeline, and let
automatic follow-ups chase quotes so jobs stop slipping through the cracks.

**Stack:** Go · chi · html/template · HTMX · Tailwind CSS · PostgreSQL

## Features

- **Public quote form** per contractor (`/c/{slug}/quote`) — submissions land
  in the dashboard as leads, the customer gets a confirmation, the contractor
  gets an alert.
- **Lead dashboard** — stat cards, follow-ups due today, recent activity.
- **Lead pipeline** — New → Contacted → Quoted → Followed Up → Booked →
  Completed / Lost, with inline HTMX status changes, search, filters, and sort.
- **Automatic follow-ups** — marking a lead *Quoted* schedules messages at
  24 hours, 3 days, and 7 days. A background worker sends them; terminal
  statuses cancel them; each one can be canceled individually.
- **Manual follow-ups, internal notes, activity timeline, message history.**
- **Review requests** — one click after a job is *Completed*, using your
  review link (Google, etc.).
- **Multi-tenant safe** — every query is scoped to the signed-in contractor.

Message delivery is abstracted behind a `MessageSender` interface. In
development a logging sender is used; Twilio (SMS) and Resend (email) stubs
are in `internal/services/sender.go` ready to be implemented.

## Quick start

Requirements: **Go 1.25+**. That's it — with no `DATABASE_URL` configured the
app starts an embedded PostgreSQL automatically (binaries are downloaded and
cached on first run; data lives in `.data/postgres`).

```bash
# 1. Seed demo data (optional but recommended)
make seed        # or: go run ./cmd/server -seed

# 2. Run the app
make dev         # or: go run ./cmd/server
```

Open http://localhost:8080 and sign in with the demo account:

- **Email:** `demo@keystonewindowpros.com`
- **Password:** `password123`

The demo contractor's public quote form is at
http://localhost:8080/c/keystone-window-pros/quote.

To use your own PostgreSQL instead, copy `.env.example` to `.env` and set
`DATABASE_URL`.

## Commands

| Command        | What it does                                              |
|----------------|-----------------------------------------------------------|
| `make dev`     | Run the server (embedded Postgres if no `DATABASE_URL`)   |
| `make test`    | Run all tests (spins up a throwaway embedded Postgres)    |
| `make migrate` | Apply SQL migrations and exit                             |
| `make seed`    | Apply migrations + insert the demo contractor and leads   |
| `make css`     | Rebuild `static/css/app.css` with Tailwind (needs `npx`)  |
| `make build`   | Build `bin/server`                                        |

`make seed` / `make migrate` can run while `make dev` is up — they connect to
the already-running embedded database.

## Configuration

All configuration is via environment variables (a `.env` file is read if
present). See `.env.example`.

| Variable         | Purpose                                                    |
|------------------|------------------------------------------------------------|
| `DATABASE_URL`   | PostgreSQL connection string (empty = embedded dev DB)     |
| `SESSION_SECRET` | Signs session cookies + CSRF tokens (required in prod)     |
| `APP_URL`        | Public base URL, used in links and cookie security         |
| `PORT`           | HTTP port (default 8080)                                   |
| `APP_ENV`        | `development` (default) or `production`                    |
| `RESEND_API_KEY` | Email provider key (sender currently stubbed)              |
| `TWILIO_*`       | SMS provider credentials (sender currently stubbed)        |

## Project structure

```
cmd/server/            entrypoint: serve, -migrate, -seed
internal/config/       env config loading
internal/db/           pgx pool, migrator, embedded dev Postgres
internal/db/migrations SQL migration files (embedded in the binary)
internal/auth/         bcrypt passwords, HMAC session cookies, CSRF
internal/middleware/   auth guard, CSRF check, request logging
internal/models/       domain types + status/urgency/source enums
internal/services/     business logic: auth, contractors, leads, follow-ups,
                       MessageSender abstraction (dev/Twilio/Resend)
internal/handlers/     HTTP handlers + router (chi)
internal/views/        html/template rendering; templates/ (layouts, pages,
                       partials — partials double as HTMX fragments)
internal/worker/       follow-up dispatcher (runs every minute, SKIP LOCKED)
internal/seed/         demo data (Keystone Window Pros)
static/                compiled Tailwind CSS + vendored htmx (embedded)
```

## How follow-up sending stays safe

The worker claims due follow-ups with `FOR UPDATE SKIP LOCKED` and flips them
to `sent` in the same transaction that writes the message and activity
records. Provider delivery happens after commit, so a crash can never cause a
double-send, and multiple app instances can run the worker concurrently.

## Deployment

Build a single static binary (`make build`) — templates, migrations, CSS and
JS are all embedded. Run it on any VPS behind a reverse proxy with
`DATABASE_URL`, `SESSION_SECRET`, `APP_URL` (https) and `APP_ENV=production`
set. A `Dockerfile` is included:

```bash
docker build -t leadline .
docker run -p 8080:8080 --env-file .env leadline
```

## Tests

```bash
make test
```

Covers session/CSRF token logic, password hashing, lead creation, status
changes with follow-up scheduling/cancellation, cross-tenant isolation,
manual follow-ups, and the worker's exactly-once dispatch.
