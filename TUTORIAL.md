# easycgi Tutorial

This tutorial walks from install to a working multi-script site with static assets and the analytics dashboard.

**Prerequisites**

- Go 1.22+  
- At least one interpreter (Python 3 is enough for this guide)  
- Optional: PHP (`php-cgi`), Ruby (`erb`) for later steps  

---

## 1. Build

```bash
cd easycgi
go build -o easycgi .
go build -o easycgi-dashboard ./cmd/easycgi-dashboard
```

On Windows the binaries are `easycgi.exe` and `easycgi-dashboard.exe`.

---

## 2. Scaffold a site

```bash
./easycgi init ./mysite
cd mysite
```

Created (if not already present):

```text
mysite/
  index.py          → /
  hello.py          → /hello
  static.html       → /static.html
  404.html          → custom not-found page
  assets/style.css  → /assets/style.css
```

---

## 3. Run in debug mode

```bash
../easycgi -debug -sqlite=off .
```

Open:

- http://localhost:8080/ — CGI index  
- http://localhost:8080/hello — CGI hello  
- http://localhost:8080/hello/from/path — same script, `PATH_INFO=/from/path`  
- http://localhost:8080/static.html — static file  
- http://localhost:8080/assets/style.css — static CSS  
- http://localhost:8080/_easycgi/routes — JSON route list (debug only)  
- http://localhost:8080/_easycgi/health — health JSON  

Inspect the process log: you should see which interpreters were found and which routes registered.

**Tip:** In debug mode, add a new file `about.py` and hit `/about` without restarting — routes reindex every request.

---

## 4. Write a CGI script

Create `time.py`:

```python
#!/usr/bin/env python3
from datetime import datetime, timezone
import os

print("Content-Type: text/html; charset=utf-8")
print()
print("<!DOCTYPE html><html><body>")
print("<h1>Server time</h1>")
print("<p>", datetime.now(timezone.utc).isoformat(), "Z</p>")
print("<p>PATH_INFO =", os.environ.get("PATH_INFO", ""), "</p>")
print("<p>QUERY =", os.environ.get("QUERY_STRING", ""), "</p>")
print("</body></html>")
```

Visit:

- http://localhost:8080/time  
- http://localhost:8080/time/utc?pretty=1  

---

## 5. Nested API-style routes

Create `api/users.py`:

```python
#!/usr/bin/env python3
import os, json

print("Content-Type: application/json")
print()
info = os.environ.get("PATH_INFO", "").strip("/")
print(json.dumps({
    "resource": "users",
    "id": info or None,
    "method": os.environ.get("REQUEST_METHOD"),
}))
```

Requests:

| URL | Behavior |
|-----|----------|
| `/api/users` | `PATH_INFO` empty |
| `/api/users/42` | `PATH_INFO=/42` |

If you later add `api/users/profile.py`, `/api/users/profile` hits that file instead (longer stem wins).

---

## 6. Shell script route

Create `status.sh` (bash must be on `PATH`; Git Bash / WSL bash is fine on Windows):

```bash
#!/usr/bin/env bash
echo "Content-Type: text/plain"
echo
echo "ok"
echo "PATH_INFO=$PATH_INFO"
echo "QUERY_STRING=$QUERY_STRING"
```

Visit `/status` and `/status/deep`.

No execute bit is required: easycgi runs scripts via `bash`/`sh`.

---

## 7. Static vs CGI priority

Create both:

- `page.py` — CGI that prints `from-cgi`  
- `page.html` — HTML saying `from-static`  

Then:

- `/page` → **CGI** (`page.py`)  
- `/page.html` → **static**  

Scripts never expose their source: `/page.py` is not downloadable if `page.py` is registered as a script.

---

## 8. Production mode & custom errors

Stop the debug server (Ctrl+C). Run:

```bash
../easycgi -sqlite easycgi.db -addr :8080 .
```

- Errors no longer show internal exception text in the browser  
- Your `404.html` is used for missing paths  
- Requests are logged to `easycgi.db`  

Generate a few 404s and successful hits.

---

## 9. Analytics dashboard

In another terminal (from the same directory as `easycgi.db`):

```bash
../easycgi-dashboard -db easycgi.db -addr :9090
```

Open http://localhost:9090/

You should see:

- Total request count  
- 4xx / 5xx  
- Top paths and client IPs  
- Hourly activity  
- Recent request table (auto-refresh)  

JSON APIs for scripting:

```bash
curl -s http://localhost:9090/api/summary | head
curl -s http://localhost:9090/api/top/paths
```

---

## 10. Multipart file upload

With the server running on `./examples`:

```bash
easycgi -debug -sqlite=off ./examples
```

Open http://localhost:8080/upload — form posts `multipart/form-data` to `upload.py`.  
See `examples/upload.py` for a minimal Python CGI implementation (uses the stdlib `cgi` module).

---

## 11. Optional: PHP and ERB

### PHP (`welcome.phtml` style)

```php
<?php
header("Content-Type: text/html; charset=utf-8");
?><h1>Hello <?= htmlspecialchars(getenv("QUERY_STRING") ?: "world") ?></h1>
```

Prefer **`php-cgi`** on `PATH`. Use `header()`, not echoed CGI status lines.

### ERB

```erb
<p>2 + 2 = <%= 2 + 2 %></p>
<p>query = <%= ENV['QUERY_STRING'] %></p>
```

easycgi wraps bare HTML with `Content-Type: text/html`.

---

## 12. Optional: compiled binary route

### Go

```go
// main.go
package main

import (
  "fmt"
  "os"
)

func main() {
  fmt.Print("Content-Type: text/plain\r\n\r\n")
  fmt.Println("PATH_INFO=", os.Getenv("PATH_INFO"))
}
```

```bash
go build -o bin/tool.exe ./...   # Windows
# or: go build -o bin/tool && chmod +x bin/tool
```

Place under the document root so the route stem is `bin/tool`. Then `/bin/tool/v1` sets `PATH_INFO=/v1`.

---

## 13. Behind a reverse proxy

```bash
easycgi -trust-proxy -addr 127.0.0.1:8080 -sqlite easycgi.db ./mysite
```

**Always prefer `127.0.0.1` (or a private interface)** when a reverse proxy terminates TLS. Binding `:8080` listens on all interfaces.

Configure Traefik/Caddy/nginx to forward:

- `X-Forwarded-For`  
- `X-Forwarded-Proto`  

CGI scripts then see the real client IP and `HTTPS=on` when appropriate.

Service unit samples: [`deploy/easycgi.service`](deploy/easycgi.service), [`deploy/windows-service.md`](deploy/windows-service.md).

---

## 14. Doctor & check (CI)

```bash
easycgi doctor ./mysite
easycgi -check -sqlite=off ./mysite
```

`doctor` reports interpreters, route count, SQLite writability, bind warnings, and port availability.

---

## 15. Check mode (CI) — routes only

```bash
easycgi -check -sqlite=off ./mysite
echo $?   # non-zero if route conflicts or bad root
```

Useful in CI before deploy: fails if `index.py` and `index.php` both exist.

---

## 14. Common mistakes

| Symptom | Fix |
|---------|-----|
| Script 500, empty body | Print CGI headers + blank line (Python/Perl/shell) |
| PHP headers appear in body | Use `header()`, install `php-cgi` |
| New file 404 in production | Restart server, or run with `-debug` for auto-reindex |
| `/foo/bar` hits wrong script | Longer stem wins; rename or nest intentionally |
| SQLite path becomes `-quiet` | Use `-sqlite=off`, not empty `""` on PowerShell |
| Dashboard empty | Same `-db` path as server `-sqlite`; generate traffic first |
| Template has no query data | Read `ENV` / `EASYCGI_DATA` / `EASYCGI_DATA_FILE` |

---

## 15. Minimal production checklist

1. `easycgi -check ./app` passes  
2. Run **without** `-debug`  
3. Set `-timeout` and `-max-body` appropriately  
4. Use `-sqlite` path on persistent disk  
5. Run `easycgi-dashboard` only on a trusted network (or behind auth)  
6. Put TLS and auth on the reverse proxy  

---

## Next reading

- [README.md](README.md) — full flag and language reference  
- [SPEC.md](SPEC.md) — formal requirements and behavior contracts  
