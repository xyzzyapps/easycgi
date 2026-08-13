#!/usr/bin/env perl
# mix/perl — census of folder=mix posts vs everyone else.
use strict; use warnings;
use JSON::PP qw(encode_json decode_json);
use POSIX qw(strftime);
my $root = $ENV{DOCUMENT_ROOT} // '.';
my $data = "$root/data"; mkdir $data unless -d $data;
my $wall = "$data/wall.jsonl";
my ($mix_n, $other_n, %seen) = (0, 0);
if (-f $wall) {
  open my $r, "<", $wall;
  while (<$r>) {
    my $o = eval { decode_json($_) };
    next unless $o && $o->{from};
    $seen{$o->{from}}++;
    if (($o->{folder} // "") eq "mix" || $o->{from} =~ /^mix-/) { $mix_n++ }
    else { $other_n++ }
  }
  close $r;
}
my $text = "mix/perl census: mix=$mix_n other=$other_n authors=" . scalar(keys %seen);
my $msg = {
  ts => strftime("%Y-%m-%dT%H:%M:%SZ", gmtime), from => "mix-perl", text => $text,
  path => $ENV{PATH_INFO}//"", folder => "mix", role => "census",
};
open my $a, ">>", $wall; print {$a} encode_json($msg), "\n"; close $a;
print "Content-Type: text/html; charset=utf-8\r\n\r\n";
print "<!DOCTYPE html><html><head><meta charset=utf-8><link rel=stylesheet href=/assets/style.css></head><body>";
print "<p class=pill>mix · perl · census</p><h1>mix/perl</h1><div class=card><pre>$text</pre>";
print "<p>Counts how many wall lines came from the mix/ folder vs the rest of the demo.</p></div>";
print "<p><a href=/mix/php>php next</a> · <a href=/mix/card>mix hub</a> · <a href=/>home</a></p></body></html>";
