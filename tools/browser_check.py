"""Drive a built board in a real browser (a dev check, not part of `go test`).
   CHROME_PATH=/path/to/chrome uv run --with playwright python tools/browser_check.py board.html [shot.png]
Works on any board; the sample from testdata/ is fine."""
import os, re, sys
from playwright.sync_api import sync_playwright

path = sys.argv[1]
shot = sys.argv[2] if len(sys.argv) > 2 else None
errors = []
here = lambda pg: int(re.match(r"(\d+) here of", pg.inner_text("#count")).group(1))
with sync_playwright() as p:
    b = p.chromium.launch(executable_path=os.environ.get("CHROME_PATH"))
    pg = b.new_page(viewport={"width": 1100, "height": 900})
    pg.on("console", lambda m: errors.append(m.text) if m.type == "error" else None)
    pg.on("pageerror", lambda e: errors.append(str(e)))
    pg.goto("file://" + path)
    first = pg.inner_text("#count")
    m = re.match(r"0 here of (\d+) expected · (\d+) seats free for walk-ins", first)
    assert m, first
    total = int(m.group(1))
    boxes = pg.locator('#teams input[data-id]')
    assert boxes.count() == total, (boxes.count(), total)
    # tick everyone on the first team: it stops being short
    pg.locator('#teams .team').first.locator('input[data-id]').first.check()
    assert pg.inner_text("#count").startswith("1 here of"), pg.inner_text("#count")
    pg.reload()
    assert pg.inner_text("#count").startswith("1 here of"), "ticks did not survive a reload"
    # find by name and merge suggestions
    pg.click("#suggest")
    assert pg.inner_text("#merges").strip() != ""
    # walk-in lands somewhere and the seat count drops by one
    seats = int(re.search(r"(\d+) seats free", pg.inner_text("#count")).group(1))
    pg.fill("#wn", "Walk In Person")
    pg.click("#wadd"); pg.click("#wok")
    seats2 = int(re.search(r"(\d+) seats free", pg.inner_text("#count")).group(1))
    assert seats2 == seats - 1, (seats, seats2)
    # copy for another desk, paste into a fresh browser context
    pg.context.grant_permissions(["clipboard-read", "clipboard-write"])
    pg.click("#share")
    desk = pg.evaluate("navigator.clipboard.readText()")
    assert desk.startswith("DESK "), desk
    pg2 = b.new_context().new_page()
    pg2.goto("file://" + path)
    pg2.fill("#paste", desk); pg2.click("#addpaste")
    assert "new arrival" in pg2.inner_text("#pres"), pg2.inner_text("#pres")
    assert pg2.inner_text("#count").startswith("2 here of"), pg2.inner_text("#count")
    # the arrivals text for an assistant never holds a name
    pg.click("#copy")
    clip = pg.evaluate("navigator.clipboard.readText()")
    assert clip.startswith("arrived:") and "Walk" not in clip, clip
    # a walk-in with the name of a registered person who is not here yet: offered them first, but a walk-in is
    # always a new person if that is what the desk says; two walk-ins with the same name are two people
    cb = pg.locator('#teams .team input[data-id]:not(:checked)').first
    same = cb.locator("xpath=..").locator(".n").evaluate("e => e.firstChild.textContent.trim()")
    before = here(pg)
    pg.fill("#wn", same); pg.click("#wadd")
    assert "A registered person has this name" in pg.inner_text("#wres"), pg.inner_text("#wres")
    pg.click("#wok")                                   # someone else with the same name
    assert here(pg) == before + 1
    pg.fill("#wn", same); pg.click("#wadd"); pg.click("#wok")   # and another
    assert here(pg) == before + 2, (here(pg), before)
    pg.fill("#wn", same); pg.click("#wadd"); pg.locator("[data-that]").first.click()   # now it is them
    assert here(pg) == before + 3 and "Checked in" in pg.inner_text("#wres")
    # more words than the roster has: "Cy Smith" at the desk for someone listed as "Cy". Find someone falls
    # back to whole words, and the walk-in step offers them, so the desk does not add them twice
    cb = pg.locator('#teams .team input[data-id]:not(:checked)').first
    name = cb.locator("xpath=..").locator(".n").evaluate("e => e.firstChild.textContent.trim()")
    longer = name.split()[0] + " Qzxwv"
    pg.fill("#q", longer)
    hits = pg.inner_text("#hits")
    assert "No exact match" in hits and name in hits, hits
    pg.fill("#q", name.split()[-1].upper())            # part of a name, any case
    assert name in pg.inner_text("#hits"), pg.inner_text("#hits")
    pg.fill("#q", "Qzxwv Vwxzq")
    assert "No match" in pg.inner_text("#hits"), pg.inner_text("#hits")
    pg.fill("#q", "")
    before = here(pg)
    pg.fill("#wn", longer); pg.click("#wadd")
    assert "share a word" in pg.inner_text("#wres") and name in pg.inner_text("#wres"), pg.inner_text("#wres")
    pg.locator("[data-that]").filter(has_text="That is them").first.click()
    assert here(pg) == before + 1 and "Checked in" in pg.inner_text("#wres")
    if shot:
        pg.screenshot(path=shot, full_page=True)
    b.close()
assert not errors, errors
print("browser check ok")
