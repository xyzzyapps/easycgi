# Living multi-language demo

All samples **share one wall** (`data/wall.jsonl`) and visit counters (`data/visits.json`).

Each language does something **different**, then leaves a trace others can read.

```powershell
# from repo root
go build -o easycgi.exe .
.\demo\build.ps1
.\easycgi.exe .\demo
# → http://localhost:8080/
```

## Interaction map

```text
                 ┌──────────────┐
                 │  hub /index  │◄── shows wall + visit tallies
                 └──────┬───────┘
        ┌───────────────┼───────────────────┐
        ▼               ▼                   ▼
  greeters (py/rb/php)  board.erb (render)  compose (php form)
        │               ▲                   │
        └──────► wall.jsonl ◄───────────────┘
                    ▲
     ┌──────────────┼──────────────┬────────────┐
     ▼              ▼              ▼            ▼
  node (riff)   perl (stats)   shell (size)  upload (file→note)
     ▲              ▲
  go/rust/c binaries (checksum / meter / stamp)
```

| Actor | Role |
|-------|------|
| **Hub** `index.py` | Live wall table + visit counts + links |
| **Python greeter** | Posts topic from `PATH_INFO`, lists other languages |
| **Python info** | Env dump; bumps visit only |
| **Ruby greeter** | Posts; lists non-Ruby voices |
| **ERB board** `/board` | Pretty HTML of entire wall; bumps `erb` visits |
| **Perl** | Posts; **word frequency** over wall |
| **PHP greeter** | Posts; shows last non-PHP message |
| **PHP compose** `/php/compose` | **Form** writes arbitrary text to wall |
| **Node** | Reads last foreign message, posts **UPPERCASE riff** |
| **Shell** | Posts; reports wall **line/byte size** |
| **Go template** | Orchestrates via links/query (can't write files) |
| **Go binary** | Posts **SHA1** of wall bytes |
| **Rust binary** | Posts **byte length** meter |
| **C binary** | Posts a **stamp** |
| **mix/** | Chain: digest → reply → census → roles → longest → closer |
| **upload** | Filename → wall note |
| **api/wall** | GET JSON wall · POST new message |
| **api/echo** | JSON mirror; `?wall=1` also posts |

## Suggested walk-through

1. Open `/` — hub shows the live wall + visit tallies.  
2. Open `/php/compose` — post “hello from the form” as Ada.  
3. Open `/js/hello` — Node uppercases Ada’s message (based_on=php-form).  
4. Open `/pl/hello` — Perl re-scans the whole wall for word stats.  
5. Open `/bin/gohello/x` then `/bin/rusthello` then `/bin/chello` — checksum / meter / stamp.  
6. Refresh `/` and `/board` — same log, two UIs (Python hub + ERB).  
7. Walk `/mix/python` → `/mix/ruby` → … → `/mix/bash` — each does a different job on the shared log.  
8. Optional: `/upload` posts a filename note; `/api/wall` is the JSON view.

## Build binaries once

```powershell
.\demo\build.ps1
```

MSYS perl/bash are **auto-discovered** by easycgi (no PATH surgery required).
