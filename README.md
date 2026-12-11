# IPwhoisVS — lightweight self-hosted "what is my IP" service

> 🌐 Readme in Russian: [README.ru.md](README.ru.md)

Server-side detection of the visitor's IP address, geolocation, ISP (ASN) and
reverse DNS. One static Go binary with zero runtime dependencies: the frontend
is embedded into the binary, GeoIP databases are local `.mmdb` files. No
frameworks, no PHP, no Node, no containers — fits even a tiny VPS.

![ipwhois web interface](docs/screenshot.png)

## Sponsor

Development of this service is supported by [DarkyVS](https://darkyvs.me).


## Features

- **Client IP** — correct extraction of the real address from `X-Forwarded-For`
  behind a reverse proxy (rightmost non-trusted entry — client spoofing is
  ignored), IPv4 and IPv6, classification (public/private/CGNAT), detection
  of the visitor's own proxy/VPN chain (`ip_behind_proxy` in the API)
- **Geolocation** from a local DB-IP Lite `.mmdb` database (country, region,
  city, coordinates, accuracy radius) — no external API calls in the request path
- **ASN** — autonomous system number and organization (ISP) name
- **AS prefixes** — networks announced by the provider in BGP (RIPEstat,
  24h cache, sortable full-list page at `/asn/{number}`)
- **Reverse DNS (PTR)** — with a 2s timeout and caching
- **Browser info** — User-Agent parsing, language, all request headers
- **Client-side checks** — browser timezone vs geo country mismatch (VPN
  detector), WebRTC real-IP leak detection
- **Privacy** — noindex headers on every response + robots.txt, logs without
  visitor IPs (opt-in flag), the page makes no external requests

## Requirements

- Linux amd64 or arm64 (Debian/Ubuntu or any systemd distro)
- ~20 MB RAM in operation (cgroup limit in the unit: 64 MB), ~150 MB disk for databases
- A TLS reverse proxy (Caddy, nginx, …) — the service does not do TLS itself

## Quick install (one script)

```bash
curl -fsSL -o install.sh https://raw.githubusercontent.com/GoGodz-VS/IPwhoisVS/main/install.sh
REPO=GoGodz-VS/IPwhoisVS bash install.sh
```

Run as root: downloads the latest release (sha256-verified), installs to
`/opt/ipwhois`, sets up a systemd unit and a monthly GeoIP update timer,
downloads the DB-IP Lite databases and starts the service on `127.0.0.1:8077`.
**It does not touch your reverse proxy** — add the proxy block yourself, see
`deploy/Caddyfile.example`.

## Manual install

```bash
# 1. Binary
curl -fsSL -o ipwhois.tar.gz \
  https://github.com/GoGodz-VS/IPwhoisVS/releases/latest/download/ipwhois-linux-amd64.tar.gz
mkdir ipwhois-pkg && tar -xzf ipwhois.tar.gz -C ipwhois-pkg
install -m 755 ipwhois-pkg/ipwhois /opt/ipwhois/ipwhois   # and deploy/*.service|timer to /etc/systemd/system

# 2. GeoIP databases (updated monthly)
mkdir -p /opt/ipwhois/data
for kind in city asn; do
  curl -fsSL "https://download.db-ip.com/free/dbip-${kind}-lite-$(date +%Y-%m).mmdb.gz" | \
    gunzip > /opt/ipwhois/data/dbip-${kind}-lite.mmdb
done

# 3. Service
systemctl daemon-reload && systemctl enable --now ipwhois
```

Build from source: `./build.sh` (Linux, Go 1.27+) or `build.ps1` (Windows).

## Reverse proxy

Caddy — all you need:

```caddy
ip.example.org {
	encode zstd gzip
	reverse_proxy 127.0.0.1:8077 {
		trusted_proxies 0.0.0.0/0 ::/0
		header_up X-Real-IP {remote_host}
	}
}
```

`trusted_proxies` makes Caddy **append** the client address to
`X-Forwarded-For` instead of replacing the whole chain — without it the
service cannot tell whether the visitor is behind their own proxy/VPN
(the `ip_behind_proxy` badge would always report a direct connection).
Client-supplied entries are still ignored by the service itself: it takes
the rightmost non-trusted address. nginx users get the same behavior
out of the box (`proxy_add_x_forwarded_for` appends).

## Configuration (flags = environment variables)

| Flag | Env | Default | Description |
|---|---|---|---|
| `-addr` | `IPWHOIS_ADDR` | `127.0.0.1:8077` | listen address (keep on loopback) |
| `-data` | `IPWHOIS_DATA` | `data` | directory with `.mmdb` databases |
| `-trusted-proxies` | `IPWHOIS_TRUSTED_PROXIES` | `127.0.0.0/8,::1/128` | CIDRs of proxies trusted for `X-Forwarded-For` |
| `-log-ip` | `IPWHOIS_LOG_IP=1` | off | log the client IP |
| `-rdns` | `IPWHOIS_RDNS=0` | on | reverse DNS (PTR) lookups |
| `-asn-ranges` | `IPWHOIS_ASN_RANGES=0` | on | AS prefixes via RIPEstat |
| — | `IPWHOIS_EXTERNAL_URL` | off | third-party API URL template for enrichment, `{ip}` is replaced |

Database file names: `dbip-city-lite.mmdb` and `dbip-asn-lite.mmdb`. The
service picks up new files by mtime (checked every 15 minutes) — update
without a restart. Monthly refresh: `deploy/update-geoip.sh` + the
`ipwhois-update.timer` systemd timer (3rd day of the month).

## API

| Route | Response |
|---|---|
| `GET /` | HTML page |
| `GET /ip` | just the IP, text/plain |
| `GET /api/v1/info` | JSON: IP, PTR, geo, ASN, AS prefixes, UA, headers |
| `GET /asn/{number}` | full, sortable prefix table for an AS |
| `GET /healthz` | liveness and database status |
| `GET /robots.txt` | indexing ban |

```bash
curl -s http://127.0.0.1:8077/ip
curl -s http://127.0.0.1:8077/api/v1/info
```

## For AI agents: deployment checklist

1. Requirements: Linux amd64/arm64, systemd, root. Only the reverse proxy has
   open ports; the service itself listens on loopback.
2. Run `install.sh` (see "Quick install") — it is idempotent.
3. Verify: `curl 127.0.0.1:8077/healthz` → `"status":"ok"`.
4. Add the domain to DNS (an A record to the server) and the reverse-proxy
   block (`deploy/Caddyfile.example`); do NOT publish links to this site if it
   is meant for a small circle — noindex protects from search engines, not
   from direct visits.
5. Upgrades: run `install.sh` again on top (binary swap is atomic,
   `systemctl restart ipwhois` after).

## Privacy and security

- noindex/nofollow/noarchive headers on every response + robots.txt
- Logs contain no visitor IPs (the `-log-ip` flag enables them)
- systemd hardening: `DynamicUser`, `ProtectSystem=strict`, `MemoryMax=64M`,
  no privileges, loopback-only listening
- Outbound requests (all cached with timeouts): the DNS resolver for PTR and
  `stat.ripe.net` for AS prefixes; both can be disabled by flags

## Licenses

- Code — [MIT](LICENSE)
- DB-IP Lite databases — [CC BY 4.0](https://db-ip.com/db/license.php)
  (attribution is kept in the page footer)
- AS prefix data — RIPE NCC (RIPEstat, open data)
