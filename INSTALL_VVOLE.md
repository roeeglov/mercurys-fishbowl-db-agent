# VVOLE install runbook — Mercurys Fishbowl DB Agent + Cloudflare Tunnel

This sets up the **read-only** Mercurys agent on VVOLE's Fishbowl server so Mercurys can pull
Fishbowl data over HTTPS. **No inbound ports are opened on VVOLE's network** — the agent binds to
`127.0.0.1` only, and Cloudflare Tunnel makes a strictly *outbound* connection to Cloudflare.

```
Mercurys (Vercel/Supabase)  ──HTTPS──▶  Cloudflare  ──tunnel──▶  cloudflared (VVOLE)
                                                                      │  127.0.0.1:7843
                                                                      ▼
                                                          Mercurys agent (this binary)
                                                            ├─ /fishbowl/db/query → MySQL :3306 (read-only)
                                                            └─ /fishbowl/rest/*   → Fishbowl REST :2456
```

> The agent listens on **`127.0.0.1:7843`** (not 7842 — that port belongs to the existing
> write-back agent). If you change the port in `config.toml`, change it in `cloudflared` `config.yml` too.

---

## Prerequisites
- The **Windows server that runs Fishbowl** (Fishbowl Advanced server with REST on `:2456` and
  MySQL on `:3306`), with **Administrator** access.
- The Fishbowl MySQL has a read-only user (`gone`) and a database (`sandbox` for now,
  `vvole_qb_live` for production).
- Internet access **outbound** (443) — no inbound firewall changes needed.
- Two small third-party tools (downloaded below): **nssm** (service manager) and **cloudflared**.

---

## Part A — Roee prepares (once, on your own machine)
Do these on your Mac/PC where you're signed into the Cloudflare account that controls
`mercurysbook.com`. The customer never needs Cloudflare access this way.

1. **Build & publish the agent binary** (or attach to a GitHub release):
   ```
   make build-windows      # produces dist/mercurys-fishbowl-db-agent.exe
   ```
2. **Generate the agent token** (256-bit). Save it — you'll paste it into the agent's `config.toml`
   *and* into Mercurys (Settings → Integrations → Fishbowl) later:
   ```
   openssl rand -hex 32
   ```
3. **Create the tunnel + DNS route** (one-time):
   ```
   cloudflared tunnel login                         # browser → pick the mercurysbook.com zone
   cloudflared tunnel create vvole-agent            # prints a <tunnel-id> + writes <tunnel-id>.json
   cloudflared tunnel route dns vvole-agent vvole.agent.mercurysbook.com
   ```
4. Hand the customer (securely): the **`.exe`**, the **`agent_token`**, the **MySQL password**, the
   tunnel **`<tunnel-id>.json`** credentials file, and the **`<tunnel-id>`** value.

> Alternative (mission's option): skip Part A's tunnel steps and have the customer run
> `cloudflared tunnel login` into your Cloudflare account via a shared invite. Pre-creating the
> tunnel (above) is cleaner — the customer never touches your Cloudflare account.

---

## Part B — On the VVOLE Windows server

### B1. Install the agent
1. Create `C:\Program Files\Mercurys\agent\` and copy **`mercurys-fishbowl-db-agent.exe`** into it.
2. Create `C:\Program Files\Mercurys\agent\config.toml` (from `config.example.toml`):
   ```toml
   listen_addr = "127.0.0.1:7843"
   agent_token = "<paste the 256-bit token Roee gave you>"

   [fishbowl_rest]
   base_url = "http://localhost:2456"

   [fishbowl_mysql]
   host     = "localhost"
   port     = 3306
   user     = "gone"
   password = "<paste the MySQL password>"
   database = "sandbox"
   max_open_conns        = 5
   query_timeout_seconds = 30
   max_rows_per_query    = 5000
   ```
   Keep this file readable only by Administrators (it holds secrets).

### B2. Install the agent as a Windows service (nssm)
Download `nssm` from <https://nssm.cc/download>, unzip, use the 64-bit `nssm.exe`. In an
**Administrator** Command Prompt:
```
nssm install MercurysFishbowlDBAgent "C:\Program Files\Mercurys\agent\mercurys-fishbowl-db-agent.exe" "-config" "C:\Program Files\Mercurys\agent\config.toml"
nssm set MercurysFishbowlDBAgent AppDirectory "C:\Program Files\Mercurys\agent"
nssm set MercurysFishbowlDBAgent Start SERVICE_AUTO_START
nssm set MercurysFishbowlDBAgent AppStdout "C:\Program Files\Mercurys\agent\agent.log"
nssm set MercurysFishbowlDBAgent AppStderr "C:\Program Files\Mercurys\agent\agent.log"
nssm start MercurysFishbowlDBAgent
```
Verify locally on the server:
```
curl http://127.0.0.1:7843/health/ping        # → {"ok":true}
```

### B3. Install Cloudflare Tunnel (cloudflared)
Download `cloudflared.exe` from <https://github.com/cloudflare/cloudflared/releases>. Place the
tunnel credentials file Roee gave you at `C:\cloudflared\<tunnel-id>.json`. Create
`C:\cloudflared\config.yml`:
```yaml
tunnel: <tunnel-id>
credentials-file: C:\cloudflared\<tunnel-id>.json
ingress:
  - hostname: vvole.agent.mercurysbook.com
    service: http://127.0.0.1:7843
  - service: http_status:404
```
Install + start as a service:
```
cloudflared --config C:\cloudflared\config.yml service install
```
(If `service install` doesn't pick up the config path on your cloudflared version, run
`cloudflared --config C:\cloudflared\config.yml tunnel run vvole-agent` once to confirm, then install.)

---

## Verification (from any internet-connected machine)
```
curl https://vvole.agent.mercurysbook.com/health/ping
# → {"ok":true}
```
Then, with the agent token, confirm Fishbowl reachability end-to-end:
```
curl -H "X-Agent-Token: <token>" https://vvole.agent.mercurysbook.com/health
# → {"ok":true,"version":"0.1.0","checks":{"fishbowl_rest":{"reachable":true,...},
#                                          "fishbowl_mysql":{"reachable":true,...}}}
```

---

## Troubleshooting
- **`/health/ping` works locally (`127.0.0.1:7843`) but not via the public URL** → cloudflared isn't
  running or the tunnel is offline. Check the `cloudflared` service; run
  `cloudflared tunnel info vvole-agent`. Confirm `config.yml` `service:` points at `http://127.0.0.1:7843`.
- **502 from Cloudflare** → the tunnel is up but the agent isn't answering on `7843`. Check the
  `MercurysFishbowlDBAgent` service and `agent.log`. Confirm the port in `config.toml` matches `config.yml`.
- **Agent service won't start** → run the binary by hand in a terminal to see the error:
  `"C:\Program Files\Mercurys\agent\mercurys-fishbowl-db-agent.exe" -config "C:\Program Files\Mercurys\agent\config.toml"`.
  A missing/placeholder `agent_token` aborts startup by design.
- **`/health` shows `fishbowl_mysql.reachable=false`** → the agent can't reach MySQL on
  `localhost:3306`, or the `gone` password is wrong. Confirm Fishbowl's MySQL is up and the password
  matches. (Running the agent on a *different* machine won't work — `gone` is granted for localhost.)
- **`/health` shows `fishbowl_rest.reachable=false`** → Fishbowl REST isn't on `:2456`, or it's
  bound elsewhere. Confirm the Fishbowl Advanced server is running.
- **401 on every authed call** → the `X-Agent-Token` header doesn't match `config.toml`'s `agent_token`.

---

## Security notes
- The **`agent_token`** is the only credential gating access through the tunnel. Treat it like a
  password. It is the same value stored (encrypted) in Mercurys's Supabase row for this org.
- **Rotation:** change `agent_token` in `config.toml`, restart the `MercurysFishbowlDBAgent` service,
  and update the token in Mercurys (Settings → Integrations → Fishbowl). Same flow for the MySQL
  password.
- The agent is **read-only**: `/fishbowl/db/query` rejects anything that isn't a single `SELECT`/`WITH`
  statement, and the `gone` MySQL user is `SELECT`-only. Keep both protections in place.
- The agent binds to `127.0.0.1` only — it is never directly exposed to the internet; all external
  access is mediated by Cloudflare + the agent token.
