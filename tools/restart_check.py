"""A desk keeps its ticks across a server restart (sessions are lost), and shows the team number.
   Starts and stops its own server.
   CHROME_PATH=... uv run --with playwright python tools/restart_check.py BIN CONFIG_DIR"""
import os, re, subprocess, sys, tempfile, time, json, urllib.request
from playwright.sync_api import sync_playwright

BIN, CFG = sys.argv[1], sys.argv[2]
PW, PORT = "restart-test-pass-1", "18082"
data = tempfile.mkdtemp()
def start():
    p = subprocess.Popen([BIN, "serve", "--dev", "--listen", "127.0.0.1:" + PORT, "--data", data, "--event", CFG + "/event.json", "--roster", CFG + "/roster.json", "--teams", CFG + "/teams.json"], env={**os.environ, "HACKDESK_STAFF_PASSPHRASE": PW}, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    for _ in range(50):
        try: urllib.request.urlopen("http://127.0.0.1:" + PORT + "/"); return p
        except Exception: time.sleep(0.1)
    raise SystemExit("server did not start")
srv = start(); errs = []
try:
    with sync_playwright() as pw:
        b = pw.chromium.launch(executable_path=os.environ.get("CHROME_PATH")); pg = b.new_page()
        pg.on("pageerror", lambda e: errs.append(str(e)))
        pg.goto("http://127.0.0.1:" + PORT + "/staff")
        pg.fill("#pass", PW); pg.click("#unlock"); pg.wait_for_selector("#lock", state="hidden")
        names = json.load(open(CFG + "/roster.json"))
        # check a person in by search: a big team number appears
        pg.fill("#q", names[0]["name"].split()[0]); pg.locator("[data-in]").first.click()
        told = pg.inner_text("#told"); assert re.search(r"Team \d+", told), told
        assert "1 here" in pg.inner_text("#count") or pg.inner_text("#count").startswith("1")
        pg.wait_for_timeout(500)
        srv.terminate(); srv.wait()
        pg.locator('#teams input[data-id]:not(:checked)').first.click()   # ticked while the server is down
        pg.wait_for_timeout(4000); assert "No connection" in pg.inner_text("#net")
        srv = start()                                                      # back, but every session is gone
        pg.locator("#lockmsg", has_text="signed out").wait_for(timeout=10000)
        pg.fill("#pass", PW); pg.click("#unlock"); pg.wait_for_selector("#lock", state="hidden")
        for _ in range(60):
            if pg.inner_text("#count").startswith("2 here") and "Shared" in pg.inner_text("#net"): break
            pg.wait_for_timeout(200)
        assert pg.inner_text("#count").startswith("2 here"), pg.inner_text("#count")
        b.close()
finally:
    srv.terminate()
log = open(data + "/state.jsonl").read()
assert log.count('"type":"arrive"') == 2, log
assert not errs, errs
print("restart check ok")
