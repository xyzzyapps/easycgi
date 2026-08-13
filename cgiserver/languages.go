package cgiserver

import "strings"

// execMode controls how a language's output is handled.
type execMode int

const (
	// modeCGI: process speaks CGI (headers + body on stdout).
	modeCGI execMode = iota
	// modeRender: stdout is a document body; we inject Content-Type if needed.
	modeRender
)

// Special interpreter tokens (not looked up on PATH).
const (
	builtinGoHTMLTemplate = "builtin:html/template"
)

// langSpec maps file extensions to interpreter candidates.
type langSpec struct {
	Exts  []string
	Bins  []string // empty/nil → execute the file itself
	Mode  execMode
	Label string
}

// languages is the trimmed built-in catalog (common tools only).
// Rare engines can still be added later; missing bins are skipped at startup.
var languages = []langSpec{
	// ── CGI / scripting ───────────────────────────────────────────────
	{
		Label: "Python",
		Exts:  []string{".py", ".pyw", ".pycgi"},
		Bins:  []string{"python3", "python"},
		Mode:  modeCGI,
	},
	{
		Label: "PHP",
		Exts:  []string{".php", ".phtml", ".php3", ".php4", ".php5", ".php7", ".php8"},
		Bins:  []string{"php-cgi", "php"},
		Mode:  modeCGI,
	},
	{
		Label: "Perl",
		Exts:  []string{".pl", ".pm"},
		Bins:  []string{"perl"},
		Mode:  modeCGI,
	},
	{
		Label: "Ruby",
		Exts:  []string{".rb"},
		Bins:  []string{"ruby"},
		Mode:  modeCGI,
	},
	{
		Label: "Node.js",
		Exts:  []string{".js", ".mjs", ".cjs"},
		Bins:  []string{"node"},
		Mode:  modeCGI,
	},
	{
		Label: "TypeScript",
		Exts:  []string{".ts", ".mts", ".cts"},
		Bins:  []string{"ts-node", "tsx"},
		Mode:  modeCGI,
	},
	{
		// Shell scripts: always via bash/sh (works even without +x when interpreter runs the file).
		Label: "Shell",
		Exts:  []string{".sh", ".bash", ".ksh", ".zsh", ".command"},
		Bins:  []string{"bash", "sh"},
		Mode:  modeCGI,
	},
	{
		// .cgi and bare binaries / shebang scripts (Go, C, Rust, …).
		// Indexed as route stem without extension; PATH_INFO works like scripts.
		Label: "executable",
		Exts:  []string{".cgi", ""},
		Bins:  nil,
		Mode:  modeCGI,
	},
	{
		Label: "Lua",
		Exts:  []string{".lua"},
		Bins:  []string{"lua", "luajit"},
		Mode:  modeCGI,
	},

	// ── Embedded / template (PHP-like pages) ───────────────────────────
	{
		Label: "EJS",
		Exts:  []string{".ejs"},
		Bins:  []string{"ejs-cli", "ejsc", "ejs"},
		Mode:  modeRender,
	},
	{
		Label: "ERB",
		Exts:  []string{".erb", ".rhtml"},
		Bins:  []string{"erb-cli", "erb"},
		Mode:  modeRender,
	},
	{
		Label: "Mako",
		Exts:  []string{".mako"},
		Bins:  []string{"mako-cli", "mako-render"},
		Mode:  modeRender,
	},
	{
		Label: "ePerl",
		Exts:  []string{".ep", ".epl", ".eperl", ".ephtml"},
		Bins:  []string{"eperl"},
		Mode:  modeRender,
	},
	{
		Label: "Jinja2",
		Exts:  []string{".j2", ".jinja", ".jinja2"},
		Bins:  []string{"minijinja-cli", "jinja2", "jinja2-cli", "j2", "jinja-cli"},
		Mode:  modeRender,
	},
	{
		// Mustache CLI: mustache data.json template.mustache
		Label: "Mustache",
		Exts:  []string{".mustache", ".ms"},
		Bins:  []string{"mustache", "mustache-cli"},
		Mode:  modeRender,
	},
	{
		// Twig (PHP ecosystem CLI or standalone twig)
		Label: "Twig",
		Exts:  []string{".twig", ".html.twig", ".xml.twig", ".js.twig", ".css.twig"},
		Bins:  []string{"twig", "twig-cli", "twiggy"},
		Mode:  modeRender,
	},
	{
		// Laravel Blade — needs a blade CLI on PATH when present
		Label: "Blade",
		Exts:  []string{".blade.php", ".blade"},
		Bins:  []string{"blade", "blade-cli", "bladeone"},
		Mode:  modeRender,
	},
	{
		// Built into easycgi (no external binary). Go html/template.
		Label: "Go html/template",
		Exts:  []string{".tmpl", ".gohtml", ".gotmpl"},
		Bins:  []string{builtinGoHTMLTemplate},
		Mode:  modeRender,
	},
	{
		Label: "Handlebars",
		Exts:  []string{".hbs", ".handlebars"},
		Bins:  []string{"handlebars", "hbs"},
		Mode:  modeRender,
	},
	{
		Label: "Nunjucks",
		Exts:  []string{".njk", ".nunjucks"},
		Bins:  []string{"nunjucks", "nunjucks-cli"},
		Mode:  modeRender,
	},
	{
		Label: "Pug",
		Exts:  []string{".pug", ".jade"},
		Bins:  []string{"pug"},
		Mode:  modeRender,
	},
	{
		Label: "Haml",
		Exts:  []string{".haml"},
		Bins:  []string{"haml"},
		Mode:  modeRender,
	},
	{
		Label: "Slim",
		Exts:  []string{".slim"},
		Bins:  []string{"slimrb", "slim"},
		Mode:  modeRender,
	},
	{
		Label: "Liquid",
		Exts:  []string{".liquid"},
		Bins:  []string{"liquid", "liquid-cli"},
		Mode:  modeRender,
	},
	{
		Label: "Template Toolkit",
		Exts:  []string{".tt", ".tt2"},
		Bins:  []string{"tpage"},
		Mode:  modeRender,
	},
}

// defaultInterpreters / modeByExt built at init.
var (
	defaultInterpreters map[string][]string
	modeByExt           map[string]execMode
	labelByExt          map[string]string
)

func init() {
	defaultInterpreters = make(map[string][]string)
	modeByExt = make(map[string]execMode)
	labelByExt = make(map[string]string)
	for _, lang := range languages {
		bins := lang.Bins
		if bins == nil {
			bins = []string{}
		}
		for _, ext := range lang.Exts {
			if _, exists := defaultInterpreters[ext]; exists {
				continue
			}
			defaultInterpreters[ext] = bins
			modeByExt[ext] = lang.Mode
			labelByExt[ext] = lang.Label
		}
	}
}

func execModeFor(ext string) execMode {
	if m, ok := modeByExt[ext]; ok {
		return m
	}
	return modeCGI
}

func isBuiltinInterpreter(bin string) bool {
	return strings.HasPrefix(bin, "builtin:")
}
