// Rust binary — appends wall note with UTF-8 byte length of current log.
use std::env;
use std::fs::{self, OpenOptions};
use std::io::Write;

fn main() {
    let root = env::var("DOCUMENT_ROOT").unwrap_or_else(|_| ".".into());
    let data = format!("{root}/data");
    let _ = fs::create_dir_all(&data);
    let wall = format!("{data}/wall.jsonl");
    let pi = env::var("PATH_INFO").unwrap_or_default();
    let bytes = fs::read(&wall).map(|b| b.len()).unwrap_or(0);
    let ts = unix_ts();
    let text = format!("Rust counted {bytes} bytes on the wall");
    let line = format!(
        "{{\"ts\":\"unix:{ts}\",\"from\":\"rust-bin\",\"text\":\"{}\",\"path\":\"{}\",\"role\":\"meter\"}}\n",
        json_escape(&text),
        json_escape(&pi)
    );
    if let Ok(mut f) = OpenOptions::new().create(true).append(true).open(&wall) {
        let _ = f.write_all(line.as_bytes());
    }
    let rust_visits = bump_visit(&format!("{data}/visits.json"), "rust-bin");

    print!("Content-Type: text/html; charset=utf-8\r\n\r\n");
    print!(
        r#"<!DOCTYPE html>
<html lang="en"><head><meta charset="utf-8"><title>Rust</title>
<link rel="stylesheet" href="/assets/style.css"></head><body>
<p class="pill">rust binary · meter</p>
<h1>Rust measured the wall</h1>
<div class="card"><p>{text}</p>
<p class="muted">PATH_INFO=<code>{pi}</code> · rust-bin visits={rust_visits}</p>
<p class="muted">Posted to <code>data/wall.jsonl</code> for hub / ERB / Perl / Node.</p></div>
<p><a href="/bin/gohello/after-rust">Go checksum</a> ·
<a href="/board">ERB board</a> · <a href="/">hub</a></p>
</body></html>"#
    );
}

/// Bump one key in visits.json without dropping other languages (best-effort parse).
fn bump_visit(path: &str, key: &str) -> u64 {
    let mut map: std::collections::BTreeMap<String, u64> = std::collections::BTreeMap::new();
    if let Ok(raw) = fs::read_to_string(path) {
        // Minimal JSON object of string→number pairs
        for part in raw.split(',') {
            let part = part.trim().trim_start_matches('{').trim_end_matches('}');
            if let Some((k, v)) = part.split_once(':') {
                let k = k.trim().trim_matches('"');
                let v = v.trim().trim_matches(',').parse::<u64>().unwrap_or(0);
                if !k.is_empty() {
                    map.insert(k.to_string(), v);
                }
            }
        }
    }
    let n = map.get(key).copied().unwrap_or(0) + 1;
    map.insert(key.to_string(), n);
    let mut out = String::from("{\n");
    for (i, (k, v)) in map.iter().enumerate() {
        if i > 0 {
            out.push_str(",\n");
        }
        out.push_str(&format!("  \"{k}\": {v}"));
    }
    out.push_str("\n}\n");
    let _ = fs::write(path, out);
    n
}

fn unix_ts() -> u64 {
    use std::time::{SystemTime, UNIX_EPOCH};
    SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .map(|d| d.as_secs())
        .unwrap_or(0)
}

fn json_escape(s: &str) -> String {
    s.replace('\\', "\\\\").replace('"', "\\\"")
}
