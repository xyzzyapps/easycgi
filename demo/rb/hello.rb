#!/usr/bin/env ruby
# Greeter — appends to data/wall.jsonl and reports how many non-Ruby voices exist.
require "json"
require "time"
require "cgi"

root = ENV["DOCUMENT_ROOT"] && !ENV["DOCUMENT_ROOT"].empty? ? ENV["DOCUMENT_ROOT"] : Dir.pwd
data = File.join(root, "data")
Dir.mkdir(data) unless Dir.exist?(data)
wall = File.join(data, "wall.jsonl")
visits_f = File.join(data, "visits.json")

path = ENV["PATH_INFO"].to_s
msg = {
  "ts" => Time.now.utc.iso8601,
  "from" => "ruby",
  "text" => "Ruby waved#{path.empty? ? '' : " from #{path}"}",
  "path" => path,
  "query" => ENV["QUERY_STRING"].to_s,
  "role" => "greeter",
}
File.open(wall, "a") { |f| f.puts(JSON.generate(msg)) }

visits = {}
if File.exist?(visits_f)
  begin
    visits = JSON.parse(File.read(visits_f))
  rescue JSON::ParserError
    visits = {}
  end
end
visits["ruby"] = visits.fetch("ruby", 0) + 1
File.write(visits_f, JSON.pretty_generate(visits))

lines = File.exist?(wall) ? File.readlines(wall) : []
others = lines.reverse.filter_map do |line|
  begin
    o = JSON.parse(line)
    o if o["from"] && o["from"] != "ruby"
  rescue JSON::ParserError
    nil
  end
end.first(5)

print "Content-Type: text/html; charset=utf-8\r\n\r\n"
print <<~HTML
<!DOCTYPE html>
<html lang="en"><head><meta charset="utf-8"><title>Ruby</title>
<link rel="stylesheet" href="/assets/style.css"></head><body>
<p class="pill">ruby · greeter</p>
<h1>Ruby was here</h1>
<div class="card"><p>Posted:</p><pre>#{CGI.escapeHTML(msg['text'])}</pre>
<p class="muted">Wall lines: #{lines.size} · ruby visits: #{visits['ruby']}</p></div>
<div class="card"><h2 style="margin-top:0">Voices that are not Ruby</h2><ul>
#{others.map { |o| "<li><strong>#{CGI.escapeHTML(o['from'].to_s)}</strong>: #{CGI.escapeHTML(o['text'].to_s)}</li>" }.join}
#{others.empty? ? "<li class='muted'>Invite Python or Node next.</li>" : ""}
</ul></div>
<p><a href="/board">ERB full board</a> · <a href="/py/hello/from-ruby">ping Python</a> · <a href="/">hub</a></p>
</body></html>
HTML
