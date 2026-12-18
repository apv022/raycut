"""Optional integration test. Run from checkout after building raycut."""

import os, tempfile, subprocess as sp, json, pathlib, shutil
from verify import verify, motion
from playwright.sync_api import sync_playwright

P = pathlib.Path
base = P(tempfile.mkdtemp())
os.environ["HOME"] = str(base)
root = base / "Projects/RayCut"
project = root / "Morning"


def cli(*args):
    r = json.loads(sp.check_output(["./raycut", *args]))
    assert not r.get("Error"), r
    return r


def start(*args):
    global server
    server = sp.Popen(["./raycut", *args], stdout=sp.PIPE, text=True)
    page.goto(server.stdout.readline().strip())
    wait()


def wait():
    page.locator("body:not(.busy)").wait_for()
    msg = page.locator("#status").inner_text()
    if msg and not (msg.startswith("Saved") or msg.endswith(".mp4")):
        raise Exception(msg)


def click(sel):
    page.locator(sel).click(timeout=4000)
    wait()


def fill(sel, value):
    page.locator(sel).fill(str(value))


def play():
    page.wait_for_timeout(750)
    assert page.locator("video").evaluate("v=>v.currentTime") > 0
    page.locator("video").evaluate("(v)=>{v.pause();v.currentTime=1.6}")
    page.wait_for_timeout(300)


with sync_playwright() as pw:
    browser = pw.chromium.launch(
        executable_path="/usr/bin/chromium", args=["--no-sandbox"]
    )
    page = browser.new_page(viewport={"width": 1440, "height": 990})
    page.on("pageerror", lambda e: print(e, flush=True))
    page.on("dialog", lambda d: d.accept("First light"))
    try:
        start()
        assets = base / "assets"
        assets.mkdir()

        def make(*args):
            sp.check_call(["ffmpeg", "-v", "error", *args])

        for c in ["19446b", "b34337", "147452"]:
            make(
                "-f",
                "lavfi",
                "-i",
                f"color=0x{c}:s=640x360:r=25:d=2,drawgrid=w=50:h=50:t=1:c=white@0.09",
                "-f",
                "lavfi",
                "-i",
                "sine=frequency=220:duration=2",
                "-c:v",
                "libx264",
                "-c:a",
                "aac",
                assets / (c + ".mp4"),
            )
        make("-f", "lavfi", "-i", "sine=frequency=880:duration=7", assets / "music.wav")
        make(
            "-f",
            "lavfi",
            "-i",
            "testsrc=size=320x240",
            "-frames:v",
            "1",
            assets / "still.png",
        )
        fill("input", "Morning")
        click("form button")
        files = ["19446b.mp4", "b34337.mp4", "147452.mp4", "music.wav"]
        page.locator("input[type=file]").set_input_files(
            [str(assets / x) for x in files]
        )
        wait()
        for i in range(3):
            click(f'[data-add="{i}"]')
        click("#left")
        click('[data-music="3"]')
        fill("#fade", 0.4)
        click("#apply")
        click("#lower")
        fill("#text", "FIRST LIGHT")
        fill("#ToX", 0.7)
        fill("#ToScale", 1.2)
        click("#apply")
        click("#rename")
        click("#preview")
        play()
        page.screenshot(path="evidence/editor.png", full_page=True)
        server.terminate()
        server.wait()
        start()
        page.screenshot(path="evidence/projects.png")
        click("[data-open]")
        click("#export")
        play()
        path = P(page.locator("#status").inner_text())
        assert path.is_file() and path.parent == project / "exports"
        shutil.copy(path, "evidence/morning.mp4")
        r = cli(project, "inspect")
        assert [x["Asset"] for x in r["Project"]["Video"]] == [0, 2, 1]
        assert r["Revision"] in path.name or r["Revision"][:12] in path.name
        verify(path, 1280, 720, 150)
        motion(path)
        r = cli(
            project,
            "edit",
            '{"Op":"trim","Track":"Video","Index":1,"Clip":{"In":5,"Frames":30}}',
        )
        page.reload()
        wait()
        click("[data-open]")
        assert "1.2s" in page.locator("[data-track=Video]").nth(1).inner_text()
        assert r["Revision"][:12] in page.content()
        click("#preview")
        play()
        page.screenshot(path="evidence/cli-edit.png", full_page=True)
        verify(page.locator("#status").inner_text(), 640, 360, 130)
        click("#back")
        click("[data-hide]")
        assert (project / "project.json").is_file()
        click("[data-open]")
        server.terminate()
        server.wait()
        other = base / "Elsewhere/Existing"
        cli(other, "init")
        shutil.copy(assets / "still.png", other)
        cli(other, "import", "still.png")
        cli(
            other,
            "edit",
            '{"Op":"insert","Track":"Video","Clip":{"Asset":0,"Frames":25,"Gain":1}}',
        )
        cli(other, "edit", '{"Op":"aspect","Aspect":"9:16"}')
        before = (other / "project.json").read_bytes()
        start(other, "serve")
        click("[data-open]")
        click("#export")
        assert (
            before == (other / "project.json").read_bytes()
            and not (root / "Existing").exists()
        )
        verify(page.locator("#status").inner_text(), 720, 1280, 25)
        print("PASS", base, path, page.locator("#status").inner_text())
    finally:
        server.terminate()
        server.wait()
        browser.close()
