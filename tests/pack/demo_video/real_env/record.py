"""Browser actions of the test demo against a real environment: `lighthouse serve`.

The test starts the server and hands its URL in `DEMO_VIDEO_BASE_URL`. CI serves the embedded
placeholder page, a local build may serve the full UI: the steps only wait for `body`. The last
step writes to `DEMO_VIDEO_BADGE_PROBE` whether the page carries the badge of fictional data.
"""

import os
from pathlib import Path

from recorder import part, step


@part("serve")
def open_server(stage):  # noqa: ANN001
    stage.page.goto(os.environ["DEMO_VIDEO_BASE_URL"])


@step("serve-open")
def show_start_page(stage):  # noqa: ANN001
    stage.page.locator("body").wait_for()


@step("serve-look")
def look_at_server(stage):  # noqa: ANN001
    stage.page.locator("body").wait_for()
    if probe := os.environ.get("DEMO_VIDEO_BADGE_PROBE"):
        badge = stage.page.evaluate('() => document.getElementById("dv-fictional") !== null')
        Path(probe).write_text("present" if badge else "absent", encoding="utf-8")
