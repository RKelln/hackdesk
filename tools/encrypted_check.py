"""Dev check for an encrypted board: wrong passphrase refused, right one opens it.
   CHROME_PATH=... uv run --with playwright python tools/encrypted_check.py enc.html PASSPHRASE"""
import os,sys
from playwright.sync_api import sync_playwright
path,pw=sys.argv[1],sys.argv[2]; errs=[]
with sync_playwright() as p:
    b=p.chromium.launch(executable_path=os.environ["CHROME_PATH"]); pg=b.new_page()
    pg.on("pageerror",lambda e:errs.append(str(e)))
    pg.goto("file://"+path)
    assert pg.is_visible("#lock") and not pg.is_visible("#count")
    pg.fill("#pass","wrong-pass"); pg.click("#unlock"); pg.locator('#lockmsg', has_text='did not open').wait_for()
    pg.fill("#pass",pw); pg.click("#unlock"); pg.wait_for_selector("#lock",state="hidden")
    t=pg.inner_text("#count"); assert "here of" in t, t
    pg.locator('#teams input[data-id]').first.check(); assert pg.inner_text("#count").startswith("1 here"),pg.inner_text("#count")
    b.close()
assert not errs,errs; print("encrypted board ok")
