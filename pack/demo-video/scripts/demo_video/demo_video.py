# /// script
# requires-python = ">=3.11"
# dependencies = [
#     "httpx",
#     "playwright>=1.59",
# ]
# ///
"""Make a demo video: `demo_video.py <check|voice|record|build|verify> <video dir>`.

Exit codes: 0 good, 1 rejected, 2 wrong usage, 3 could not be run.
"""

import argparse
import json
import os
import subprocess
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).parent))

import httpx  # noqa: E402

import captions  # noqa: E402
import hashing  # noqa: E402
import montage  # noqa: E402
import recorder  # noqa: E402
import story  # noqa: E402
import verify  # noqa: E402
import viewer  # noqa: E402
import voice  # noqa: E402

# The `lighthouse config` keys the engine reads (the config reference lists this file as reader).
CONFIG_KEYS = ("demo_video.dir", "demo_video.voice_id", "demo_video.model_id")

COMMANDS = ("check", "voice", "record", "build", "verify")


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(prog="demo_video.py", description=__doc__)
    parser.add_argument("command", choices=COMMANDS)
    parser.add_argument("video_dir", type=Path)
    parser.add_argument("--estimate", action="store_true", help="voice: only show the cost")
    parser.add_argument("--silent", action="store_true", help="build: make a silent video")
    parser.add_argument("--part", action="append", help="record: only this part (repeatable)")
    return parser


def _line(problem: story.Problem) -> str:
    where = f" stap {problem.step}" if problem.step else ""
    return f"regel {problem.rule}{where}: {problem.message}"


def command_check(video_dir: Path) -> int:
    story_path = video_dir / "story.md"
    if not story_path.is_file():
        print(f"story.md ontbreekt in {video_dir}", file=sys.stderr)
        return 3
    try:
        parsed = story.parse(story_path.read_text(encoding="utf-8"))
    except story.StoryError as error:
        where = f" stap {error.step}" if error.step else ""
        print(f"regel 1{where}: {error.message}")
        return 1
    except (OSError, UnicodeDecodeError) as error:
        print(f"story.md is niet te lezen: {error}", file=sys.stderr)
        return 3
    problems = story.check(parsed, fit_check=captions.fit_reason)
    record_path = video_dir / "record.py"
    if record_path.is_file():
        try:
            recorder.load_record(record_path)
        except recorder.RecordError as error:
            print(f"record.py: {error}")
            return 1
        problems.extend(recorder.compare(parsed))
    for problem in problems:
        print(_line(problem))
    return 1 if problems else 0


def read_config(key: str) -> str | None:
    """A value of `lighthouse config`, or None when the command is missing or fails."""
    try:
        done = subprocess.run(  # noqa: S603
            ["lighthouse", "config", key],  # noqa: S607
            capture_output=True,
            text=True,
            check=False,
            env=voice.safe_env(os.environ),
        )
    except OSError:
        return None
    value = done.stdout.strip()
    return value if done.returncode == 0 and value else None


# One way to measure audio for voice, record and build, so the part hashes agree.
probe_duration = montage.probe_seconds


def command_voice(video_dir: Path, estimate: bool) -> int:
    try:
        parsed = story.parse((video_dir / "story.md").read_text(encoding="utf-8"))
    except story.StoryError as error:
        print(f"regel 1: {error.message}")
        return 1
    except (OSError, UnicodeDecodeError) as error:
        print(f"story.md is niet te lezen: {error}", file=sys.stderr)
        return 3
    voice_id = read_config("demo_video.voice_id")
    model_id = read_config("demo_video.model_id")
    if voice_id is None or model_id is None:
        print("lighthouse config geeft geen stem of model; werk lighthouse bij", file=sys.stderr)
        return 3
    try:
        key = None if estimate else voice.load_key(os.environ, Path.home())
    except voice.VoiceError as error:
        print(error.message, file=sys.stderr)
        return 1
    with httpx.Client(base_url="https://api.elevenlabs.io", timeout=120.0) as client:
        return voice.run(
            parsed,
            video_dir,
            client,
            estimate=estimate,
            key=key,
            voice_id=voice_id,
            model_id=model_id,
            probe_duration=probe_duration,
        )


def command_record(video_dir: Path, parts: list[str] | None) -> int:
    if not (video_dir / "record.py").is_file():
        print(f"record.py ontbreekt in {video_dir}: schrijf eerst het opnamescript")
        return 1
    code = command_check(video_dir)
    if code != 0:
        return code
    parsed = story.parse((video_dir / "story.md").read_text(encoding="utf-8"))
    durations = voice.spoken_durations(parsed, video_dir, probe_duration)
    # Playwright hands its driver, and so the browser, a copy of os.environ: record needs no key.
    os.environ.pop(voice.KEY_VARIABLE, None)
    try:
        from playwright.sync_api import sync_playwright  # noqa: PLC0415
    except ImportError:
        print("playwright ontbreekt; start de motor met uv run --script", file=sys.stderr)
        return 3
    with sync_playwright() as playwright:
        try:
            browser = recorder.launch_browser(playwright.chromium)
        except recorder.BrowserMissing as error:
            print(str(error), file=sys.stderr)
            return 3
        try:
            recorder.record_story(parsed, video_dir, durations, browser, parts=parts, report=print)
        except recorder.RecordError as error:
            print(f"opname gestopt: {error}; eerdere delen blijven staan")
            return 1
        finally:
            browser.close()
    timeline = recorder.timeline_path(video_dir)
    print(f"tijdlijn in {timeline.relative_to(video_dir).as_posix()}")
    return 0


def _write_hashes(video_dir: Path, parsed: story.Story, prepared: montage.Inputs) -> Path:
    """`work/hashes.json` for the result just built (spec table *Wat verouderd is*)."""
    return hashing.write(video_dir, hashing.current(video_dir, parsed, prepared))


def _voice_text(video_dir: Path, silent: bool) -> str:
    if silent:
        return "geen: stille video met ondertitels"
    settings = json.loads((video_dir / "work" / "voice.json").read_text(encoding="utf-8"))
    return f"ElevenLabs, stem `{settings['voice_id']}`, model `{settings['model_id']}`"


def _fallbacks(prepared: montage.Inputs, silent_reason: str | None) -> list[str]:
    used = []
    if silent_reason:
        used.append(f"stille video met ondertitels ({silent_reason})")
    else:
        unaligned = [name for name in prepared.audio if name not in prepared.char_times]
        if unaligned:
            used.append(
                f"audio zonder tijden per teken bij {len(unaligned)} zin(nen): "
                "ondertitels verdeeld naar lengte"
            )
    return used


def _write_page_and_report(  # noqa: PLR0913
    video_dir: Path,
    parsed: story.Story,
    prepared: montage.Inputs,
    result: montage.BuildResult,
    hashes: dict,
    silent_reason: str | None,
) -> None:
    """`index.html` and `report.md` next to the video, from the subtitle files just written."""
    outdir = result.mp4.parent
    cues_nl = captions.read_cues(result.vtt_nl)
    cues_en = captions.read_cues(result.vtt_en)
    viewer.write_index(parsed, outdir, result.mp4.stem, cues_nl, cues_en)
    viewer.write_report(
        outdir,
        title=parsed.title,
        duration=result.duration,
        cues_nl=cues_nl,
        cues_en=cues_en,
        voice=_voice_text(video_dir, result.silent),
        fallbacks=_fallbacks(prepared, silent_reason),
        hashes=hashes,
    )


def command_build(video_dir: Path, silent_flag: bool) -> int:  # noqa: PLR0911
    problems = montage.preflight()
    if problems:
        for problem in problems:
            print(problem, file=sys.stderr)
        return 3
    try:
        parsed = story.parse((video_dir / "story.md").read_text(encoding="utf-8"))
    except story.StoryError as error:
        print(f"regel 1: {error.message}")
        return 1
    except (OSError, UnicodeDecodeError) as error:
        print(f"story.md is niet te lezen: {error}", file=sys.stderr)
        return 3
    silent = silent_flag or montage.silent_state(video_dir)
    try:
        prepared = montage.inputs(parsed, video_dir, silent=silent)
    except montage.MontageError as error:
        for message in error.messages:
            print(message)
        return 1
    # Playwright hands its driver, and so the browser, a copy of os.environ: build needs no key.
    os.environ.pop(voice.KEY_VARIABLE, None)
    try:
        from playwright.sync_api import sync_playwright  # noqa: PLC0415
    except ImportError:
        print("playwright ontbreekt; start de motor met uv run --script", file=sys.stderr)
        return 3
    with sync_playwright() as playwright:
        try:
            browser = recorder.launch_browser(playwright.chromium)
        except recorder.BrowserMissing as error:
            print(str(error), file=sys.stderr)
            return 3
        try:
            result = montage.build(
                parsed,
                video_dir,
                video_dir / "output",
                silent=silent,
                renderer=montage.BrowserRenderer(browser),
                prepared=prepared,
            )
        except montage.MontageError as error:
            for message in error.messages:
                print(message)
            return 1
        except montage.FfmpegError as error:
            print(str(error), file=sys.stderr)
            return 3
        finally:
            browser.close()
    _write_hashes(video_dir, parsed, prepared)
    hashes = hashing.read(video_dir) or {}
    reason = None
    if result.silent:
        reason = "--silent" if silent_flag else "stand stil, geen sleutel"
        print(f"terugval: stille video met ondertitels ({reason}); draai later voice voor een stem")
    _write_page_and_report(video_dir, parsed, prepared, result, hashes, reason)
    print(f"video in {result.mp4.relative_to(video_dir).as_posix()} ({result.duration:.1f} s)")
    return 0


def command_verify(video_dir: Path) -> int:
    # Playwright hands its driver, and so the browser, a copy of os.environ: verify needs no key.
    os.environ.pop(voice.KEY_VARIABLE, None)
    try:
        failures = verify.run(video_dir / "output", video_dir)
    except verify.VerifyError as error:
        print(str(error), file=sys.stderr)
        return 3
    lines = [f"regel {failure.code}: {failure.explanation}" for failure in failures]
    for line in lines:
        print(line)
    viewer.write_checks(video_dir / "output", lines or [verify.ALL_GOOD])
    if not failures:
        print(verify.ALL_GOOD)
    return 1 if failures else 0


def main(argv: list[str] | None = None) -> int:
    args = build_parser().parse_args(argv)
    if not args.video_dir.is_dir():
        print(f"geen map: {args.video_dir}", file=sys.stderr)
        return 2
    if args.command == "check":
        return command_check(args.video_dir)
    if args.command == "voice":
        return command_voice(args.video_dir, args.estimate)
    if args.command == "record":
        return command_record(args.video_dir, args.part)
    if args.command == "build":
        return command_build(args.video_dir, args.silent)
    return command_verify(args.video_dir)


if __name__ == "__main__":
    sys.exit(main())
