"""Browser actions of the example platform demo: a fictional form, database and dashboard.

All text is in `story.md`; this file only acts in the browser and points at the elements that
get a frame. The three systems are views of one local page, `site/index.html`, chosen by the
part of the URL after `#`. The dashboard takes a moment to catch up after the link is back:
that wait is cut from the video (`stage.wait_cut`), so the engine adds the real total duration
at the end.
"""

from pathlib import Path

from recorder import part, step

SITE = "site/index.html"
# How long the dashboard needs after the link is back; the page itself takes 1.5 s.
SYNC_SECONDS = 2.0


def _open(stage, view):  # noqa: ANN001
    url = (Path(__file__).resolve().parent / SITE).as_uri()
    stage.page.goto(f"{url}#{view}")


@part("form")
def open_form(stage):  # noqa: ANN001
    _open(stage, "view=form")


@step("form-open")
def show_form(stage):  # noqa: ANN001
    stage.page.get_by_label("fte").wait_for()


@step("form-save", frames=["saved"])
def save_form(stage):  # noqa: ANN001
    stage.page.get_by_label("fte").fill("0,6")
    stage.page.get_by_role("button", name="Opslaan").click()
    return {"saved": stage.page.get_by_role("status")}


@part("db")
def open_database(stage):  # noqa: ANN001
    _open(stage, "view=db&fte=0,6")


@step("fte-before", frames=["fte-cell"])
def show_fte(stage):  # noqa: ANN001
    row = stage.page.get_by_role("row", name="100042")
    return {"fte-cell": row.get_by_role("cell").nth(2)}


@part("dash")
def open_dashboard(stage):  # noqa: ANN001
    _open(stage, "view=dash&fte=1,0&next=0,6&link=off")


@step("link-down", frames=["error"])
def refresh_without_link(stage):  # noqa: ANN001
    stage.page.get_by_role("button", name="Vernieuwen").click()
    return {"error": stage.page.get_by_role("alert")}


@step("link-restored", frames=["dash-fte"])
def restore_link(stage):  # noqa: ANN001
    stage.page.get_by_role("button", name="Koppeling herstellen").click()
    stage.wait_cut(SYNC_SECONDS)
    stage.page.get_by_text("Bijgewerkt").wait_for()
    return {"dash-fte": stage.page.get_by_test_id("dash-fte")}
