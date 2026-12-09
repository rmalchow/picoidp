"""Wireframes for the sign-in redesign: few words, the situation shows what is asked.
Writes docs/proposals/sign-in-redesign/pages.html with one inline SVG per page."""
import html
import pathlib
import sys

OUT = pathlib.Path(sys.argv[1])
W, H = 300, 360
ACC = "#2f5fd0"


def esc(s):
    return html.escape(s, quote=True)


class Card:
    def __init__(self, title):
        self.title, self.parts, self.y = title, [], 0

    def add(self, s):
        self.parts.append(s)

    def band(self, app="Harbor"):
        self.add(f'<rect x="20" y="16" width="260" height="34" rx="6" fill="none" stroke="currentColor" stroke-opacity=".25"/>'
                 f'<rect x="30" y="23" width="20" height="20" rx="4" fill="{ACC}" fill-opacity=".8"/>'
                 f'<text x="58" y="38" font-size="13" fill="currentColor">{esc(app)}</text>')

    def account(self, y, name="Alice Smith", user="alice", x_btn=True, arrow=True):
        s = (f'<rect x="20" y="{y}" width="260" height="46" rx="8" fill="none" stroke="currentColor" stroke-opacity=".5"/>'
             f'<circle cx="43" cy="{y+23}" r="13" fill="{ACC}" fill-opacity=".25"/>'
             f'<text x="43" y="{y+27}" font-size="11" text-anchor="middle" fill="currentColor">{name[0]}</text>'
             f'<text x="64" y="{y+20}" font-size="13" fill="currentColor">{esc(name)}</text>'
             f'<text x="64" y="{y+35}" font-size="11" fill="currentColor" fill-opacity=".6">{esc(user)}</text>')
        if arrow:
            s += f'<text x="240" y="{y+28}" font-size="16" fill="currentColor" fill-opacity=".6">›</text>'
        if x_btn:
            s += (f'<circle cx="266" cy="{y}" r="9" fill="var(--bg, #fff)" stroke="currentColor" stroke-opacity=".5"/>'
                  f'<text x="266" y="{y+4}" font-size="11" text-anchor="middle" fill="currentColor">×</text>')
        self.add(s)

    def chip(self, y, text="alice"):
        self.add(f'<rect x="20" y="{y}" width="{40+7*len(text)}" height="26" rx="13" fill="none" stroke="currentColor" stroke-opacity=".4"/>'
                 f'<text x="32" y="{y+17}" font-size="12" fill="currentColor">‹</text>'
                 f'<text x="46" y="{y+17}" font-size="12" fill="currentColor">{esc(text)}</text>')

    def field(self, y, ph, w=260, x=20):
        self.add(f'<rect x="{x}" y="{y}" width="{w}" height="34" rx="6" fill="none" stroke="currentColor" stroke-opacity=".5"/>'
                 f'<text x="{x+10}" y="{y+22}" font-size="12" fill="currentColor" fill-opacity=".45">{esc(ph)}</text>')

    def boxes(self, y, n=6, filled=""):
        bw, gap = 32, 9
        x0 = 20 + (260 - (n * bw + (n - 1) * gap)) / 2
        for i in range(n):
            x = x0 + i * (bw + gap)
            self.add(f'<rect x="{x}" y="{y}" width="{bw}" height="40" rx="6" fill="none" stroke="currentColor" stroke-opacity=".5"/>')
            if i < len(filled):
                self.add(f'<text x="{x+bw/2}" y="{y+26}" font-size="16" text-anchor="middle" fill="currentColor">{filled[i]}</text>')

    def button(self, y, text, primary=True, x=20, w=260):
        fill = f'fill="{ACC}"' if primary else 'fill="none" stroke="currentColor" stroke-opacity=".5"'
        col = "#fff" if primary else "currentColor"
        self.add(f'<rect x="{x}" y="{y}" width="{w}" height="36" rx="8" {fill}/>'
                 f'<text x="{x+w/2}" y="{y+23}" font-size="13" text-anchor="middle" fill="{col}">{esc(text)}</text>')

    def icon_text(self, x, y, icon, text, size=12, op=1):
        self.add(f'<text x="{x}" y="{y}" font-size="{size+4}" fill="currentColor">{icon}</text>'
                 f'<text x="{x+24}" y="{y-1}" font-size="{size}" fill="currentColor" fill-opacity="{op}">{esc(text)}</text>')

    def text(self, x, y, t, size=12, op=1, anchor="start", weight="normal"):
        self.add(f'<text x="{x}" y="{y}" font-size="{size}" text-anchor="{anchor}" font-weight="{weight}" fill="currentColor" fill-opacity="{op}">{esc(t)}</text>')

    def check(self, y, label, on=False):
        mark = f'<text x="25" y="{y+12}" font-size="12" fill="currentColor">✓</text>' if on else ""
        self.add(f'<rect x="20" y="{y}" width="16" height="16" rx="3" fill="none" stroke="currentColor" stroke-opacity=".6"/>{mark}'
                 f'<text x="44" y="{y+13}" font-size="12" fill="currentColor">{esc(label)}</text>')

    def tile(self, x, y, icon, label, w=125):
        self.add(f'<rect x="{x}" y="{y}" width="{w}" height="86" rx="8" fill="none" stroke="currentColor" stroke-opacity=".5"/>'
                 f'<text x="{x+w/2}" y="{y+42}" font-size="28" text-anchor="middle" fill="currentColor">{icon}</text>'
                 f'<text x="{x+w/2}" y="{y+70}" font-size="12" text-anchor="middle" fill="currentColor">{esc(label)}</text>')

    def svg(self):
        return (f'<svg viewBox="0 0 {W} {H}" width="{W}" role="img" aria-label="{esc(self.title)}" '
                f'font-family="system-ui, sans-serif">'
                f'<rect x="1" y="1" width="{W-2}" height="{H-2}" rx="12" fill="none" stroke="currentColor" stroke-opacity=".3"/>'
                + "".join(self.parts) + "</svg>")


PAGES = []


def page(title, card, notes):
    PAGES.append((title, card.svg(), notes))


c = Card("Sign-in, remembered entry")
c.band()
c.account(80)
c.text(150, 152, "or", 11, .5, "middle")
c.field(166, "Username or email")
c.button(212, "→")
c.button(258, "🔑", primary=False)
c.check(310, "Remember me")
page("Sign-in (alice remembered)", c, [
    "The remembered account is a card: avatar, name, username. Clicking it continues. No sentence says \"you were here before\".",
    "The <strong>×</strong> on the card's corner forgets it. Accessible name: \"Forget alice on this browser\".",
    "Below it the name field, and the passkey as an icon button.",
    "\"Remember me\" is the only label longer than a word, and it sits next to its checkbox."])

c = Card("Sign-in, nobody remembered")
c.band()
c.field(80, "Username or email")
c.button(126, "→")
c.button(172, "🔑", primary=False)
c.check(226, "Remember me")
c.text(150, 330, "Create account", 11, .7, "middle")
page("Sign-in (fresh browser)", c, ["The same page without the card: nothing to explain."])

c = Card("Password")
c.band()
c.chip(76)
c.field(118, "Password")
c.button(164, "→")
c.text(150, 226, "Forgot?", 11, .7, "middle")
c.check(310, "Remember me")
page("Password", c, [
    "The chip ‹ alice says who is signing in. Tapping it goes back (\"Not you?\" without the words).",
    "One field, one button."])

c = Card("Second factor, TOTP")
c.band()
c.chip(76)
c.icon_text(20, 140, "📱", "")
c.text(52, 139, "Code from your app", 13, 1, "start", "600")
c.boxes(160)
c.button(220, "→")
c.add(f'<text x="150" y="290" font-size="18" text-anchor="middle" fill="currentColor" fill-opacity=".7">🔑   ⋯</text>')
page("Second factor (one, the user's pick)", c, [
    "The phone icon, \"Code from your app\", six boxes.",
    "Below it, icons for the user's other held factors (🔑 passkey, ⋯ recovery code). Tapping one switches to it.",
    "Only factors the user holds are shown. A user with one factor sees no switcher."])

c = Card("Mail code")
c.band()
c.chip(76)
c.add(f'<text x="150" y="146" font-size="30" text-anchor="middle" fill="currentColor">✉</text>')
c.text(150, 164, "Check your mail", 14, 1, "middle", "600")
c.boxes(178)
c.button(236, "→")
c.add(f'<text x="150" y="304" font-size="16" text-anchor="middle" fill="currentColor" fill-opacity=".7">↻</text>')
page("Mail code", c, [
    "An envelope, \"Check your mail\", six boxes. That heading is the whole explanation. The \"why\" sentences of today (\"to reset your password…\") go: the user just pressed the thing that sent it.",
    "↻ sends a new code. After a send, the icon briefly turns into ✓."])

c = Card("New password")
c.band()
c.chip(76)
c.field(118, "New password")
c.field(160, "Repeat")
c.text(20, 212, "8+  ·  not your name", 11, .55)
c.button(230, "→")
page("Choose a password", c, [
    "The rule is a terse hint under the fields. It is not a sentence.",
    "A mismatch marks the second field red. It is not a paragraph."])

c = Card("Enrol")
c.band()
c.chip(76)
c.add(f'<text x="150" y="132" font-size="22" text-anchor="middle" fill="currentColor">🛡</text>')
c.text(150, 146, "Add a second factor", 13, 1, "middle", "600")
c.tile(20, 158, "📱", "App")
c.tile(155, 158, "🔑", "Passkey")
c.text(150, 280, "✉  Email me a code", 11, .7, "middle")
c.text(150, 330, "✕", 13, .6, "middle")
page("Add a second factor", c, [
    "A shield, a short heading, two tiles to pick from.",
    "The mail fallback is a quiet link, shown only where allowed.",
    "✕ stops signing in."])

c = Card("Account choice")
c.band()
c.account(80)
c.add(f'<rect x="20" y="150" width="260" height="46" rx="8" fill="none" stroke="currentColor" stroke-opacity=".5" stroke-dasharray="4 3"/>'
      f'<text x="43" y="178" font-size="18" text-anchor="middle" fill="currentColor">+</text>'
      f'<text x="64" y="177" font-size="13" fill="currentColor">Another account</text>')
page("Account choice (ask every time)", c, [
    "The app band, the remembered account card with its ×, and a dashed \"+ Another account\" card.",
    "That is the whole page. The band already says which application is asking."])

c = Card("Consent")
c.band("Notes")
c.add(f'<text x="150" y="88" font-size="16" text-anchor="middle" fill="currentColor" fill-opacity=".6">↓</text>')
c.account(100, x_btn=False, arrow=False)
c.icon_text(30, 186, "👤", "Name")
c.icon_text(30, 214, "✉", "Email")
c.icon_text(30, 242, "↻", "Stay signed in")
c.button(290, "Deny", primary=False, x=20, w=125)
c.button(290, "Allow", primary=True, x=155, w=125)
page("Consent", c, [
    "The application's band, an arrow, the user's card: \"this goes to that\".",
    "One icon row per thing the application gets. Then Deny and Allow.",
    "No paragraph about scopes."])

c = Card("Refused")
c.band()
c.account(80, x_btn=False, arrow=False)
c.add(f'<text x="150" y="190" font-size="40" text-anchor="middle" fill="#c0392b">⦸</text>')
c.add(f'<rect x="20" y="226" width="260" height="46" rx="8" fill="none" stroke="currentColor" stroke-opacity=".5" stroke-dasharray="4 3"/>'
      f'<text x="43" y="254" font-size="18" text-anchor="middle" fill="currentColor">+</text>'
      f'<text x="64" y="253" font-size="13" fill="currentColor">Another account</text>')
page("Not admitted (403)", c, [
    "Band, the user's card, a red \"no entry\" sign. The way out is the same \"+ Another account\" card.",
    "One short line under the sign is enough (\"No access\")."])

cards = "\n".join(
    f'<div class="wf"><h3>{esc(t)}</h3>{svg}<ul>' + "".join(f"<li>{n}</li>" for n in notes) + "</ul></div>"
    for t, svg, notes in PAGES)
OUT.write_text(f"""<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Sign-in redesign: pages</title>
<link rel="stylesheet" href="../proposal.css">
<style>
.wfs {{ display: grid; grid-template-columns: repeat(auto-fill, minmax(300px, 1fr)); gap: 24px; }}
.wf h3 {{ margin: 0 0 8px; font-size: 1rem; }}
.wf svg {{ display: block; max-width: 100%; height: auto; }}
.wf ul {{ font-size: .88rem; margin: .5em 0 0; }}
</style>
</head>
<body>
<main>
<p class="back"><a href="index.html">← Sign-in redesign</a></p>
<h1>Sign-in redesign: pages</h1>
<p class="status">Shaping · 2026-12-09 · wireframes, not final visuals · <a href="flows.html">flows</a></p>
<div class="banner">Wireframes for the <a href="index.html">sign-in redesign</a>. No authority.</div>
<h2>Rule: the situation says it</h2>
<ul>
  <li><strong>One question per page.</strong> The controls on it are the question.</li>
  <li><strong>Show the thing, not a sentence about it.</strong> The account is a card with avatar and name.
    The application is its band. A code is six boxes. A factor is its icon.</li>
  <li><strong>Few words, and the clearest ones.</strong> A short heading is often the clearest thing on
    the page: "Check your mail" says it all. Explanations are allowed, but adding more rarely makes a page
    clearer. No paragraphs, no "why" sentences; more detail only when something went wrong, at the place
    it went wrong.</li>
  <li><strong>Icons carry accessible names</strong> (× is "Forget alice on this browser", ‹ is "Not alice?",
    ↻ is "Send a new code"). Screen readers get the words the eye does not need.</li>
  <li><strong>Same place, same meaning:</strong> the primary action is always the full-width button under
    the input. Going back is always the chip at the top.</li>
  <li><strong>Consequence for the specs:</strong> short headings such as "Check your mail" stay. The
    sentences piled on them ("Valid for 10 minutes", the code step's "why" lines) are revised by the split,
    into the error state or an accessible name.</li>
</ul>
<h2>Pages</h2>
<div class="wfs">
{cards}
</div>
</main>
</body>
</html>
""")
print("wrote", OUT, len(PAGES), "pages")
