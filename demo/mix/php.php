<?php
// mix/php — role spotlight: list unique roles seen on the wall.
header("Content-Type: text/html; charset=utf-8");
$root = getenv("DOCUMENT_ROOT") ?: getcwd();
$data = $root . "/data";
if (!is_dir($data)) mkdir($data, 0777, true);
$wall = "$data/wall.jsonl";
$roles = [];
if (is_file($wall)) foreach (file($wall, FILE_IGNORE_NEW_LINES) as $line) {
  $o = json_decode($line, true);
  if (!$o) continue;
  $r = $o["role"] ?? "unknown";
  $roles[$r] = ($roles[$r] ?? 0) + 1;
}
$summary = [];
foreach ($roles as $r => $n) $summary[] = "$r=$n";
$text = "mix/php roles: " . (count($summary) ? implode(", ", $summary) : "none yet");
$msg = ["ts"=>gmdate("c"),"from"=>"mix-php","text"=>$text,"path"=>getenv("PATH_INFO")?:"" ,"folder"=>"mix","role"=>"roles"];
file_put_contents($wall, json_encode($msg)."\n", FILE_APPEND);
?>
<!DOCTYPE html><html><head><meta charset=utf-8>
<link rel=stylesheet href=/assets/style.css></head><body>
<p class=pill>mix · php · roles</p><h1>mix/php</h1>
<div class=card><pre><?= htmlspecialchars($text) ?></pre>
<p>Aggregates <code>role</code> fields left by greeters, binaries, and APIs.</p></div>
<p><a href="/mix/node">node next</a> · <a href="/mix/card">mix hub</a> · <a href="/">home</a></p>
</body></html>
