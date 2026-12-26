"""Tests for `montage.py` and the `build` command.

The tests that run ffmpeg make their own test audio and video with it and carry
`needs_ffmpeg`. The engine images come from a fake renderer that draws solid PNGs with ffmpeg,
so only the tests that use the real renderer need Chromium.
"""

import json
import re
import subprocess
from pathlib import Path

import demo_video
import hashing
import montage
import pytest
import recorder
import shots
import stage
import story
import voice

STORY = """---
title: Titel van de demo
title_en: Title of the demo
summary: Een korte samenvatting.
summary_en: A short summary.
type: application
data: fictional
---

## deel: Het deel

### s1
nl: Hier opent het scherm.
en: Here the screen opens.

### s2
nl: Daarna klik je op opslaan.
en: Then you click save.
"""

VOICE = {"voice_id": "v", "model_id": "m"}
NAVY = (0x0B, 0x1F, 0x3A)
GREEN = (0x00, 0xFF, 0x00)
RED = (0xFF, 0x00, 0x00)
BLUE = (0x00, 0x00, 0xFF)


# --- helpers --------------------------------------------------------------------------------


def ffmpeg(*args):
    done = subprocess.run(
        ["ffmpeg", "-hide_banner", "-nostdin", "-y", *args], capture_output=True, text=True, check=False
    )
    assert done.returncode == 0, done.stderr[-2000:]
    return done


def make_webm(path, colour, seconds):
    path.parent.mkdir(parents=True, exist_ok=True)
    ffmpeg(
        "-f", "lavfi", "-i", f"color=c={colour}:s=1280x720:r=25:d={seconds}",
        "-c:v", "libvpx", "-b:v", "1M", "-deadline", "realtime", "-cpu-used", "8", str(path),
    )


def make_mp3(path, seconds, expression="0.1*sin(2*PI*440*t)"):
    path.parent.mkdir(parents=True, exist_ok=True)
    ffmpeg(
        "-f", "lavfi", "-i", f"aevalsrc={expression}:s=44100:c=mono:d={seconds}",
        "-c:a", "libmp3lame", "-b:a", "128k", str(path),
    )


def write_timeline(directory, steps, cut=False, moments=None, total=8.0):
    data = {
        "total_seconds": total,
        "cut": cut,
        "parts": {"deel": {"elapsed": total, "cuts": [[1.0, 2.0]] if cut else [], "steps": steps}},
        "moments": moments or {},
    }
    path = recorder.timeline_path(directory)
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(data))


def entry(name, sentence_at, seconds, segments):
    return {
        "video": f"rec/deel/{name}.webm",
        "segments": [{"video": f"rec/deel/{file}", "recorded": recorded} for file, recorded in segments],
        "start": sentence_at,
        "sentence_at": sentence_at,
        "seconds": seconds,
    }


def prepare(directory, *, timeline_steps=None, recordings=True, colours=("red", "blue")):
    directory.mkdir(parents=True, exist_ok=True)
    (directory / "story.md").write_text(STORY)
    steps = timeline_steps or {
        "s1": entry("s1", 0.5, 2.2, [("s1.webm", 2.7)]),
        "s2": entry("s2", 0.5, 2.5, [("s2.webm", 3.0)]),
    }
    write_timeline(directory, steps)
    if recordings:
        for (name, item), colour in zip(steps.items(), colours, strict=False):
            for segment in item["segments"]:
                make_webm(directory / "work" / segment["video"], colour, segment["recorded"] + 0.3)
    return story.parse(STORY)


def write_voice(directory, parsed, seconds=1.2, expression="0.1*sin(2*PI*440*t)", skip=()):
    work = directory / "work"
    work.mkdir(parents=True, exist_ok=True)
    (work / "voice.json").write_text(json.dumps(VOICE))
    for sentence in shots.sentences(parsed, recorder.read_timeline(directory)):
        if sentence.name in skip:
            continue
        key = voice.cache_key(sentence.nl, voice.LANGUAGE, VOICE["voice_id"], VOICE["model_id"])
        make_mp3(work / "audio" / f"{key}.mp3", seconds, expression)
        (work / "audio" / f"{key}.json").write_text(json.dumps({"alignment": None, "duration": seconds}))


def write_voice_files_only(directory, parsed, skip=()):
    """Voice cache entries without real audio, for the checks that run before ffmpeg."""
    work = directory / "work"
    (work / "audio").mkdir(parents=True, exist_ok=True)
    (work / "voice.json").write_text(json.dumps(VOICE))
    for sentence in shots.sentences(parsed, recorder.read_timeline(directory)):
        if sentence.name in skip:
            continue
        key = voice.cache_key(sentence.nl, voice.LANGUAGE, VOICE["voice_id"], VOICE["model_id"])
        (work / "audio" / f"{key}.mp3").write_bytes(b"mp3")
        (work / "audio" / f"{key}.json").write_text(json.dumps({"alignment": None, "duration": 1.0}))


def stamp_part_hashes(directory, parsed):
    """The part hashes `record` stores with each part, for a timeline made by hand."""
    data = recorder.read_timeline(directory)
    for key, value in hashing.part_hashes(directory, parsed).items():
        data["parts"][key]["hash"] = value
    recorder.timeline_path(directory).write_text(json.dumps(data))


class FakeRenderer:
    """Solid PNGs: navy pages, a fully transparent overlay, a green label."""

    def __init__(self):
        self.pages = []
        self.overlays = []

    def page(self, html, out):
        self.pages.append(html)
        ffmpeg("-f", "lavfi", "-i", "color=c=0x0b1f3a:s=1280x720", "-frames:v", "1", str(out))

    def overlay(self, html, out):
        self.overlays.append(html)
        ffmpeg(
            "-f", "lavfi", "-i", "color=c=black@0.0:s=1280x720,format=rgba",
            "-frames:v", "1", str(out),
        )

    def label(self, out):
        size = f"{stage.LABEL_W}x{stage.LABEL_H}"
        ffmpeg("-f", "lavfi", "-i", f"color=c=0x00ff00:s={size}", "-frames:v", "1", str(out))


def probe(path):
    done = subprocess.run(
        ["ffprobe", "-v", "error", "-show_streams", "-show_format", "-of", "json", str(path)],
        capture_output=True, text=True, check=True,
    )
    return json.loads(done.stdout)


def streams(path, kind):
    return [s for s in probe(path)["streams"] if s["codec_type"] == kind]


def pixel(path, at, x, y, *, last=False):
    """The colour at (x, y) of the frame at `at` seconds, or of the very last frame."""
    seek = ["-sseof", "-0.5"] if last else ["-ss", f"{at:.3f}"]
    count = [] if last else ["-frames:v", "1"]
    done = subprocess.run(
        ["ffmpeg", "-v", "error", *seek, "-i", str(path), *count,
         "-f", "rawvideo", "-pix_fmt", "rgb24", "-"],
        capture_output=True, check=True,
    )
    size = 1280 * 720 * 3
    frame = done.stdout[-size:] if last else done.stdout[:size]
    assert len(frame) == size
    i = (y * 1280 + x) * 3
    return tuple(frame[i : i + 3])


def near(colour, wanted, slack=48):
    return all(abs(a - b) <= slack for a, b in zip(colour, wanted, strict=True))


def loudness(path):
    done = subprocess.run(
        ["ffmpeg", "-hide_banner", "-nostats", "-i", str(path), "-map", "0:a",
         "-af", "ebur128=peak=true", "-f", "null", "-"],
        capture_output=True, text=True, check=True,
    )
    integrated = float(re.findall(r"I:\s+(-?[\d.]+) LUFS", done.stderr)[-1])
    peak = float(re.findall(r"Peak:\s+(-?[\d.]+|-inf) dBFS", done.stderr)[-1])
    return integrated, peak


def first_sound(path):
    done = subprocess.run(
        ["ffmpeg", "-hide_banner", "-nostats", "-i", str(path), "-map", "0:a",
         "-af", "silencedetect=n=-50dB:d=0.2", "-f", "null", "-"],
        capture_output=True, text=True, check=True,
    )
    return float(re.findall(r"silence_end: ([\d.]+)", done.stderr)[0])


def run_build(directory, parsed, *, silent):
    return montage.build(parsed, directory, directory / "output", silent=silent, renderer=FakeRenderer())


# --- preflight ------------------------------------------------------------------------------


@pytest.mark.parametrize(
    ("system", "release", "command"),
    [
        ("Darwin", "", "brew install ffmpeg"),
        ("Linux", "ID=ubuntu\nID_LIKE=debian\n", "sudo apt-get install ffmpeg"),
        ("Linux", "ID=debian\n", "sudo apt-get install ffmpeg"),
        ("Linux", 'ID=fedora\n', "sudo dnf install ffmpeg"),
        ("Linux", 'ID="rocky"\nID_LIKE="rhel centos fedora"\n', "sudo dnf install ffmpeg"),
        ("Linux", "ID=arch\n", "sudo pacman -S ffmpeg"),
        ("Windows", "", "winget install --id Gyan.FFmpeg"),
    ],
)
def test_install_command_per_os(system, release, command):
    assert montage.install_command(system, release) == command


def test_install_command_unknown_linux_still_names_ffmpeg():
    assert "ffmpeg" in montage.install_command("Linux", "ID=plan9\n")


def test_preflight_names_missing_tools_with_install_command():
    problems = montage.preflight(which=lambda tool: None)
    assert len(problems) == 2
    assert "ffmpeg ontbreekt" in problems[0]
    assert "ffprobe ontbreekt" in problems[1]
    assert all(montage.install_command() in problem for problem in problems)


def test_preflight_names_missing_h264_and_filters():
    def capture(args):
        return " V....D libx265 H.265\n" if args[-1] == "-encoders" else " .. ebur128 A->N\n"

    problems = montage.preflight(which=lambda tool: f"/bin/{tool}", capture=capture)
    text = "\n".join(problems)
    assert "H.264" in text
    assert "loudnorm" in text
    assert "tpad" in text


def test_preflight_passes_with_everything():
    filters = "".join(f" T. {name} A->A x\n" for name in montage.FILTERS)

    def capture(args):
        return " V....D libx264 H.264\n" if args[-1] == "-encoders" else filters

    assert montage.preflight(which=lambda tool: f"/bin/{tool}", capture=capture) == []


def test_missing_ffmpeg_exit_3_with_install_command(tmp_path, monkeypatch, capsys):
    (tmp_path / "story.md").write_text(STORY)
    monkeypatch.setenv("PATH", "")
    assert demo_video.main(["build", str(tmp_path), "--silent"]) == 3
    err = capsys.readouterr().err
    assert "ffmpeg ontbreekt" in err
    assert montage.install_command() in err


# --- builders and the loudness rule ---------------------------------------------------------


def test_loudness_filter_one_gain_and_limiter_only_above_the_ceiling():
    assert montage.loudness_filter(-26.0, -12.0) == "volume=10.00dB"
    quiet_peaks = montage.loudness_filter(-26.0, -11.6)
    assert quiet_peaks == "volume=10.00dB"
    loud_peaks = montage.loudness_filter(-26.0, -11.4)
    assert loud_peaks.startswith("volume=10.00dB,")
    assert ",alimiter=" in loud_peaks
    assert "level=0" in loud_peaks, "no automatic level: the gain stays the one correction"
    assert montage.loudness_filter(-12.0, -3.0) == "volume=-4.00dB"


def test_parse_loudnorm_reads_the_last_json_block():
    text = 'noise {"a": 1}\n[Parsed_loudnorm_0 @ 0x1]\n{\n "input_i" : "-23.40",\n "input_tp" : "-5.10"\n}\n'
    assert montage.parse_loudnorm(text) == (-23.4, -5.1)
    with pytest.raises(montage.MontageError):
        montage.parse_loudnorm('{"input_i": "-inf", "input_tp": "-inf"}')
    with pytest.raises(montage.FfmpegError):
        montage.parse_loudnorm("no json")


def test_builders_are_argument_lists(tmp_path):
    png, out, label = tmp_path / "a b.png", tmp_path / "o.mp4", tmp_path / "l.png"
    built = [
        montage.image_clip_args(png, out, 30, label),
        montage.image_clip_args(png, out, 30, label, tmp_path / "m.png"),
        montage.recording_clip_args([tmp_path / "s.webm", tmp_path / "s.1.webm"], out, 30, 0.5, label),
        montage.audio_track_args([(1.0, tmp_path / "x.mp3", 2.0)], 4.0, out),
        montage.mux_args(tmp_path / "c.txt", None, tmp_path / "n.srt", tmp_path / "e.srt", out, None),
        montage.frame_args(out, 1.0, tmp_path / "f.jpg"),
    ]
    for args in built:
        assert isinstance(args, list)
        assert all(isinstance(arg, str) for arg in args)
        assert args[0] == "ffmpeg"
    assert str(png) in built[0]


def test_builders_pass_absolute_paths(tmp_path, monkeypatch):
    # ffmpeg reads a relative `a:b.png` as protocol `a`: every file goes in absolute
    monkeypatch.chdir(tmp_path)
    rel = Path("a:b")
    built = [
        montage.image_clip_args(rel / "p.png", rel / "o.mp4", 30, rel / "l.png", rel / "m.png"),
        montage.recording_clip_args([rel / "s.webm"], rel / "o.mp4", 30, 0.5, rel / "l.png"),
        montage.audio_track_args([(1.0, rel / "x.mp3", 2.0)], 4.0, rel / "t.wav"),
        montage.loudness_args(rel / "t.wav"),
        montage.mux_args(rel / "c.txt", rel / "t.wav", rel / "n.srt", rel / "e.srt", rel / "o.mp4", None),
        montage.frame_args(rel / "o.mp4", 1.0, rel / "f.jpg"),
    ]
    for args in built:
        named = [arg for arg in args if "a:b" in arg]
        assert named, args
        assert all(arg.startswith(str(tmp_path.resolve())) for arg in named), named


def test_probes_pass_absolute_paths(tmp_path, monkeypatch):
    monkeypatch.chdir(tmp_path)
    seen = []
    monkeypatch.setattr(montage, "_run", lambda args: seen.append(args) or subprocess.CompletedProcess(args, 0, "1\n", ""))
    montage.probe_seconds(Path("a:b.mp3"))
    montage.has_frames(Path("a:b.webm"))
    assert [args[-1] for args in seen] == [str(tmp_path.resolve() / "a:b.mp3"), str(tmp_path.resolve() / "a:b.webm")]


def test_image_input_takes_the_path_literally(tmp_path):
    args = montage.image_clip_args(tmp_path / "100%.png", tmp_path / "o.mp4", 30, tmp_path / "l.png")
    first = args.index(str(tmp_path / "100%.png"))
    assert args[first - 9 : first - 5] == ["-f", "image2", "-pattern_type", "none"]


def test_mux_marks_nl_default_and_adds_aac_only_with_a_track(tmp_path):
    silent = montage.mux_args(tmp_path / "c.txt", None, tmp_path / "n.srt", tmp_path / "e.srt", tmp_path / "o.mp4", None)
    voiced = montage.mux_args(tmp_path / "c.txt", tmp_path / "v.wav", tmp_path / "n.srt", tmp_path / "e.srt", tmp_path / "o.mp4", "volume=1dB")
    assert "aac" not in silent
    assert "-an" in silent
    assert voiced[voiced.index("-c:a") + 1] == "aac"
    assert voiced[voiced.index("-af") + 1] == "volume=1dB"
    for args in (silent, voiced):
        assert args[args.index("-disposition:s:0") + 1] == "default"
        assert args[args.index("-disposition:s:1") + 1] == "0"
        assert "language=dut" in args
        assert "language=eng" in args


def test_concat_list_quotes_paths(tmp_path):
    text = montage.concat_list_text([tmp_path / "it's.mp4"])
    assert text == f"file '{tmp_path.resolve()}/it'\\''s.mp4'\n"


# --- what build needs before it starts ------------------------------------------------------


def touch_recordings(directory):
    for name in ("s1", "s2"):
        path = directory / "work" / "rec" / "deel" / f"{name}.webm"
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_bytes(b"")


def test_build_without_voice_run_stops_unless_silent_flag(tmp_path):
    parsed = prepare(tmp_path, recordings=False)
    touch_recordings(tmp_path)
    with pytest.raises(montage.MontageError) as error:
        montage.inputs(parsed, tmp_path, silent=False)
    text = " ".join(error.value.messages)
    assert "voice is nog niet gedraaid" in text
    assert "--silent" in text
    assert montage.inputs(parsed, tmp_path, silent=True).silent


def test_half_voiced_story_stops(tmp_path):
    parsed = prepare(tmp_path, recordings=False)
    write_voice_files_only(tmp_path, parsed, skip={"s2"})
    with pytest.raises(montage.MontageError) as error:
        montage.inputs(parsed, tmp_path, silent=False)
    text = " ".join(error.value.messages)
    assert "stap s2" in text
    assert "stap s1" not in text
    assert "voice opnieuw" in text


def test_missing_closing_sentence_after_a_cut_names_it_and_voice_again(tmp_path):
    parsed = prepare(tmp_path, recordings=False)
    tl = recorder.read_timeline(tmp_path)
    tl["cut"] = True
    recorder.timeline_path(tmp_path).write_text(json.dumps(tl))
    write_voice_files_only(tmp_path, parsed, skip={shots.FINAL})
    with pytest.raises(montage.MontageError) as error:
        montage.inputs(parsed, tmp_path, silent=False)
    assert error.value.messages[0].startswith("stap slotbeeld")
    assert "voice opnieuw" in error.value.messages[0]


def test_silent_state_allows_silent_build_inputs(tmp_path):
    parsed = prepare(tmp_path, recordings=False)
    assert not montage.silent_state(tmp_path)
    (tmp_path / "work" / "state.json").write_text(json.dumps({"voice": voice.SILENT_STATE}))
    assert montage.silent_state(tmp_path)


def test_nothing_recorded_stops(tmp_path):
    (tmp_path / "story.md").write_text(STORY)
    with pytest.raises(montage.MontageError) as error:
        montage.inputs(story.parse(STORY), tmp_path, silent=True)
    assert "draai eerst record" in error.value.messages[0]


def test_missing_recording_file_names_the_part(tmp_path):
    parsed = prepare(tmp_path, recordings=False)
    with pytest.raises(montage.MontageError) as error:
        montage.inputs(parsed, tmp_path, silent=True)
    assert "record --part deel" in error.value.messages[0]


# --- build with ffmpeg ----------------------------------------------------------------------


@pytest.mark.needs_ffmpeg
def test_build_has_two_subtitle_tracks_nl_default(tmp_path):
    parsed = prepare(tmp_path / "261225_demo")
    result = run_build(tmp_path / "261225_demo", parsed, silent=True)
    assert result.mp4 == tmp_path / "261225_demo" / "output" / "261225_demo.mp4"
    subtitles = streams(result.mp4, "subtitle")
    assert [s["tags"]["language"] for s in subtitles] in (["dut", "eng"], ["nld", "eng"])
    assert [s["disposition"]["default"] for s in subtitles] == [1, 0]
    first = subprocess.run(
        ["ffmpeg", "-v", "error", "-i", str(result.mp4), "-map", "0:s:0", "-f", "srt", "-"],
        capture_output=True, text=True, check=True,
    ).stdout
    assert "Hier opent het scherm." in first, "the default stream holds the Dutch text"
    assert result.srt_nl.name == "261225_demo.srt"
    assert result.srt_en.name == "261225_demo.en.srt"
    assert "Hier opent het scherm." in result.srt_nl.read_text()
    assert "Here the screen opens." in result.srt_en.read_text()
    assert result.vtt_nl.read_text().startswith("WEBVTT")
    assert "Then you click save." in result.vtt_en.read_text()
    assert streams(result.mp4, "video")[0]["codec_name"] == "h264"


@pytest.mark.needs_ffmpeg
def test_silent_build_has_no_audio_stream(tmp_path):
    parsed = prepare(tmp_path)
    result = run_build(tmp_path, parsed, silent=True)
    assert streams(result.mp4, "audio") == []


@pytest.mark.needs_ffmpeg
def test_voice_build_has_aac(tmp_path):
    parsed = prepare(tmp_path)
    write_voice(tmp_path, parsed)
    result = run_build(tmp_path, parsed, silent=False)
    audio = streams(result.mp4, "audio")
    assert [s["codec_name"] for s in audio] == ["aac"]
    video = streams(result.mp4, "video")[0]
    assert abs(float(audio[0]["duration"]) - float(video["duration"])) < 0.1


@pytest.mark.needs_ffmpeg
def test_video_lasts_the_planned_frames_and_steps_are_trimmed(tmp_path):
    # recordings run 0.3 s past their planned length: the step keeps sentence_at + seconds
    parsed = prepare(tmp_path)
    result = run_build(tmp_path, parsed, silent=True)
    planned = shots.FPS * shots.TITLE_SECONDS + round(2.7 * shots.FPS) + round(3.0 * shots.FPS)
    video = streams(result.mp4, "video")[0]
    assert int(video["nb_frames"]) == planned
    assert result.duration == pytest.approx(planned / shots.FPS)


@pytest.mark.needs_ffmpeg
def test_speech_starts_at_sentence_at(tmp_path):
    parsed = prepare(tmp_path)
    write_voice(tmp_path, parsed)
    result = run_build(tmp_path, parsed, silent=False)
    assert first_sound(result.mp4) == pytest.approx(shots.TITLE_SECONDS + 0.5, abs=0.1)


@pytest.mark.needs_ffmpeg
def test_loudness_within_1lu_of_minus_16(tmp_path):
    parsed = prepare(tmp_path)
    write_voice(tmp_path, parsed, expression="0.02*sin(2*PI*440*t)")
    result = run_build(tmp_path, parsed, silent=False)
    integrated, peak = loudness(result.mp4)
    assert abs(integrated - montage.TARGET_LUFS) <= 1.0
    assert peak <= -1.0


@pytest.mark.needs_ffmpeg
def test_limiter_keeps_the_true_peak_at_most_minus_1(tmp_path):
    # a quiet tone with short loud clicks: one gain to -16 LUFS would push the clicks far over
    parsed = prepare(tmp_path)
    clicks = "0.1*sin(2*PI*440*t)+if(lt(mod(t\\,0.5)\\,0.0005)\\,0.8\\,0)"
    write_voice(tmp_path, parsed, expression=clicks)
    result = run_build(tmp_path, parsed, silent=False)
    integrated, peak = loudness(result.mp4)
    assert peak <= -1.0
    assert abs(integrated - montage.TARGET_LUFS) <= 1.0


@pytest.mark.needs_ffmpeg
def test_label_in_first_and_last_frame(tmp_path):
    parsed = prepare(tmp_path)
    result = run_build(tmp_path, parsed, silent=True)
    x = montage.LABEL_X + stage.LABEL_W // 2
    y = montage.LABEL_Y + stage.LABEL_H // 2
    assert near(pixel(result.mp4, 0.0, x, y), GREEN)
    assert near(pixel(result.mp4, 0.0, x, y, last=True), GREEN)
    assert near(pixel(result.mp4, shots.TITLE_SECONDS + 1.0, x, y), GREEN)
    assert near(pixel(result.mp4, 0.0, 640, 360), NAVY)
    assert near(pixel(result.mp4, 0.0, 640, 360, last=True), BLUE)
    assert montage.LABEL_X + stage.LABEL_W <= stage.WIDTH
    assert montage.LABEL_X >= stage.WIDTH - stage.SAFE_RIGHT
    assert montage.LABEL_Y + stage.LABEL_H <= stage.SAFE_TOP


@pytest.mark.needs_ffmpeg
def test_segments_of_a_step_are_joined_in_order(tmp_path):
    steps = {
        "s1": entry("s1", 0.5, 2.2, [("s1.webm", 1.0), ("s1.1.webm", 1.7)]),
        "s2": entry("s2", 0.5, 2.5, [("s2.webm", 3.0)]),
    }
    parsed = prepare(tmp_path, timeline_steps=steps, recordings=False)
    make_webm(tmp_path / "work" / "rec" / "deel" / "s1.webm", "red", 1.0)
    make_webm(tmp_path / "work" / "rec" / "deel" / "s1.1.webm", "blue", 2.0)
    make_webm(tmp_path / "work" / "rec" / "deel" / "s2.webm", "red", 3.3)
    result = run_build(tmp_path, parsed, silent=True)
    start = shots.TITLE_SECONDS
    assert near(pixel(result.mp4, start + 0.3, 640, 360), RED)
    assert near(pixel(result.mp4, start + 1.5, 640, 360), BLUE)


@pytest.mark.needs_ffmpeg
def test_moment_overlay_is_rendered_for_a_step_after_a_cut(tmp_path):
    parsed = prepare(tmp_path)
    tl = recorder.read_timeline(tmp_path)
    tl["cut"] = True
    tl["moments"] = {"s2": {"seconds": 420.0, "nl": "na 7 minuten", "en": "after 7 minutes"}}
    recorder.timeline_path(tmp_path).write_text(json.dumps(tl))
    renderer = FakeRenderer()
    result = montage.build(parsed, tmp_path, tmp_path / "output", silent=True, renderer=renderer)
    assert len(renderer.overlays) == 1
    assert "na 7 minuten" in renderer.overlays[0]
    assert "(na 7 minuten)" in result.srt_nl.read_text()
    assert any("Totale duur" in html for html in renderer.pages)


@pytest.mark.needs_ffmpeg
def test_frames_and_poster_are_derived(tmp_path):
    parsed = prepare(tmp_path)
    result = run_build(tmp_path, parsed, silent=True)
    names = sorted(path.name for path in (tmp_path / "output" / "frames").iterdir())
    assert names == ["end.jpg", "middle.jpg", "part-deel.jpg", "start.jpg"]
    assert result.poster == tmp_path / "output" / "poster.jpg"
    assert result.poster.read_bytes()[:2] == b"\xff\xd8"
    assert streams(tmp_path / "output" / "frames" / "end.jpg", "video")[0]["width"] == 1280


@pytest.mark.needs_ffmpeg
def test_path_with_spaces_and_non_ascii(tmp_path):
    directory = tmp_path / "map met spatie é" / "261225_ü"
    parsed = prepare(directory)
    result = run_build(directory, parsed, silent=True)
    assert result.mp4.is_file()


# --- the build command ----------------------------------------------------------------------


def test_build_command_stops_exit_1_without_voice(tmp_path, monkeypatch, capsys):
    prepare(tmp_path, recordings=False)
    monkeypatch.setattr(montage, "preflight", lambda: [])
    assert demo_video.main(["build", str(tmp_path)]) == 1
    assert "voice is nog niet gedraaid" in capsys.readouterr().out


def test_build_command_removes_key_before_the_browser(tmp_path, monkeypatch):
    prepare(tmp_path, recordings=False)
    monkeypatch.setattr(montage, "preflight", lambda: [])
    monkeypatch.setattr(montage, "inputs", lambda *a, **k: object())
    monkeypatch.setattr(recorder, "stale_parts", lambda *a: [])
    monkeypatch.setattr(hashing, "current", lambda *a: {"output": "x"})
    monkeypatch.setenv("ELEVENLABS_API_KEY", "sk-test-123")
    seen = {}

    def no_browser(chromium, **_kwargs):
        import os  # noqa: PLC0415

        seen["key"] = os.environ.get("ELEVENLABS_API_KEY")
        raise recorder.BrowserMissing("geen browser")

    monkeypatch.setattr(recorder, "launch_browser", no_browser)
    assert demo_video.main(["build", str(tmp_path), "--silent"]) == 3
    assert seen == {"key": None}


@pytest.mark.needs_ffmpeg
@pytest.mark.needs_chromium
def test_build_command_makes_a_silent_video_and_writes_hashes(tmp_path, capsys):
    directory = tmp_path / "261225_demo"
    prepare(directory)
    (directory / "record.py").write_text("X = 1\n")
    (directory / "work" / "state.json").write_text(json.dumps({"voice": voice.SILENT_STATE}))
    stamp_part_hashes(directory, story.parse(STORY))
    assert demo_video.main(["build", str(directory)]) == 0
    out = capsys.readouterr().out
    assert "stil" in out
    mp4 = directory / "output" / "261225_demo.mp4"
    assert streams(mp4, "audio") == []
    # the blue square of the real label, on the first and the last frame
    x, y = montage.LABEL_X + 36, montage.LABEL_Y + 36
    assert near(pixel(mp4, 0.0, x, y), (0x00, 0x33, 0x99), slack=24)
    assert near(pixel(mp4, 0.0, x, y, last=True), (0x00, 0x33, 0x99), slack=24)
    hashes = json.loads((directory / "work" / "hashes.json").read_text())
    assert hashes["state"] == "silent"
    assert set(hashes["parts"]) == {"deel"}
    assert len(hashes["output"]) == 64
    assert len(hashes["engine_version"]) == 64


@pytest.mark.needs_chromium
def test_browser_renderer_renders_label_and_transparent_overlay(tmp_path):
    from playwright.sync_api import sync_playwright  # noqa: PLC0415

    with sync_playwright() as playwright:
        browser = playwright.chromium.launch()
        try:
            renderer = montage.BrowserRenderer(browser)
            renderer.label(tmp_path / "label.png")
            renderer.overlay(stage.moment_html("na 7 minuten"), tmp_path / "moment.png")
            renderer.page(stage.final_html(420.0, "nl"), tmp_path / "final.png")
        finally:
            browser.close()
    for name in ("label.png", "moment.png", "final.png"):
        assert Path(tmp_path / name).read_bytes()[:8] == b"\x89PNG\r\n\x1a\n"
    # colour type 6 (RGBA) for the overlay and the label
    assert (tmp_path / "moment.png").read_bytes()[25] == 6
    assert (tmp_path / "label.png").read_bytes()[25] == 6


def test_a_hanging_ffmpeg_stops_with_an_error(monkeypatch):
    def hang(args, **kwargs):
        assert kwargs["timeout"] == montage.TIMEOUT_SECONDS
        raise subprocess.TimeoutExpired(args, kwargs["timeout"])

    monkeypatch.setattr(montage.subprocess, "run", hang)
    with pytest.raises(montage.FfmpegError, match="reageert niet"):
        montage._run(["ffmpeg", "-version"])


def test_part_hash_at_build_follows_the_voice_cache_not_the_silent_flag(tmp_path, monkeypatch):
    # a voice run happened, then `build --silent`: the part hashes match a voiced build,
    # because `record` planned the parts from that same voice cache
    parsed = prepare(tmp_path, recordings=False)
    touch_recordings(tmp_path)
    write_voice_files_only(tmp_path, parsed)
    monkeypatch.setattr(montage, "probe_seconds", lambda path: 1.0)

    def build_hashes(silent):
        # what `build` writes after the montage: `hashing.current`, then `hashing.write`
        prepared = montage.inputs(parsed, tmp_path, silent=silent)
        return hashing.write(tmp_path, hashing.current(tmp_path, parsed, prepared))

    voiced_parts = json.loads(build_hashes(silent=False).read_text())["parts"]
    silent = build_hashes(silent=True)
    data = json.loads(silent.read_text())
    assert data["state"] == "silent"
    assert data["parts"] == voiced_parts
    durations = voice.spoken_durations(parsed, tmp_path, montage.probe_seconds)
    expected = hashing.part_hash(parsed.parts[0], b"", durations, hashing.engine_version())
    assert data["parts"]["deel"] == expected


def test_one_probe_for_voice_record_and_build():
    assert demo_video.probe_duration is montage.probe_seconds


def test_silent_build_after_a_voice_run_needs_no_new_recording(tmp_path):
    # the voice was faster than the estimate: `record` gave s2 a slot of 1.6 s + rest
    steps = {
        "s1": entry("s1", 0.5, 2.2, [("s1.webm", 2.7)]),
        "s2": entry("s2", 0.5, 2.1, [("s2.webm", 2.6)]),
    }
    parsed = prepare(tmp_path, timeline_steps=steps, recordings=False)
    touch_recordings(tmp_path)
    write_voice_files_only(tmp_path, parsed)
    prepared = montage.inputs(parsed, tmp_path, silent=True)
    assert prepared.silent
    assert prepared.shots[2].frames == shots.to_frames(0.5 + 2.1)
