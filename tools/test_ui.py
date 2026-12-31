"""End-to-end UI test, using a disposable copy of the example INIs."""
import argparse
import json
import re
import shutil
import subprocess
import tempfile
from contextlib import contextmanager
from pathlib import Path

from playwright.sync_api import expect, sync_playwright

PROJECT = Path(__file__).resolve().parents[1]
parser = argparse.ArgumentParser()
parser.add_argument("--url-file", type=Path)
parser.add_argument("--binary", type=Path)
parser.add_argument("--wine", action="store_true", help="Run a Windows build using wine64 on Linux")
parser.add_argument("--chrome", default=shutil.which("chromium") or shutil.which("google-chrome"))
parser.add_argument("--screens", type=Path, default=PROJECT / "out/screens")
args = parser.parse_args()
args.screens.mkdir(parents=True, exist_ok=True)


@contextmanager
def server():
    if args.url_file:
        yield args.url_file.read_text().strip()
        return
    binary = args.binary or PROJECT / "out/ZZZHashHelper"
    cmd = (["wine64"] if args.wine else []) + [str(binary.resolve()), "ui", "-no-browser"]
    with subprocess.Popen(cmd, cwd=PROJECT,
                          stdout=subprocess.PIPE, text=True, encoding="utf-8") as proc:
        try:
            for s in proc.stdout:
                if s.startswith("http://127.0.0.1:"):
                    yield s.strip()
                    break
            else:
                raise RuntimeError("No local session")
        finally:
            if proc.poll() is None:
                proc.terminate()
                proc.wait(timeout=10)


def app_path(p):
    return "Z:" + str(p.resolve()).replace("/", chr(92)) if args.wine else str(p.resolve())


def ini_bytes(folder):
    return {p.relative_to(folder): p.read_bytes() for p in folder.rglob("*.ini")}


def test(url, tmp):
    temp = Path(tmp)
    mods = temp / "中文 模组" / "Mods"
    shutil.copytree(PROJECT / "examples/Mods", mods)
    original = ini_bytes(mods)
    errors = []
    with sync_playwright() as pw:
        browser = pw.chromium.launch(executable_path=args.chrome, headless=True)
        ctx = browser.new_context(viewport={"width": 1360, "height": 900}, locale="zh-CN")
        page = ctx.new_page()
        page.on("pageerror", lambda e: errors.append(str(e)))
        page.on("console", lambda msg: errors.append(msg.text) if msg.type == "error" and "400 (Bad Request)" not in msg.text else None)
        loc = page.locator
        click = page.click
        def shot(name):
            page.screenshot(path=args.screens / (name + ".png"), full_page=True, animations="disabled")
        page.goto(url)
        expect(loc("#catalogDate")).to_contain_text("/")
        assert "#" not in page.url
        page.fill("#root", "")
        shot("home")
        click("#demo")
        expect(loc("#results .dataRow")).to_have_count(6)
        expect(loc("#actions")).to_be_hidden()
        click('[data-row="6"] .openDetail button')
        expect(loc(".detail")).to_contain_text("59094")
        shot("demo")
        click("#leaveDemo")
        page.fill("#root", app_path(mods))
        click("#scan")
        expect(loc("#results .dataRow")).to_have_count(6)
        expect(loc("#selected")).to_contain_text("已选 3 条")
        assert original == ini_bytes(mods)
        assert not (mods / "DISABLED_ZZZHashBackups").exists()
        shot("review")
        click('[data-filter="review"]')
        expect(loc("#results .dataRow")).to_have_count(1)
        expect(loc("#all")).to_be_disabled()
        page.check('[data-check="6"]')
        expect(loc(".detail")).to_contain_text("match_index_count")
        expect(loc("#selected")).to_contain_text("已选 4 条")
        click("#apply")
        expect(loc("#proceed")).to_be_disabled()
        expect(loc("#dialogContent")).to_contain_text("筛选")
        click("#cancel")
        page.uncheck('[data-check="6"]')
        click('[data-filter="all"]')
        page.fill("#find", "安比")
        expect(loc("#results .dataRow")).to_have_count(2)
        page.uncheck("#all")
        expect(loc("#selected")).to_contain_text("已选 2 条")
        page.check("#all")
        click("#scope")
        expect(loc("#selected")).to_contain_text("已选 1 条")
        page.fill("#find", "")
        page.check("#all")
        with page.expect_download() as download:
            click("#export")
        report = json.loads(download.value.path().read_text(encoding="utf-8"))
        assert len(report["rows"]) == 6 and "root" not in report and len(report["selectedIds"]) == 3
        assert "note" not in report["source"] and "id" not in report and "notices" not in report
        click("#apply")
        expect(loc("#proceed")).to_be_enabled()
        expect(loc("#dialogTitle")).to_contain_text("2 个文件")
        shot("confirm")
        click("#proceed")
        expect(loc("#success")).to_be_visible()
        assert original != ini_bytes(mods)
        assert (mods / "示例/蕾米埃尔.ini").read_bytes() == original[Path("示例/蕾米埃尔.ini")]
        click("#seeHistory")
        expect(loc(".batch")).to_have_count(1)
        shot("backup")
        click("[data-restore]")
        click("#proceed")
        expect(loc(".batch .restored")).to_be_visible()
        assert original == ini_bytes(mods)
        click('[data-view="library"]')
        expect(loc("#profiles button")).not_to_have_count(0)
        page.fill("#catalogQuery", "4f4a54f0")
        expect(loc("#agent")).to_have_text("艾莲")
        expect(loc("#values")).to_contain_text("ed9cb852")
        page.fill("#catalogQuery", "艾莲")
        shot("library")
        page.fill("#catalogQuery", "安比")
        expect(loc("#agent")).to_have_text("安比")
        click('[data-view="repair"]')
        click('[data-mode="local"]')
        sample = temp / "local"
        shutil.copytree(PROJECT / "examples/LocalMods", sample)
        page.fill("#root", app_path(sample))
        for attr in ("old", "new"):
            page.fill("#" + attr, app_path(PROJECT / "examples" / attr))
        click("#scan")
        expect(loc("#results .dataRow")).to_have_count(3)
        page.check('[data-check="2"]')
        click("#apply")
        page.check("#confirmReview")
        click("#proceed")
        expect(loc("#success")).to_be_visible()
        changed = (sample / "Example.ini").read_text(encoding="utf-8")
        assert "bbbbbbbb" in changed and "135" in changed and "= 90" in changed
        assert "11111111" in changed and "33333333" in changed
        click('[data-mode="reference"]')
        page.fill("#root", app_path(mods))
        page.fill("#reference", app_path(PROJECT / "examples/Reference"))
        click("#scan")
        expect(loc("#results .review")).to_have_count(1)
        expect(loc("#results")).to_contain_text("496a781d")
        expect(loc("#apply")).to_be_disabled()
        click('[data-mode="frame"]')
        capture=temp / "FrameAnalysis-模拟"
        capture.mkdir()
        for slot,h in (("ib","5c0240db"),("vb2","313933a0"),("vb1","faded001")):
            (capture / f"000111-{slot}={h}-vs=e8425f64cfb887cd.txt").touch()
        page.fill("#root", app_path(mods))
        page.fill("#frame",app_path(capture))
        click("#scan")
        expect(loc("#results .review")).to_have_count(1)
        expect(loc("#results")).to_contain_text("faded001")
        expect(loc("#apply")).to_be_disabled()
        click('[data-mode="manual"]')
        page.fill("#root", app_path(mods))
        page.set_input_files("#csv", str(PROJECT / "examples/rules.csv"))
        expect(loc("#rules")).to_have_value(re.compile(".*39538886.*", re.S))
        click("#scan")
        expect(loc("#results .review")).to_have_count(2)
        expect(loc("#apply")).to_be_disabled()
        click('[data-mode="library"]')
        page.fill("#root","")
        for width,height in ((1024,768),(820,900),(460,840),(375,812),(320,630)):
            page.set_viewport_size({"width":width,"height":height})
            for which in ("home","demo"):
                if which=="demo":
                    click("#demo")
                    expect(loc("#results .dataRow")).to_have_count(6)
                assert page.evaluate("document.documentElement.scrollWidth<=window.innerWidth"), (width,which)
                if which=="demo":
                    assert page.evaluate("document.querySelector('.repairs').getBoundingClientRect().width <= window.innerWidth+1")
                if width in (1024,375):
                    shot(which+str(width))
                if which=="demo":
                    click("#leaveDemo")
        click('[data-view="d3dx"]')
        manager = temp / "d3dxSkinManage"
        (manager / "home/绝区零/classification").mkdir(parents=True)
        (manager / "home/绝区零/work/Mods").mkdir(parents=True)
        (manager / "d3dxSkinManage.exe").write_bytes(b"fixture")
        page.set_viewport_size({"width": 1360, "height": 900})
        shot("manager")
        click('[data-view="repair"]')
        page.fill("#root", app_path(manager / "home/绝区零/work/Mods"))
        click('[data-view="d3dx"]')
        expect(loc("#managerPath")).to_have_value(app_path(manager))
        expect(loc("#profileList")).to_contain_text("绝区零")
        assert not (manager / "plugins").exists()
        click("#installSlots")
        click("#cancel")
        assert not (manager / "plugins").exists()
        click("#installSlots")
        click("#proceed")
        expect(loc("#managerState")).to_have_text("已安装 ZZZSlots")
        plugin = manager / "plugins/ZZZSlots"
        for f in ["description.txt", "main.py", "agents.json"]:
            assert (plugin/f).read_bytes() == (PROJECT/"plugins/ZZZSlots"/f).read_bytes()
        (plugin/"main.py").write_bytes(b"custom")
        click("#detectSlots")
        expect(loc("#managerState")).to_contain_text("已有其他版本")
        expect(loc("#installSlots")).to_be_hidden()
        for width in [320, 390, 840, 900, 1024, 1100]:
            page.set_viewport_size({"width":width,"height":820})
            assert page.evaluate("document.documentElement.scrollWidth<=window.innerWidth"), width
        click("#help")
        expect(loc("#dialogTitle")).to_contain_text("使用说明")
        click("#proceed")
        click("#exit")
        click("#proceed")
        expect(loc("#ended")).to_be_visible()
        browser.close()
    assert not errors, errors
    print("UI OK: demo, table, filters, review gate, JSON export, write, history, undo, library, local comparison, reference Mod, FrameAnalysis, CSV, D3dx detection and installation, viewport checks, exit")


if __name__ == "__main__":
    (PROJECT / "out").mkdir(exist_ok=True)
    with tempfile.TemporaryDirectory(dir=PROJECT / "out") as tmp, server() as address:
        test(address, tmp)
