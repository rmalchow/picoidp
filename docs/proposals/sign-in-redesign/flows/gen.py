"""Builds docs/proposals/sign-in-redesign/flows.html: every flow as a Graphviz graph, inlined as SVG."""
import pathlib
import subprocess
import sys

OUT = pathlib.Path(sys.argv[1])
WORK = pathlib.Path(__file__).parent / "flows"
WORK.mkdir(exist_ok=True)

HEAD = """digraph G {
graph [rankdir=TB, fontname="Helvetica", fontsize=11, nodesep=0.28, ranksep=0.32, bgcolor="transparent", pad=0.1];
node [shape=box, style="rounded", fontname="Helvetica", fontsize=11, color="#8a93a3", margin="0.18,0.06"];
edge [fontname="Helvetica", fontsize=10, color="#8a93a3", arrowsize=0.7];
"""
# Node classes
STYLE = {
    "q": 'shape=diamond, style="", margin="0.02,0.02", fontsize=10',
    "ok": 'color="#2f8f4e", penwidth=1.6, fontcolor="#2f8f4e"',
    "no": 'color="#c0392b", penwidth=1.4, fontcolor="#c0392b"',
    "mail": 'shape=note, style="", color="#b7791f", fontcolor="#b7791f"',
    "page": 'style="rounded,bold"',
    "ref": 'style="rounded,dashed", color="#2f5fd0", fontcolor="#2f5fd0"',
}


def dot(body: str) -> str:
    out = []
    for line in body.strip().splitlines():
        line = line.strip()
        # "id :cls label" defines a node of a class
        if line and not line.startswith("//") and "->" not in line and " :" in line.split("[")[0]:
            nid, rest = line.split(" :", 1)
            cls, _, label = rest.partition(" ")
            label = label.replace('"', '\\"')
            out.append(f'{nid} [label="{label}", {STYLE[cls]}];')
        else:
            out.append(line)
    return HEAD + "\n".join(out) + "\n}\n"


FLOWS = []


def flow(fid, title, intro, body, cases=""):
    FLOWS.append((fid, title, intro, dot(body), cases))


# ---------------------------------------------------------------------------------------------
flow("authorize", "1. An authorization request, end to end",
"""<p>Every application sign-in starts here: the application sends the browser to
<code>/oauth2/authorize</code>. The boxes with a dashed blue frame are the flows drawn further down.
Dashed edges are what <code>prompt=none</code> (a silent check, no page allowed) answers instead.</p>""",
r"""
start [label="Application sends the browser to\n/oauth2/authorize", shape=box, style="rounded,filled", fillcolor="#2f5fd022"];
v :q client and\nredirect_uri\nknown?
errpage :no Error page\n(never a redirect)
valid :q request\nvalid?
errredir :no redirect to client\nerror=invalid_request
sess :q a sign-in for THIS app,\nor the remembered one\n+ its browser key?
plog :q prompt=login or\nmax_age exceeded?
ask :q client asks every time\nor prompt=select_account?
pick [label="Use this app's sign-in,\nelse resume the remembered one\nfor this app (flow 14)"];
chooser :ref Account choice (flow 5)
signin :ref Sign-in (flow 2)
need [label="Effective requirement\n= server floor tightened by the client (flow 4)"];
meets :q sign-in's factor\nkinds meet it?
holds :q user holds a\nfactor that would?
stepup :ref Step-up (flow 6)
enrol :ref Enrolment (flow 7)
gate :q client admits\nthe user?
deny :no 403 page\n(prompt=none: access_denied)
admin :q idp-admin and no proof\nin the last 5 minutes?
proof :ref Confirm it's you (flow 6)
consent :q consent implicit, or stored\nconsent covers the scopes\n(and no prompt=consent)?
cpage :ref Consent (flow 8)
code :ok redirect to client\ncode, state, iss
e1 :no login_required
e2 :no account_selection_required
e3 :no consent_required

start -> v
v -> errpage [label="no"]
v -> valid [label="yes"]
valid -> errredir [label="no"]
valid -> sess [label="yes"]
sess -> signin [label="no"]
sess -> plog [label="yes"]
plog -> signin [label="yes"]
plog -> ask [label="no"]
signin -> need [label="signed in;\nnot asked again"]
ask -> chooser [label="yes"]
ask -> pick [label="no"]
chooser -> need
pick -> need
need -> meets
meets -> gate [label="yes"]
meets -> holds [label="no"]
holds -> stepup [label="yes"]
holds -> enrol [label="no"]
stepup -> gate
enrol -> gate
gate -> deny [label="no"]
gate -> admin [label="yes"]
admin -> proof [label="yes"]
admin -> consent [label="no"]
proof -> consent
consent -> code [label="yes"]
consent -> cpage [label="no"]
cpage -> code [label="Allow"]
sess -> e1 [style=dashed, label="none"]
holds -> e1 [style=dashed]
ask -> e2 [style=dashed]
consent -> e3 [style=dashed]
{rank=same; e1; e2; e3}
""",
"""<table>
<tr><th>Case</th><th>Path</th></tr>
<tr><td>alice, remembered with TOTP, opens the wiki (no requirement, implicit)</td><td>resume for the wiki (silent signature) → meets → gate → code. No page to click.</td></tr>
<tr><td>bob signed in to My profile without remember me, then opens the wiki</td><td>no sign-in for the wiki (bob's is for My profile only) → sign-in</td></tr>
<tr><td>bob, password only, signs in to GitLab, which requires a second factor; bob has none</td><td>sign-in → meets: no → holds: no → enrolment → gate → code</td></tr>
<tr><td>alice opens the admin app 20 minutes after signing in</td><td>meets → gate → admin: yes → Confirm it's you → code</td></tr>
<tr><td>Harbor asks every time; alice is remembered in this browser</td><td>account choice: Continue as alice, or use another account for Harbor only</td></tr>
<tr><td>a single-page app renews silently (<code>prompt=none</code>) and consent is missing</td><td>consent_required, no page</td></tr>
</table>""")

# ---------------------------------------------------------------------------------------------
flow("signin", "2. Sign-in (name first)",
"""<p>The sign-in asks for the name first and answers every name alike (same page, same timing), so it
never reveals whether an account exists. After the first factor comes <strong>one second factor the
user holds</strong> (their pick, if they hold several), then whatever the target still needs. At the end the user's "Remember me" choice
decides the kind of sign-in. Without it, the sign-in is valid <strong>only for the application it was
made for</strong> (My profile and the admin app are applications too).</p>""",
r"""
login :page /login\n[remembered: Continue as alice · Forget]\nname (+ passkey button\nif passkey_first_factor)
pk [label="Passkey as first factor\n(with PIN / biometric)"];
res :ref resume alice (flow 14)
fgt [label="Forget: remembered sign-in ends,\npage shows the name field only"];
which :q account has a\nfirst factor?
mailS :mail sign-in code
code :page /login/code\nenter the code
pw :page /login/password\npassword
forgot :ref Forgot password (flow 3)
pwok :q password\ncorrect?
wrong :no same page, same message\n(401; unknown names alike)
held :q holds a\nsecond factor?
mfa :page /login/mfa\nONE of: TOTP · a passkey · recovery code\n(user's pick)
rec [label="recovery code used\n(confirm code follows)"];
newpw :page Choose a password
verified :q address\nverified?
mailC :mail confirm code\n(skipped if a mail code\nwas accepted ≤ 5 min ago)
need :q flow's factors meet\nthe target's requirement?
enrol :ref Enrolment (flow 7)
remember :q Remember me ticked\n(and the browser can\nhold a key)?
remS :ok the browser's remembered sign-in\n(replaces any earlier one)\nbrowser key registered, sliding 7 d\n+ a sign-in for this app
tmpS :ok sign-in for this app only\nbrowser-session cookie, 8 h idle
ret [label="Return target\n(application request, My profile, …)", shape=box, style="rounded,filled", fillcolor="#2f8f4e22"];

login -> which [label="name"]
login -> pk [label="passkey"]
login -> res [label="Continue as alice"]
login -> fgt [label="Forget"]
fgt -> login
which -> mailS [label="no password, no first-factor passkey,\naddress may get codes"]
which -> pw [label="otherwise\n(and every unknown name)"]
mailS -> code
code -> held
pw -> pwok
pw -> forgot [style=dashed]
pwok -> wrong [label="no"]
pwok -> held [label="yes"]
pk -> verified [label="counts as two factors"]
held -> mfa [label="yes: one is asked\neven if not required"]
held -> newpw [label="no, after a code"]
held -> verified [label="no, after a password"]
mfa -> rec [label="recovery"]
mfa -> newpw [label="after a code"]
mfa -> verified [label="TOTP / passkey"]
rec -> mailC
newpw -> verified
verified -> mailC [label="no"]
verified -> need [label="yes"]
mailC -> need
need -> enrol [label="no"]
need -> remember [label="yes"]
enrol -> remember
remember -> remS [label="yes"]
remember -> tmpS [label="no"]
remS -> ret
tmpS -> ret
""",
"""<table>
<tr><th>Who</th><th>What they see</th></tr>
<tr><td>alice: password + TOTP, verified</td><td>name → password → TOTP code → remember me? → in</td></tr>
<tr><td>bob: password only, verified, server allows "none"</td><td>name → password → in</td></tr>
<tr><td>bob, but the target (GitLab) requires a second factor</td><td>name → password → confirm code (password alone before a first factor) → enrolment → in</td></tr>
<tr><td>carl: created by an admin, no password</td><td>name → sign-in code → choose a password → (GitLab: enrolment, <em>no</em> second mail) → in</td></tr>
<tr><td>dora: address not verified</td><td>name → password → confirm code → in</td></tr>
<tr><td>erin: passkey with PIN, <code>passkey_first_factor</code> on</td><td>passkey button → in (two factors)</td></tr>
<tr><td>alice lost her phone</td><td>name → password → recovery code → confirm code → offer of a replacement factor → in</td></tr>
<tr><td>alice is remembered; she signed out of the wiki</td><td>/login shows "Continue as alice" with "Forget"; Continue resumes by signature, no password</td></tr>
<tr><td>shared machine, alice is done</td><td>Forget on /login: the remembered sign-in ends</td></tr>
<tr><td>unknown name</td><td>name → password page → "wrong password", exactly like a wrong password</td></tr>
</table>""")

# ---------------------------------------------------------------------------------------------
flow("forgot", "3. Forgot password",
"""<p>From the password page. Every name is answered alike, and a code is mailed only to an active
user's verified address. A held second factor (one, the user's pick) is asked <em>before</em> the new password is written.
Choosing the password ends the user's other sign-ins, remembered ones included.</p>""",
r"""
pw :page /login/password
f [label="Forgot your password?"];
mail :mail sign-in code\n(verified addresses only;\nevery name answered alike)
code :page enter the code
held :q holds a\nsecond factor?
mfa :page /login/mfa
newpw :page Choose a password
ends [label="other sessions (remembered too)\nand offline sign-ins end;\nmail: sign-in settings changed"];
cont :ref continue sign-in at\n"requirement met?" (flow 2)

pw -> f -> mail -> code -> held
held -> mfa [label="yes"]
held -> newpw [label="no"]
mfa -> newpw
newpw -> ends -> cont
""")

# ---------------------------------------------------------------------------------------------
flow("requirement", "4. The effective requirement: stricter, never looser",
"""<p>What a target needs is computed when it is judged: at the authorization, and again at every code
exchange and refresh. The client can only add to the server floor. Saving a client that names a method
the server does not allow is refused.</p>""",
r"""
t :q what is the\ntarget?
prof [label="My profile / own pages:\nserver floor only"];
cl [label="Client's own fields:\nrequire_second_factor,\nmethods ⊆ server methods,\nrequire_user_verification,\nrefuse_passkey_alone, refuse_mail_fallback"];
adm [label="idp-admin: built in\nrequire_second_factor = on\n+ proof within 5 min"];
floor [label="Server floor:\npassword always · passkey_first_factor\nsecond_factor.required · methods"];
eff [label="Effective requirement\nrequired = server OR client\nmethods = server ∩ client\nuv = client"];
judge :q do the sign-in's\nfactor kinds meet it?
k1 [label="counts: totp, passkey (methods),\npasskey without PIN only if no uv,\nrecovery with totp,\npasskey alone unless refused,\nmail code: only for a user holding\nno totp/passkey, unless refused"];
yes :ok met
no :no not met → step-up or enrolment\n(at refresh: invalid_grant)

t -> prof [label="profile"]
t -> cl [label="application"]
t -> adm [label="admin app"]
floor -> eff
prof -> eff
cl -> eff
adm -> eff
eff -> judge
k1 -> judge [style=dotted, arrowhead=none]
judge -> yes [label="yes"]
judge -> no [label="no"]
""",
"""<table>
<tr><th>Server</th><th>Client</th><th>Effective</th></tr>
<tr><td>none required; totp, passkey</td><td>(nothing)</td><td>none required</td></tr>
<tr><td>none required; totp, passkey</td><td>require_second_factor</td><td>totp or passkey required</td></tr>
<tr><td>required; totp, passkey</td><td>methods: passkey</td><td>passkey required (TOTP no longer counts there)</td></tr>
<tr><td>required; totp, passkey</td><td>passkey + require_user_verification</td><td>passkey with PIN/biometric required</td></tr>
<tr><td>required; totp</td><td>methods: passkey</td><td>refused when saving</td></tr>
<tr><td>none required</td><td>idp-admin (built in)</td><td>second factor required + proof ≤ 5 min</td></tr>
<tr><td>passkey as first factor on</td><td>refuse_passkey_alone</td><td>a passkey-alone sign-in must add the password there</td></tr>
<tr><td>required; totp, passkey</td><td>(nothing); bob holds neither</td><td>bob may use a mail code (fallback) until he enrols one</td></tr>
<tr><td>required; totp, passkey</td><td>refuse_mail_fallback</td><td>bob must enrol TOTP or a passkey</td></tr>
</table>""")

# ---------------------------------------------------------------------------------------------
flow("choice", "5. Account choice (\"ask every time\")",
"""<p>The browser keeps <strong>one</strong> remembered sign-in. The chooser offers it, or another account.
Another account signed in without "Remember me" is valid only for this application, so the remembered one
is untouched and offered again next time. Ticked, it becomes the browser's remembered sign-in instead.</p>""",
r"""
list :page Choose an account\nContinue as alice · Use another account
cont [label="Continue as alice"];
sig :ref resume alice for this app (flow 14)
forget [label="Forget alice"];
other [label="Use another account"];
end1 [label="alice's remembered sign-in ends"];
signin :ref Sign-in (flow 2)\nreturn = this request
rem :q Remember me\nticked?
repl [label="becomes the browser's remembered sign-in\n(alice's ends)"];
one [label="sign-in for this app only\n(alice stays remembered)"];
mark [label="request marked as chosen\n(not asked again, even after a step-up)"];
next :ref effective requirement (flow 1)

list -> cont -> sig -> mark
list -> forget -> end1 -> signin
list -> other -> signin
signin -> rem
rem -> repl [label="yes"]
rem -> one [label="no"]
repl -> mark
one -> mark
mark -> next
""",
"""<table>
<tr><th>Case</th><th>Result</th></tr>
<tr><td>alice remembered; Harbor asks; she needs deploy-bot once</td><td>Use another account → deploy-bot, no remember me → a sign-in for Harbor only; alice offered next time</td></tr>
<tr><td>same, remember me ticked</td><td>deploy-bot becomes the remembered account; next time "Continue as deploy-bot"</td></tr>
<tr><td>shared machine: "Forget alice"</td><td>her remembered sign-in ends; the sign-in page follows</td></tr>
<tr><td>no remembered sign-in, Harbor asks every time</td><td>no choice to make: the sign-in page</td></tr>
</table>""")

# ---------------------------------------------------------------------------------------------
flow("stepup", "6. Step-up and \"Confirm it's you\"",
"""<p>An existing sign-in that falls short is <strong>upgraded</strong>, not replaced: the same user,
the same authentication time and the same "remembered" state, with the new factor kind added.
"Confirm it's you" (the admin app, removals in My profile) proves a held factor again within 5
minutes.</p>""",
r"""
s :page Confirm it's you\noffers only factors that count
again [label="Sign in again"];
f :q factor\ncorrect?
wrong :no 401, nothing changes
rec :q recovery\ncode?
mail :mail confirm code
up :ok sign-in upgraded\nkinds + factor, same auth time;\nwritten to the remembered one too
back [label="back to the request\n(not asked to choose again)"];
signin :ref Sign-in (flow 2)

s -> f
s -> again -> signin
f -> wrong [label="no"]
f -> rec [label="yes"]
rec -> mail [label="yes"]
rec -> up [label="no"]
mail -> up
up -> back
""")

# ---------------------------------------------------------------------------------------------
flow("enrol", "7. Enrolment (upgrade by adding a factor)",
"""<p>When the user holds nothing that would meet the requirement. A confirm code comes first where a
thief with only the password could otherwise add their own factor, <strong>unless the flow already
accepted a mail code in the last 5 minutes</strong> (the owner's rule: one mail per flow). The mail code is only a <strong>fallback</strong>: offered when
the user holds no authenticator app and no passkey, and the application does not refuse it.</p>""",
r"""
start [label="requirement not met,\nnothing held that would meet it"];
conf :q confirm code needed?\n(address unverified · only a password proved\nbefore a first factor · recovery code used;\nwith the mail fallback offered: only once\nTOTP or passkey is picked)
recent :q mail code accepted\nin this flow ≤ 5 min ago?
mail :mail confirm code
choice :page Set up two-step sign-in\nthe effective methods\n(passkey with PIN if uv required)\n+ "Email me a code instead" if allowed
stop :no Stop signing in
mailf :mail second-factor code\n(fallback; skipped if a mail code\nwas accepted ≤ 5 min ago)
totp [label="Authenticator app\nscan, enter code"];
pk [label="Passkey\nname, browser prompt"];
first :q first second\nfactor?
codes :page Save your recovery codes\n(shown once)
ends [label="other sessions end\n(remembered too);\nmail: settings changed"];
done :ok sign-in completes / upgraded\nwith the new factor kind

start -> conf
conf -> recent [label="yes"]
conf -> choice [label="no"]
recent -> choice [label="yes"]
recent -> mail [label="no"]
mail -> choice
choice -> totp
choice -> pk
choice -> stop
choice -> mailf [label="Email me a code"]
mailf -> done [label="nothing enrolled;\nasked again next time"]
totp -> first
pk -> first
first -> codes [label="yes"]
first -> ends [label="no"]
codes -> ends
ends -> done
""")

# ---------------------------------------------------------------------------------------------
flow("consent", "8. Consent",
"""<p>Per client and user, remembered as a set of scopes. Clients switched to "implicit consent" and the
admin app never ask. The page answers as the authorization would, so a sign-in that ended while the
page was open goes back to the sign-in instead of storing anything.</p>""",
r"""
imp :q client implicit\nor idp-admin?
cov :q stored consent covers the\neffective scopes, and\nno prompt=consent?
page :page Allow "Notes" to …\nname, username, email · stay signed in\nSigned in as alice · Not you?
recheck :q authorization still\nanswered by a code?\n(session, gate, requirement)
other [label="answer as authorization would\n(sign-in, step-up, 403)\nnothing stored"];
allow [label="store union of scopes\n(consent.grant if changed)"];
code :ok code issued
deny :no access_denied\nnothing stored
notyou :ref Sign-in (flow 2)

imp -> code [label="yes"]
imp -> cov [label="no"]
cov -> code [label="yes"]
cov -> page [label="no"]
page -> recheck [label="Allow / Deny"]
page -> notyou [label="Not you?"]
recheck -> other [label="no"]
recheck -> allow [label="yes, Allow"]
recheck -> deny [label="yes, Deny"]
allow -> code
""")

# ---------------------------------------------------------------------------------------------
flow("tokens", "9. Token side: code exchange, refresh, userinfo, introspection",
"""<p>No browser here. A grant (one sign-in of one user to one client) is judged again at every use, so a
stricter client, a removed group, or a withdrawn consent takes effect without waiting for the token to
expire.</p>""",
r"""
req [label="code exchange · refresh ·\nuserinfo · introspection"];
act :q user\nactive?
online :q online grant: its\nsign-in still valid?
gate :q client still\nadmits the user?
need :q grant's factor kinds meet the\neffective requirement now?
cons :q client asks consent:\nconsent still covers it?
ok :ok answered
no :no invalid_grant / 401 /\n{"active": false}

req -> act
act -> online [label="yes"]
online -> gate [label="yes, or offline grant"]
gate -> need [label="yes"]
need -> cons [label="yes"]
cons -> ok [label="yes, or implicit"]
act -> no [label="no"]
online -> no [label="no"]
gate -> no [label="no"]
need -> no [label="no"]
cons -> no [label="no"]
""")

# ---------------------------------------------------------------------------------------------
flow("lifecycle", "10. Lifetime of a sign-in",
"""<p>A remembered sign-in slides forward with every use up to its absolute maximum. A temporary one dies
with the browser or its idle timeout. Credential changes end every other sign-in of the user.</p>""",
r"""
mk [label="sign-in created\n(for one app, and maybe remembered)"];
use [label="each use"];
slide [label="remembered (one per browser): 7 d sliding,\nslides only on a resume signed by its browser key\nper-app sign-in: idle 8 h, cookie dies with the browser"];
ended :no ended
r1 [label="idle / max passed"];
r2 [label="user disabled or deleted"];
r3 [label="password set, factor added or removed,\nadmin removes credentials\n(all but the current one)"];
r4 [label="sign-out, Forget, ended in My profile,\nRP logout"];
r5 [label="passkey_first_factor switched off\n(sign-ins made by a passkey alone)"];

mk -> use -> slide -> use
r1 -> ended
r2 -> ended
r3 -> ended
r4 -> ended
r5 -> ended
slide -> r1 [style=dashed]
""")

# ---------------------------------------------------------------------------------------------
flow("signout", "11. Sign-out, Forget, and RP-initiated logout",
"""<p>"Sign out" ends the sign-in of the application it is pressed in and lands on the sign-in page. There
the remembered sign-in, if any, is shown as "Continue as alice" with a <strong>Forget</strong> button,
which ends it. An application's own logout (with an ID token hint) acts on the sign-in that token came
from, so leaving Harbor never touches My profile or the remembered sign-in.</p>""",
r"""
a [label="Sign out (an app's account menu)"];
c [label="Application sends\n/oauth2/logout?id_token_hint=…"];
e1 [label="that app's sign-in ends,\nits grants too"];
login :page /login\n[Continue as alice · Forget]\nname field
fg :ok remembered sign-in ends\n(Forget)
cont :ref resume alice (flow 14)
q2 :page Sign out of Harbor?
hint :q hint names a sign-in\nthis browser holds?
out :ok that sign-in ends\nredirect post-logout URI
stay [label="Stay signed in:\nnothing ends, back to the app"];
prof [label="My profile › Security:\nForget this browser,\nend sign-ins"];

a -> e1 -> login
login -> fg [label="Forget"]
login -> cont [label="Continue"]
c -> hint
hint -> q2 [label="yes"]
hint -> login [label="no: nothing to end"]
q2 -> out [label="Sign out"]
q2 -> stay [label="Stay"]
prof -> fg
""")

# ---------------------------------------------------------------------------------------------
flow("signup", "12. Sign-up",
"""<p>Where sign-up is open. The link in the mail proves the address, so no confirm code follows, and an
enrolment the target requires needs no further mail.</p>""",
r"""
s :page /signup\nemail (+ fields of the setting)
mail :mail sign-up link
v :page link opened\nconfirm
pw :page Choose a password
appr :q approval\nrequired?
wait :no account awaits approval\n(no sign-in)
need :q target requirement met?
enrol :ref Enrolment (flow 7)\nno confirm code: the link was mail
rem :q Remember me?
done :ok signed in (remembered / temporary)

s -> mail -> v -> pw -> appr
appr -> wait [label="yes"]
appr -> need [label="no"]
need -> enrol [label="no"]
need -> rem [label="yes"]
enrol -> rem
rem -> done
""")

# ---------------------------------------------------------------------------------------------
flow("links", "13. My profile: enrolment links",
"""<p>Changing the password or adding a factor from My profile runs a sign-in locked to the signed-in user:
one held second factor first, then what the link names. The remembered sign-in, if any, is updated with the change.</p>""",
r"""
p [label="My profile › Security"];
l [label="/login?enrol=password · totp · passkey ·\nsecond-factor · proof"];
lock [label="name fixed to the signed-in user\n(another user's password counts as wrong)"];
held [label="password (or passkey) +\none held second factor"];
what :q link names?
pw :page Choose a password
en :ref Enrolment (flow 7)
pr [label="proof: nothing added,\nfactor recorded as proved now"];
done :ok My profile's sign-in replaced,\nremembered one updated if any,\nback to My profile

p -> l -> lock -> held -> what
what -> pw [label="password"]
what -> en [label="totp / passkey /\nsecond-factor"]
what -> pr [label="proof"]
pw -> done
en -> done
pr -> done
""")

# ---------------------------------------------------------------------------------------------
flow("resume", "14. Resuming a remembered sign-in (browser key)",
"""<p>The remembered cookie alone is <strong>not</strong> a sign-in. Otherwise it would be a bearer token
valid for days. Ticking "Remember me" makes the page create (once per browser) a <em>non-extractable</em>
ECDSA P-256 key with WebCrypto, kept in IndexedDB. The public key is stored with the remembered sign-in.
Scripts on the page can use the private key, but nobody can read it out, so copying the cookie to another
machine gets nothing. The idp turns the remembered sign-in into a sign-in for the requesting application only after the browser
signs a single-use challenge. The same design is in the owner's reference SSO
(<code>RememberKey</code>, <code>remember.js</code>).</p>""",
r"""
need [label="a request needs a sign-in;\nno temporary one, remembered cookie present"];
page :page /login/resume\n(signs automatically;\nscripts off: password page)
ch [label="server issues a single-use challenge\nbound to this browser's remembered list"];
sign [label="browser signs\nchallenge : sign-in id\nwith its IndexedDB key"];
ok :q signature valid for\nthat sign-in's stored key,\nsign-in still valid?
tmp :ok new sign-in for this app\nsame user, factor kinds, auth time;\nremembered expiry slides 7 d
pw :page password page for that user\n(name prefilled; factors as usual)
nokey :q browser has\nno key at all?
drop [label="remembered entry dropped\nfrom this browser's list"];
ret [label="back to the request\n(requirement, gate, consent as usual)"];

need -> page -> ch -> sign -> ok
ok -> tmp [label="yes"]
ok -> nokey [label="no"]
nokey -> drop [label="yes (storage cleared,\nother browser)"]
nokey -> pw [label="no (wrong key)"]
drop -> pw
tmp -> ret
""",
"""<table>
<tr><th>Case</th><th>Result</th></tr>
<tr><td>alice reopens her laptop's browser after the weekend</td><td>the first request resumes silently (one redirect through <code>/login/resume</code>): a sign-in for that app</td></tr>
<tr><td>alice then opens a second app</td><td>resumes again for that app, silently</td></tr>
<tr><td>alice returns after 8 days</td><td>the remembered sign-in has expired: an ordinary sign-in</td></tr>
<tr><td>the remembered cookie is copied to another machine</td><td>no key there: the entry is dropped, the password page for alice</td></tr>
<tr><td>alice cleared her site data</td><td>cookie and key both gone: an ordinary sign-in</td></tr>
<tr><td>browser without IndexedDB / WebCrypto (rare, some private modes)</td><td>"Remember me" is disabled with "This browser cannot remember you"; the sign-in is temporary</td></tr>
<tr><td>Harbor asks every time; alice clicks "Continue as alice"</td><td>the choice signs the challenge for alice's entry; no extra page</td></tr>
</table>""")

# ---------------------------------------------------------------------------------------------
for fid, *_rest, src, _c in [(f[0], f[1], f[2], f[3], f[4]) for f in FLOWS]:
    (WORK / f"{fid}.dot").write_text(src)
subprocess.run(["node", str(pathlib.Path(__file__).parent / "render.mjs"), str(WORK)], check=True)

toc = "\n".join(f'  <li><a href="#{fid}">{title}</a></li>' for fid, title, *_ in FLOWS)
sections = []
for fid, title, intro, _src, cases in FLOWS:
    svg = (WORK / f"{fid}.svg").read_text()
    sections.append(f'<h2 id="{fid}">{title}</h2>\n{intro}\n<figure class="flow">\n{svg}\n</figure>\n{cases}')

html = f"""<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Sign-in redesign: every flow</title>
<link rel="stylesheet" href="../proposal.css">
<style>
figure.flow {{ margin: 1em 0 1.4em; overflow-x: auto; }}
figure.flow svg {{ display: block; height: auto; margin: 0 auto; }}
.legend span {{ display: inline-block; margin-right: 1.2em; }}
</style>
</head>
<body>
<main>
<p class="back"><a href="index.html">← Sign-in redesign</a></p>
<h1>Sign-in redesign: every flow</h1>
<p class="status">Shaping · 2026-12-09 · graphs generated from Graphviz sources (<code>flows/*.dot</code>)</p>
<div class="banner">
  Working material for the <a href="index.html">sign-in redesign</a>. It has no authority. Each graph
  shows one flow; the dashed blue boxes link to the other graphs. Open questions are listed in the
  proposal.
</div>
<p class="legend">
  <span>◇ decision</span>
  <span><b>bold box</b>: a page the user sees</span>
  <span style="color:#b7791f">▯ a mail is sent</span>
  <span style="color:#2f8f4e">green: success</span>
  <span style="color:#c0392b">red: refusal or error</span>
  <span style="color:#2f5fd0">dashed blue: another flow</span>
</p>
<h2>Flows</h2>
<ul>
{toc}
</ul>
{chr(10).join(sections)}
</main>
</body>
</html>
"""
OUT.write_text(html)
(OUT.parent / "flows").mkdir(exist_ok=True)
for fid, *_ in FLOWS:
    (OUT.parent / "flows" / f"{fid}.dot").write_text((WORK / f"{fid}.dot").read_text())
print("wrote", OUT, len(FLOWS), "flows")
