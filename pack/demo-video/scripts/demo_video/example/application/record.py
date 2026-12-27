"""Browser actions of the example application demo: a fictional timetable app.

All text is in `story.md`; this file only acts in the browser and points at the elements that
get a frame. The app is one local page, `site/index.html`; the part of the URL after `#` picks
the screen. An application demo has no overview of the engine: its first step shows the start
page, which shows the whole app.
"""

from pathlib import Path

from recorder import part, step

SITE = "site/index.html"


def _open(stage, view):  # noqa: ANN001
    url = (Path(__file__).resolve().parent / SITE).as_uri()
    stage.page.goto(f"{url}#view={view}")


@part("home")
def open_home(stage):  # noqa: ANN001
    _open(stage, "home")


@step("home-overview")
def show_home(stage):  # noqa: ANN001
    stage.page.get_by_role("table", name="weekrooster").wait_for()


@step("home-free", frames=["room-b2"])
def show_free_room(stage):  # noqa: ANN001
    return {"room-b2": stage.page.get_by_role("cell", name="B2 vrij")}


@part("plan")
def open_planner(stage):  # noqa: ANN001
    _open(stage, "plan")


@step("plan-form")
def fill_form(stage):  # noqa: ANN001
    stage.page.get_by_label("Vak").select_option("Statistiek")
    stage.page.get_by_label("Lokaal").select_option("B2")


@step("plan-save", frames=["lesson"])
def save_lesson(stage):  # noqa: ANN001
    stage.page.get_by_role("button", name="Opslaan").click()
    return {"lesson": stage.page.get_by_role("listitem").filter(has_text="Statistiek")}


@step("plan-done")
def show_timetable(stage):  # noqa: ANN001
    stage.page.get_by_role("list", name="lessen").wait_for()
