"""Staff move one person to another team and to a new team; a second desk sees it; the participant page follows.
   Starts and stops its own server.
   CHROME_PATH=... uv run --with playwright python tools/move_check.py BIN CONFIG_DIR"""
import os, re, subprocess, sys, tempfile, time, json, urllib.request
from playwright.sync_api import sync_playwright

BIN, CFG = sys.argv[1], sys.argv[2]
PW, PORT = "move-test-pass-1", "18083"
U = "http://127.0.0.1:" + PORT
data = tempfile.mkdtemp()
srv = subprocess.Popen([BIN, "serve", "--dev", "--listen", "127.0.0.1:" + PORT, "--data", data, "--event", CFG + "/event.json", "--roster", CFG + "/roster.json", "--teams", CFG + "/teams.json"], env={**os.environ, "HACKDESK_STAFF_PASSPHRASE": PW}, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
for _ in range(50):
    try: urllib.request.urlopen(U + "/"); break
    except Exception: time.sleep(0.1)
errs = []
def desk(b):
    pg = b.new_page(viewport={"width": 390, "height": 800}); pg.on("pageerror", lambda e: errs.append(str(e)))
    pg.goto(U + "/staff"); pg.fill("#pass", PW); pg.click("#unlock"); pg.wait_for_selector("#lock", state="hidden"); return pg
def card(pg, name):  # the team card section that holds this person
    return pg.locator("#teams section.team", has=pg.locator("label.m", has_text=name))
try:
    with sync_playwright() as pw:
        b = pw.chromium.launch(executable_path=os.environ.get("CHROME_PATH"))
        a, c = desk(b), desk(b)
        who = json.load(open(CFG + "/roster.json"))[1]["name"]   # not in a closed group
        before = card(a, who).get_attribute("aria-label")
        a.locator("label.m", has_text=who).locator("button.mv").click()
        assert a.locator("#movep").is_visible()
        # the sheet does not offer the team they are already in
        assert before not in [x.strip().split("\n")[0] for x in a.locator("#movep [data-to]").all_inner_texts()], before
        a.locator("#movep [data-to]:not([data-to=new])").first.click()
        assert not a.locator("#movep").is_visible()
        after = card(a, who).get_attribute("aria-label"); assert after != before, (before, after)
        assert "moved from" in card(a, who).inner_text()
        assert re.search(r"moved", a.inner_text("#told")) and after.split(" + ")[0].split()[0] in a.inner_text("#told")
        # a second desk sees it after its next sync
        c.wait_for_timeout(3600)
        assert card(c, who).get_attribute("aria-label") == after, "second desk did not see the move"
        # move to a brand new team: numbered after the planned ones
        n = len(a.locator("#teams section.team").all())
        a.locator("label.m", has_text=who).locator("button.mv").click()
        a.locator('#movep [data-to=new]').click()
        assert len(a.locator("#teams section.team").all()) == n + 1
        assert re.search(r"Team %d\b" % (n + 1), card(a, who).get_attribute("aria-label")), card(a, who).get_attribute("aria-label")
        # the person's own phone page follows
        r = urllib.request.Request(U + "/api/me", data=json.dumps({"name": who}).encode(), headers={"Content-Type": "application/json", "Origin": U}, method="POST")
        got = json.load(urllib.request.urlopen(r)); assert got["team"] == "Team %d" % (n + 1), got
        # a walk-in can be moved too
        a.fill("#wn", "Wally Walkin"); a.click("#wadd"); a.locator("#wok").click()
        a.locator("label.m", has_text="Wally Walkin").locator("button.mv").click()
        a.locator("#movep [data-to]:not([data-to=new])").last.click()
        assert not a.locator("#movep").is_visible()
        # the sheet closes with Escape and does not move anyone
        a.locator("label.m", has_text=who).locator("button.mv").click(); a.keyboard.press("Escape"); assert not a.locator("#movep").is_visible()
        assert a.evaluate("document.documentElement.scrollWidth") <= 390
        b.close()
    assert not errs, errs
    print("move check ok")
finally:
    srv.terminate(); srv.wait()
