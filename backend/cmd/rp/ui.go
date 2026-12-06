package main

import (
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// app is the look the RP wears, chosen by its client id: wiki and crm pose as small business
// apps, anything else (dev-rp) is the token inspector. RP_NAME and RP_ACCENT override name and
// accent colour. The technical view stays reachable in every look.
type app struct {
	Kind, Name, Accent, Tagline string
}

var looks = map[string]app{
	"wiki":   {"wiki", "Company Wiki", "#0f766e", "Handbooks, runbooks and policies in one place."},
	"crm":    {"crm", "Sales CRM", "#c2410c", "Your pipeline, deals and accounts."},
	"dev-rp": {"inspector", "Token inspector", "#4f46e5", "Signs in and shows what the identity provider sent back."},
}

var hexColour = regexp.MustCompile(`^#(?:[0-9a-fA-F]{3}){1,2}$`)

func lookFor(id, name, accent string) (app, error) {
	a, ok := looks[id]
	if !ok {
		a = app{"inspector", id, "#4f46e5", looks["dev-rp"].Tagline}
	}
	if name != "" {
		a.Name = name
	}
	if accent != "" {
		if !hexColour.MatchString(accent) {
			return app{}, errors.New("RP_ACCENT must be a hex colour such as #0f766e")
		}
		a.Accent = accent
	}
	return a, nil
}

// user is who is signed in, read from the verified ID token's claims (userinfo as fallback).
type user struct {
	Name, Username, Email, Initials, Picture string
	Groups                                   []string
}

func userOf(s *signin) *user {
	if s == nil || s.Claims == nil {
		return nil
	}
	str := func(k string) string {
		if v, ok := s.Claims[k].(string); ok && v != "" {
			return v
		}
		v, _ := s.Info[k].(string)
		return v
	}
	u := &user{Name: str("name"), Username: str("preferred_username"), Email: str("email"), Picture: str("picture")}
	if u.Name == "" {
		u.Name = u.Username
	}
	gs, ok := s.Claims["groups"].([]any)
	if !ok {
		gs, _ = s.Info["groups"].([]any)
	}
	for _, g := range gs {
		if g, ok := g.(string); ok {
			u.Groups = append(u.Groups, g)
		}
	}
	for _, w := range strings.Fields(u.Name) {
		if len(u.Initials) < 2 {
			u.Initials += strings.ToUpper(string([]rune(w)[:1]))
		}
	}
	return u
}

// The wiki's pages and the CRM's deals: fixed sample content.

type wikiPage struct {
	Slug, Title, Updated string
	Body                 []string
}

var wikiPages = []wikiPage{
	{"welcome", "Welcome to ACME", "2 days ago", []string{
		"This wiki is where ACME writes things down: how we work, who to ask, and what to do when the pager goes off.",
		"Pages are readable by all staff. Members of wiki-editors may edit them; ask HR if you need access.",
	}},
	{"onboarding", "Your first week", "1 week ago", []string{
		"Day one: collect your laptop from the front desk, sign in with your company account and set up a passkey under My profile.",
		"Day two: meet your buddy, read the engineering handbook or the sales playbook, and join the team channels.",
		"By Friday: ship something small. A typo fix counts.",
	}},
	{"handbook", "Engineering handbook", "3 weeks ago", []string{
		"Every change is reviewed by one other engineer. Small changes, often.",
		"Main is always deployable. If it is not, fixing it is everyone's first priority.",
		"Write the runbook entry before you hand a service to on-call.",
	}},
	{"oncall", "On-call runbook", "yesterday", []string{
		"The on-call rotation is the group oncall. Acknowledge a page within 15 minutes.",
		"Start with the dashboard, then the last deploy. Roll back first, investigate second.",
		"Write a short incident note within two working days; blameless, factual, with follow-ups.",
	}},
	{"expenses", "Travel and expenses", "2 months ago", []string{
		"Book travel through the travel desk. Economy for flights under six hours.",
		"Submit receipts within 30 days. Finance reimburses with the next payroll run.",
	}},
	{"holidays", "Holidays 2027", "1 month ago", []string{
		"The office is closed on public holidays and between 24 and 31 December.",
		"Annual leave: 28 days. Book it in the HR system at least two weeks ahead for anything over three days.",
	}},
}

type deal struct {
	Company, Deal, Stage, Owner, Close string
	Value                              int // euros
}

var deals = []deal{
	{"Northwind Traders", "Warehouse rollout, 40 seats", "Negotiation", "Carol Diaz", "2027-01-15", 48000},
	{"Contoso Ltd", "Platform renewal", "Proposal", "Dave Brenner", "2027-01-31", 36500},
	{"Fabrikam", "Pilot, analytics add-on", "Qualified", "Erin Walsh", "2027-02-28", 12000},
	{"Tailspin Toys", "Retail POS integration", "Lead", "Niaj Rahman", "2027-03-31", 22000},
	{"Wide World Importers", "Customs module", "Proposal", "Olivia Grant", "2027-02-14", 54000},
	{"Litware Inc", "Support upgrade to premium", "Won", "Carol Diaz", "2026-11-28", 18000},
	{"Adventure Works", "Field team licences", "Negotiation", "Dave Brenner", "2027-01-10", 27500},
	{"Coho Winery", "Starter plan", "Lost", "Erin Walsh", "2026-11-20", 6000},
}

func euros(n int) string {
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return "€" + s
}

type crmSummary struct{ Open, Won string }

var crmTotals = func() crmSummary {
	var open, won int
	for _, d := range deals {
		switch d.Stage {
		case "Won":
			won += d.Value
		case "Lost":
		default:
			open += d.Value
		}
	}
	return crmSummary{euros(open), euros(won)}
}()

// view is what the page template gets.
type view struct {
	App      app
	S        *signin
	User     *user
	Client   string
	Page     wikiPage
	Pages    []wikiPage
	Deals    []deal
	Totals   crmSummary
	Received bool // open the technical panel
}

func (r *rp) home(w http.ResponseWriter, req *http.Request) {
	_, s := r.current(req)
	v := view{App: r.app, S: s, User: userOf(s), Client: clientID, Pages: wikiPages, Deals: deals, Totals: crmTotals}
	v.Page = wikiPages[0]
	if i := slices.IndexFunc(wikiPages, func(p wikiPage) bool { return p.Slug == req.URL.Query().Get("p") }); i >= 0 {
		v.Page = wikiPages[i]
	}
	v.Received = r.app.Kind == "inspector" || req.URL.Query().Has("received")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if err := page.Execute(w, v); err != nil {
		r.log.Error("rendering the page", "error", err)
	}
}

func (r *rp) css(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = fmt.Fprintf(w, ":root{--accent:%s}\n%s", r.app.Accent, stylesheet)
}

func (r *rp) icon(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = fmt.Fprintf(w, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><rect width="24" height="24" rx="6" fill="%s"/>%s</svg>`,
		r.app.Accent, glyphs[r.app.Kind])
}

// secure adds the security headers to every response: a strict CSP (no script at all, styles
// from /app.css only, images from here and the issuer's avatars).
func (r *rp) secure(h http.Handler) http.Handler {
	origin := r.issuer
	if u, err := url.Parse(r.issuer); err == nil {
		origin = u.Scheme + "://" + u.Host
	}
	csp := "default-src 'none'; style-src 'self'; img-src 'self' " + origin + "; form-action 'self'; base-uri 'none'; frame-ancestors 'none'"
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Security-Policy", csp)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		h.ServeHTTP(w, req)
	})
}

// glyphs are the white marks drawn on the accent square (24×24 view box).
var glyphs = map[string]string{
	"wiki":      `<path d="M6 6.5h5a2 2 0 0 1 1 .3 2 2 0 0 1 1-.3h5v11h-5a2 2 0 0 0-1 .3 2 2 0 0 0-1-.3H6z" fill="none" stroke="#fff" stroke-width="1.6" stroke-linejoin="round"/><path d="M12 7v11" stroke="#fff" stroke-width="1.6"/>`,
	"crm":       `<path d="M6 17.5h12M8 15v-4M12 15V7M16 15v-6" stroke="#fff" stroke-width="2" stroke-linecap="round"/>`,
	"inspector": `<path d="M9 7l-4 5 4 5M15 7l4 5-4 5" fill="none" stroke="#fff" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"/>`,
}

var page = template.Must(template.New("page").Funcs(template.FuncMap{
	"glyph": func(kind string) template.HTML { return template.HTML(glyphs[kind]) },
	"euros": euros,
	"stage": func(s string) string { return "stage-" + strings.ToLower(s) },
	"editor": func(u *user) bool {
		return u != nil && slices.Contains(u.Groups, "wiki-editors")
	},
}).Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>{{.App.Name}}</title><link rel="stylesheet" href="/app.css"><link rel="icon" href="/icon.svg" type="image/svg+xml"></head>
<body>
<header class="bar"><div class="wrap bar-in">
<a class="brand" href="/"><svg viewBox="0 0 24 24" width="32" height="32" aria-hidden="true"><rect width="24" height="24" rx="6" class="accent-fill"/>{{glyph .App.Kind}}</svg><span>{{.App.Name}}</span></a>
<div class="who">{{with .User}}
<span class="avatar" aria-hidden="true">{{if .Picture}}<img src="{{.Picture}}" alt="">{{else}}{{.Initials}}{{end}}</span>
<span class="who-text"><span class="muted small">Signed in as</span> <strong>{{.Name}}</strong></span>
<a class="btn ghost" href="/logout">Sign out</a>
{{else}}<a class="btn" href="/login">Sign in</a>{{end}}</div>
</div></header>
<main class="wrap">
{{with .S}}{{if .Error}}<div class="alert" role="alert"><strong>Something went wrong.</strong> {{.Error}}</div>{{end}}{{end}}
{{if eq .App.Kind "wiki"}}{{template "wiki" .}}{{else if eq .App.Kind "crm"}}{{template "crm" .}}{{else}}{{template "inspector" .}}{{end}}
{{template "received" .}}
</main>
<footer class="wrap muted small">{{.App.Name}} is a demo relying party: client <code>{{.Client}}</code>, signed in through OpenID Connect.</footer>
</body></html>

{{define "landing"}}<section class="hero">
<svg viewBox="0 0 24 24" width="64" height="64" aria-hidden="true"><rect width="24" height="24" rx="6" class="accent-fill"/>{{glyph .App.Kind}}</svg>
<h1>{{.App.Name}}</h1><p class="lead">{{.App.Tagline}}</p>
<p><a class="btn big" href="/login">Sign in with your company account</a></p>
</section>{{end}}

{{define "wiki"}}{{if not .User}}{{template "landing" .}}{{else}}
<div class="cols">
<nav class="side card"><h2 class="small muted">Pages</h2><ul>
{{$cur := .Page.Slug}}{{range .Pages}}<li><a href="/?p={{.Slug}}"{{if eq .Slug $cur}} class="current" aria-current="page"{{end}}>{{.Title}}</a></li>{{end}}
</ul></nav>
<article class="card doc">
<div class="doc-head"><h1>{{.Page.Title}}</h1>{{if editor .User}}<span class="btn ghost disabled" title="Demo: editing is not wired up">Edit page</span>{{end}}</div>
<p class="muted small">Updated {{.Page.Updated}}</p>
{{range .Page.Body}}<p>{{.}}</p>{{end}}
</article>
<aside class="card"><h2 class="small muted">Your access</h2>
<p><strong>{{.User.Name}}</strong><br><span class="muted small">{{.User.Email}}</span></p>
<p class="small muted">Roles (from the groups claim)</p>
<p>{{range .User.Groups}}<span class="chip">{{.}}</span> {{else}}<span class="chip">reader</span>{{end}}</p>
<p class="small">{{if editor .User}}You may edit pages.{{else}}You may read pages. Editing needs wiki-editors.{{end}}</p>
</aside>
</div>{{end}}{{end}}

{{define "crm"}}{{if not .User}}{{template "landing" .}}{{else}}
<div class="crm-head"><div><h1>Pipeline</h1><p class="muted">Welcome back, {{.User.Name}}.{{with .User.Groups}} Teams: {{range .}}<span class="chip">{{.}}</span> {{end}}{{end}}</p></div>
<div class="tiles"><div class="tile"><span class="muted small">Open pipeline</span><strong>{{.Totals.Open}}</strong></div>
<div class="tile"><span class="muted small">Won this quarter</span><strong>{{.Totals.Won}}</strong></div></div></div>
<div class="card table-card"><table>
<thead><tr><th>Account</th><th>Deal</th><th>Stage</th><th class="num">Value</th><th>Owner</th><th>Close</th></tr></thead>
<tbody>{{range .Deals}}<tr><td><strong>{{.Company}}</strong></td><td>{{.Deal}}</td><td><span class="stage {{stage .Stage}}">{{.Stage}}</span></td><td class="num">{{euros .Value}}</td><td>{{.Owner}}</td><td class="muted">{{.Close}}</td></tr>{{end}}</tbody>
</table></div>{{end}}{{end}}

{{define "inspector"}}<section class="intro"><h1>{{.App.Name}}</h1><p class="lead">{{.App.Tagline}}</p>
{{if not .User}}<p><a class="btn big" href="/login">Sign in</a></p>{{end}}</section>
{{with .User}}<div class="tiles"><div class="tile"><span class="muted small">Name</span><strong>{{.Name}}</strong></div>
<div class="tile"><span class="muted small">Username</span><strong>{{.Username}}</strong></div>
<div class="tile"><span class="muted small">Email</span><strong>{{.Email}}</strong></div></div>{{end}}{{end}}

{{define "received"}}<details class="card received"{{if .Received}} open{{end}}>
<summary>What the app received</summary>
<div class="received-body">
<p class="small muted">Sign in again with other parameters:</p>
<p class="links"><a class="btn ghost" href="/login?prompt=login">prompt=login</a> <a class="btn ghost" href="/login?acr=mfa">acr_values=mfa</a> <a class="btn ghost" href="/login?offline=1">offline_access</a></p>
{{with .S}}{{if .IDClaims}}
<div class="actions"><form method="post" action="/refresh"><button class="btn ghost">Refresh tokens</button></form>
<form method="post" action="/revoke"><button class="btn ghost">Revoke refresh token</button></form>
<a class="btn ghost" href="/logout">Sign out (RP-initiated)</a></div>
<h3>ID token claims</h3><pre>{{.IDClaims}}</pre>
<h3>Access token claims</h3><pre>{{or .AccessClaims "(not a JWT)"}}</pre>
<h3>UserInfo</h3><pre>{{.UserInfo}}</pre>
<h3>Refresh token</h3><pre>{{if .RefreshToken}}present{{else}}none (sign in with offline_access){{end}}</pre>
{{else}}<p class="muted">Nothing yet: not signed in.</p>{{end}}{{else}}<p class="muted">Nothing yet: not signed in.</p>{{end}}
</div></details>{{end}}`))

const stylesheet = `*{box-sizing:border-box}
body{margin:0;font:15px/1.5 system-ui,-apple-system,"Segoe UI",Roboto,sans-serif;color:#1f2937;background:#f5f6f8}
a{color:var(--accent)}
.wrap{max-width:72rem;margin:0 auto;padding:0 1.25rem}
.bar{background:#fff;border-bottom:1px solid #e5e7eb;border-top:4px solid var(--accent)}
.bar-in{display:flex;align-items:center;justify-content:space-between;min-height:4rem;gap:1rem}
.brand{display:flex;align-items:center;gap:.6rem;font-weight:650;font-size:1.15rem;color:#111827;text-decoration:none}
.accent-fill{fill:var(--accent)}
.who{display:flex;align-items:center;gap:.75rem}
.who-text{display:flex;flex-direction:column;line-height:1.2}
.avatar{width:2.25rem;height:2.25rem;border-radius:50%;background:var(--accent);color:#fff;display:inline-flex;align-items:center;justify-content:center;font-weight:600;font-size:.85rem;overflow:hidden}
.avatar img{width:100%;height:100%;object-fit:cover}
main{padding:1.75rem 1.25rem}
footer{padding:1rem 1.25rem 2.5rem}
.muted{color:#6b7280}.small{font-size:.82rem}
.btn{display:inline-block;background:var(--accent);color:#fff;border:1px solid var(--accent);border-radius:.5rem;padding:.45rem .9rem;font:inherit;font-weight:600;text-decoration:none;cursor:pointer}
.btn:hover{filter:brightness(1.08)}
.btn.ghost{background:#fff;color:var(--accent)}
.btn.big{padding:.75rem 1.5rem;font-size:1.05rem}
.btn.disabled{opacity:.55;cursor:not-allowed}
.card{background:#fff;border:1px solid #e5e7eb;border-radius:.75rem;padding:1.25rem}
.hero{text-align:center;padding:4rem 1rem 3rem}
.hero h1{margin:.75rem 0 .25rem;font-size:2rem}
.lead{font-size:1.1rem;color:#4b5563}
.intro h1{margin:0 0 .25rem}
.alert{background:#fef2f2;border:1px solid #fecaca;color:#991b1b;border-radius:.5rem;padding:.75rem 1rem;margin-bottom:1rem}
.cols{display:grid;grid-template-columns:14rem 1fr 15rem;gap:1.25rem;align-items:start}
@media (max-width:60rem){.cols{grid-template-columns:1fr}}
.side ul{list-style:none;margin:0;padding:0}
.side h2,aside h2{margin:0 0 .5rem;text-transform:uppercase;letter-spacing:.04em}
.side a{display:block;padding:.35rem .5rem;border-radius:.375rem;color:#374151;text-decoration:none}
.side a:hover{background:#f3f4f6}
.side a.current{background:var(--accent);color:#fff}
.doc{padding:1.5rem 2rem}
.doc-head{display:flex;justify-content:space-between;align-items:center;gap:1rem}
.doc h1{margin:0}
.chip{display:inline-block;border:1px solid var(--accent);color:var(--accent);border-radius:999px;padding:.05rem .6rem;font-size:.8rem;margin:.1rem 0}
.crm-head{display:flex;justify-content:space-between;align-items:flex-end;gap:1rem;flex-wrap:wrap;margin-bottom:1rem}
.crm-head h1{margin:0}
.tiles{display:flex;gap:1rem;flex-wrap:wrap;margin-bottom:1rem}
.tile{background:#fff;border:1px solid #e5e7eb;border-left:4px solid var(--accent);border-radius:.5rem;padding:.6rem 1rem;display:flex;flex-direction:column;min-width:11rem}
.tile strong{font-size:1.25rem}
.table-card{padding:0;overflow:auto}
table{width:100%;border-collapse:collapse}
th,td{text-align:left;padding:.65rem 1rem;border-bottom:1px solid #f0f1f3;white-space:nowrap}
th{font-size:.78rem;text-transform:uppercase;letter-spacing:.04em;color:#6b7280;background:#fafafa}
.num{text-align:right;font-variant-numeric:tabular-nums}
.stage{border-radius:999px;padding:.1rem .6rem;font-size:.8rem;font-weight:600;background:#eef2ff;color:#3730a3}
.stage-won{background:#dcfce7;color:#166534}.stage-lost{background:#f3f4f6;color:#6b7280}
.stage-negotiation{background:#ffedd5;color:#9a3412}.stage-proposal{background:#fef9c3;color:#854d0e}
.received{margin-top:1.75rem}
.received summary{cursor:pointer;font-weight:650}
.received h3{margin:1.25rem 0 .4rem;font-size:.95rem}
.links .btn,.actions .btn{margin:.15rem .25rem .15rem 0}
.actions{display:flex;flex-wrap:wrap;gap:.25rem;margin-top:.75rem}
.actions form{display:inline}
pre{background:#0f172a;color:#e2e8f0;border-radius:.5rem;padding:.75rem 1rem;overflow:auto;white-space:pre-wrap;word-break:break-all;font-size:.82rem}
code{font-size:.85em}
`
