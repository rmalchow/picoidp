#!/usr/bin/env python3
"""The reference page's screenshot check: `development/dev ui-check` (openspec reference-screenshots).

Runs in the image of development/reference-shots/Dockerfile, with the repository mounted read-only. It opens the
reference page (the Angular app `reference`, served by `ng serve reference` on the host; --url) in Chromium at 320, 768
and 1280 px, in the light and the dark theme (data-theme set on <html>), and writes six pictures to --out. Each picture
is compared byte for byte with the file of the same name in --baseline. Exit 1 on any difference or missing baseline file.

  shots.py [--url URL] [--update-baseline] [--out DIR] [--baseline DIR]

--update-baseline rewrites the baseline from this run. Only that flag ever writes to the baseline folder.
"""

import argparse
import pathlib
import shutil
import sys

from playwright.sync_api import sync_playwright

ROOT = pathlib.Path(__file__).resolve().parents[2]
DEFAULT_URL = "http://localhost:4440/"
WIDTHS = (320, 768, 1280)
THEMES = ("light", "dark")
HEIGHT = 900


def capture(browser, url, theme, width, target):
    page = browser.new_page(viewport={"width": width, "height": HEIGHT}, color_scheme=theme, device_scale_factor=1)
    try:
        page.goto(url)
        page.wait_for_selector("idp-reference kit-user-menu .who")
        page.evaluate("theme => document.documentElement.setAttribute('data-theme', theme)", theme)
        page.evaluate("() => document.fonts.ready.then(() => true)")
        page.screenshot(path=str(target), full_page=True, animations="disabled", caret="hide")
    finally:
        page.close()


def main():
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--url", default=DEFAULT_URL, help="the reference page's dev URL (ng serve reference)")
    parser.add_argument("--update-baseline", action="store_true", help="rewrite the baseline from this run")
    parser.add_argument("--out", type=pathlib.Path, default=ROOT / "development" / "reference-shots" / "out")
    parser.add_argument("--baseline", type=pathlib.Path, default=ROOT / "development" / "reference-shots" / "baseline")
    args = parser.parse_args()

    names = [f"{theme}-{width}.png" for theme in THEMES for width in WIDTHS]
    args.out.mkdir(parents=True, exist_ok=True)
    with sync_playwright() as pw:
        browser = pw.chromium.launch()
        try:
            for theme in THEMES:
                for width in WIDTHS:
                    capture(browser, args.url, theme, width, args.out / f"{theme}-{width}.png")
        finally:
            browser.close()

    if args.update_baseline:
        args.baseline.mkdir(parents=True, exist_ok=True)
        for name in names:
            shutil.copyfile(args.out / name, args.baseline / name)
        print(f"reference screenshots: baseline of {len(names)} pictures written to {args.baseline}")
        return 0

    failures = []
    for name in names:
        accepted = args.baseline / name
        if not accepted.exists():
            failures.append(f"no baseline for {name}")
        elif accepted.read_bytes() != (args.out / name).read_bytes():
            failures.append(f"changed: {name}")
    if failures:
        for line in failures:
            print(line, file=sys.stderr)
        print(f"reference screenshots: {len(failures)} of {len(names)} differ from the baseline; pictures in {args.out}. "
              "Fix the rule, or run development/dev ui-check --update-baseline if the look is meant to change.",
              file=sys.stderr)
        return 1
    print(f"reference screenshots: {len(names)} pictures match the baseline")
    return 0


if __name__ == "__main__":
    sys.exit(main())
