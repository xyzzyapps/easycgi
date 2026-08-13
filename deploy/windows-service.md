# Running easycgi as a Windows service

easycgi is a normal console process. To run it as a Windows service, use one of:

## Option A — NSSM (recommended)

1. Download [NSSM](https://nssm.cc/).
2. Install:

```bat
nssm install easycgi "C:\path\to\easycgi.exe"
nssm set easycgi AppParameters "-addr 127.0.0.1:8080 -trust-proxy -sqlite C:\data\easycgi.db -root C:\www\app"
nssm set easycgi AppDirectory C:\www\app
nssm set easycgi AppStdout C:\data\easycgi-stdout.log
nssm set easycgi AppStderr C:\data\easycgi-stderr.log
nssm start easycgi
```

Dashboard (optional, loopback only):

```bat
nssm install easycgi-dashboard "C:\path\to\easycgi-dashboard.exe"
nssm set easycgi-dashboard AppParameters "-db C:\data\easycgi.db -addr 127.0.0.1:9090"
nssm start easycgi-dashboard
```

## Option B — Task Scheduler

Create a task that runs at startup:

```bat
easycgi.exe -addr 127.0.0.1:8080 -sqlite C:\data\easycgi.db -root C:\www\app
```

Run whether user is logged on or not, highest privileges only if required.

## Reverse proxy

Point IIS / Caddy / nginx on Windows to `http://127.0.0.1:8080` and set:

- `X-Forwarded-For`
- `X-Forwarded-Proto`

Start easycgi with `-trust-proxy`.

## Notes

- Prefer **127.0.0.1** for both server and dashboard when a reverse proxy terminates TLS.
- The dashboard has **no built-in auth** — do not bind it to `0.0.0.0` on a public host.
