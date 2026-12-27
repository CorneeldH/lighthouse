"""What is out of date (spec table *Wat verouderd is*): the commands skip work that still holds.

A part is recorded again only when its hash changed: its steps, all of `record.py`, the
duration of each sentence or the engine. `build` skips the montage when the hash of the
result is unchanged, and stops on a recording that is out of date.
"""

import contextlib
import json
import subprocess
import sys
import textwrap
import time

import demo_video
import hashing
import montage
import pytest
import recorder
import stage
import story
import voice

SCRIPT = recorder.__file__.replace("recorder.py", "demo_video.py")

STORY = """---
title: Titel
title_en: Title
summary: Samenvatting.
summary_en: Summary.
type: application
data: fictional
---

## a: Deel a

### a1
nl: Een zin.
en: A sentence.

## b: Deel b

### b1
nl: Nog een zin.
en: One more sentence.
"""

RECORD = """\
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


@pytest.fixture(autouse=True)
def _clean_state():
    recorder.PARTS.clear()
    recorder.STEPS.clear()
    stage.CUTS.clear()
    yield
    recorder.PARTS.clear()
    recorder.STEPS.clear()
    stage.CUTS.clear()


def write(directory, text=STORY, record=RECORD):
    directory.mkdir(parents=True, exist_ok=True)
    (directory / "story.md").write_text(text, encoding="utf-8")
    (directory / "record.py").write_text(record, encoding="utf-8")
    return story.parse(text)


def fake_recording(directory, parsed):
    """What `record` leaves behind, without a browser: files, timeline and the part hashes."""
    hashes = hashing.part_hashes(directory, parsed)
    parts = {}
    for item in parsed.parts:
        steps = {}
        for step in item.steps:
            video = f"rec/{item.key}/{step.name}.webm"
            path = directory / "work" / video
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_bytes(b"webm")
            steps[step.name] = {
                "video": video,
                "segments": [{"video": video, "recorded": 2.0}],
                "start": 0.0,
                "sentence_at": 0.0,
                "seconds": 2.0,
            }
        parts[item.key] = {
            "elapsed": 2.0,
            "cuts": [],
            "steps": steps,
            "hash": hashes[item.key],
        }
    data = {"total_seconds": 4.0, "cut": False, "parts": parts, "moments": {}}
    recorder.timeline_path(directory).write_text(json.dumps(data), encoding="utf-8")


# --- record: which parts are out of date ----------------------------------------------------


def test_recorded_parts_with_unchanged_inputs_are_current(tmp_path):
    parsed = write(tmp_path)
    fake_recording(tmp_path, parsed)
    assert (
        recorder.stale_parts(parsed, tmp_path, hashing.part_hashes(tmp_path, parsed))
        == []
    )


def test_changed_record_py_invalidates_all_recordings(tmp_path):
    parsed = write(tmp_path)
    fake_recording(tmp_path, parsed)
    (tmp_path / "record.py").write_text(
        RECORD + "\n# a better frame\n", encoding="utf-8"
    )
    assert recorder.stale_parts(
        parsed, tmp_path, hashing.part_hashes(tmp_path, parsed)
    ) == ["a", "b"]


def test_changed_sentence_rerecords_only_its_part(tmp_path):
    parsed = write(tmp_path)
    fake_recording(tmp_path, parsed)
    changed = write(
        tmp_path, STORY.replace("nl: Nog een zin.", "nl: Nog een andere zin.")
    )
    assert recorder.stale_parts(
        changed, tmp_path, hashing.part_hashes(tmp_path, changed)
    ) == ["b"]


def test_new_audio_duration_rerecords_only_the_part_of_that_sentence(
    tmp_path, monkeypatch
):
    parsed = write(tmp_path)
    fake_recording(tmp_path, parsed)
    work = tmp_path / "work"
    (work / "voice.json").write_text(json.dumps({"voice_id": "v", "model_id": "m"}))
    name = voice.cache_key("Een zin.", voice.LANGUAGE, "v", "m")
    (work / "audio").mkdir()
    (work / "audio" / f"{name}.mp3").write_bytes(b"mp3")
    (work / "audio" / f"{name}.json").write_text(
        json.dumps({"alignment": None, "duration": 1.7})
    )
    monkeypatch.setattr(montage, "probe_seconds", lambda path: None)
    assert recorder.stale_parts(
        parsed, tmp_path, hashing.part_hashes(tmp_path, parsed)
    ) == ["a"]


def test_changed_engine_invalidates_all_recordings(tmp_path, monkeypatch):
    parsed = write(tmp_path)
    fake_recording(tmp_path, parsed)
    monkeypatch.setattr(hashing, "engine_version", lambda engine_dir=None: "other")
    assert recorder.stale_parts(
        parsed, tmp_path, hashing.part_hashes(tmp_path, parsed)
    ) == ["a", "b"]


def test_a_missing_recording_file_makes_its_part_stale(tmp_path):
    parsed = write(tmp_path)
    fake_recording(tmp_path, parsed)
    (tmp_path / "work" / "rec" / "a" / "a1.webm").unlink()
    assert recorder.stale_parts(
        parsed, tmp_path, hashing.part_hashes(tmp_path, parsed)
    ) == ["a"]


def test_a_part_without_a_recorded_hash_is_stale(tmp_path):
    parsed = write(tmp_path)
    fake_recording(tmp_path, parsed)
    data = recorder.read_timeline(tmp_path)
    del data["parts"]["b"]["hash"]
    recorder.timeline_path(tmp_path).write_text(json.dumps(data))
    assert recorder.stale_parts(
        parsed, tmp_path, hashing.part_hashes(tmp_path, parsed)
    ) == ["b"]


def test_build_hashes_use_the_same_part_hashes_as_record(tmp_path):
    parsed = write(tmp_path)
    fake_recording(tmp_path, parsed)
    (tmp_path / "work" / "state.json").write_text(
        json.dumps({"voice": voice.SILENT_STATE})
    )
    prepared = montage.inputs(parsed, tmp_path, silent=True)
    assert hashing.current(tmp_path, parsed, prepared)["parts"] == hashing.part_hashes(
        tmp_path, parsed
    )


# --- the commands skip what is current ------------------------------------------------------


def no_browser(_chromium, **_kwargs):
    raise AssertionError("the browser must not start")


def test_unchanged_inputs_skip(tmp_path, monkeypatch, capsys):
    parsed = write(tmp_path)
    fake_recording(tmp_path, parsed)
    monkeypatch.setattr(montage, "preflight", list)
    monkeypatch.setattr(recorder, "launch_browser", no_browser)
    # record: every part is current, so no browser starts
    assert demo_video.main(["record", str(tmp_path)]) == 0
    out = capsys.readouterr().out
    assert "deel a is actueel" in out
    assert "deel b is actueel" in out
    # build: the stored hashes match and the result is there, so no browser starts
    (tmp_path / "work" / "state.json").write_text(
        json.dumps({"voice": voice.SILENT_STATE})
    )
    prepared = montage.inputs(parsed, tmp_path, silent=True)
    hashing.write(tmp_path, hashing.current(tmp_path, parsed, prepared))
    out_dir = tmp_path / "output"
    out_dir.mkdir()
    name = tmp_path.resolve().name
    for file in (
        f"{name}.mp4",
        f"{name}.srt",
        f"{name}.en.srt",
        f"{name}.vtt",
        f"{name}.en.vtt",
        "index.html",
        "report.md",
    ):
        (out_dir / file).write_text("x")
    assert demo_video.main(["build", str(tmp_path)]) == 0
    assert "het resultaat is actueel" in capsys.readouterr().out


def test_build_runs_again_when_an_input_changed(tmp_path, monkeypatch, capsys):
    parsed = write(tmp_path)
    fake_recording(tmp_path, parsed)
    (tmp_path / "work" / "state.json").write_text(
        json.dumps({"voice": voice.SILENT_STATE})
    )
    prepared = montage.inputs(parsed, tmp_path, silent=True)
    hashing.write(tmp_path, hashing.current(tmp_path, parsed, prepared))
    out_dir = tmp_path / "output"
    out_dir.mkdir()
    name = tmp_path.resolve().name
    for file in (
        f"{name}.mp4",
        f"{name}.srt",
        f"{name}.en.srt",
        f"{name}.vtt",
        f"{name}.en.vtt",
        "index.html",
        "report.md",
    ):
        (out_dir / file).write_text("x")
    (tmp_path / "work" / "rec" / "a" / "a1.webm").write_bytes(b"another take")
    monkeypatch.setattr(montage, "preflight", list)
    started = []

    def browser_missing(_chromium, **_kwargs):
        started.append(True)
        raise recorder.BrowserMissing("geen browser")

    monkeypatch.setattr(recorder, "launch_browser", browser_missing)
    assert demo_video.main(["build", str(tmp_path)]) == 3
    assert started == [True]
    assert "actueel" not in capsys.readouterr().out


def test_build_stops_on_a_stale_recording(tmp_path, monkeypatch, capsys):
    parsed = write(tmp_path)
    fake_recording(tmp_path, parsed)
    (tmp_path / "work" / "state.json").write_text(
        json.dumps({"voice": voice.SILENT_STATE})
    )
    (tmp_path / "record.py").write_text(RECORD + "\n# changed\n", encoding="utf-8")
    monkeypatch.setattr(montage, "preflight", list)
    monkeypatch.setattr(recorder, "launch_browser", no_browser)
    assert demo_video.main(["build", str(tmp_path)]) == 1
    out = capsys.readouterr().out
    assert "de opname van deel a is verouderd; draai record --part a" in out
    assert "deel b" in out


# --- record in a real browser: only the stale part is recorded again ------------------------


def run_record(directory):
    return subprocess.run(
        [sys.executable, SCRIPT, "record", str(directory)],
        capture_output=True,
        text=True,
        check=False,
    )


@pytest.mark.needs_ffmpeg
@pytest.mark.needs_chromium
def test_later_rerecorded_part_updates_total_duration(tmp_path):
    write(tmp_path)
    first = run_record(tmp_path)
    assert first.returncode == 0, first.stdout + first.stderr
    rec = tmp_path / "work" / "rec"
    a_before = (rec / "a" / "a1.webm").stat().st_mtime_ns
    before = recorder.read_timeline(tmp_path)
    again = run_record(tmp_path)
    assert again.returncode == 0, again.stdout + again.stderr
    assert "deel a is actueel" in again.stdout
    assert "deel b is actueel" in again.stdout
    assert recorder.read_timeline(tmp_path) == before

    # a longer sentence in part b: only b is recorded again, and the total follows it
    longer = (
        "Nog een zin die nu veel langer is dan hij eerst was, met meer woorden erin."
    )
    write(tmp_path, STORY.replace("nl: Nog een zin.", f"nl: {longer}"))
    time.sleep(0.05)
    third = run_record(tmp_path)
    assert third.returncode == 0, third.stdout + third.stderr
    assert "deel a is actueel" in third.stdout
    assert "deel b opgenomen" in third.stdout
    assert (rec / "a" / "a1.webm").stat().st_mtime_ns == a_before
    after = recorder.read_timeline(tmp_path)
    assert after["parts"]["a"] == before["parts"]["a"]
    assert after["parts"]["b"]["elapsed"] > before["parts"]["b"]["elapsed"]
    assert after["total_seconds"] == pytest.approx(
        after["parts"]["a"]["elapsed"] + after["parts"]["b"]["elapsed"]
    )
    assert after["total_seconds"] > before["total_seconds"]


@pytest.mark.needs_ffmpeg
@pytest.mark.needs_chromium
def test_explicit_part_is_recorded_even_when_current(tmp_path):
    write(tmp_path)
    assert run_record(tmp_path).returncode == 0
    done = subprocess.run(
        [sys.executable, SCRIPT, "record", str(tmp_path), "--part", "a"],
        capture_output=True,
        text=True,
        check=False,
    )
    assert done.returncode == 0, done.stdout + done.stderr
    assert "deel a opgenomen" in done.stdout
    assert "deel b" not in done.stdout


# --- .gitignore -----------------------------------------------------------------------------


def test_gitignore_written_once(tmp_path):
    demo_video.ensure_gitignore(tmp_path)
    demo_video.ensure_gitignore(tmp_path)
    assert (tmp_path / ".gitignore").read_text() == "work/\noutput/\n"


def test_gitignore_keeps_own_lines_and_adds_only_what_is_missing(tmp_path):
    (tmp_path / ".gitignore").write_text("*.tmp\nwork/")
    demo_video.ensure_gitignore(tmp_path)
    demo_video.ensure_gitignore(tmp_path)
    assert (tmp_path / ".gitignore").read_text() == "*.tmp\nwork/\noutput/\n"


@pytest.mark.parametrize("command", ["voice", "record", "build"])
def test_commands_that_write_work_or_output_write_the_gitignore(
    tmp_path, monkeypatch, command
):
    write(tmp_path)
    monkeypatch.delenv(voice.KEY_VARIABLE, raising=False)
    monkeypatch.setattr(demo_video.Path, "home", lambda: tmp_path / "home")
    monkeypatch.setattr(
        demo_video, "read_config", lambda key, cwd=None: key.rsplit(".", 1)[1]
    )
    monkeypatch.setattr(montage, "preflight", lambda: ["ffmpeg ontbreekt"])
    with contextlib.suppress(SystemExit):
        demo_video.main([command, str(tmp_path)])
    assert (tmp_path / ".gitignore").read_text() == "work/\noutput/\n"


def test_check_and_estimate_write_no_gitignore(tmp_path, monkeypatch):
    write(tmp_path, record=textwrap.dedent(RECORD))
    monkeypatch.setattr(
        demo_video, "read_config", lambda key, cwd=None: key.rsplit(".", 1)[1]
    )
    demo_video.main(["check", str(tmp_path)])
    demo_video.main(["voice", str(tmp_path), "--estimate"])
    assert not (tmp_path / ".gitignore").exists()
