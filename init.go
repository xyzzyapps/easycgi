package main

import (
	"fmt"
	"os"
	"path/filepath"
)

func runInit(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	assets := filepath.Join(dir, "assets")
	if err := os.MkdirAll(assets, 0o755); err != nil {
		return err
	}

	files := map[string]string{
		"index.py": `#!/usr/bin/env python3
print("Content-Type: text/html; charset=utf-8")
print()
print("""<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <title>easycgi</title>
  <link rel="stylesheet" href="/assets/style.css">
</head>
<body>
  <h1>easycgi works</h1>
  <p>Edit <code>index.py</code> or add more scripts.</p>
  <ul>
    <li><a href="/hello">/hello</a> (hello.py)</li>
    <li><a href="/static.html">static file</a></li>
  </ul>
</body>
</html>""")
`,
		"hello.py": `#!/usr/bin/env python3
import os
print("Content-Type: text/plain")
print()
print("hello from CGI")
print("PATH_INFO =", os.environ.get("PATH_INFO", ""))
print("QUERY_STRING =", os.environ.get("QUERY_STRING", ""))
`,
		"static.html": `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <title>Static</title>
  <link rel="stylesheet" href="/assets/style.css">
</head>
<body>
  <h1>Static page</h1>
  <p>Served by the embedded file server.</p>
  <p><a href="/">Home</a></p>
</body>
</html>
`,
		"404.html": `<!DOCTYPE html>
<html lang="en">
<head><meta charset="utf-8"><title>404</title>
<link rel="stylesheet" href="/assets/style.css"></head>
<body>
  <h1>404</h1>
  <p>Nothing here. <a href="/">Home</a></p>
</body>
</html>
`,
		"assets/style.css": `body {
  font-family: system-ui, sans-serif;
  max-width: 40rem;
  margin: 2rem auto;
  padding: 0 1rem;
  line-height: 1.5;
}
code { background: #f0f2f5; padding: 0.1em 0.35em; border-radius: 4px; }
a { color: #3b4cca; }
`,
	}

	created := 0
	for name, body := range files {
		path := filepath.Join(dir, name)
		if _, err := os.Stat(path); err == nil {
			fmt.Fprintf(os.Stderr, "easycgi init: skip existing %s\n", path)
			continue
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "easycgi init: wrote %s\n", path)
		created++
	}

	abs, _ := filepath.Abs(dir)
	fmt.Fprintf(os.Stderr, `
easycgi init: ready in %s (%d new file(s))

  cd %s
  easycgi -debug .

Then open http://localhost:8080/
`, abs, created, abs)
	return nil
}
