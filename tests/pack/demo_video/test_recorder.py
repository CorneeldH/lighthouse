"""The recording (`recorder.record_part`, `record_story`) and the `record` command.

The tests that record carry `needs_chromium`. They record a mini page of the test itself; the
local test page of the example comes later. A video is measured in Chromium too: its length and
the colour of one pixel, so no `ffmpeg` is needed.
"""

import contextlib
import json
import os
import re
import subprocess
import sys
import textwrap
import time

import demo_video
import montage
import pytest
import recorder
import stage
import story
import timing
import voice

SCRIPT = recorder.__file__.replace("recorder.py", "demo_video.py")
YELLOW = (255, 210, 63)  # the frame colour of stage.frame_overlay_js (#ffd23f)
NAVY = (11, 31, 58)  # the badge background of stage.fictional_badge_css (#0b1f3a)


def story_text(parts, data="real"):
    """`parts` is `{key: [(name, nl, frames, extra), ...]}`; frames are `(name, label)`."""
    text = textwrap.dedent(f"""\
        ---
        title: Titel
        title_en: Title
        summary: Samenvatting.
        summary_en: Summary.
        type: application
        data: {data}
        ---
        """)
    for key, steps in parts.items():
        text += f"\n## {key}: Deel {key}\n"
        for name, nl, frames, extra in steps:
            text += f"\n### {name}\nnl: {nl}\nen: {nl}\n"
            for frame, label in frames:
                text += f"frame: {frame} | {label}\n"
            text += extra
    return text


def prepare(directory, parts, record_body, data="real"):
    """Write story.md and record.py into `directory`, load both; return the story."""
    directory.mkdir(parents=True, exist_ok=True)
    text = story_text(parts, data)
    (directory / "story.md").write_text(text, encoding="utf-8")
    (directory / "record.py").write_text(textwrap.dedent(record_body), encoding="utf-8")
    recorder.load_record(directory / "record.py")
    return story.parse(text)


@pytest.fixture(autouse=True)
def _clean_state(monkeypatch):
    recorder.PARTS.clear()
    recorder.STEPS.clear()
    stage.CUTS.clear()
    monkeypatch.setattr(recorder, "ACTION_TIMEOUT_MS", 1500)
    yield
    recorder.PARTS.clear()
    recorder.STEPS.clear()
    stage.CUTS.clear()


@pytest.fixture(scope="module")
def browser():
    from playwright.sync_api import sync_playwright  # noqa: PLC0415

    with sync_playwright() as p:
        b = p.chromium.launch()
        yield b
        b.close()


def _video_page(browser, path):
    page = browser.new_page()
    page.route(
        "http://dv.test/v.webm",
        lambda route: route.fulfill(path=str(path), content_type="video/webm"),
    )
    page.route(
        "http://dv.test/",
        lambda route: route.fulfill(body="<video src='/v.webm' muted></video>", content_type="text/html"),
    )
    page.goto("http://dv.test/")
    return page


def video_seconds(browser, path):
    page = _video_page(browser, path)
    try:
        return page.evaluate("""async () => { const v = document.querySelector('video');
          if (v.readyState < 1) await new Promise(r => v.addEventListener('loadedmetadata', r, {once: true}));
          if (!isFinite(v.duration)) { v.currentTime = 1e9;
            await new Promise(r => v.addEventListener('durationchange', r, {once: true})); }
          return v.duration; }""")
    finally:
        page.close()


def video_pixel(browser, path, at, x, y):
    """The colour at `x`, `y` in the first frame shown at or after `at` seconds.

    The video is played, not seeked: a screencast WebM has no cues, so a seek lands on the
    first frame.
    """
    page = _video_page(browser, path)
    try:
        rgba = page.evaluate(
            """async ([at, x, y]) => { const v = document.querySelector('video');
              const c = document.createElement('canvas');
              await v.play();
              return await new Promise(done => { const tick = () => {
                if (v.currentTime < at && !v.ended) return v.requestVideoFrameCallback(tick);
                v.pause(); c.width = v.videoWidth; c.height = v.videoHeight;
                const g = c.getContext('2d'); g.drawImage(v, 0, 0);
                done([...g.getImageData(x, y, 1, 1).data]); };
                v.requestVideoFrameCallback(tick); }); }""",
            [at, x, y],
        )
    finally:
        page.close()
    return tuple(rgba[:3])


def lasts(actual, planned):
    """A screencast runs a little long (encoder start and end), never short."""
    return planned - 0.3 <= actual <= planned + 1.0


def near(colour, wanted, slack=40):
    return all(abs(a - b) <= slack for a, b in zip(colour, wanted, strict=True))


def run_record(directory):
    """The `record` command in its own process, as the agent starts it."""
    return subprocess.run(  # noqa: S603
        [sys.executable, SCRIPT, "record", str(directory)],
        capture_output=True,
        text=True,
        check=False,
    )


def timeline(directory):
    return json.loads((directory / "work" / "timeline.json").read_text(encoding="utf-8"))


# A white page with one cell at a fixed place: left 200, top 200, 200 by 60.
PAGE_RECORD = """
    from recorder import part, step

    PAGE = (
        "<body style='margin:0;background:#fff;height:3000px'>"
        "<div id='cell' style='position:absolute;left:200px;top:200px;width:200px;height:60px;"
        "font-size:30px;color:#000'>CELL</div>"
        "<div id='low' style='position:absolute;left:200px;top:1500px'>0,6</div>"
        "<div id='side' style='position:absolute;left:-80px;top:300px;width:200px'>0,6</div>"
        "</body>"
    )
"""


def cell_page(cell_text):
    return PAGE_RECORD.replace("CELL", cell_text)


# --- failures that stop the recording ------------------------------------------------------


@pytest.mark.needs_chromium
def test_step_failure_stops_and_keeps_earlier_parts(tmp_path, browser):
    parts = {
        "a": [("a1", "Het eerste deel.", [], "")],
        "b": [("b1", "Het tweede deel.", [], "")],
    }
    body = """
        from recorder import part, step

        @part("a")
        def a(stage):
            stage.page.set_content("<p>a</p>")

        @step("a1")
        def a1(stage):
            stage.page.click("p")

        @part("b")
        def b(stage):
            stage.page.set_content("<p>b</p>")

        @step("b1")
        def b1(stage):
            stage.page.click("#missing")
    """
    parsed = prepare(tmp_path, parts, body)
    with pytest.raises(recorder.RecordError) as raised:
        recorder.record_story(parsed, tmp_path, {}, browser)
    assert "stap b1" in str(raised.value)
    assert "de handeling mislukt" in str(raised.value)
    assert (tmp_path / "work" / "rec" / "a" / "a1.webm").stat().st_size > 0
    assert not (tmp_path / "work" / "rec" / "b" / "b1.webm").exists()
    data = timeline(tmp_path)
    assert set(data["parts"]) == {"a"}


@pytest.mark.needs_ffmpeg
@pytest.mark.needs_chromium
def test_record_command_stops_with_exit_1_and_keeps_earlier_part(tmp_path):
    parts = {
        "a": [("a1", "Het eerste deel.", [], "")],
        "b": [("b1", "Het tweede deel.", [], "")],
    }
    body = """
        from recorder import part, step

        @part("a")
        def a(stage):
            stage.page.set_content("<p>a</p>")

        @step("a1")
        def a1(stage):
            pass

        @part("b")
        def b(stage):
            stage.page.set_content("<p>b</p>")

        @step("b1")
        def b1(stage):
            stage.page.click("#missing")
    """
    directory = tmp_path / "video met spatie é"
    prepare(directory, parts, body)
    done = run_record(directory)
    assert done.returncode == 1, done.stderr
    out = done.stdout
    assert "opname gestopt" in out
    assert "stap b1" in out
    assert "eerdere delen blijven staan" in out
    assert (directory / "work" / "rec" / "a" / "a1.webm").is_file()
    assert set(timeline(directory)["parts"]) == {"a"}


@pytest.mark.needs_ffmpeg
@pytest.mark.needs_chromium
def test_record_command_records_every_part_exit_0(tmp_path):
    parts = {"a": [("a1", "Het eerste deel.", [], "")], "b": [("b1", "Het tweede deel.", [], "")]}
    body = """
        from recorder import part, step

        @part("a")
        def a(stage):
            stage.page.set_content("<p>a</p>")

        @step("a1")
        def a1(stage):
            pass

        @part("b")
        def b(stage):
            stage.page.set_content("<p>b</p>")

        @step("b1")
        def b1(stage):
            pass
    """
    prepare(tmp_path, parts, body)
    done = run_record(tmp_path)
    assert done.returncode == 0, done.stdout + done.stderr
    assert set(timeline(tmp_path)["parts"]) == {"a", "b"}
    assert "deel a opgenomen" in done.stdout


def test_record_command_refuses_a_story_that_fails_check(tmp_path, monkeypatch, capsys):
    # A number without a frame (rule 5): no browser starts, exit 1.
    parts = {"a": [("a1", "Er zijn 3 rijen.", [], "")]}
    body = """
        from recorder import part, step

        @part("a")
        def a(stage):
            pass

        @step("a1")
        def a1(stage):
            pass
    """
    prepare(tmp_path, parts, body)

    def no_browser(_chromium, **_kwargs):
        raise AssertionError("the browser must not start")

    monkeypatch.setattr(recorder, "launch_browser", no_browser)
    assert demo_video.main(["record", str(tmp_path)]) == 1
    assert "regel 5 stap a1" in capsys.readouterr().out
    assert not (tmp_path / "work").exists()


def test_record_command_without_record_py_exit_1(tmp_path, capsys):
    (tmp_path / "story.md").write_text(story_text({"a": [("a1", "Een zin.", [], "")]}))
    assert demo_video.main(["record", str(tmp_path)]) == 1
    assert "record.py ontbreekt" in capsys.readouterr().out


@pytest.mark.needs_chromium
def test_missing_frame_element_fails(tmp_path, browser):
    parts = {"a": [("a1", "Kijk hier.", [("cell", "de cel")], "")]}
    body = """
        from recorder import part, step

        @part("a")
        def a(stage):
            stage.page.set_content("<p>leeg</p>")

        @step("a1", frames=["cell"])
        def a1(stage):
            return {"cell": stage.page.locator("#nothing")}
    """
    parsed = prepare(tmp_path, parts, body)
    with pytest.raises(recorder.RecordError, match="stap a1: kader cell ontbreekt"):
        recorder.record_part("a", parsed, tmp_path, {}, browser)


@pytest.mark.needs_chromium
@pytest.mark.parametrize("element", ["#low", "#side"])
def test_frame_element_outside_viewport_fails(tmp_path, browser, element):
    parts = {"a": [("a1", "De waarde is 0,6.", [("cell", "de cel")], "")]}
    body = (
        cell_page("x")
        + f"""
    @part("a")
    def a(stage):
        stage.page.set_content(PAGE)

    @step("a1", frames=["cell"])
    def a1(stage):
        return {{"cell": stage.page.locator("{element}")}}
"""
    )
    parsed = prepare(tmp_path, parts, body)
    with pytest.raises(recorder.RecordError, match="stap a1: kader cell staat niet volledig in beeld"):
        recorder.record_part("a", parsed, tmp_path, {}, browser)


@pytest.mark.needs_chromium
def test_frame_element_fully_in_view_passes(tmp_path, browser):
    parts = {"a": [("a1", "De waarde is 0,6.", [("cell", "de cel")], "")]}
    body = (
        cell_page("0,6")
        + """
    @part("a")
    def a(stage):
        stage.page.set_content(PAGE)

    @step("a1", frames=["cell"])
    def a1(stage):
        return {"cell": stage.page.locator("#cell")}
"""
    )
    parsed = prepare(tmp_path, parts, body)
    result = recorder.record_part("a", parsed, tmp_path, {}, browser)
    assert result.videos["a1"].is_file()


@pytest.mark.needs_chromium
@pytest.mark.parametrize("returned", ["{}", '{"other": stage.page.locator("#cell")}', "None"])
def test_frames_returned_differ_from_declared_fails(tmp_path, browser, returned):
    parts = {"a": [("a1", "De waarde is 0,6.", [("cell", "de cel")], "")]}
    body = (
        cell_page("0,6")
        + f"""
    @part("a")
    def a(stage):
        stage.page.set_content(PAGE)

    @step("a1", frames=["cell"])
    def a1(stage):
        return {returned}
"""
    )
    parsed = prepare(tmp_path, parts, body)
    with pytest.raises(recorder.RecordError, match="stap a1: record.py geeft kaders .* aangekondigd"):
        recorder.record_part("a", parsed, tmp_path, {}, browser)


@pytest.mark.needs_chromium
def test_number_not_in_framed_text_fails(tmp_path, browser):
    parts = {"a": [("a1", "De fte is nu 0,8.", [("cell", "fte")], "")]}
    body = (
        cell_page("fte 0,6")
        + """
    @part("a")
    def a(stage):
        stage.page.set_content(PAGE)

    @step("a1", frames=["cell"])
    def a1(stage):
        return {"cell": stage.page.locator("#cell")}
"""
    )
    parsed = prepare(tmp_path, parts, body)
    with pytest.raises(recorder.RecordError, match="stap a1: de zin noemt 0,8"):
        recorder.record_part("a", parsed, tmp_path, {}, browser)


@pytest.mark.needs_chromium
@pytest.mark.parametrize(
    ("sentence", "cell"),
    [("De fte is nu 0,6.", "0.6"), ("De fte is nu 0.6.", "0,6"), ("Er zijn 1.000 rijen.", "1000")],
)
def test_comma_and_dot_equal(tmp_path, browser, sentence, cell):
    parts = {"a": [("a1", sentence, [("cell", "waarde")], "")]}
    body = (
        cell_page(cell)
        + """
    @part("a")
    def a(stage):
        stage.page.set_content(PAGE)

    @step("a1", frames=["cell"])
    def a1(stage):
        return {"cell": stage.page.locator("#cell")}
"""
    )
    parsed = prepare(tmp_path, parts, body)
    result = recorder.record_part("a", parsed, tmp_path, {}, browser)
    assert result.videos["a1"].is_file()


@pytest.mark.needs_chromium
def test_no_frame_reason_skips_number_check(tmp_path, browser):
    parts = {"a": [("a1", "Het verhaal heeft 3 delen.", [], "no_frame: telt de delen\n")]}
    body = """
        from recorder import part, step

        @part("a")
        def a(stage):
            stage.page.set_content("<p>x</p>")

        @step("a1")
        def a1(stage):
            pass
    """
    parsed = prepare(tmp_path, parts, body)
    assert recorder.record_part("a", parsed, tmp_path, {}, browser).videos["a1"].is_file()


# --- what lands in the video ---------------------------------------------------------------


@pytest.mark.needs_chromium
def test_each_step_has_own_file(tmp_path, browser):
    parts = {"a": [("s1", "Een.", [], ""), ("s2", "Twee.", [], "")]}
    body = """
        from recorder import part, step

        @part("a")
        def a(stage):
            stage.page.set_content("<p>x</p>")

        @step("s1")
        def s1(stage):
            pass

        @step("s2")
        def s2(stage):
            pass
    """
    parsed = prepare(tmp_path, parts, body)
    result = recorder.record_part("a", parsed, tmp_path, {"s1": 1.0, "s2": 2.5}, browser)
    rec = tmp_path / "work" / "rec" / "a"
    assert result.videos == {"s1": rec / "s1.webm", "s2": rec / "s2.webm"}
    # Each step lasts its sentence plus half a second of rest.
    assert result.steps["s1"].seconds == pytest.approx(1.5)
    assert result.steps["s2"].seconds == pytest.approx(3.0)
    # The video holds the (empty) action and then the sentence with its rest.
    s1_video = result.steps["s1"].sentence_at + 1.5
    s2_video = result.steps["s2"].sentence_at + 3.0
    assert lasts(video_seconds(browser, rec / "s1.webm"), s1_video)
    assert lasts(video_seconds(browser, rec / "s2.webm"), s2_video)


def test_step_seconds_audio_estimate_and_visual():
    parsed = story.parse(
        story_text({"a": [("s1", "Een korte zin hier.", [], "visual: Een schema.\n"), ("s2", "Twee.", [], "")]})
    )
    s1, s2 = parsed.steps()
    # With audio: its length; the visual description comes before it and adds its estimate.
    assert recorder.step_seconds(s1, {"s1": 2.0}) == pytest.approx(2.0 + timing.estimate_seconds("Een schema.") + 0.5)
    # Without audio: the estimate of the sentence (one word, five characters: the 1 s minimum).
    assert recorder.step_seconds(s2, {}) == pytest.approx(1.5)


@pytest.mark.needs_chromium
def test_frame_drawn_in_video_and_gone_in_next_step(tmp_path, browser):
    parts = {
        "a": [
            ("s1", "De fte is nu 0,6.", [("cell", "fte")], ""),
            ("s2", "Verder.", [], ""),
        ]
    }
    body = (
        cell_page("0,6")
        + """
    @part("a")
    def a(stage):
        stage.page.set_content(PAGE)

    @step("s1", frames=["cell"])
    def s1(stage):
        return {"cell": stage.page.locator("#cell")}

    @step("s2")
    def s2(stage):
        pass
"""
    )
    parsed = prepare(tmp_path, parts, body, data="fictional")
    result = recorder.record_part("a", parsed, tmp_path, {"s1": 1.0, "s2": 1.0}, browser)
    # The frame border runs 2 to 6 px outside the cell (left 200): x = 196 is on it.
    assert near(video_pixel(browser, result.videos["s1"], 0.8, 196, 230), YELLOW)
    assert near(video_pixel(browser, result.videos["s2"], 0.8, 196, 230), (255, 255, 255))
    # The fictional-data badge sits top left in every step.
    assert near(video_pixel(browser, result.videos["s2"], 0.8, 22, 22), NAVY)


@pytest.mark.needs_chromium
def test_real_data_has_no_fictional_badge(tmp_path, browser):
    parts = {"a": [("s1", "Verder.", [], "")]}
    body = (
        cell_page("x")
        + """
    @part("a")
    def a(stage):
        stage.page.set_content(PAGE)

    @step("s1")
    def s1(stage):
        pass
"""
    )
    parsed = prepare(tmp_path, parts, body, data="real")
    result = recorder.record_part("a", parsed, tmp_path, {"s1": 1.0}, browser)
    assert near(video_pixel(browser, result.videos["s1"], 0.8, 22, 22), (255, 255, 255))


# --- real duration and cut waits -----------------------------------------------------------

TWO_PARTS = """
    from recorder import part, step

    @part("a")
    def a(stage):
        stage.page.set_content("<p>a</p>")

    @step("a1")
    def a1(stage):
        pass

    @part("b")
    def b(stage):
        stage.page.set_content("<p>b</p>")

    @step("b1")
    def b1(stage):
        pass
"""


@pytest.mark.needs_chromium
def test_total_duration_sums_parts_not_gaps(tmp_path, browser):
    parts = {"a": [("a1", "Een.", [], "")], "b": [("b1", "Twee.", [], "")]}
    parsed = prepare(tmp_path, parts, TWO_PARTS)
    begin = time.monotonic()
    recorder.record_story(parsed, tmp_path, {}, browser, parts=["a"])
    time.sleep(2.0)  # the pause between two sessions
    recorder.record_story(parsed, tmp_path, {}, browser, parts=["b"])
    wall = time.monotonic() - begin
    data = timeline(tmp_path)
    elapsed_a = data["parts"]["a"]["elapsed"]
    elapsed_b = data["parts"]["b"]["elapsed"]
    assert elapsed_a >= 1.5
    assert elapsed_b >= 1.5
    assert data["total_seconds"] == pytest.approx(elapsed_a + elapsed_b)
    assert data["total_seconds"] <= wall - 2.0


@pytest.mark.needs_chromium
def test_wait_cut_records_moment_not_in_video(tmp_path, browser):
    parts = {"a": [("s1", "Een.", [], ""), ("s2", "Twee.", [], "")], "b": [("b1", "Drie.", [], "")]}
    body = """
        from recorder import part, step

        @part("a")
        def a(stage):
            stage.page.set_content("<body style='margin:0;background:#fff'></body>")

        @step("s1")
        def s1(stage):
            pass

        @step("s2")
        def s2(stage):
            stage.page.evaluate("document.body.style.background = '#ffd23f'")
            stage.page.wait_for_timeout(500)
            stage.wait_cut(3)

        @part("b")
        def b(stage):
            stage.page.set_content("<p>b</p>")

        @step("b1")
        def b1(stage):
            pass
    """
    parsed = prepare(tmp_path, parts, body)
    recorder.record_story(parsed, tmp_path, {"s1": 1.0, "s2": 1.0, "b1": 1.0}, browser)
    data = timeline(tmp_path)
    (cut,) = data["parts"]["a"]["cuts"]
    # Wall-clock time only grows on a busy runner: a lower bound holds, an upper bound does not.
    # The browser timer may fire a millisecond early (CI measured 2.999999 s), so 50 ms of slack.
    assert cut[1] - cut[0] >= 3.0 - 0.05
    # The cut is real time: it counts in the duration of the part, not in the video.
    assert data["parts"]["a"]["elapsed"] >= 3.0 + 1.5 + 1.5 - 0.05
    assert data["cut"] is True
    # The cut splits the step video in two segments, in order; the cut itself is in neither.
    s2 = data["parts"]["a"]["steps"]["s2"]
    assert [seg["video"] for seg in s2["segments"]] == ["rec/a/s2.webm", "rec/a/s2.1.webm"]
    assert s2["video"] == "rec/a/s2.webm"
    rec = tmp_path / "work"
    lengths = [video_seconds(browser, rec / seg["video"]) for seg in s2["segments"]]
    assert sum(lengths) < 3.0
    # The recorded action (0.5 s) is in the first segment; the sentence starts after it.
    assert near(video_pixel(browser, rec / "rec/a/s2.webm", 0.3, 640, 360), YELLOW)
    assert 0.45 <= s2["sentence_at"] < 3.0  # a cut in the video would put it at 3.5 or more
    # Each segment lasts at least its planned time (0.5 s action, 1.5 s sentence plus rest) and,
    # even on a slow runner, stays well under the 3 s cut: a cut inside a segment would show here.
    first, second = (seg["recorded"] for seg in s2["segments"])
    assert 0.5 <= first < 3.0
    assert 1.5 <= second < 3.0
    # The moment is shown at every step after the cut, in the next part too; not before it.
    moments = data["moments"]
    assert set(moments) == {"s2", "b1"}
    assert moments["s2"]["seconds"] >= 1.5 + 0.5 + 3.0
    assert moments["b1"]["seconds"] >= data["parts"]["a"]["elapsed"]
    assert moments["s2"]["nl"] == f"na {round(moments['s2']['seconds'])} seconden"
    assert moments["s2"]["en"] == f"after {round(moments['s2']['seconds'])} seconds"


@pytest.mark.needs_chromium
def test_action_is_in_the_video_before_the_sentence(tmp_path, browser):
    parts = {"a": [("s1", "Een.", [], "")]}
    body = """
        from recorder import part, step

        @part("a")
        def a(stage):
            stage.page.set_content("<body style='margin:0;background:#fff'></body>")

        @step("s1")
        def s1(stage):
            stage.page.wait_for_timeout(700)
            stage.page.evaluate("document.body.style.background = '#ffd23f'")
    """
    parsed = prepare(tmp_path, parts, body)
    result = recorder.record_part("a", parsed, tmp_path, {"s1": 1.0}, browser)
    video = result.videos["s1"]
    # Before the action finishes the page is white, after it yellow: the action is filmed.
    assert near(video_pixel(browser, video, 0.2, 640, 360), (255, 255, 255))
    assert near(video_pixel(browser, video, 1.4, 640, 360), YELLOW)
    timing_s1 = result.steps["s1"]
    assert 0.65 <= timing_s1.sentence_at < 1.3
    assert timing_s1.seconds == pytest.approx(1.5)
    assert lasts(video_seconds(browser, video), timing_s1.sentence_at + 1.5)


@pytest.mark.needs_ffmpeg
@pytest.mark.needs_chromium
def test_record_command_keeps_the_key_out_of_the_browser_environment(tmp_path):
    # Playwright gives its driver (and so Chromium) a copy of os.environ at launch.
    parts = {"a": [("a1", "Een.", [], "")]}
    body = """
        import os

        from recorder import part, step

        @part("a")
        def a(stage):
            stage.page.set_content("<p>a</p>")

        @step("a1")
        def a1(stage):
            if "ELEVENLABS_API_KEY" in os.environ:
                raise RuntimeError("the key is in the environment of the browser")
    """
    prepare(tmp_path, parts, body)
    done = subprocess.run(  # noqa: S603
        [sys.executable, SCRIPT, "record", str(tmp_path)],
        capture_output=True,
        text=True,
        check=False,
        env={**os.environ, "ELEVENLABS_API_KEY": "sk-test-secret"},
    )
    assert done.returncode == 0, done.stdout + done.stderr
    assert "sk-test-secret" not in done.stdout + done.stderr


@pytest.mark.needs_chromium
def test_no_cut_no_moments(tmp_path, browser):
    parts = {"a": [("a1", "Een.", [], "")], "b": [("b1", "Twee.", [], "")]}
    parsed = prepare(tmp_path, parts, TWO_PARTS)
    recorder.record_story(parsed, tmp_path, {}, browser)
    data = timeline(tmp_path)
    assert data["cut"] is False
    assert data["moments"] == {}


@pytest.mark.needs_chromium
def test_part_rerecordable_alone(tmp_path, browser):
    parts = {"a": [("a1", "Een.", [], "")], "b": [("b1", "Twee.", [], "")]}
    body = """
        from recorder import part, step

        @part("a")
        def a(stage):
            stage.page.set_content("<p>a</p>")

        @step("a1")
        def a1(stage):
            pass

        @part("b")
        def b(stage):
            stage.page.set_content("<p id='fresh'>b</p>")

        @step("b1")
        def b1(stage):
            stage.page.wait_for_selector("#fresh")
    """
    parsed = prepare(tmp_path, parts, body)
    recorder.record_story(parsed, tmp_path, {}, browser)
    rec = tmp_path / "work" / "rec"
    a_before = (rec / "a" / "a1.webm").stat().st_mtime_ns
    b_before = (rec / "b" / "b1.webm").stat().st_mtime_ns
    (rec / "b" / "stale.webm").write_bytes(b"old")
    first = timeline(tmp_path)
    time.sleep(0.05)
    recorder.record_story(parsed, tmp_path, {"b1": 2.0}, browser, parts=["b"])
    assert (rec / "a" / "a1.webm").stat().st_mtime_ns == a_before
    assert (rec / "b" / "b1.webm").stat().st_mtime_ns > b_before
    assert not (rec / "b" / "stale.webm").exists()
    second = timeline(tmp_path)
    assert second["parts"]["a"] == first["parts"]["a"]
    assert second["parts"]["b"]["steps"]["b1"]["seconds"] == pytest.approx(2.5)
    assert second["total_seconds"] == pytest.approx(second["parts"]["a"]["elapsed"] + second["parts"]["b"]["elapsed"])


def test_unknown_part_fails(tmp_path):
    parsed = prepare(tmp_path, {"a": [("a1", "Een.", [], "")]}, TWO_PARTS.replace('"b"', '"c"'))
    with pytest.raises(recorder.RecordError, match="deel x staat niet in story.md"):
        recorder.record_story(parsed, tmp_path, {}, object(), parts=["x"])


# --- choice of browser ---------------------------------------------------------------------


class FakeChromium:
    """`playwright.chromium` whose `launch` works only for the channels in `works`."""

    def __init__(self, works):
        self.works = works
        self.tried = []

    def launch(self, channel=None):
        self.tried.append(channel)
        if channel in self.works:
            return f"browser:{channel}"
        raise RuntimeError(f"Executable doesn't exist ({channel})")


def test_playwright_chromium_first():
    chromium = FakeChromium({None, "chrome"})
    assert recorder.launch_browser(chromium) == "browser:None"
    assert chromium.tried == [None]


@pytest.mark.parametrize(("works", "channel"), [({"chrome"}, "chrome"), ({"msedge"}, "msedge")])
def test_installed_chrome_or_edge_next(works, channel):
    chromium = FakeChromium(works)
    assert recorder.launch_browser(chromium) == f"browser:{channel}"


def test_no_browser_names_the_install_command_and_installs_nothing():
    chromium = FakeChromium(set())
    with pytest.raises(recorder.BrowserMissing) as raised:
        recorder.launch_browser(chromium)
    assert chromium.tried == [None, "chrome", "msedge"]
    assert re.search(r"uvx playwright@[\d.]+ install chromium", str(raised.value))


def test_record_command_without_browser_exit_3(tmp_path, monkeypatch, capsys):
    monkeypatch.setattr(montage, "preflight", lambda: [])
    prepare(tmp_path, {"a": [("a1", "Een.", [], "")], "b": [("b1", "Twee.", [], "")]}, TWO_PARTS)

    import playwright.sync_api  # noqa: PLC0415

    class NoBrowser:
        def launch(self, channel=None):
            raise RuntimeError(f"Executable doesn't exist ({channel})")

    @contextlib.contextmanager
    def fake_playwright():
        yield type("Playwright", (), {"chromium": NoBrowser()})()

    monkeypatch.setattr(playwright.sync_api, "sync_playwright", fake_playwright)
    assert demo_video.main(["record", str(tmp_path)]) == 3
    assert re.search(r"uvx playwright@[\d.]+ install chromium", capsys.readouterr().err)


# --- durations for the command -------------------------------------------------------------


def test_spoken_durations_from_voice_cache(tmp_path):
    parsed = story.parse(story_text({"a": [("a1", "Een.", [], ""), ("a2", "Twee.", [], "")]}))
    audio = tmp_path / "work" / "audio"
    audio.mkdir(parents=True)
    (tmp_path / "work" / "voice.json").write_text(json.dumps({"voice_id": "v", "model_id": "m"}))
    name = voice.cache_key("Een.", "nl", "v", "m")
    (audio / f"{name}.mp3").write_bytes(b"mp3")
    (audio / f"{name}.json").write_text(json.dumps({"alignment": None, "duration": 1.75}))
    assert voice.spoken_durations(parsed, tmp_path) == {"a1": 1.75}
    (tmp_path / "work" / "state.json").write_text(json.dumps({"voice": "silent-no-key"}))
    assert voice.spoken_durations(parsed, tmp_path) == {}


def test_spoken_durations_without_voice_run_is_empty(tmp_path):
    parsed = story.parse(story_text({"a": [("a1", "Een.", [], "")]}))
    assert voice.spoken_durations(parsed, tmp_path) == {}


@pytest.mark.needs_chromium
def test_failed_rerecord_drops_the_old_recording_of_that_part(tmp_path, browser):
    parts = {"a": [("a1", "Een.", [], "")], "b": [("b1", "Twee.", [], "")]}
    parsed = prepare(tmp_path, parts, TWO_PARTS)
    recorder.record_story(parsed, tmp_path, {}, browser)
    broken = TWO_PARTS.replace(
        '''    @step("b1")
    def b1(stage):
        pass''',
        '''    @step("b1")
    def b1(stage):
        stage.page.click("#missing")''',
    )
    parsed = prepare(tmp_path, parts, broken)
    with pytest.raises(recorder.RecordError, match="stap b1"):
        recorder.record_story(parsed, tmp_path, {}, browser, parts=["b"])
    data = timeline(tmp_path)
    assert set(data["parts"]) == {"a"}
    assert data["total_seconds"] == pytest.approx(data["parts"]["a"]["elapsed"])
    assert not (tmp_path / "work" / "rec" / "b").exists()
    assert (tmp_path / "work" / "rec" / "a" / "a1.webm").is_file()


# --- names that would leave work/rec -------------------------------------------------------


def _story_with(part_key, step_name):
    """A story built directly, past the name check of `story.parse`."""
    step = story.Step(step_name, part_key, nl="Een zin.", en="A sentence.")
    return story.Story(
        type="application", data="real", parts=[story.Part(part_key, "Deel", [step])]
    )


@pytest.mark.parametrize("part_key", ["../outside", "{absolute}", ".."])
def test_escaping_part_key_deletes_nothing(tmp_path, part_key):
    part_key = part_key.replace("{absolute}", str(tmp_path / "absolute"))
    workdir = tmp_path / "video"
    (workdir / "work" / "rec").mkdir(parents=True)
    victim = (workdir / "work" / "rec" / part_key).resolve()
    victim.mkdir(parents=True, exist_ok=True)
    (victim / "keep.txt").write_text("blijft", encoding="utf-8")
    recorder.PARTS[part_key] = lambda stage: None
    with pytest.raises(recorder.RecordError, match="buiten work/rec"):
        recorder.record_story(_story_with(part_key, "s1"), workdir, {}, object())
    assert (victim / "keep.txt").is_file()


@pytest.mark.parametrize("step_name", ["../../outside", "a/b", "../sibling"])
def test_escaping_step_name_is_refused_before_recording(tmp_path, step_name):
    workdir = tmp_path / "video"
    old = workdir / "work" / "rec" / "a" / "old.webm"
    old.parent.mkdir(parents=True)
    old.write_bytes(b"x")
    recorder.PARTS["a"] = lambda stage: None
    with pytest.raises(recorder.RecordError, match="buiten work/rec"):
        recorder.record_part("a", _story_with("a", step_name), workdir, {}, object())
    assert old.is_file()
