#!/usr/bin/env python3
"""README screenshots: each page in light (top-left) and dark (bottom-right), split on the diagonal."""
import argparse
import os
import tempfile
from pathlib import Path

from PIL import Image, ImageDraw
from playwright.sync_api import sync_playwright

SUPERSAMPLE = 2
LINE_COLOR = (128, 128, 128)
NO_MOTION = "*,*::before,*::after{transition:none!important;animation:none!important;caret-color:transparent!important}"


def pages(task: str, user_id: str) -> dict[str, tuple[str, bool, bool]]:
    key, num = task.rsplit("-", 1)
    return {
        "dashboard": ("/dashboard", True, False),
        "task": (f"/projects/{key}/tasks/{num}", False, False),
        "board": (f"/projects/{key}?tab=board", False, False),
        "stats": (f"/projects/{key}?tab=stats", False, False),
        "workflow": (f"/projects/{key}?tab=workflow", False, False),
        "graph": ("/graph?state_types=&users=demo&projects=ENG10", False, True),
        "profile": (f"/profile/{user_id}", False, False),
        "pomodoro": ("/pomodoro", False, False),
    }


def sign_in(page, base: str, email: str, password: str) -> str:
    page.goto(f"{base}/signin", wait_until="networkidle")
    page.fill("#identifier", email)
    page.fill("#password", password)
    with page.expect_response(lambda r: r.url.endswith("/api/v1/signin")) as resp:
        page.click("button[type=submit]")
    page.wait_for_url(lambda url: "/signin" not in url)
    return resp.value.json()["user"]["id"]


def capture(page, url: str, assistant: bool, run_graph: bool, mode: str, out: Path) -> None:
    page.emulate_media(color_scheme=mode, reduced_motion="reduce")
    page.evaluate(
        "([mode, open]) => { localStorage.setItem('bureaucat-color-mode', mode); localStorage.setItem('bureaucat.workspaceSwitcherHintSeen', '1'); sessionStorage.setItem('bureaucat:assistant-open', open ? '1' : '0') }",
        [mode, assistant],
    )
    page.goto(url, wait_until="networkidle")
    page.add_style_tag(content=NO_MOTION)
    if run_graph:
        page.get_by_role("button", name="Run", exact=True).click()
        page.wait_for_selector(".vue-flow__node", timeout=60_000)
        page.wait_for_load_state("networkidle")
    page.wait_for_timeout(1000)
    page.screenshot(path=out)


def stitch(light: Path, dark: Path, out: Path) -> None:
    a, b = Image.open(light).convert("RGB"), Image.open(dark).convert("RGB")
    w, h = a.size
    big = (w * SUPERSAMPLE, h * SUPERSAMPLE)
    mask = Image.new("L", big, 0)
    ImageDraw.Draw(mask).polygon([(0, 0), (big[0], 0), (0, big[1])], fill=255)
    line = Image.new("L", big, 0)
    ImageDraw.Draw(line).line([(big[0], 0), (0, big[1])], fill=255, width=SUPERSAMPLE)
    img = Image.composite(a, b, mask.resize((w, h), Image.Resampling.LANCZOS))
    img.paste(LINE_COLOR, (0, 0, w, h), line.resize((w, h), Image.Resampling.LANCZOS))
    img.save(out, optimize=True)


def main() -> None:
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--task", default="ENG1-22", help="KEY-N of a task with subtasks and blockers, in a project with a workflow; its project is used for the board, stats and workflow shots")
    p.add_argument("--base-url", default="http://localhost:1341")
    p.add_argument("--width", type=int, default=1600, help="Viewport width in CSS pixels")
    p.add_argument("--height", type=int, default=1000, help="Viewport height in CSS pixels")
    p.add_argument("--scale", type=float, default=3, help="Device pixel ratio; output is width*scale x height*scale")
    p.add_argument("--out", default="docs/screenshots", type=Path)
    p.add_argument("--email", default=os.getenv("DEMO_USER_EMAIL", "demo@example.com"))
    p.add_argument("--password", default=os.getenv("DEMO_USER_PASSWORD", "password"))
    args = p.parse_args()
    args.out.mkdir(parents=True, exist_ok=True)

    with sync_playwright() as pw, tempfile.TemporaryDirectory() as tmp:
        browser = pw.chromium.launch()
        page = browser.new_page(viewport={"width": args.width, "height": args.height}, device_scale_factor=args.scale)
        user_id = sign_in(page, args.base_url, args.email, args.password)
        for name, (path, assistant, run_graph) in pages(args.task, user_id).items():
            shots = {}
            for mode in ("light", "dark"):
                shots[mode] = Path(tmp) / f"{name}-{mode}.png"
                capture(page, args.base_url + path, assistant, run_graph, mode, shots[mode])
            stitch(shots["light"], shots["dark"], args.out / f"{name}.png")
            print(f"saved {args.out / name}.png")
        browser.close()


if __name__ == "__main__":
    main()
