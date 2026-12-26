"""Tests for `verify.py` and the `verify` command.

Every rule test starts from a real result: `build` runs once per module with ffmpeg and the
real renderer (Chromium), on a story with a cut wait, a moment and a voice made of test tones.
Each test copies that result and breaks one thing, the way it breaks in practice: a remux
with ffmpeg, an edited subtitle file, a changed `record.py`. It then expects exactly the code
of that rule, and no other.
"""

import contextlib
import json
import re
import shutil
import subprocess
from pathlib import Path

import captions
import demo_video
import hashing
import montage
import pytest
import recorder
import shots
import stage
import story
import timing
import verify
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

NAME = "261225_demo"
VOICE = {"voice_id": "v", "model_id": "m"}
TOTAL = 425.0
MOMENT = {"seconds": 62.0, "nl": "na 1 minuut", "en": "after 1 minute"}
SENTENCE_AT = 0.5

# --- helpers --------------------------------------------------------------------------------


def ffmpeg(*args):
    done = subprocess.run(
        ["ffmpeg", "-hide_banner", "-nostdin", "-y", "-loglevel", "error", *args],
        capture_output=True, text=True, check=False,
    )  # fmt: skip
    assert done.returncode == 0, done.stderr[-2000:]


def _planned(text):
    """The slot `record` gives a sentence: its estimate plus the rest, a little more."""
    return round(timing.estimate_seconds(text) + timing.REST_SECONDS + 0.1, 2)


def make_result(directory, *, silent, cut=True):
    """Everything `build` needs, made by hand: story, record.py, timeline, recordings, audio."""
    directory.mkdir(parents=True)
    (directory / "story.md").write_text(STORY, encoding="utf-8")
    (directory / "record.py").write_text("X = 1\n", encoding="utf-8")
    parsed = story.parse(STORY)
    steps = {}
    for step in parsed.steps():
        seconds = _planned(step.nl)
        video = f"rec/deel/{step.name}.webm"
        steps[step.name] = {
            "video": video,
            "segments": [{"video": video, "recorded": SENTENCE_AT + seconds}],
            "start": SENTENCE_AT,
            "sentence_at": SENTENCE_AT,
            "seconds": seconds,
        }
        out = directory / "work" / video
        out.parent.mkdir(parents=True, exist_ok=True)
        length = SENTENCE_AT + seconds + 0.3
        ffmpeg(
            "-f", "lavfi", "-i", f"color=c=red:s=1280x720:r=25:d={length}",
            "-c:v", "libvpx", "-b:v", "1M", "-deadline", "realtime", "-cpu-used", "8", str(out),
        )  # fmt: skip
    timeline = {
        "total_seconds": TOTAL,
        "cut": cut,
        "parts": {"deel": {"elapsed": TOTAL, "cuts": [[1.0, 2.0]] if cut else [], "steps": steps}},
        "moments": {"s2": MOMENT} if cut else {},
    }
    recorder.timeline_path(directory).write_text(json.dumps(timeline), encoding="utf-8")
    work = directory / "work"
    if silent:
        (work / "state.json").write_text(json.dumps({"voice": voice.SILENT_STATE}))
        stamp_part_hashes(directory, parsed)
        return
    (work / "voice.json").write_text(json.dumps(VOICE))
    for sentence in shots.sentences(parsed, timeline):
        key = voice.cache_key(sentence.nl, voice.LANGUAGE, VOICE["voice_id"], VOICE["model_id"])
        mp3 = work / "audio" / f"{key}.mp3"
        mp3.parent.mkdir(parents=True, exist_ok=True)
        seconds = round(timing.estimate_seconds(sentence.nl), 2)
        ffmpeg(
            "-f", "lavfi", "-i", f"aevalsrc=0.02*sin(2*PI*440*t):s=44100:c=mono:d={seconds}",
            "-c:a", "libmp3lame", "-b:a", "128k", str(mp3),
        )  # fmt: skip
        (work / "audio" / f"{key}.json").write_text(json.dumps({"alignment": None, "duration": seconds}))
    stamp_part_hashes(directory, parsed)


def stamp_part_hashes(directory, parsed):
    """The part hashes `record` stores with each part, for a timeline made by hand."""
    data = recorder.read_timeline(directory)
    for key, value in hashing.part_hashes(directory, parsed).items():
        data["parts"][key]["hash"] = value
    recorder.timeline_path(directory).write_text(json.dumps(data))


def built(base, *, silent):
    directory = base / NAME
    make_result(directory, silent=silent)
    assert demo_video.main(["build", str(directory)]) == 0
    return directory


@pytest.fixture(scope="module")
def voiced_result(tmp_path_factory):
    return built(tmp_path_factory.mktemp("voiced"), silent=False)


@pytest.fixture(scope="module")
def silent_result(tmp_path_factory):
    return built(tmp_path_factory.mktemp("silent"), silent=True)


@pytest.fixture
def result(voiced_result, tmp_path):
    """A fresh copy of the voiced result, to break."""
    copy = tmp_path / NAME
    shutil.copytree(voiced_result, copy)
    return copy


def codes(directory):
    return sorted({failure.code for failure in verify.run(directory / "output", directory)})


def output(directory, suffix):
    return directory / "output" / f"{NAME}{suffix}"


def remux(directory, *args):
    """Rewrite the video with ffmpeg `args` between input and output."""
    mp4 = output(directory, ".mp4")
    broken = mp4.with_name("broken.mp4")
    ffmpeg("-i", str(mp4), *args, str(broken))
    broken.replace(mp4)


def edit_cues(path, change):
    cues = captions.read_cues(path)
    changed = change(cues)
    if path.suffix == ".srt":
        captions.write_srt(changed, path)
    else:
        captions.write_vtt(changed, path)


def final_start(directory):
    """Where the final image begins: the shots of the result, planned again."""
    parsed = story.parse((directory / "story.md").read_text(encoding="utf-8"))
    planned = montage.inputs(parsed, directory, silent=False).shots
    return sum(shot.seconds for shot in planned[:-1])


# --- the good result ------------------------------------------------------------------------


@pytest.mark.needs_ffmpeg
@pytest.mark.needs_chromium
def test_good_result_has_no_failures(result):
    assert verify.run(result / "output", result) == []


@pytest.mark.needs_ffmpeg
@pytest.mark.needs_chromium
def test_good_silent_result_has_no_failures(silent_result):
    assert verify.run(silent_result / "output", silent_result) == []


# --- one broken thing, one code -------------------------------------------------------------


@pytest.mark.needs_ffmpeg
@pytest.mark.needs_chromium
def test_verify_rule_1_too_long_english_subtitle(result):
    def longer(cues):
        first = cues[0]
        return [captions.Cue(first.start, first.end, "Here the screen opens wide, very wide indeed!"), *cues[1:]]

    edit_cues(output(result, ".en.srt"), longer)
    failures = verify.run(result / "output", result)
    assert sorted({f.code for f in failures}) == [1]
    assert any("Engels" in f.explanation for f in failures)


@pytest.mark.needs_ffmpeg
@pytest.mark.needs_chromium
def test_verify_rule_2_overlapping_subtitles(result):
    def overlap(cues):
        index = next(i for i, cue in enumerate(cues) if cue.text == "(na 1 minuut)")
        moment = cues[index]
        cues[index] = captions.Cue(moment.start, moment.end + 0.3, moment.text)
        return cues

    edit_cues(output(result, ".srt"), overlap)
    assert codes(result) == [2]


@pytest.mark.needs_ffmpeg
@pytest.mark.needs_chromium
def test_verify_rule_2_subtitle_after_the_end_of_the_video(result):
    def longer(cues):
        last = cues[-1]
        return [*cues[:-1], captions.Cue(last.start, last.end + 0.5, last.text)]

    edit_cues(output(result, ".vtt"), longer)
    assert codes(result) == [2]


@pytest.mark.needs_ffmpeg
@pytest.mark.needs_chromium
def test_verify_rule_3_label_missing_in_one_second(result):
    box = f"drawbox=x={montage.LABEL_X}:y={montage.LABEL_Y}:w={stage.LABEL_W}:h={stage.LABEL_H}"
    remux(
        result, "-map", "0", "-c", "copy", "-c:v", "libx264", "-pix_fmt", "yuv420p",
        "-vf", f"{box}:color=black:t=fill:enable='between(t,2,2.9)'",
    )  # fmt: skip
    failures = verify.run(result / "output", result)
    assert sorted({f.code for f in failures}) == [3]
    assert "2 s" in failures[0].explanation


@pytest.mark.needs_ffmpeg
@pytest.mark.needs_chromium
def test_verify_rule_3_label_missing_in_the_last_frame(result):
    frames = round(float(verify.probe(output(result, ".mp4"))["video"]["duration"]) * shots.FPS)
    box = f"drawbox=x={montage.LABEL_X}:y={montage.LABEL_Y}:w={stage.LABEL_W}:h={stage.LABEL_H}"
    remux(
        result, "-map", "0", "-c", "copy", "-c:v", "libx264", "-pix_fmt", "yuv420p",
        "-vf", f"{box}:color=black:t=fill:enable='gte(t,{(frames - 1) / shots.FPS - 0.01:.3f})'",
    )  # fmt: skip
    failures = verify.run(result / "output", result)
    assert sorted({f.code for f in failures}) == [3]
    assert "laatste beeld" in failures[0].explanation


@pytest.mark.needs_ffmpeg
@pytest.mark.needs_chromium
def test_verify_rule_4_subtitle_tracks_reversed(result):
    remux(result, "-map", "0:v", "-map", "0:a", "-map", "0:s:1", "-map", "0:s:0", "-c", "copy")
    failures = verify.run(result / "output", result)
    assert sorted({f.code for f in failures}) == [4]
    assert any("volgorde eng, dut" in f.explanation for f in failures)


@pytest.mark.needs_ffmpeg
@pytest.mark.needs_chromium
def test_verify_rule_4_english_also_default(result):
    # mp4 marks the first subtitle stream default when none is: so make both default
    remux(result, "-map", "0", "-c", "copy", "-disposition:s:1", "default")
    assert codes(result) == [4]


@pytest.mark.needs_ffmpeg
@pytest.mark.needs_chromium
def test_verify_rule_5_audio_longer_than_the_picture(result):
    remux(result, "-map", "0", "-c", "copy", "-c:a", "aac", "-af", "apad=pad_dur=0.2")
    failures = verify.run(result / "output", result)
    assert sorted({f.code for f in failures}) == [5]
    assert "geluid" in failures[0].explanation


@pytest.mark.needs_ffmpeg
@pytest.mark.needs_chromium
def test_verify_rule_5_sentence_outside_its_step(result):
    # the first sentence starts after the title image; here it begins on the title image
    def earlier(cues):
        first = cues[0]
        return [captions.Cue(first.start - 1.0, first.end, first.text), *cues[1:]]

    edit_cues(output(result, ".srt"), earlier)
    failures = verify.run(result / "output", result)
    assert sorted({f.code for f in failures}) == [5]


@pytest.mark.needs_ffmpeg
@pytest.mark.needs_chromium
def test_verify_rule_6_too_quiet(result):
    remux(result, "-map", "0", "-c", "copy", "-c:a", "aac", "-af", "volume=-4dB")
    failures = verify.run(result / "output", result)
    assert sorted({f.code for f in failures}) == [6]
    assert "LUFS" in failures[0].explanation


@pytest.mark.needs_ffmpeg
@pytest.mark.needs_chromium
def test_verify_rule_6_peak_above_minus_1(result):
    # a short click every second: the loudness stays within 1 LU, the true peak goes over -1 dBTP
    remux(
        result, "-map", "0", "-c", "copy", "-c:a", "aac", "-b:a", "320k",
        "-af", "aeval=exprs='val(0)+0.95*lt(mod(t\\,1)\\,0.002)':c=same",
    )  # fmt: skip
    failures = verify.run(result / "output", result)
    assert sorted({f.code for f in failures}) == [6]
    assert "dBTP" in failures[0].explanation


@pytest.mark.needs_ffmpeg
@pytest.mark.needs_chromium
def test_verify_rule_7_no_default_track_over_a_server(result):
    page = result / "output" / "index.html"
    page.write_text(page.read_text(encoding="utf-8").replace(" default>", ">"), encoding="utf-8")
    failures = verify.run(result / "output", result)
    assert sorted({f.code for f in failures}) == [7]
    assert "lokale server" in failures[0].explanation


@pytest.mark.needs_ffmpeg
@pytest.mark.needs_chromium
def test_verify_rule_7_no_embedded_texts_from_disk(result):
    page = result / "output" / "index.html"
    text = re.sub(r"<script>.*?</script>", "", page.read_text(encoding="utf-8"), flags=re.DOTALL)
    page.write_text(text, encoding="utf-8")
    failures = verify.run(result / "output", result)
    assert sorted({f.code for f in failures}) == [7]
    assert "schijf" in failures[0].explanation


@pytest.mark.needs_ffmpeg
@pytest.mark.needs_chromium
def test_verify_rule_8_record_py_changed_after_build(result):
    with (result / "record.py").open("a", encoding="utf-8") as handle:
        handle.write("# een betere klik\n")
    failures = verify.run(result / "output", result)
    assert sorted({f.code for f in failures}) == [8]
    assert any("record --part deel" in f.explanation for f in failures)


@pytest.mark.needs_ffmpeg
@pytest.mark.needs_chromium
def test_verify_rule_8_story_changed_after_build(result):
    path = result / "story.md"
    path.write_text(path.read_text(encoding="utf-8") + "\n", encoding="utf-8")
    assert codes(result) == [8]


@pytest.mark.needs_ffmpeg
@pytest.mark.needs_chromium
def test_verify_rule_9_cut_wait_without_final_sentence(result):
    start = final_start(result)
    edit_cues(output(result, ".srt"), lambda cues: [cue for cue in cues if cue.start < start - 0.01])
    failures = verify.run(result / "output", result)
    assert sorted({f.code for f in failures}) == [9]
    assert "totale duur" in failures[0].explanation


@pytest.mark.needs_ffmpeg
@pytest.mark.needs_chromium
def test_silent_video_with_audio_stream_fails(silent_result, tmp_path):
    copy = tmp_path / NAME
    shutil.copytree(silent_result, copy)
    remux(
        copy, "-f", "lavfi", "-i", "anullsrc=r=44100:cl=mono", "-map", "0", "-map", "1:a",
        "-c", "copy", "-c:a", "aac", "-shortest",
    )  # fmt: skip
    failures = verify.run(copy / "output", copy)
    assert sorted({f.code for f in failures}) == [4]
    assert "stille video" in failures[0].explanation


@pytest.mark.needs_ffmpeg
@pytest.mark.needs_chromium
def test_voiced_video_without_audio_stream_fails(result):
    remux(result, "-map", "0:v", "-map", "0:s", "-c", "copy")
    failures = verify.run(result / "output", result)
    assert sorted({f.code for f in failures}) == [4]
    assert "geen geluidsspoor" in failures[0].explanation


# --- the verify command ---------------------------------------------------------------------


@pytest.mark.needs_ffmpeg
@pytest.mark.needs_chromium
def test_verify_command_exit_0_and_writes_the_checks_to_the_report(result, capsys):
    assert demo_video.main(["verify", str(result)]) == 0
    report = (result / "output" / "report.md").read_text(encoding="utf-8")
    assert "Nog niet gekeurd" not in report
    assert "alle negen regels kloppen" in report
    assert "| Stem | ElevenLabs, stem `v`, model `m` |" in report
    assert "| Samenvatting | Een korte samenvatting. |" in report
    assert "| Summary | A short summary. |" in report
    assert "| Terugval | audio zonder tijden per teken" in report


@pytest.mark.needs_ffmpeg
@pytest.mark.needs_chromium
def test_verify_command_exit_1_names_the_rule(result, capsys):
    (result / "record.py").write_text("X = 2\n", encoding="utf-8")
    assert demo_video.main(["verify", str(result)]) == 1
    out = capsys.readouterr().out
    assert re.search(r"^regel 8: ", out, re.MULTILINE)
    assert "regel 8: " in (result / "output" / "report.md").read_text(encoding="utf-8")


def test_verify_command_without_output_exit_3(tmp_path, capsys):
    make_story_only(tmp_path)
    assert demo_video.main(["verify", str(tmp_path)]) == 3
    assert "draai eerst build" in capsys.readouterr().err


def test_verify_command_removes_key_before_the_browser(tmp_path, monkeypatch):
    make_story_only(tmp_path)
    monkeypatch.setenv("ELEVENLABS_API_KEY", "sk-test-123")
    seen = {}

    def fake_run(outdir, workdir):
        import os  # noqa: PLC0415

        seen["key"] = os.environ.get("ELEVENLABS_API_KEY")
        return []

    monkeypatch.setattr(verify, "run", fake_run)
    assert demo_video.main(["verify", str(tmp_path)]) == 0
    assert seen == {"key": None}


def make_story_only(directory):
    (directory / "story.md").write_text(STORY, encoding="utf-8")


# --- parsing --------------------------------------------------------------------------------


def test_parse_ebur128_reads_the_summary():
    text = (
        "[Parsed_ebur128_0 @ 0x1] t: 1.2 M: -20.1 S: -21.0 I: -30.0 LUFS\n"
        "[Parsed_ebur128_0 @ 0x1] Summary:\n\n  Integrated loudness:\n    I:         -16.4 LUFS\n"
        "    Threshold: -26.5 LUFS\n\n  True peak:\n    Peak:       -1.7 dBFS\n"
    )
    assert verify.parse_ebur128(text) == (-16.4, -1.7)


def test_parse_ebur128_without_summary_cannot_check():
    with pytest.raises(verify.VerifyError):
        verify.parse_ebur128("no summary here")


def test_loudness_limits_on_both_sides():
    assert verify.loudness_problems(-17.0, -1.0) == []
    assert verify.loudness_problems(-15.0, -3.0) == []
    assert verify.loudness_problems(-17.01, -2.0)
    assert verify.loudness_problems(-14.99, -2.0)
    assert verify.loudness_problems(-16.0, -0.99)


def test_path_of_a_video_dir_with_spaces_keeps_its_name(tmp_path):
    directory = tmp_path / "map met spatie é" / NAME
    directory.mkdir(parents=True)
    assert verify.video_name(directory) == NAME


def test_files_of_the_result_are_named_after_the_video_dir(tmp_path):
    names = [path.name for path in verify.result_files(tmp_path / "output", NAME).values()]
    assert sorted(names) == sorted(
        [f"{NAME}.mp4", f"{NAME}.srt", f"{NAME}.en.srt", f"{NAME}.vtt", f"{NAME}.en.vtt", "index.html"]
    )


def test_read_cues_reads_back_what_write_wrote(tmp_path):
    cues = [captions.Cue(1.0, 2.5, "Eerste regel\ntweede"), captions.Cue(2.5, 4.0, "Daarna")]
    captions.write_srt(cues, tmp_path / "a.srt")
    captions.write_vtt(cues, tmp_path / "a.vtt")
    assert captions.read_cues(tmp_path / "a.srt") == cues
    assert captions.read_cues(tmp_path / "a.vtt") == cues


def test_ffmpeg_calls_pass_absolute_paths(tmp_path, monkeypatch):
    # ffmpeg reads a relative `a:b.mp4` as protocol `a`: every file goes in absolute
    monkeypatch.chdir(tmp_path)
    mp4, label = Path("a:b.mp4"), Path("a:l.png")
    built = [verify.label_args(mp4, label, [0]), verify.loudness_args(mp4)]
    seen = []
    monkeypatch.setattr(verify, "_run", lambda args: seen.append(args) or subprocess.CompletedProcess(args, 0, "{}", ""))
    with contextlib.suppress(verify.VerifyError):
        verify.probe(mp4)
    for args in [*built, *seen]:
        named = [arg for arg in args if arg.endswith(("a:b.mp4", "a:l.png"))]
        assert named, args
        assert all(arg.startswith(str(tmp_path.resolve())) for arg in named), named
