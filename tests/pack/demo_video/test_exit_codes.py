"""Exit codes and the fallback table (spec *Terugval*): 0 good, 1 rejected, 2 wrong usage, 3 could not be run.

Every fallback is printed by the command that hits it and lands in `report.md`. The config
comes from `lighthouse config`; the tests that need it put a binary built from this checkout
first on `PATH`.
"""

import base64
import contextlib
import json
import os
import socket
import subprocess
import sys
import textwrap
from pathlib import Path

import demo_video
import httpx
import montage
import pytest
import recorder
import stage
import story
import voice

REPO = Path(__file__).resolve().parents[3]
SCRIPT = recorder.__file__.replace("recorder.py", "demo_video.py")
KEY = "sk-test-123"

STORY = """---
title: Titel
title_en: Title
summary: Samenvatting.
summary_en: Summary.
type: application
data: real
---

## a: Deel a

### a1
nl: Een zin.
en: A sentence.
"""

RECORD = """\
from recorder import part, step


@part("a")
def a(stage):
    stage.page.set_content("<p>a</p>")


@step("a1")
def a1(stage):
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


# --- 2: wrong usage -------------------------------------------------------------------------


@pytest.mark.parametrize("command", ["check", "voice", "record", "build", "verify"])
def test_exit_2_without_videodir(tmp_path, command, capsys):
    assert demo_video.main([command, str(tmp_path / "missing")]) == 2
    assert "geen map" in capsys.readouterr().err


def test_exit_2_for_an_unknown_command(tmp_path):
    with pytest.raises(SystemExit) as raised:
        demo_video.main(["publish", str(tmp_path)])
    assert raised.value.code == 2


# --- the key stays out of every program the engine starts -----------------------------------


@pytest.mark.parametrize("command", ["record", "build"])
def test_api_key_removed_from_subprocess_env(tmp_path, monkeypatch, command):
    # ffmpeg is the first program record and build start: the key is gone before it
    write(tmp_path)
    monkeypatch.setenv(voice.KEY_VARIABLE, KEY)
    seen = {}

    def preflight():
        seen["key"] = os.environ.get(voice.KEY_VARIABLE)
        return ["ffmpeg ontbreekt"]

    monkeypatch.setattr(montage, "preflight", preflight)
    assert demo_video.main([command, str(tmp_path)]) == 3
    assert seen == {"key": None}


def test_ffmpeg_subprocess_gets_no_key(monkeypatch):
    monkeypatch.setenv(voice.KEY_VARIABLE, KEY)
    seen = []

    class Done:
        stdout = ""
        stderr = ""

    def fake_run(args, **kwargs):
        seen.append(kwargs["env"])
        return Done()

    monkeypatch.setattr(montage.subprocess, "run", fake_run)
    montage.preflight(which=lambda tool: f"/bin/{tool}")
    assert seen
    assert all(voice.KEY_VARIABLE not in env for env in seen)


# --- 3: config through `lighthouse config` --------------------------------------------------


@pytest.fixture(scope="module")
def lighthouse_dir(tmp_path_factory):
    directory = tmp_path_factory.mktemp("lighthouse-bin")
    subprocess.run(
        ["go", "build", "-o", str(directory / "lighthouse"), "./cmd/lighthouse"],
        cwd=REPO,
        check=True,
        capture_output=True,
        text=True,
    )
    return directory


def git_repo(path):
    path.mkdir(parents=True, exist_ok=True)
    subprocess.run(["git", "init", "-q", "-b", "main", str(path)], check=True)
    return path


def test_config_from_lighthouse_in_the_repo_of_the_video(
    tmp_path, monkeypatch, lighthouse_dir
):
    monkeypatch.setenv("PATH", f"{lighthouse_dir}{os.pathsep}{os.environ['PATH']}")
    repo = git_repo(tmp_path / "repo")
    (repo / "lighthouse.toml").write_text('[demo_video]\nvoice_id = "voice-x"\n')
    video = repo / "demo-videos" / "261225_demo"
    video.mkdir(parents=True)
    assert demo_video.read_config("demo_video.voice_id", video) == "voice-x"
    assert demo_video.read_config("demo_video.model_id", video) == "eleven_v4"


def test_unknown_config_key_names_a_too_old_binary(
    tmp_path, monkeypatch, lighthouse_dir
):
    monkeypatch.setenv("PATH", f"{lighthouse_dir}{os.pathsep}{os.environ['PATH']}")
    repo = git_repo(tmp_path / "repo")
    with pytest.raises(demo_video.ConfigError) as raised:
        demo_video.read_config("demo_video.unknown", repo)
    assert "demo_video.unknown" in str(raised.value)
    assert "te oud" in str(raised.value)


def test_voice_outside_a_repo_exit_3(tmp_path, monkeypatch, lighthouse_dir, capsys):
    monkeypatch.setenv("PATH", f"{lighthouse_dir}{os.pathsep}{os.environ['PATH']}")
    monkeypatch.delenv(voice.KEY_VARIABLE, raising=False)
    monkeypatch.setattr(demo_video.Path, "home", lambda: tmp_path / "home")
    monkeypatch.setenv("GIT_CEILING_DIRECTORIES", str(tmp_path))
    write(tmp_path / "video")
    assert demo_video.main(["voice", str(tmp_path / "video")]) == 3
    err = capsys.readouterr().err
    assert "repository root not found" in err
    assert "te oud" in err
    assert not (tmp_path / "video" / "work").exists()


def test_voice_with_a_binary_without_config_exit_3(tmp_path, monkeypatch, capsys):
    old = tmp_path / "old-bin"
    old.mkdir()
    fake = old / "lighthouse"
    fake.write_text(
        '#!/bin/sh\necho \'unknown command "config" for "lighthouse"\' >&2\nexit 1\n'
    )
    fake.chmod(0o755)
    monkeypatch.setenv("PATH", f"{old}{os.pathsep}{os.environ['PATH']}")
    write(tmp_path / "video")
    assert demo_video.main(["voice", str(tmp_path / "video"), "--estimate"]) == 3
    err = capsys.readouterr().err
    assert "unknown command" in err
    assert "te oud" in err


def test_voice_without_lighthouse_on_path_exit_3(tmp_path, monkeypatch, capsys):
    monkeypatch.setenv("PATH", str(tmp_path / "empty"))
    write(tmp_path / "video")
    assert demo_video.main(["voice", str(tmp_path / "video"), "--estimate"]) == 3
    assert "lighthouse" in capsys.readouterr().err


def test_voice_without_key_in_a_real_repo_is_silent_exit_0(
    tmp_path, monkeypatch, lighthouse_dir
):
    monkeypatch.setenv("PATH", f"{lighthouse_dir}{os.pathsep}{os.environ['PATH']}")
    monkeypatch.delenv(voice.KEY_VARIABLE, raising=False)
    monkeypatch.setattr(demo_video.Path, "home", lambda: tmp_path / "home")
    repo = git_repo(tmp_path / "repo")
    (repo / "lighthouse.toml").write_text("")
    video = repo / "demo-videos" / "261225_demo"
    write(video)
    assert demo_video.main(["voice", str(video)]) == 0
    assert json.loads((video / "work" / "state.json").read_text()) == {
        "voice": voice.SILENT_STATE
    }


# --- 3: ElevenLabs cannot be used -----------------------------------------------------------


def answer(status):
    client = httpx.Client(
        transport=httpx.MockTransport(lambda request: httpx.Response(status)),
        base_url="https://api.test",
    )
    parsed = story.Story(
        parts=[
            story.Part(
                "deel",
                "Deel",
                [story.Step("s1", "deel", nl="Een zin.", en="A sentence.")],
            )
        ]
    )
    return parsed, client


@pytest.mark.parametrize("status", [401, 402, 403, 404, 503])
def test_elevenlabs_failure_is_exit_3(tmp_path, status, capsys):
    parsed, client = answer(status)
    code = voice.run(
        parsed,
        tmp_path,
        client,
        estimate=False,
        key=KEY,
        voice_id="v",
        model_id="eleven_v4",
        sleep=lambda s: None,
    )
    assert code == 3
    assert "--silent" in capsys.readouterr().out or status == 404


def test_unknown_model_is_rejected_exit_1(tmp_path):
    parsed, client = answer(200)
    code = voice.run(
        parsed,
        tmp_path,
        client,
        estimate=False,
        key=KEY,
        voice_id="v",
        model_id="eleven_v1",
    )
    assert code == 1


# --- fallbacks on stdout and in report.md ---------------------------------------------------


def test_audio_without_char_times_is_printed_by_voice(tmp_path, capsys):
    body = {"audio_base64": base64.b64encode(b"mp3").decode()}
    client = httpx.Client(
        transport=httpx.MockTransport(lambda request: httpx.Response(200, json=body)),
        base_url="https://api.test",
    )
    parsed, _ = answer(200)
    assert (
        voice.run(
            parsed,
            tmp_path,
            client,
            estimate=False,
            key=KEY,
            voice_id="v",
            model_id="eleven_v4",
        )
        == 0
    )
    out = capsys.readouterr().out
    assert "terugval: geen tijden per teken" in out
    assert "ondertitels verdeeld naar lengte" in out


class FakeChromium:
    def __init__(self, works):
        self.works = works

    def launch(self, channel=None):
        if channel in self.works:
            return f"browser:{channel}"
        raise RuntimeError(f"Executable doesn't exist ({channel})")


def test_launch_browser_reports_the_installed_browser_it_used():
    used = []
    assert (
        recorder.launch_browser(FakeChromium({"msedge"}), on_fallback=used.append)
        == "browser:msedge"
    )
    assert len(used) == 1
    assert "Edge" in used[0]
    assert "Chromium van Playwright ontbreekt" in used[0]
    used.clear()
    recorder.launch_browser(FakeChromium({None, "chrome"}), on_fallback=used.append)
    assert used == []


def test_record_prints_the_browser_fallback_and_keeps_it_in_the_timeline(
    tmp_path, monkeypatch, capsys
):
    write(tmp_path)
    monkeypatch.setattr(montage, "preflight", list)
    import playwright.sync_api

    class Browser:
        def close(self):
            pass

    @contextlib.contextmanager
    def fake_playwright():
        yield type("Playwright", (), {"chromium": FakeChromium({"chrome"})})()

    seen = {}

    def fake_launch(chromium, on_fallback=None):
        on_fallback(recorder.fallback_text("chrome"))
        seen["channel_reported"] = True
        return Browser()

    def fake_record_story(parsed, workdir, durations, browser, **kwargs):
        seen.update(kwargs)

    monkeypatch.setattr(playwright.sync_api, "sync_playwright", fake_playwright)
    monkeypatch.setattr(recorder, "launch_browser", fake_launch)
    monkeypatch.setattr(recorder, "record_story", fake_record_story)
    assert demo_video.main(["record", str(tmp_path)]) == 0
    out = capsys.readouterr().out
    assert "terugval: " in out
    assert "Chrome" in out
    assert seen["browser_fallback"] == recorder.fallback_text("chrome")


def test_build_report_lists_every_fallback(tmp_path):
    timeline = {
        "parts": {
            "a": {"steps": {}, "browser": recorder.fallback_text("chrome")},
            "b": {"steps": {}},
        }
    }
    prepared = montage.Inputs(
        timeline, [], silent=False, audio={"s1": tmp_path / "x.mp3"}, char_times={}
    )
    used = demo_video._fallbacks(
        prepared, None, build_browser=recorder.fallback_text("msedge")
    )
    text = "; ".join(used)
    assert "deel a" in text
    assert "Chrome" in text
    assert "Edge" in text
    assert "tijden per teken" in text
    silent = montage.Inputs(timeline, [], silent=True)
    assert any(
        "stille video" in line for line in demo_video._fallbacks(silent, "--silent")
    )


def test_ffmpeg_missing_stops_record_before_the_recording(
    tmp_path, monkeypatch, capsys
):
    write(tmp_path)
    monkeypatch.setenv("PATH", str(tmp_path / "empty"))

    def no_browser(_chromium, **_kwargs):
        raise AssertionError("the browser must not start")

    monkeypatch.setattr(recorder, "launch_browser", no_browser)
    assert demo_video.main(["record", str(tmp_path)]) == 3
    err = capsys.readouterr().err
    assert "ffmpeg ontbreekt" in err
    assert montage.install_command() in err
    assert not (tmp_path / "work" / "rec").exists()


def test_ffmpeg_without_h264_stops_record_before_the_recording(
    tmp_path, monkeypatch, capsys
):
    write(tmp_path)
    monkeypatch.setattr(
        montage, "preflight", lambda: ["ffmpeg heeft geen H.264-encoder (libx264)"]
    )
    assert demo_video.main(["record", str(tmp_path)]) == 3
    assert "H.264" in capsys.readouterr().err
    assert not (tmp_path / "work" / "rec").exists()


# --- 3: the environment cannot be reached ---------------------------------------------------


@pytest.mark.needs_ffmpeg
@pytest.mark.needs_chromium
def test_unreachable_environment_exit_3_hint_fictional(tmp_path):
    with socket.socket() as probe:  # a port nobody listens on
        probe.bind(("127.0.0.1", 0))
        port = probe.getsockname()[1]
    unreachable = textwrap.dedent(f"""\
        from recorder import part, step


        @part("a")
        def a(stage):
            stage.page.goto("http://127.0.0.1:{port}/")


        @step("a1")
        def a1(stage):
            pass
        """)
    write(tmp_path, record=unreachable)
    done = subprocess.run(
        [sys.executable, SCRIPT, "record", str(tmp_path)],
        capture_output=True,
        text=True,
        check=False,
    )
    assert done.returncode == 3, done.stdout + done.stderr
    assert "niet bereikbaar" in done.stdout
    assert "data: fictional" in done.stdout
