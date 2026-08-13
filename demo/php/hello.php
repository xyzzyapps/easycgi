<?php
header("Content-Type: text/html; charset=utf-8");
$root = getenv("DOCUMENT_ROOT") ?: getcwd();
$data = $root . DIRECTORY_SEPARATOR . "data";
if (!is_dir($data)) mkdir($data, 0777, true);
$wall = $data . DIRECTORY_SEPARATOR . "wall.jsonl";
$visitsF = $data . DIRECTORY_SEPARATOR . "visits.json";

$path = getenv("PATH_INFO") ?: "";
$msg = [
  "ts" => gmdate("Y-m-d\\TH:i:s\\Z"),
  "from" => "php",
  "text" => "PHP said hi" . ($path !== "" ? " via $path" : ""),
  "path" => $path,
  "role" => "greeter",
];
file_put_contents($wall, json_encode($msg, JSON_UNESCAPED_UNICODE) . "\n", FILE_APPEND);

$visits = [];
if (is_file($visitsF)) {
  $visits = json_decode(file_get_contents($visitsF), true) ?: [];
}
$visits["php"] = ($visits["php"] ?? 0) + 1;
file_put_contents($visitsF, json_encode($visits, JSON_PRETTY_PRINT));

// Last non-php message
$lastOther = null;
if (is_file($wall)) {
  $lines = file($wall, FILE_IGNORE_NEW_LINES | FILE_SKIP_EMPTY_LINES);
  foreach (array_reverse($lines) as $line) {
    $o = json_decode($line, true);
    if ($o && ($o["from"] ?? "") !== "php") {
      $lastOther = $o;
      break;
    }
  }
}
?>
<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <title>PHP greeter</title>
  <link rel="stylesheet" href="/assets/style.css">
</head>
<body>
  <p class="pill">php · greeter</p>
  <h1>PHP joined the wall</h1>
  <div class="card">
    <p>Posted: <strong><?= htmlspecialchars($msg["text"]) ?></strong></p>
    <p class="muted">php visits: <?= (int)$visits["php"] ?></p>
  </div>
  <div class="card">
    <h2 style="margin-top:0">Last non-PHP voice</h2>
    <?php if ($lastOther): ?>
      <p><span class="pill"><?= htmlspecialchars($lastOther["from"]) ?></span>
      <?= htmlspecialchars($lastOther["text"] ?? "") ?></p>
    <?php else: ?>
      <p class="muted">Nobody else yet — try <a href="/rb/hello">Ruby</a>.</p>
    <?php endif; ?>
  </div>
  <p>
    <a href="/php/compose">compose form</a> ·
    <a href="/board">ERB board</a> ·
    <a href="/">hub</a>
  </p>
</body>
</html>
