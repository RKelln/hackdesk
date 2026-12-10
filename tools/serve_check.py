"""Two desks against a running `hackdesk serve --dev`: sign-in, sync both ways, walk-in, undo, merge,
and a dropped connection that recovers.
  CHROME_PATH=... uv run --with playwright python tools/serve_check.py http://127.0.0.1:8080 PASSPHRASE"""
import os, re, sys
from playwright.sync_api import sync_playwright

url, pw = sys.argv[1], sys.argv[2]
errs = []

def here(pg):
    return int(re.match(r"(\d+) here of", pg.inner_text("#count")).group(1))

def wait_here(pg, n, secs=8):
    for _ in range(secs * 10):
        try:
            if here(pg) == n: return
        except Exception: pass
        pg.wait_for_timeout(100)
    raise AssertionError(f"expected {n} here, saw {pg.inner_text('#count')}")

def desk(b):
    ctx = b.new_context(); pg = ctx.new_page()
    pg.on("pageerror", lambda e: errs.append(str(e)))
    pg.on("console", lambda m: errs.append(m.text) if m.type == "error" and "401" not in m.text and "Failed to load resource" not in m.text else None)
    pg.goto(url + "/staff")
    assert pg.is_visible("#lock") and "Fakelee" not in pg.content()
    assert pg.get_attribute("#pass", "type") == "password"
    pg.check("#showpass"); assert pg.get_attribute("#pass", "type") == "text"
    pg.uncheck("#showpass"); assert pg.get_attribute("#pass", "type") == "password"
    pg.fill("#pass", "wrong-wrong-wrong"); pg.click("#unlock")
    pg.locator("#lockmsg", has_text="did not open").wait_for()
    pg.fill("#pass", pw); pg.click("#unlock")
    pg.wait_for_selector("#lock", state="hidden")
    return ctx, pg

with sync_playwright() as p:
    b = p.chromium.launch(executable_path=os.environ.get("CHROME_PATH"))
    ca, a = desk(b); cb, bb = desk(b)
    assert not a.is_visible("#deskpanel") and not a.is_visible("#reset")
    assert here(a) == 0 and here(bb) == 0
    # A ticks one person; B sees it
    a.locator('#teams input[data-id]').first.check()
    wait_here(a, 1); wait_here(bb, 1)
    assert "Shared with the other desks" in a.inner_text("#net")
    # B adds a walk-in; A sees the count go up
    bb.fill("#wn", "Wally Walkin"); bb.click("#wadd"); bb.click("#wok")
    wait_here(bb, 2); wait_here(a, 2)
    assert "Wally Walkin" in a.inner_text("#teams")
    # B unticks the person (a mistake fixed); A follows
    bb.locator('#teams input[data-id]:checked').first.click()
    wait_here(bb, 1); wait_here(a, 1)
    # a dropped connection: A ticks while offline, the tick is kept and sent when it is back
    ca.set_offline(True)
    a.locator('#teams input[data-id]:not(:checked)').first.click()
    a.wait_for_timeout(4500)
    assert "No connection" in a.inner_text("#net"), a.inner_text("#net")
    assert here(a) == 2 and here(bb) == 1
    ca.set_offline(False)
    wait_here(bb, 2, 10)
    assert "Shared with" in a.inner_text("#net")
    # a reload keeps nothing on the device: it comes back from the server
    a.reload(); a.fill("#pass", pw); a.click("#unlock"); a.wait_for_selector("#lock", state="hidden"); wait_here(a, 2)
    ls = a.evaluate("JSON.stringify(Object.keys(localStorage))")
    assert "checkin-board" not in ls, ls
    b.close()
assert not errs, errs
print("serve check ok")
