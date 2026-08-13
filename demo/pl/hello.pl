#!/usr/bin/env perl
# Analyst — appends a note and computes word stats over the whole wall.
use strict;
use warnings;
use JSON::PP qw(encode_json decode_json);
use POSIX qw(strftime);

my $root = $ENV{DOCUMENT_ROOT} // '.';
my $data = "$root/data";
mkdir $data unless -d $data;
my $wall = "$data/wall.jsonl";
my $visits_f = "$data/visits.json";

my $path = $ENV{PATH_INFO} // '';
my $msg = {
  ts   => strftime("%Y-%m-%dT%H:%M:%SZ", gmtime),
  from => "perl",
  text => "Perl analyzed the wall" . ($path ne '' ? " (path $path)" : ""),
  path => $path,
  role => "analyst",
};
open my $af, ">>", $wall or die $!;
print {$af} encode_json($msg), "\n";
close $af;

my %visits;
if (-f $visits_f) {
  local $/;
  open my $vf, "<", $visits_f;
  my $raw = <$vf> // "{}";
  close $vf;
  eval { %visits = %{ decode_json($raw) }; };
}
$visits{perl} = ($visits{perl} // 0) + 1;
open my $vw, ">", $visits_f;
print {$vw} JSON::PP->new->pretty->encode(\%visits);
close $vw;

# Word stats
my %words;
my $msgs = 0;
if (-f $wall) {
  open my $rf, "<", $wall;
  while (my $line = <$rf>) {
    chomp $line;
    next unless $line;
    my $o = eval { decode_json($line) };
    next unless $o && $o->{text};
    $msgs++;
    for my $w (split /\W+/, lc $o->{text}) {
      next if length($w) < 3;
      $words{$w}++;
    }
  }
  close $rf;
}
my @top = sort { $words{$b} <=> $words{$a} || $a cmp $b } keys %words;
@top = @top[0 .. ($#top > 9 ? 9 : $#top)];

print "Content-Type: text/html; charset=utf-8\r\n\r\n";
print <<"HTML";
<!DOCTYPE html>
<html lang="en"><head><meta charset="utf-8"><title>Perl analyst</title>
<link rel="stylesheet" href="/assets/style.css"></head><body>
<p class="pill">perl · analyst</p>
<h1>Wall word stats</h1>
<div class="card">
  <p>Messages scanned: <strong>$msgs</strong></p>
  <p>I also left a perl note on the wall for others to see.</p>
</div>
<div class="card">
  <h2 style="margin-top:0">Top words (length ≥ 3)</h2>
  <table><thead><tr><th>Word</th><th>Count</th></tr></thead><tbody>
HTML
for my $w (@top) {
  print "<tr><td><code>$w</code></td><td>$words{$w}</td></tr>\n";
}
print <<"HTML";
  </tbody></table>
</div>
<p><a href="/board">ERB board</a> · <a href="/api/wall">JSON</a> · <a href="/">hub</a></p>
</body></html>
HTML
