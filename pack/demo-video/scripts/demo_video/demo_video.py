# /// script
# requires-python = ">=3.11"
# dependencies = [
#     "httpx",
#     "playwright>=1.59",
# ]
# ///
"""Make a demo video: `demo_video.py <check|voice|voices|record|build|verify|scan> <video dir>`.

Exit codes: 0 good, 1 rejected, 2 wrong usage, 3 could not be run.
"""

import argparse
import json
import os
import subprocess
import sys
from collections.abc import Callable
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
CONFIG_KEYS = ("demo_video.dir", "demo_video.voice", "demo_video.voice_id", "demo_video.model_id")

COMMANDS = ("check", "voice", "voices", "record", "build", "verify", "scan")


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


class ConfigError(Exception):
    """`lighthouse config` gives no value: no binary, no repo, or a binary too old (exit 3)."""


_CONFIG_HINT = (
    "staat de videomap in een repo met lighthouse, en is lighthouse niet te oud? "
    "Een te oude binary kent `lighthouse config` of deze sleutel niet; werk hem bij met "
    "`lighthouse self-update`"
)


def _run_config(key: str, cwd: Path | None) -> subprocess.CompletedProcess[str]:
    try:
        return subprocess.run(  # noqa: S603
            ["lighthouse", "config", key],  # noqa: S607
            capture_output=True,
            text=True,
            check=False,
            cwd=cwd,
            env=voice.safe_env(os.environ),
        )
    except OSError as error:
        msg = f"lighthouse is niet te starten ({error.__class__.__name__}); installeer lighthouse, of {_CONFIG_HINT}"
        raise ConfigError(msg) from None


def _config_failure(key: str, done: subprocess.CompletedProcess[str]) -> ConfigError:
    said = (done.stderr.strip() or done.stdout.strip() or f"exit {done.returncode}").splitlines()[0]
    return ConfigError(f"lighthouse config {key} geeft geen waarde ({said}); {_CONFIG_HINT}")


def read_config(key: str, cwd: Path | None = None) -> str:
    """A value of `lighthouse config <key>`, run in `cwd` (the video dir, inside its repo)."""
    done = _run_config(key, cwd)
    value = done.stdout.strip()
    if done.returncode != 0 or not value:
        raise _config_failure(key, done)
    return value


def read_optional_config(key: str, cwd: Path | None = None) -> str | None:
    """Like `read_config`, but None when the key is not set (exit 1 with `is not set`)."""
    done = _run_config(key, cwd)
    if done.returncode == 1 and "is not set" in done.stderr:
        return None
    value = done.stdout.strip()
    if done.returncode != 0 or not value:
        raise _config_failure(key, done)
    return value


GITIGNORE_LINES = ("work/", "output/")


def ensure_gitignore(video_dir: Path) -> None:
    """Keep `work/` and `output/` of the video out of git; add only the lines that are missing."""
    path = video_dir / ".gitignore"
    text = path.read_text(encoding="utf-8") if path.is_file() else ""
    present = {line.strip() for line in text.splitlines()}
    missing = [line for line in GITIGNORE_LINES if line not in present]
    if not missing:
        return
    if text and not text.endswith("\n"):
        text += "\n"
    path.write_text(text + "".join(f"{line}\n" for line in missing), encoding="utf-8")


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
    try:
        voice_id = read_config("demo_video.voice_id", video_dir)
        model_id = read_config("demo_video.model_id", video_dir)
        voice_choice = read_optional_config("demo_video.voice", video_dir)
    except ConfigError as error:
        print(str(error), file=sys.stderr)
        return 3
    try:
        if not estimate:
            key = voice.load_key(os.environ, Path.home())
        elif voice_choice is not None and voice.needs_lookup(voice_choice):
            try:
                key = voice.load_key(os.environ, Path.home())
            except voice.VoiceError:
                key = None
        else:
            key = None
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
            voice_choice=voice_choice,
            probe_duration=probe_duration,
        )


def command_voices(video_dir: Path) -> int:  # noqa: ARG001
    """List the voices of the account as `naam<TAB>soort<TAB>id`; no audio, no `work/`."""
    try:
        key = voice.load_key(os.environ, Path.home())
    except voice.VoiceError as error:
        print(error.message, file=sys.stderr)
        return 1
    if key is None:
        print(
            "de sleutel van ElevenLabs ontbreekt; een stem opzoeken vraagt ELEVENLABS_API_KEY met het recht voices_read",
            file=sys.stderr,
        )
        return 3
    with httpx.Client(base_url="https://api.elevenlabs.io", timeout=120.0) as client:
        try:
            found = voice.list_voices(client, key)
        except voice.VoiceError as error:
            print(error.message, file=sys.stderr)
            return 1 if error.kind in voice.REJECTED_KINDS else 3
    print("naam\tsoort\tid")
    for item in found:
        print(f"{item.name or ''}\t{item.category or ''}\t{item.voice_id}")
    return 0


def _drop_key() -> None:
    """Playwright and ffmpeg get a copy of os.environ: only `voice` needs the key."""
    os.environ.pop(voice.KEY_VARIABLE, None)


def _preflight() -> int:
    """Exit 3 with the install command when ffmpeg, ffprobe, H.264 or a filter is missing."""
    problems = montage.preflight()
    for problem in problems:
        print(problem, file=sys.stderr)
    return 3 if problems else 0


def _fallback(lines: list[str]) -> Callable[[str], None]:
    def note(line: str) -> None:
        lines.append(line)
        print(f"terugval: {line}")

    return note


def command_record(video_dir: Path, parts: list[str] | None) -> int:  # noqa: PLR0911
    _drop_key()
    if not (video_dir / "record.py").is_file():
        print(f"record.py ontbreekt in {video_dir}: schrijf eerst het opnamescript")
        return 1
    code = command_check(video_dir)
    if code != 0:
        return code
    # Before the recording: without ffmpeg there is no video to make of it.
    code = _preflight()
    if code != 0:
        return code
    parsed = story.parse((video_dir / "story.md").read_text(encoding="utf-8"))
    durations = voice.spoken_durations(parsed, video_dir, probe_duration)
    hashes = hashing.part_hashes(video_dir, parsed)
    if parts is None:
        todo = recorder.stale_parts(parsed, video_dir, hashes)
        for item in parsed.parts:
            if item.key not in todo:
                print(f"deel {item.key} is actueel; overgeslagen")
        if not todo:
            return 0
    else:
        todo = parts
    try:
        from playwright.sync_api import sync_playwright  # noqa: PLC0415
    except ImportError:
        print("playwright ontbreekt; start de motor met uv run --script", file=sys.stderr)
        return 3
    used: list[str] = []
    with sync_playwright() as playwright:
        try:
            browser = recorder.launch_browser(playwright.chromium, on_fallback=_fallback(used))
        except recorder.BrowserMissing as error:
            print(str(error), file=sys.stderr)
            return 3
        try:
            recorder.record_story(
                parsed,
                video_dir,
                durations,
                browser,
                parts=todo,
                report=print,
                hashes=hashes,
                browser_fallback=used[0] if used else None,
            )
        except recorder.EnvironmentUnreachable as error:
            print(
                f"opname gestopt: de omgeving is niet bereikbaar ({error}); eerdere delen blijven "
                "staan. Probeer het later opnieuw, of kies bewust `data: fictional` in story.md "
                "met een fictieve omgeving"
            )
            return 3
        except recorder.RecordError as error:
            print(f"opname gestopt: {error}; eerdere delen blijven staan")
            return 1
        finally:
            browser.close()
    timeline = recorder.timeline_path(video_dir)
    print(f"tijdlijn in {timeline.relative_to(video_dir).as_posix()}")
    return 0


def _voice_text(video_dir: Path, silent: bool) -> str:
    if silent:
        return "geen: stille video met ondertitels"
    settings = json.loads((video_dir / "work" / "voice.json").read_text(encoding="utf-8"))
    return f"ElevenLabs, stem `{settings['voice_id']}`, model `{settings['model_id']}`"


def _fallbacks(
    prepared: montage.Inputs, silent_reason: str | None, build_browser: str | None = None
) -> list[str]:
    """Every fallback the result was made with (spec table *Terugval*), for output and report."""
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
    for key, entry in prepared.timeline.get("parts", {}).items():
        if isinstance(entry, dict) and entry.get("browser"):
            used.append(f"opname van deel {key}: {entry['browser']}")
    if build_browser:
        used.append(f"montage: {build_browser}")
    return used


def _write_page_and_report(  # noqa: PLR0913
    video_dir: Path,
    parsed: story.Story,
    prepared: montage.Inputs,
    result: montage.BuildResult,
    hashes: dict,
    fallbacks: list[str],
) -> None:
    """`index.html` and `report.md` next to the video, from the subtitle files just written."""
    outdir = result.mp4.parent
    cues_nl = captions.read_cues(result.vtt_nl)
    cues_en = captions.read_cues(result.vtt_en)
    viewer.write_index(parsed, outdir, result.mp4.stem, cues_nl, cues_en)
    viewer.write_report(
        outdir,
        story=parsed,
        duration=result.duration,
        cues_nl=cues_nl,
        cues_en=cues_en,
        voice=_voice_text(video_dir, result.silent),
        fallbacks=fallbacks,
        hashes=hashes,
    )


def _result_is_current(video_dir: Path, now: dict) -> bool:
    """The hashes of the last build equal `now`, and every file of that result is there."""
    if hashing.read(video_dir) != now:
        return False
    outdir = video_dir / "output"
    files = [*verify.result_files(outdir, verify.video_name(video_dir)).values(), outdir / viewer.REPORT]
    return all(path.is_file() for path in files)


def command_build(video_dir: Path, silent_flag: bool) -> int:  # noqa: PLR0911, C901
    _drop_key()
    code = _preflight()
    if code != 0:
        return code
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
    stale = recorder.stale_parts(parsed, video_dir, hashing.part_hashes(video_dir, parsed))
    for key in stale:
        print(f"de opname van deel {key} is verouderd; draai record --part {key}")
    if stale:
        return 1
    now = hashing.current(video_dir, parsed, prepared)
    if _result_is_current(video_dir, now):
        print(f"het resultaat is actueel (hash {now['output'][:12]}); build slaat de montage over")
        return 0
    try:
        from playwright.sync_api import sync_playwright  # noqa: PLC0415
    except ImportError:
        print("playwright ontbreekt; start de motor met uv run --script", file=sys.stderr)
        return 3
    used: list[str] = []
    with sync_playwright() as playwright:
        try:
            browser = recorder.launch_browser(playwright.chromium, on_fallback=used.append)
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
    hashing.write(video_dir, now)
    reason = None
    if result.silent:
        reason = "--silent" if silent_flag else "stand stil, geen sleutel"
    fallbacks = _fallbacks(prepared, reason, used[0] if used else None)
    for line in fallbacks:
        print(f"terugval: {line}")
    if result.silent:
        print("draai later voice voor een stem")
    _write_page_and_report(video_dir, parsed, prepared, result, now, fallbacks)
    print(f"video in {result.mp4.relative_to(video_dir).as_posix()} ({result.duration:.1f} s)")
    return 0


def command_verify(video_dir: Path) -> int:
    _drop_key()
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


def command_scan(video_dir: Path) -> int:
    """Fail when the ElevenLabs key stands in any file of the video directory."""
    try:
        key = voice.load_key(os.environ, Path.home())
    except voice.VoiceError as error:
        print(f"geen bruikbare sleutel: {error}", file=sys.stderr)
        return 2
    if not key:
        print("geen sleutel ingesteld, niets te scannen", file=sys.stderr)
        return 2
    if len(key) < 8:
        print("geen bruikbare sleutel: korter dan 8 tekens, niet gescand", file=sys.stderr)
        return 2
    if not (video_dir / "output").is_dir():
        print(f"output/ ontbreekt in {video_dir}", file=sys.stderr)
        return 3
    try:
        found = voice.files_holding_key(video_dir, key)
    except OSError as error:
        print(f"kon {error.filename or video_dir} niet lezen: {error.strerror}", file=sys.stderr)
        return 3
    if found:
        print(f"sleutel gevonden in: {', '.join(found)}")
        return 1
    print("sleutel nergens gevonden")
    return 0


def main(argv: list[str] | None = None) -> int:
    args = build_parser().parse_args(argv)
    if not args.video_dir.is_dir():
        print(f"geen map: {args.video_dir}", file=sys.stderr)
        return 2
    if args.command in ("record", "build") or (args.command == "voice" and not args.estimate):
        ensure_gitignore(args.video_dir)
    if args.command == "check":
        return command_check(args.video_dir)
    if args.command == "voice":
        return command_voice(args.video_dir, args.estimate)
    if args.command == "voices":
        return command_voices(args.video_dir)
    if args.command == "record":
        return command_record(args.video_dir, args.part)
    if args.command == "build":
        return command_build(args.video_dir, args.silent)
    if args.command == "scan":
        return command_scan(args.video_dir)
    return command_verify(args.video_dir)


if __name__ == "__main__":
    sys.exit(main())
