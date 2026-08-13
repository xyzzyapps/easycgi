# easycgi Software Requirements Specification (SRS)

| Field | Value |
|-------|--------|
| **Document** | SPEC.md |
| **Product** | easycgi + easycgi-dashboard |
| **Version** | 1.2 |
| **Status** | Normative for current codebase |
| **License** | GPLv3 |
| **Last updated** | 2026-08-10 |

This document is the authoritative statement of **what the system must do**. Items marked *non-normative* may change without a major SPEC bump if external behavior of **M**-requirements is preserved.

---

## 1. Introduction

### 1.1 Purpose

Define functional and non-functional requirements for a zero-configuration multi-language CGI HTTP server and its companion analytics dashboard.

### 1.2 Scope

**In scope**

- HTTP serving of CGI-style scripts, embedded templates, and static files  
- Implicit interpreter selection by file extension (including compound extensions)  
- Built-in Go `html/template` rendering without external binaries  
- Longest-match URL routing with `PATH_INFO`  
- Production vs debug error presentation  
- Request timeouts, body limits, security headers, optional CORS  
- Access logging to stderr and SQLite (`duration_ms`, `script_ms`)  
- Analytics dashboard (filters, windows, SSE tail)  
- Commands: `init`, `doctor`, `-check`  
- Symlink-aware containment under the document root  

**Out of scope**

- Long-lived app servers (PHP-FPM workers, ASGI, Node cluster)  
- Built-in TLS termination  
- Dashboard authentication / multi-tenancy  
- Guaranteed availability of every optional template CLI  
- WebSocket protocol for user CGI scripts  

### 1.3 Definitions

| Term | Definition |
|------|------------|
| **Document root** | Filesystem directory of scripts and static assets |
| **Route stem** | URL path without leading slash and without script extension |
| **PATH_INFO** | URL remainder after the matched stem |
| **CGI mode** | Child process emits CGI headers+body (or bare HTML) |
| **Embed mode** | Template render; server may inject `Content-Type: text/html` |
| **Builtin interpreter** | Token `builtin:…` handled inside easycgi (no `PATH` binary) |
| **Kind** | Log class: `cgi:<stem>`, `static`, `miss`, `debug`, `cors` |
| **script_ms** | Wall time of the CGI/embed child (or builtin template exec) |
| **duration_ms** | Wall time of full request handling |

### 1.4 References

- RFC 3875 — CGI 1.1  
- Go `net/http`, `html/template`  
- Upstream inspiration: mback2k/simple-cgi-server  

---

## 2. Overall description

### 2.1 Product perspective

| Binary | Role |
|--------|------|
| **easycgi** | Origin HTTP server |
| **easycgi-dashboard** | Read-mostly analytics UI over the same SQLite schema |

### 2.2 Users

Developer, operator, analyst (see README).

### 2.3 Environment

Linux, macOS, Windows; pure-Go SQLite; interpreters via `PATH`.

### 2.4 Constraints

- No config file required for basic operation  
- Static requests must not spawn CGI processes  
- SQLite logging must not block requests indefinitely (async batch + drop-on-full)  

---

## 3. Functional requirements

Priority: **M** must · **S** should · **C** could.

### 3.1 Lifecycle

| ID | Pri | Requirement |
|----|-----|-------------|
| FR-001 | M | Accept document root via flag, env, or positional argument. |
| FR-002 | M | Listen on configurable address (default `:8080`). |
| FR-003 | M | On SIGINT/SIGTERM: graceful shutdown within a bound and flush SQLite if enabled. |
| FR-004 | M | `easycgi -check` indexes routes; exit 0 on success, non-zero on fatal errors. |
| FR-005 | M | `easycgi init [dir]` scaffolds a minimal site without overwriting existing files. |
| FR-006 | M | `easycgi doctor` reports interpreters, routes, SQLite writability, bind risks. |

### 3.2 Interpreter discovery

| ID | Pri | Requirement |
|----|-----|-------------|
| FR-010 | M | Map known extensions to first matching `PATH` binary at prepare. |
| FR-011 | M | Missing optional binaries skip that extension (non-fatal). |
| FR-012 | M | Bare executables: Unix no-ext +x, Unix `.cgi` +x, Windows `.exe` → stems without extension. |
| FR-013 | M | Shell extensions run via `bash`/`sh` without requiring +x. |
| FR-014 | M | Builtin interpreters (`builtin:html/template`) always register without `PATH`. |
| FR-015 | M | Compound extensions (`.blade.php`, `.html.twig`, …) take precedence over simple `filepath.Ext`. |

### 3.3 Indexing

| ID | Pri | Requirement |
|----|-----|-------------|
| FR-020 | M | Walk document root; register eligible scripts under route stems. |
| FR-021 | M | Skip hidden names, `node_modules`, `vendor`, `__pycache__`. |
| FR-022 | M | Duplicate stems → fatal error listing conflicts. |
| FR-023 | M | Debug reindex each request; on conflict keep previous map + log. |
| FR-024 | M | Scripts whose real path (after symlink eval) escapes docroot SHALL NOT be indexed. |

### 3.4 Routing

| ID | Pri | Requirement |
|----|-----|-------------|
| FR-030 | M | Clean URL with `path.Clean` before resolve. |
| FR-031 | M | Order: debug endpoints → longest script stem → static → error. |
| FR-032 | M | Try stems from full path down to first segment; remainder = `PATH_INFO`. |
| FR-033 | M | Directory indexes `index`/`Index` only when URL ends at that directory. |
| FR-034 | M | Exact stem beats `…/index` (e.g. `foo.py` over `foo/index.py` for `/foo`). |
| FR-035 | M | Same PATH_INFO rules for binaries, shell, and templates. |
| FR-036 | M | CGI/script routes beat static files at the same path without extension. |

### 3.5 Execution

| ID | Pri | Requirement |
|----|-----|-------------|
| FR-040 | M | Matched scripts run with CGI-relevant environment. |
| FR-041 | M | CWD = directory of the script file. |
| FR-042 | M | Interpreter-based scripts receive script path in argv (unless CLI needs different shape, e.g. mustache). |
| FR-043 | M | Timeout → kill child → HTTP 504. |
| FR-044 | M | Enforce `MaxBodyBytes` when positive. |
| FR-045 | M | Embed/bare body without CGI headers → `text/html; charset=utf-8`. |
| FR-046 | M | Valid CGI/MIME header prefix → parse status/headers. |
| FR-047 | M | PHP extensions get `REDIRECT_STATUS=200`. |
| FR-048 | S | Expose `EASYCGI_DATA` / `EASYCGI_DATA_FILE` JSON. |
| FR-049 | M | Final execute path must pass symlink containment check. |
| FR-050 | M | Go `html/template` files render in-process with request/query data; HTML-escaped by default. |
| FR-051 | M | Measure **script_ms** around child or builtin template execution; log total **duration_ms** separately. |

### 3.6 Static

| ID | Pri | Requirement |
|----|-----|-------------|
| FR-060 | M | Serve non-script files under docroot. |
| FR-061 | M | Directory may serve `index.html` / `index.htm`. |
| FR-062 | M | No directory listings. |
| FR-063 | M | Registered script files not downloadable as static. |
| FR-064 | M | No path traversal outside docroot. |
| FR-065 | M | Block sensitive segments (`.env`, `.git`, other dot segments). |
| FR-066 | M | Symlink targets outside real docroot rejected. |

### 3.7 Errors

| ID | Pri | Requirement |
|----|-----|-------------|
| FR-070 | M | Unmatched → 404 HTML/JSON. |
| FR-071 | M | Caught execution failures → 500; timeout → 504. |
| FR-072 | M | Production errors omit internal exception strings. |
| FR-073 | M | Debug errors may include full detail. |
| FR-074 | S | Custom `NNN.html` / `errors/NNN.html` / `NNN.debug.html`. |
| FR-075 | S | JSON errors when Accept prefers `application/json`. |
| FR-076 | M | Escape user-controlled path/detail in HTML errors. |

### 3.8 Proxy & headers

| ID | Pri | Requirement |
|----|-----|-------------|
| FR-080 | M | Trust-proxy: `REMOTE_ADDR` from left-most `X-Forwarded-For` or `X-Real-IP`. |
| FR-081 | M | Trust-proxy + `X-Forwarded-Proto: https` → `HTTPS=on`. |
| FR-082 | S | Security headers when enabled (default on). |
| FR-083 | S | Optional CORS Allow-Origin; OPTIONS short-circuit when CORS set. |

### 3.9 Logging

| ID | Pri | Requirement |
|----|-----|-------------|
| FR-090 | M | Access-log stderr line: IP method URI status duration [script=] kind. |
| FR-091 | M | SQLite (when enabled): async rows with duration_ms, script_ms, and identity fields. |
| FR-092 | M | Buffer full → drop event + warn (no unbounded block). |
| FR-093 | M | `off`/`none`/`false`/`0`/`-`/empty/flag-like paths disable SQLite. |

### 3.10 Debug control plane

| ID | Pri | Requirement |
|----|-----|-------------|
| FR-100 | M | Debug endpoints only when debug on. |
| FR-101 | M | `GET /_easycgi/health` JSON. |
| FR-102 | M | `GET /_easycgi/routes` JSON. |

### 3.11 Dashboard

| ID | Pri | Requirement |
|----|-----|-------------|
| FR-110 | M | Open SQLite for analytics (migrate schema if needed). |
| FR-111 | M | HTML UI at `/`. |
| FR-112 | M | JSON APIs: summary, tops, hourly, slow, recent, health. |
| FR-113 | M | Time windows `1h`/`24h`/`7d`/`all` via `?window=`. |
| FR-114 | M | Filters: kind, path prefix, status exact, status class (2xx–5xx). |
| FR-115 | M | Metrics include avg/p95 total and script latency where applicable. |
| FR-116 | M | Live tail via SSE `/api/tail`. |
| FR-117 | S | Auto-refresh UI. |
| FR-118 | M | Configurable listen address (default `:9090`). |

---

## 4. Interfaces

### 4.1 CGI environment (minimum)

`REQUEST_METHOD`, `QUERY_STRING`, `PATH_INFO`, `SCRIPT_NAME`, `SCRIPT_FILENAME`, `DOCUMENT_ROOT`, `GATEWAY_INTERFACE`, `SERVER_SOFTWARE`, `SERVER_PROTOCOL`, `SERVER_NAME`, `SERVER_PORT`, `REMOTE_ADDR`, `HTTP_HOST`, `CONTENT_LENGTH`/`CONTENT_TYPE` when present, `HTTP_*`, optional `HTTPS`, optional `REMOTE_USER`, optional `EASYCGI_DATA*`, PHP `REDIRECT_STATUS`.

### 4.2 SQLite `requests`

| Column | Type |
|--------|------|
| id | INTEGER PK |
| ts | TEXT RFC3339Nano UTC |
| method, path, query | TEXT |
| status | INTEGER |
| duration_ms, script_ms | REAL |
| bytes | INTEGER |
| client_ip, user_agent, kind, host, referer | TEXT |

Indexes: `ts`, `status`, `path`, `kind`, `client_ip`, `script_ms`.

### 4.3 Language catalog (normative groups)

**CGI:** Python, PHP, Perl, Ruby, Node, TypeScript, Shell, Lua, executable  

**Embed:** EJS, ERB, Mako, ePerl, Jinja2, Mustache, Twig, Blade, **Go html/template (builtin)**, Handlebars, Nunjucks, Pug, Haml, Slim, Liquid, Template Toolkit  

Candidate binary names may evolve if “first on PATH” behavior is preserved.

---

## 5. Non-functional requirements

| ID | Pri | Requirement |
|----|-----|-------------|
| NFR-001 | M | Defaults: timeout 30s, max body 10 MiB. |
| NFR-002 | M | Reject traversal / symlink escape from docroot. |
| NFR-003 | M | HTML errors escape user-controlled strings. |
| NFR-004 | S | Prepare without network beyond filesystem/`PATH`. |
| NFR-005 | S | Batch SQLite inserts. |
| NFR-006 | M | Production errors do not leak internal exception text. |
| NFR-007 | C | Dashboard unauthenticated (operator must bind/ACL). |
| NFR-008 | S | Warn when binding all interfaces (`:port` / `0.0.0.0`). |

---

## 6. Architecture (non-normative)

```text
                 ┌──────────────────────────────────────┐
                 │     Reverse proxy (optional TLS)      │
                 └──────────────────┬───────────────────┘
                                    │
                 ┌──────────────────▼───────────────────┐
                 │              easycgi                   │
                 │  prefer 127.0.0.1:8080                 │
                 │                                      │
                 │  ServeHTTP                           │
                 │   1 debug /_easycgi/*                │
                 │   2 longest-match script/template    │
                 │      exec | builtin html/template    │
                 │      script_ms timed                 │
                 │   3 static ServeFile                 │
                 │   4 error pages                      │
                 │                                      │
                 │  log → stderr + SQLite (async)       │
                 └──────────────────┬───────────────────┘
                                    │ easycgi.db (WAL)
                 ┌──────────────────▼───────────────────┐
                 │         easycgi-dashboard              │
                 │  prefer 127.0.0.1:9090                 │
                 │  UI + /api/* + SSE /api/tail           │
                 └──────────────────────────────────────┘

  document root ──► scripts (.py .tmpl .blade.php …) + static assets
  PATH ──► python3 php-cgi bash node erb mustache twig …
  builtin ──► html/template
```

### Trust boundaries

| Zone | Trust |
|------|--------|
| Document root scripts | Fully trusted code |
| Static files | Data only |
| Client HTTP | Untrusted |
| SQLite | Sensitive ops data |
| Dashboard network | Untrusted unless locked down |

---

## 6A. Threat model

### Core assumption

**Any executable script under the document root is arbitrary code as the easycgi OS user.** easycgi does not sandbox interpreters.

### Assets

Process identity, secrets near the docroot, access logs, co-hosted services.

### Actors

Internet client; writer of docroot files; local port scanner; spoofing client if `-trust-proxy` misconfigured.

### Risks (summary)

| Risk | Severity | Mitigation |
|------|----------|------------|
| Malicious/vulnerable script | Critical | Trust only deploy pipeline; unprivileged user |
| Writable docroot | Critical | Strict FS perms |
| Upload → executable route | High | Store uploads outside indexed roots |
| Debug on public bind | High | Loopback; no `-debug` in prod Internet |
| Dashboard exposure | High | `127.0.0.1` or auth proxy |
| XFF spoof | Medium | Trust-proxy only behind real proxy |
| CGI DoS | Medium | Timeout, proxy limits |
| Symlink escape | High | Contained path checks |

### Non-mitigations

No seccomp, no per-script caps, no WAF, no dashboard login.

### Recommended posture

Unprivileged user · non-world-writable docroot · `127.0.0.1` + TLS proxy · careful trust-proxy · no public debug/dashboard · SQLite ACL + retention.

---

## 7. Verification

### 7.1 Automated tests (normative coverage map)

| Area | Test locations (representative) |
|------|----------------------------------|
| Routing / PATH_INFO / longest match | `cgiserver/*_test.go`, `spec_edge_test.go` |
| Conflicts incl. compound ext | `spec_edge_test.go` |
| Static / traversal / dotfiles | `static_test.go`, `spec_edge_test.go` |
| CGI / POST / proxy / timeout | `exhaustive_test.go`, `features_test.go`, `spec_edge_test.go` |
| Prod/debug errors / custom 404 / JSON | `errors_test.go`, `spec_edge_test.go` |
| Go html/template + compound detect | `gotemplate_test.go`, `spec_edge_test.go` |
| Catalog Twig/Blade/Mustache/Go | `spec_edge_test.go` |
| SQLite script_ms + filters | `spec_edge_test.go`, `accesslog/*_test.go` |
| Security headers / CORS | `spec_edge_test.go` |
| SQLite path normalize | `spec_edge_test.go` |
| Benchmarks | `bench_test.go` (non-normative) |

```bash
go test ./...
```

### 7.2 Manual checklist

| # | Action | Expected |
|---|--------|----------|
| 1 | `easycgi init d && easycgi -check -sqlite=off d` | Exit 0 |
| 2 | `easycgi doctor ./examples` | OK, lists routes |
| 3 | `easycgi -debug -sqlite=off ./examples` GET `/greet?name=Ada` | 200, name rendered |
| 4 | GET `/hello/x` | PATH_INFO |
| 5 | GET `/missing` | 404 |
| 6 | GET `/_easycgi/routes` debug on/off | 200 / 404 |
| 7 | SQLite + dashboard filters + tail | Data updates |
| 8 | `index.py`+`index.php` | Start fails |

### 7.3 Strange edge cases (required automated)

The suite SHALL include tests for at least:

1. Deep PATH_INFO (`/api/v1/users/42/posts`)  
2. Exact stem vs parent vs `index` precedence  
3. `//` and `/./` cleaning  
4. `page.php` vs `page.blade.php` stem conflict  
5. `x.py` vs `x.tmpl` conflict  
6. CGI vs static same basename; source not downloadable  
7. Traversal attempts not leaking files outside root  
8. `.env` / `.git` not served  
9. No directory listing  
10. Timeout → 504  
11. Trust-proxy left-most XFF + HTTPS  
12. Prod hides / debug shows error detail  
13. Go template escapes HTML in query params  
14. Compound extension detection  
15. Debug reindex picks up new files  
16. script_ms > 0 for CGI, 0 for static in SQLite  
17. Accesslog filters: kind, path prefix, status class/exact  
18. OPTIONS + CORS when configured  
19. Security headers when enabled  
20. POST body echo to CGI  

---

## 8. Limitations

- Process-per-request; not a replacement for FPM/ASGI  
- Embed CLIs vary; some need data files  
- Builtin Go templates only — not full Twig/Blade semantics  
- Dashboard not a SIEM; no built-in retention  

---

## 9. Revision history

| Ver | Date | Notes |
|-----|------|--------|
| 1.0 | 2026-08-10 | Initial SRS |
| 1.1 | 2026-08-10 | script_ms, security, doctor, dashboard windows/SSE |
| 1.2 | 2026-08-10 | Twig/Blade/Go template/Mustache; filters; edge-case test matrix |

---

## 10. Approval

**M**-priority changes require a SPEC revision. This 1.2 baseline matches the repository tests under `go test ./...`.
