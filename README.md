# Flare

**Reliability command center for SaaS teams — entirely in Go.**

Flare is not another “ping a URL” toy. It models the real reliability loop teams struggle with:

**detect → assess blast radius → protect error budgets → communicate to customers.**

Built as a senior-level portfolio SaaS: multi-tenant workspaces, background workers, heartbeats, dependency topology, SLOs, maintenance windows, webhook alerts, live SSE feeds, public status pages, and a Bearer API.

## The problem

SaaS companies usually duct-tape:

- an uptime checker
- a status page product
- Slack/Pager noise
- tribal knowledge about “what depends on what”

That stack fails in three common ways:

1. **Silent jobs die** — cron/workers aren’t HTTP, so classic uptime tools stay green while invoices stop sending.
2. **Blast radius is guesswork** — on-call sees one red check and doesn’t know which customer journeys are impacted.
3. **Error budgets are invisible** — teams keep shipping while reliability is already burning.

Flare tackles that as one product.

## Quick start

```bash
cd flare
rm -f flare.db          # optional: fresh demo seed
go run ./cmd/server
```

Open [http://localhost:8080](http://localhost:8080).

### Demo credentials

| | |
|---|---|
| Email | `demo@flare.dev` |
| Password | `demo12345` |
| Public status | [/status/northwind](http://localhost:8080/status/northwind) |
| API key | `flare_demo_api_key_northwind_01` |
| Heartbeat demo | `POST /heartbeat/demoheartbeat001122334455` |

### Client walkthrough (5 minutes)

1. Landing page — explain the problem statement  
2. Sign in → **Command center** — live SSE feed + SLO burn bars  
3. **Topology** — click **Compute blast radius** on Payments canary  
4. **SLOs** — show budget remaining / at-risk  
5. **Monitors** — open Invoice cron heartbeat + curl the ingest URL  
6. **Status page** — customer view  
7. **Settings** — webhook + API key; call overview API:

```bash
curl -s -H "Authorization: Bearer flare_demo_api_key_northwind_01" \
  http://localhost:8080/api/v1/overview | jq
```

## Product surface

| Area | What it does |
|------|----------------|
| HTTP monitors | Probe endpoints on an interval, track latency/uptime |
| Heartbeats | Dead-man’s switch for crons/workers |
| Dependency map | Service graph + blast-radius computation |
| SLOs | Target % + error budget remaining |
| Maintenance windows | Suppress auto-incidents during planned work |
| Incidents | Manual + automatic timelines |
| Status pages | Public customer communication |
| Alert webhooks | JSON POSTs on incident open/resolve |
| Live feed | Server-Sent Events in the dashboard |
| API | `GET /api/v1/overview` with Bearer key |
| Audit log | Who/what changed in the workspace |

## Architecture

```
cmd/server            process entry + graceful shutdown
internal/config       env configuration
internal/domain       models
internal/store        SQLite persistence
internal/service      business rules
internal/worker       probe + heartbeat miss detection + webhooks
internal/events       in-process SSE hub
internal/http         router, UI handlers, JSON API
internal/seed         Northwind demo tenant
web/                  embedded templates + CSS/JS
```

Stack: Go `net/http`, SQLite (`modernc.org/sqlite`, no CGO), `html/template`, `log/slog`, bcrypt sessions.

## Configuration

| Env | Default | Meaning |
|-----|---------|---------|
| `FLARE_ADDR` | `:8080` | Listen address |
| `FLARE_DB` | `flare.db` | SQLite file |
| `FLARE_SEED` | `true` | Seed demo data if missing |
| `FLARE_CHECK_INTERVAL` | `30s` | Worker tick |
| `FLARE_APP_URL` | `http://localhost:8080` | Used in heartbeat snippets |

## One-liner pitch

> Flare is a Go-native reliability command center: it watches HTTP and heartbeats, maps blast radius, tracks SLO error budgets, and turns failures into incidents + customer status — without stitching five tools together.
