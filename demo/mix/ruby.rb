#!/usr/bin/env ruby
# mix/ruby — reply chain: quote the latest non-ruby message.
require "json"
require "cgi"
root = ENV["DOCUMENT_ROOT"].to_s
root = Dir.pwd if root.empty?
data = File.join(root, "data")
Dir.mkdir(data) unless Dir.exist?(data)
wall = File.join(data, "wall.jsonl")
lines = File.exist?(wall) ? File.readlines(wall) : []
quote = nil
lines.reverse.each do |l|
  begin
    o = JSON.parse(l)
    if o["from"] && o["from"] != "mix-ruby" && o["from"] != "ruby"
      quote = o
      break
    end
  rescue JSON::ParserError
  end
end
text = if quote
  "mix/ruby replied to #{quote['from']}: «#{quote['text'].to_s[0, 60]}»"
else
  "mix/ruby found silence — starting the chain"
end
msg = { "ts" => Time.now.utc.iso8601, "from" => "mix-ruby", "text" => text, "path" => ENV["PATH_INFO"].to_s, "folder" => "mix", "role" => "reply" }
File.open(wall, "a") { |f| f.puts JSON.generate(msg) }
print "Content-Type: text/html; charset=utf-8\r\n\r\n"
print "<!DOCTYPE html><html><head><meta charset=utf-8><link rel=stylesheet href=/assets/style.css></head><body>"
print "<p class=pill>mix · ruby · reply</p><h1>mix/ruby</h1><div class=card><pre>#{CGI.escapeHTML(text)}</pre></div>"
print "<p><a href=/mix/perl>perl next</a> · <a href=/mix/card>mix hub</a> · <a href=/>home</a></p></body></html>"
