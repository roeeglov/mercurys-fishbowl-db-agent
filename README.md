# Mercurys Fishbowl DB Agent

A thin, token-gated HTTP proxy that runs **on the customer's machine** (next to Fishbowl) and lets
Mercurys read Fishbowl data over a Cloudflare Tunnel — **read-only**. All sync, mapping, and
scheduling logic lives in Mercurys; this agent is a dumb pass-through.

It exposes two transports to a local Fishbowl install:
- **`/fishbowl/db/query`** — read-only (`SELECT`-only) MySQL queries (the data-pull path).
- **`/fishbowl/rest/*`** — transparent proxy to the Fishbowl Advanced REST API on `:2456` (used by
  the future write-back path; available now).

> This is the **read** agent. It is separate from, and coexists with, the existing TS write-back
> agent. It listens on **`127.0.0.1:7843`** (the TS agent uses `7842`).

## Security model
- **Read-only by design.** Every `/fishbowl/db/query` statement must pass `IsReadOnly`: single
  statement, must start with `SELECT`/`WITH`, no `;`, no inline comments, no write/DDL/file keywords.
  Belt-and-suspenders on top of a `SELECT`-only MySQL grant.
- **Token auth.** Every request except `GET /health/ping` requires `X-Agent-Token` (constant-time
  compare; 401 reveals nothing about why).
- **Binds to loopback** (`127.0.0.1`) — only reachable via the local Cloudflare Tunnel, never the
  public internet directly.
- **No secrets in git.** MySQL password + agent token live in `config.toml` (gitignored) or `MFB_*`
  env vars. The repo ships `config.example.toml` only.

## Build
```
make build-mac        # dist/mercurys-fishbowl-db-agent-macos   (darwin/arm64)
make build-windows    # dist/mercurys-fishbowl-db-agent.exe     (windows/amd64)
make build-linux      # dist/mercurys-fishbowl-db-agent-linux   (linux/amd64)
make build-all
make test
```
Static (`CGO_ENABLED=0`), ~7 MB per binary.

## Run
```
cp config.example.toml config.toml   # then fill in agent_token + MySQL password
./dist/mercurys-fishbowl-db-agent-macos -config config.toml
```
Or supply secrets via env (service managers): `MFB_AGENT_TOKEN`, `MFB_FISHBOWL_MYSQL_PASSWORD`, etc.

## Endpoints
| Method | Path | Auth | Purpose |
|--------|------|------|---------|
| GET | `/health/ping` | none | Tunnel liveness → `{"ok":true}` |
| GET | `/health` | token | REST + MySQL reachability + latency |
| POST | `/fishbowl/db/query` | token | `{sql, params[]}` → `{columns, rows, row_count, truncated, elapsed_ms}` |
| ANY | `/fishbowl/rest/*` | token | Proxy to `http://localhost:2456/api/*` |

## Smoke test (verified 2026-05-28, macOS, agent on `:7843`, no local Fishbowl)
```
TOKEN=$(openssl rand -hex 32)
MFB_AGENT_TOKEN="$TOKEN" ./dist/mercurys-fishbowl-db-agent-macos &

curl -s http://127.0.0.1:7843/health/ping
# {"ok":true}                                                                    [200]

curl -s http://127.0.0.1:7843/health
# {"error":"unauthorized"}                                                       [401]

curl -s -H "X-Agent-Token: $TOKEN" http://127.0.0.1:7843/health
# {"checks":{"fishbowl_mysql":{"reachable":false,...},"fishbowl_rest":{"reachable":false,...}},
#  "ok":false,"version":"0.1.0"}                                                 [200]

curl -s -H "X-Agent-Token: $TOKEN" -d '{"sql":"UPDATE part SET description=1"}' \
  http://127.0.0.1:7843/fishbowl/db/query
# {"error":"query rejected: only read-only SELECT/WITH queries are allowed"}     [400]

curl -s -H "X-Agent-Token: $TOKEN" -d '{"sql":"SELECT 1; DROP TABLE part"}' \
  http://127.0.0.1:7843/fishbowl/db/query
# {"error":"query rejected: semicolons are not allowed (single statement only)"} [400]

curl -s -H "X-Agent-Token: $TOKEN" -d '{"sql":"SELECT COUNT(*) FROM part"}' \
  http://127.0.0.1:7843/fishbowl/db/query
# passes the guard; 502 only because no Fishbowl MySQL is reachable locally      [502]

curl -s -d '{"sql":"SELECT 1"}' http://127.0.0.1:7843/fishbowl/db/query
# {"error":"unauthorized"}                                                       [401]
```

### Live MySQL/REST test (run on the Fishbowl host)
The agent must run **where Fishbowl is reachable** — i.e. on the VVOLE Windows server, where
`gone@localhost` works (no remote-host grant needed). With `config.toml` pointing at
`localhost:3306` (db `sandbox`) and `localhost:2456`:
```
curl -s -H "X-Agent-Token: $TOKEN" -d '{"sql":"SELECT COUNT(*) FROM part"}' \
  http://127.0.0.1:7843/fishbowl/db/query        # → ~2289
curl -s -H "X-Agent-Token: $TOKEN" -X POST -H 'Content-Type: application/json' \
  -d '<fishbowl login body>' http://127.0.0.1:7843/fishbowl/rest/login   # → 200 + token
```
> Running on a different machine against `192.168.180.5:3306` will fail auth (`gone` is granted for
> localhost only). MySQL testing belongs on the Fishbowl host.

## Layout
```
cmd/agent/main.go            entry point, config load, graceful shutdown
internal/config/             TOML loader + MFB_* env overrides + validation
internal/server/             handlers, token auth, safe_sql (read-only guard) + tests
internal/fishbowl/           mysql.go (read-only pool), rest.go (reverse proxy)
config.example.toml          copy to config.toml and fill in secrets
```
