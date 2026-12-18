"""Take a path to a 5+ second landscape clip, e.g. MDN's CC0 flower.mp4."""

import json, os, subprocess as sp, sys, tempfile
from pathlib import Path
from playwright.sync_api import sync_playwright
from verify import verify

base = Path(tempfile.mkdtemp())
os.environ["HOME"] = str(base)
root = base / "SolDrive" / "Projects"
os.environ["RAYCUT_ROOT"] = str(root)
sources = []
for name, effect in [
    ("Bloom", "null"),
    ("Petals", "crop=iw*0.6:ih*0.6,scale=960:540"),
    ("Garden", "hflip,eq=saturation=0.7"),
]:
    out = base / (name + ".mp4")
    sp.check_call(
        [
            "ffmpeg",
            "-loglevel",
            "error",
            "-i",
            sys.argv[1],
            "-t",
            "4",
            "-vf",
            effect,
            "-an",
            "-c:v",
            "libx264",
            out,
        ]
    )
    sources.append(out)
wav = base / "Pulse.wav"
sp.check_call(
    [
        "ffmpeg",
        "-loglevel",
        "error",
        "-f",
        "lavfi",
        "-i",
        "sine=frequency=330:duration=12,volume=0.2+0.2*sin(3*t):eval=frame",
        wav,
    ]
)
sources.append(wav)


def cli(*args):
    return json.loads(sp.check_output(["./raycut", project, *args]))


def wait():
    page.locator("body:not(.busy)").wait_for()
    msg = page.locator("#status").inner_text()
    assert not msg or msg.startswith("Saved") or msg.endswith(".mp4"), msg


def click(sel):
    b = page.locator(sel)
    if touch:
        b.tap()
    else:
        b.click()
    wait()


def capture(name):
    page.evaluate("window.scrollTo(0,0)")
    page.wait_for_timeout(300)
    page.screenshot(path="evidence/" + name + ".png")


def widths():
    assert page.evaluate("document.documentElement.scrollWidth<=innerWidth")
    assert page.evaluate(
        """[...document.querySelectorAll('nav button')].every(b=>!b.offsetWidth||b.scrollWidth<=b.clientWidth+1)"""
    ), page.viewport_size


def play():
    page.wait_for_timeout(800)
    assert page.eval_on_selector("video", "v=>v.currentTime>0")
    page.eval_on_selector("video", "v=>{v.pause();v.currentTime=2}")
    page.wait_for_timeout(500)


with sync_playwright() as pw:
    browser = pw.chromium.launch(executable_path="/usr/bin/chromium")
    for device, w, h, touch in [
        ("desktop", 1440, 940, False),
        ("phone", 390, 844, True),
    ]:
        project = root / "Botanical study"
        server = sp.Popen(["./raycut"], stdout=sp.PIPE, text=True)
        url = server.stdout.readline().strip()
        page = browser.new_page(
            viewport=dict(width=w, height=h), is_mobile=touch, has_touch=touch
        )
        page.set_default_timeout(18000)
        errors = []
        page.on("pageerror", lambda e: errors.append(e))
        try:
            page.goto(url)
            wait()
            if not touch:
                page.fill("form input", project.name)
                click("form button")
                page.locator("input[type=file]").set_input_files(sources)
                wait()
                for i in range(3):
                    click(f'[data-add="{i}"]')
                click('[data-music="3"]')
                click("#lower")
                for id, value in dict(
                    text="In bloom",
                    start=0.4,
                    length=3.8,
                    FromX=0.05,
                    FromY=0.78,
                    FromScale=0.85,
                    FromOpacity=0.4,
                    ToX=0.16,
                    ToY=0.78,
                    ToScale=1.1,
                ).items():
                    page.fill("#" + id, str(value))
                click("#apply")
                click('[data-track=Video][data-i="0"]')
            else:
                click("[data-open]")
                click("#drawer")
                click("#hideRail")
            click("#preview")
            play()
            widths()
            capture("after-" + device)
            if touch:
                for ww, hh in [
                    (320, 620),
                    (360, 740),
                    (768, 1024),
                    (844, 390),
                    (390, 844),
                ]:
                    page.set_viewport_size(dict(width=ww, height=hh))
                    page.wait_for_timeout(200)
                    widths()
                click("#more")
                assert page.eval_on_selector(
                    "#tracks", "s=>s.scrollWidth>s.clientWidth"
                )
                click("#fit")
                click('[data-track=Video][data-i="0"]')
                click("#tools")
            else:
                page.locator('[data-track=Video][data-i="0"]').click(button="right")
            capture("tools-" + device)
            click("#toolsMenu [data-value=split]")
            assert len(cli("inspect")["Project"]["Video"]) == 4
            if touch:
                click("#undo")
            else:
                page.keyboard.press("Control+z")
                wait()
                page.keyboard.press("Alt+ArrowLeft")
                wait()
                assert cli("inspect")["Project"]["Video"][0]["Asset"] == 1
                page.keyboard.press("Control+z")
                wait()
            assert len(cli("inspect")["Project"]["Video"]) == 3
            click('[data-track=Video][data-i="0"]')
            page.fill("#length", "3")
            click("#apply")
            click("#export")
            verify(page.locator("#status").inner_text(), 1280, 720, 275)
            r = cli(
                "edit",
                '{"Op":"trim","Track":"Video","Index":0,"Clip":{"In":0,"Frames":100}}',
            )
            page.reload()
            wait()
            click("[data-open]")
            assert r["Revision"][:12] in page.content()
            assert page.input_value("#length") == "4"
            if touch:
                page.locator("input[type=file]").set_input_files(wav)
                wait()
                click('[data-music="4"]')
                assert len(cli("inspect")["Project"]["Music"]) == 2
            assert not errors, errors
            print(device, "PASS")
        finally:
            server.terminate()
            server.wait()
            page.close()
    browser.close()
