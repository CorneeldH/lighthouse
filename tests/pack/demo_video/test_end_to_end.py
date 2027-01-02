"""The example stories of the pack end to end: check, voice, record, build and verify.

The voice comes from an `httpx.MockTransport` that answers with a short real mp3, made by
ffmpeg, plus `alignment`: never the real API. `voice` runs in process through
`demo_video.main`, the one way to hand it that transport (the CLI builds its own client);
only `lighthouse config` is replaced there, by the default values. `check`, `record`, `build`
and `verify` run as the real CLI in a subprocess.

The platform example cuts a wait in its last part, so its flow is voice, record, voice (only
the closing sentence with the real total duration), build, verify.
"""

import base64
import contextlib
import io
import json
import os
import shutil
import subprocess
import sys
from dataclasses import dataclass, field
from pathlib import Path

import demo_video
import httpx
import pytest
import recorder
import shots
import stage
import story
import voice

from tests.pack.demo_video import evidence

ENGINE = Path(recorder.__file__).resolve().parent
SCRIPT = ENGINE / "demo_video.py"
EXAMPLE = ENGINE / "example"
KEY = "sk-e2e-fictief-0000"
VOICE_ID = "gCJROUe9eMZaWlhNj1z0"
MODEL_ID = "eleven_v4"
DIALOGUE = "/v1/text-to-dialogue/with-timestamps"
# The longer sentence of the re-recorded part: same number, so the frame still holds.
LONGER_RECOVERY = (
    "Na herstel en een nieuwe synchronisatie toont het dashboard ook een fte van 0,6."
)

# --- helpers --------------------------------------------------------------------------------


def copy_example(kind: str, dest: Path) -> Path:
    shutil.copytree(EXAMPLE / kind, dest)
    return dest


def cli(command: str, video: Path, *args: str) -> subprocess.CompletedProcess:
    """The real CLI, with the key in the environment: the command must drop it itself."""
    env = {**os.environ, voice.KEY_VARIABLE: KEY}
    return subprocess.run(
        [sys.executable, str(SCRIPT), command, str(video), *args],
        capture_output=True,
        text=True,
        check=False,
        env=env,
    )


def ok(done: subprocess.CompletedProcess) -> str:
    assert done.returncode == 0, done.stdout + done.stderr
    return done.stdout


def parsed(video: Path) -> story.Story:
    return story.parse((video / "story.md").read_text(encoding="utf-8"))


def flat(text: str) -> str:
    return " ".join(text.split())


def srt_text(video: Path, language: str) -> str:
    suffix = ".srt" if language == "nl" else ".en.srt"
    path = video / "output" / f"{video.resolve().name}{suffix}"
    lines = [
        line
        for line in path.read_text(encoding="utf-8").splitlines()
        if line.strip() and "-->" not in line and not line.strip().isdigit()
    ]
    return flat(" ".join(lines))


def streams(video: Path) -> list[dict]:
    mp4 = video / "output" / f"{video.resolve().name}.mp4"
    done = subprocess.run(
        ["ffprobe", "-v", "error", "-show_streams", "-of", "json", str(mp4)],
        capture_output=True,
        text=True,
        check=True,
    )
    return json.loads(done.stdout)["streams"]


@dataclass
class FakeElevenLabs:
    """Answers each text-to-dialogue request with a real mp3 as long as the sentence needs."""

    scratch: Path
    requests: list[httpx.Request] = field(default_factory=list)

    def texts(self, since: int = 0) -> list[str]:
        return [json.loads(r.content)["inputs"][0]["text"] for r in self.requests[since:]]

    def _mp3(self, seconds: float) -> bytes:
        path = self.scratch / f"{seconds:.2f}.mp3"
        if not path.is_file():
            self.scratch.mkdir(parents=True, exist_ok=True)
            subprocess.run(
                [
                    "ffmpeg", "-hide_banner", "-nostdin", "-y", "-f", "lavfi",
                    "-i", f"aevalsrc=0.2*sin(2*PI*220*t)*(0.6+0.4*sin(2*PI*3*t)):s=44100:c=mono:d={seconds:.2f}",
                    "-c:a", "libmp3lame", "-b:a", "128k", str(path),
                ],
                capture_output=True,
                check=True,
            )
        return path.read_bytes()

    def handle(self, request: httpx.Request) -> httpx.Response:
        self.requests.append(request)
        text = json.loads(request.content)["inputs"][0]["text"]
        # A calm speaker: thirteen characters a second, never under 1.2 s.
        seconds = round(max(1.2, len(text) / 13), 2)
        step = seconds / len(text)
        alignment = {
            "characters": list(text),
            "character_start_times_seconds": [round(i * step, 3) for i in range(len(text))],
            "character_end_times_seconds": [round((i + 1) * step, 3) for i in range(len(text))],
        }
        body = {"audio_base64": base64.b64encode(self._mp3(seconds)).decode(), "alignment": alignment}
        return httpx.Response(200, json=body)


def run_voice(video: Path, api: FakeElevenLabs | None, home: Path) -> tuple[int, str]:
    """`demo_video.main(["voice", video])` in process, with the key and the fake API.

    Without `api` there is no key: `voice` must record the silent state.
    """
    real_client = httpx.Client

    def no_request(request: httpx.Request) -> httpx.Response:
        raise AssertionError(f"voice without a key sent a request: {request.url}")

    def client(**kwargs):
        handle = api.handle if api is not None else no_request
        return real_client(transport=httpx.MockTransport(handle), **kwargs)

    with pytest.MonkeyPatch.context() as patch:
        if api is None:
            patch.delenv(voice.KEY_VARIABLE, raising=False)
        else:
            patch.setenv(voice.KEY_VARIABLE, KEY)
        patch.setattr(demo_video.Path, "home", lambda: home)
        defaults = {"demo_video.voice_id": VOICE_ID, "demo_video.model_id": MODEL_ID}
        patch.setattr(demo_video, "read_config", lambda key, cwd=None: defaults[key])
        patch.setattr(demo_video, "read_optional_config", lambda key, cwd=None: None)
        patch.setattr(httpx, "Client", client)
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            code = demo_video.main(["voice", str(video)])
    return code, out.getvalue()


def assert_streams(video: Path, *, voiced: bool) -> None:
    """Picture, AAC only with a voice, then the Dutch (default) and the English subtitles."""
    found = streams(video)
    kinds = [s["codec_type"] for s in found]
    assert kinds == (["video", "audio"] if voiced else ["video"]) + ["subtitle", "subtitle"]
    if voiced:
        assert found[1]["codec_name"] == "aac"
    subtitles = [s for s in found if s["codec_type"] == "subtitle"]
    assert [s["tags"]["language"] for s in subtitles] in (["dut", "eng"], ["nld", "eng"])
    assert [s["disposition"]["default"] for s in subtitles] == [1, 0]
    # The tags alone do not prove it: the Dutch stream holds the Dutch text, and so on.
    mp4 = video / "output" / f"{video.resolve().name}.mp4"
    for index, language in enumerate(("nl", "en")):
        done = subprocess.run(
            ["ffmpeg", "-v", "error", "-i", str(mp4), "-map", f"0:s:{index}", "-f", "srt", "-"],
            capture_output=True,
            text=True,
            check=True,
        )
        lines = [
            line
            for line in done.stdout.splitlines()
            if line.strip() and "-->" not in line and not line.strip().isdigit()
        ]
        assert flat(" ".join(lines)) == srt_text(video, language), language


def assert_every_sentence_in_subtitles(video: Path, *, closing: bool) -> None:
    told = parsed(video)
    timeline = recorder.read_timeline(video)
    nl, en = srt_text(video, "nl"), srt_text(video, "en")
    for sentence in shots.sentences(told, timeline):
        assert flat(sentence.nl) in nl, sentence.where
        assert flat(sentence.en) in en, sentence.where
    final_nl = stage.final_sentence(float(timeline.get("total_seconds") or 0.0), "nl")
    assert (flat(final_nl) in nl) is closing


# --- the examples as shipped ----------------------------------------------------------------


@pytest.mark.parametrize("kind", ["platform", "application"])
def test_example_passes_check(kind):
    done = cli("check", EXAMPLE / kind)
    assert done.returncode == 0, done.stdout + done.stderr
    assert done.stdout == ""


def test_platform_example_announces_its_fault_and_recovers():
    kinds = [step.kind for step in parsed(EXAMPLE / "platform").steps()]
    start = kinds.index("fault-notice")
    assert kinds[start : start + 3] == ["fault-notice", "fault", "recovery"]
    told = parsed(EXAMPLE / "platform")
    assert told.type == "platform"
    assert told.data == "fictional"
    assert parsed(EXAMPLE / "application").type == "application"


def test_check_passes_on_the_installed_example(lighthouse_bin, tmp_path, init_repo):
    init_repo(lighthouse_bin, tmp_path, "--pack", "demo-video")
    installed = tmp_path / ".lighthouse" / "scripts" / "demo_video"
    for kind in ("platform", "application"):
        video = installed / "example" / kind
        assert (video / "site" / "index.html").is_file()
        # init marks every Markdown file of a pack: check must skip that frontmatter field.
        assert "metadata:" in (video / "story.md").read_text(encoding="utf-8")
        done = subprocess.run(
            [sys.executable, str(installed / "demo_video.py"), "check", str(video)],
            capture_output=True,
            text=True,
            check=False,
        )
        assert done.returncode == 0, done.stdout + done.stderr


# --- platform with a voice ------------------------------------------------------------------


@dataclass
class Flow:
    video: Path
    api: FakeElevenLabs
    first: list[str]
    second: list[str]
    outputs: dict[str, str]


@pytest.fixture(scope="module")
def voiced_platform(tmp_path_factory) -> Flow:
    """The platform example with a voice: check, voice, record, voice, build, verify."""
    root = tmp_path_factory.mktemp("voiced")
    video = copy_example("platform", root / "platform")
    api = FakeElevenLabs(root / "mp3")
    outputs = {"check": ok(cli("check", video))}
    code, outputs["voice 1"] = run_voice(video, api, root / "home")
    assert code == 0, outputs["voice 1"]
    first = api.texts()
    outputs["record"] = ok(cli("record", video))
    code, outputs["voice 2"] = run_voice(video, api, root / "home")
    assert code == 0, outputs["voice 2"]
    second = api.texts(len(first))
    outputs["build"] = ok(cli("build", video))
    outputs["verify"] = ok(cli("verify", video))
    return Flow(video, api, first, second, outputs)


@pytest.mark.needs_ffmpeg
@pytest.mark.needs_chromium
def test_platform_with_voice(voiced_platform):
    flow = voiced_platform
    video = flow.video
    told = parsed(video)
    # The first voice run speaks every sentence: the overview ones of the engine and the steps.
    assert flow.first == [s.nl for s in shots.sentences(told, {})]
    for request in flow.api.requests:
        assert request.url.path == DIALOGUE
        assert request.headers["xi-api-key"] == KEY
        assert json.loads(request.content)["inputs"][0]["voice_id"] == VOICE_ID
    # The recording cut a wait: the second run adds only the closing sentence.
    timeline = recorder.read_timeline(video)
    assert timeline["cut"] is True
    assert flow.second == [stage.final_sentence(timeline["total_seconds"], "nl")]
    assert voice.NO_CHAR_TIMES not in flow.outputs["voice 1"]
    assert voice.NO_CHAR_TIMES not in flow.outputs["voice 2"]
    assert "terugval" not in flow.outputs["build"]
    assert "alle negen regels kloppen" in flow.outputs["verify"]
    assert_streams(video, voiced=True)
    assert_every_sentence_in_subtitles(video, closing=True)
    # A step after the cut shows its moment in the subtitles of both languages.
    moments = timeline["moments"]
    assert moments
    for entry in moments.values():
        assert f"({entry['nl']})" in srt_text(video, "nl")
        assert f"({entry['en']})" in srt_text(video, "en")
    output = video / "output"
    assert (output / "poster.jpg").is_file()
    assert (output / "index.html").is_file()
    assert sorted(p.name for p in (output / "frames").iterdir())
    report = (output / "report.md").read_text(encoding="utf-8")
    assert VOICE_ID in report
    assert "sleutel nergens gevonden" in ok(cli("scan", video))
    for name, text in flow.outputs.items():
        assert KEY not in text, name


@pytest.mark.needs_ffmpeg
@pytest.mark.needs_chromium
def test_part_recorded_again_later_gets_a_new_closing_sentence(voiced_platform, tmp_path):
    video = tmp_path / "platform"
    shutil.copytree(voiced_platform.video, video)
    before = recorder.read_timeline(video)
    path = video / "story.md"
    text = path.read_text(encoding="utf-8")
    old = next(s.nl for s in parsed(video).steps() if s.kind == "recovery")
    path.write_text(text.replace(f"nl: {old}", f"nl: {LONGER_RECOVERY}"), encoding="utf-8")
    api = FakeElevenLabs(tmp_path / "mp3")

    code, out = run_voice(video, api, tmp_path / "home")
    assert code == 0, out
    # Only the changed sentence: the closing one still holds the old total, from the cache.
    assert api.texts() == [LONGER_RECOVERY]

    recorded = ok(cli("record", video))
    assert "deel form is actueel" in recorded
    assert "deel db is actueel" in recorded
    assert "deel dash opgenomen" in recorded
    after = recorder.read_timeline(video)
    for key in ("form", "db"):
        assert after["parts"][key] == before["parts"][key]
    assert after["total_seconds"] == pytest.approx(
        sum(entry["elapsed"] for entry in after["parts"].values())
    )
    assert after["total_seconds"] > before["total_seconds"]

    code, out = run_voice(video, api, tmp_path / "home")
    assert code == 0, out
    final_old = stage.final_sentence(before["total_seconds"], "nl")
    final_new = stage.final_sentence(after["total_seconds"], "nl")
    assert api.texts(1) == ([final_new] if final_new != final_old else [])

    ok(cli("build", video))
    assert "alle negen regels kloppen" in ok(cli("verify", video))
    nl = srt_text(video, "nl")
    assert flat(final_new) in nl
    assert flat(LONGER_RECOVERY) in nl
    assert_streams(video, voiced=True)


# --- application with a voice ---------------------------------------------------------------


@pytest.mark.needs_ffmpeg
@pytest.mark.needs_chromium
def test_application_with_voice(tmp_path):
    video = copy_example("application", tmp_path / "application")
    api = FakeElevenLabs(tmp_path / "mp3")
    ok(cli("check", video))
    code, out = run_voice(video, api, tmp_path / "home")
    assert code == 0, out
    told = parsed(video)
    # No overview in an application demo: only the sentences of the steps.
    assert api.texts() == [step.nl for step in told.steps()]
    ok(cli("record", video))
    assert recorder.read_timeline(video)["cut"] is False
    ok(cli("build", video))
    assert "alle negen regels kloppen" in ok(cli("verify", video))
    assert_streams(video, voiced=True)
    assert_every_sentence_in_subtitles(video, closing=False)
    nl = srt_text(video, "nl")
    assert stage.overview_sentences(told, "nl")[0] not in nl
    visual = next(step.visual for step in told.steps() if step.visual)
    assert f"[{visual}]" in nl


# --- platform without a key -----------------------------------------------------------------


@pytest.fixture(scope="module")
def recorded_platform(tmp_path_factory) -> Path:
    """The platform example recorded, `voice` never run, in a path with a space and an accent."""
    video = copy_example("platform", tmp_path_factory.mktemp("recorded") / "opname met spatie é")
    ok(cli("record", video))
    return video


@pytest.mark.needs_ffmpeg
@pytest.mark.needs_chromium
def test_platform_without_key_is_silent_and_passes_verify(recorded_platform, tmp_path):
    video = tmp_path / "stille vídeo"
    shutil.copytree(recorded_platform, video)
    code, out = run_voice(video, None, tmp_path / "home")
    assert code == 0, out
    assert "sleutel van ElevenLabs ontbreekt" in out
    # No sentence changes length without a voice: every part is still current.
    recorded = ok(cli("record", video))
    assert "opgenomen" not in recorded
    built = ok(cli("build", video))
    assert "terugval: stille video met ondertitels (stand stil, geen sleutel)" in built
    assert "alle negen regels kloppen" in ok(cli("verify", video))
    assert_streams(video, voiced=False)
    assert_every_sentence_in_subtitles(video, closing=True)
    mp4 = video / "output" / f"{video.name}.mp4"
    srt = video / "output" / f"{video.name}.srt"
    assert mp4.is_file() and srt.is_file()
    assert all(s["codec_type"] != "audio" for s in streams(video))
    if target := os.environ.get("DEMO_VIDEO_EVIDENCE_DIR"):
        folder = evidence.write(video, Path(target) / "stil")
        for frame in ("frame-begin.png", "frame-midden.png", "frame-einde.png"):
            assert (folder / frame).stat().st_size > 0


@pytest.mark.needs_ffmpeg
@pytest.mark.needs_chromium
def test_build_stops_when_voice_never_ran(recorded_platform, tmp_path):
    video = tmp_path / "platform"
    shutil.copytree(recorded_platform, video)
    done = cli("build", video)
    assert done.returncode == 1, done.stdout + done.stderr
    assert "voice is nog niet gedraaid" in done.stdout
    assert not (video / "output").exists()
