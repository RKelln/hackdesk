"""A participant finds their own team on a phone-sized screen, then a staff desk sees them marked.
   Starts and stops its own server.
   CHROME_PATH=... uv run --with playwright python tools/me_check.py BIN CONFIG_DIR"""
import json, os, re, subprocess, sys, tempfile, time, unicodedata, urllib.request
from playwright.sync_api import sync_playwright

BIN, CFG = sys.argv[1], sys.argv[2]
PW, PORT = "me-check-pass-12", "18083"
data = tempfile.mkdtemp()
p = subprocess.Popen([BIN, "serve", "--dev", "--listen", "127.0.0.1:" + PORT, "--data", data, "--event", CFG + "/event.json", "--roster", CFG + "/roster.json", "--teams", CFG + "/teams.json"], env={**os.environ, "HACKDESK_STAFF_PASSPHRASE": PW}, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
for _ in range(50):
    try: urllib.request.urlopen("http://127.0.0.1:" + PORT + "/"); break
    except Exception: time.sleep(0.1)
errs = []
try:
    roster = json.load(open(CFG + "/roster.json"))
    teams = json.load(open(CFG + "/teams.json"))
    who = roster[3]
    team = next(t for t in teams if who["id"] in t["members"])
    # how a person might really type it: lower case, accents and punctuation gone, last name first
    plain = "".join(c for c in unicodedata.normalize("NFD", who["name"]) if not unicodedata.combining(c))
    first, *rest = plain.split()
    typed = (" ".join(rest) + ", " + first).lower() if rest else plain.lower()
    with sync_playwright() as pw:
        b = pw.chromium.launch(executable_path=os.environ.get("CHROME_PATH"))
        phone = b.new_context(viewport={"width": 390, "height": 800}, is_mobile=True, has_touch=True)
        pg = phone.new_page()
        pg.on("pageerror", lambda e: errs.append(str(e)))
        pg.goto("http://127.0.0.1:" + PORT + "/")
        assert "Fakelee" not in pg.content() and "roster" not in pg.content().lower().replace("signed up", "")
        pg.fill("#n", "Nobody Atall"); pg.click("#go")
        pg.locator("#out", has_text="cannot tell who that is").wait_for()
        pg.fill("#n", typed); pg.press("#n", "Enter")
        pg.locator("#out.found").wait_for()
        out = pg.inner_text("#out")
        assert team["label"] in out, (out, team["label"])
        assert team["label"] != "" and all(n["name"] not in out for n in roster if n["id"] != who["id"]), out   # only their own team
        assert pg.evaluate("document.documentElement.scrollWidth <= window.innerWidth"), "sideways scroll on a phone"
        staff = b.new_context(); sp = staff.new_page()
        sp.on("pageerror", lambda e: errs.append(str(e)))
        sp.goto("http://127.0.0.1:" + PORT + "/staff")
        sp.fill("#pass", PW); sp.click("#unlock"); sp.wait_for_selector("#lock", state="hidden")
        for _ in range(60):
            if "1 on their phone" in sp.inner_text("#count"): break
            sp.wait_for_timeout(200)
        assert "1 on their phone" in sp.inner_text("#count"), sp.inner_text("#count")
        assert "checked in on their phone" in sp.inner_text("#teams")
        # staff untick it: the badge goes
        sp.locator("#teams label.m:has(small:text('checked in on their phone')) input").click()
        for _ in range(60):
            if "on their phone" not in sp.inner_text("#count"): break
            sp.wait_for_timeout(200)
        assert "on their phone" not in sp.inner_text("#count")
        b.close()
finally:
    p.terminate()
assert not errs, errs
print("me check ok")
