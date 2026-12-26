"""The checks of the result (spec *Controle van het resultaat*): `verify` fails with a code and
an explanation when

1. a subtitle breaks a limit of the table, in either language;
2. subtitles overlap or run on past the end of the video;
3. the AI label is missing from a frame: every second, and the first and last frame, are
   compared with the label;
4. the number or order of the streams is wrong, or Dutch is not the default subtitle stream;
   also when a silent video has an audio stream, or a voiced video none;
5. sound and picture differ more than 0.1 s in length, or a sentence falls outside its step;
6. the loudness is more than 1 LU off -16 LUFS, or a peak goes above -1 dBTP;
7. the subtitles on the viewing page do not appear without a click, over a local server and
   from disk;
8. a hash of *Wat verouderd is* no longer matches the files as they are now;
9. a wait was cut and the sentence with the total duration is missing.

A silent video has no audio: rule 5 then only checks the sentences, rule 6 does not apply.
The state (voice or silent) is the one `build` wrote in `work/hashes.json`.

Every ffmpeg call is a list of arguments and runs without the ElevenLabs key in its
environment; the key is also gone from `os.environ` before the browser starts.
"""

import contextlib
import functools
import http.server
import itertools
import json
import os
import re
import shutil
import subprocess
import tempfile
import threading
from collections.abc import Iterator
from dataclasses import dataclass
from pathlib import Path

import captions
import hashing
import montage
import recorder
import shots
import stage
import story as story_module
import viewer
import voice

TARGET_LUFS = montage.TARGET_LUFS
LOUDNESS_SLACK = 1.0  # LU
PEAK_LIMIT = -1.0  # dBTP
LENGTH_SLACK = 0.1  # seconds between sound and picture
# Times in the subtitle files are rounded to the millisecond.
TIME_SLACK = 0.002
# The label region compared with the label laid over itself: equal when the label is there.
LABEL_MIN_PSNR = 30.0
PAGE_TIMEOUT_MS = 10_000
ALL_GOOD = "alle negen regels kloppen"
LANGUAGES = {"nl": "Nederlands", "en": "Engels"}
DUTCH_TAGS = ("dut", "nld")


@dataclass(frozen=True)
class Failure:
    """A rule (1-9) the result breaks, with what is wrong and what to do."""

    code: int
    explanation: str


class VerifyError(Exception):
    """The result cannot be checked: no result, no ffmpeg, no browser (exit 3)."""


# --- files and tools ------------------------------------------------------------------------


def video_name(workdir: Path) -> str:
    """The name of the video: the name of its directory, as `build` uses it."""
    return Path(workdir).resolve().name


def result_files(outdir: Path, name: str) -> dict[str, Path]:
    outdir = Path(outdir)
    return {
        "mp4": outdir / f"{name}.mp4",
        "srt nl": outdir / f"{name}.srt",
        "srt en": outdir / f"{name}.en.srt",
        "vtt nl": outdir / f"{name}.vtt",
        "vtt en": outdir / f"{name}.en.vtt",
        "page": outdir / viewer.PAGE,
    }


def _run(args: list[str]) -> subprocess.CompletedProcess:
    try:
        done = subprocess.run(  # noqa: S603
            args,
            capture_output=True,
            text=True,
            check=False,
            env=voice.safe_env(os.environ),
            timeout=montage.TIMEOUT_SECONDS,
        )
    except (OSError, subprocess.TimeoutExpired) as error:
        msg = f"{args[0]} kon niet draaien: {error}"
        raise VerifyError(msg) from None
    if done.returncode != 0:
        lines = [line for line in done.stderr.splitlines() if line.strip()]
        msg = f"{args[0]} faalde: {lines[-1] if lines else f'exit {done.returncode}'}"
        raise VerifyError(msg)
    return done


def probe(mp4: Path) -> dict:
    """The streams of `mp4` by kind (`video`, `audio`, `subtitle`: lists) plus `video` itself."""
    args = ["ffprobe", "-v", "error", "-show_streams", "-show_format", "-of", "json"]
    args.append(montage.file_arg(mp4))
    try:
        data = json.loads(_run(args).stdout)
    except ValueError:
        msg = f"ffprobe gaf geen leesbare uitvoer voor {mp4.name}"
        raise VerifyError(msg) from None
    streams = data.get("streams") or []
    by_kind: dict = {"streams": streams, "format": data.get("format") or {}}
    for kind in ("video", "audio", "subtitle"):
        by_kind[kind + "s"] = [s for s in streams if s.get("codec_type") == kind]
    videos = by_kind["videos"]
    if not videos:
        msg = f"{mp4.name} heeft geen beeld; draai build opnieuw"
        raise VerifyError(msg)
    by_kind["video"] = videos[0]
    return by_kind


def _duration(stream: dict, fallback: dict) -> float:
    for source in (stream, fallback):
        try:
            return float(source["duration"])
        except (KeyError, TypeError, ValueError):
            continue
    return 0.0


# --- rules 1 and 2: the subtitle files ------------------------------------------------------


def _where(language: str, kind: str, number: int) -> str:
    return f"{LANGUAGES[language]}e ondertitel {number} ({kind})"


def rule_1(cue_files: dict[tuple[str, str], list[captions.Cue]]) -> list[Failure]:
    failures = []
    for (kind, language), cues in cue_files.items():
        for number, cue in enumerate(cues, start=1):
            for problem in captions.violations([cue]):
                detail = problem.split(": ", 1)[-1]
                failures.append(Failure(1, f"{_where(language, kind, number)}: {detail}"))
    return failures


def rule_2(cue_files: dict[tuple[str, str], list[captions.Cue]], seconds: float) -> list[Failure]:
    failures = []
    for (kind, language), cues in cue_files.items():
        for number, (before, cue) in enumerate(itertools.pairwise(cues), start=2):
            if cue.start < before.end - TIME_SLACK:
                failures.append(
                    Failure(
                        2, f"{_where(language, kind, number)} overlapt met de ondertitel ervoor"
                    )
                )
        for number, cue in enumerate(cues, start=1):
            if cue.end > seconds + 1 / shots.FPS + TIME_SLACK:
                failures.append(
                    Failure(
                        2,
                        f"{_where(language, kind, number)} loopt tot {cue.end:.2f} s, "
                        f"de video duurt {seconds:.2f} s",
                    )
                )
    return failures


# --- rule 3: the label ----------------------------------------------------------------------


def _checked_frames(frames: int) -> list[int]:
    """Every second, and the first and last frame."""
    return sorted({*range(0, frames, shots.FPS), frames - 1})


def label_args(mp4: Path, label: Path, frames: list[int]) -> list[str]:
    """PSNR, per frame in `frames`, of the label region against that region with the label
    laid over it once more: the same picture when the label is there."""
    chosen = "+".join(f"eq(n\\,{n})" for n in frames)
    crop = f"crop={stage.LABEL_W}:{stage.LABEL_H}:{montage.LABEL_X}:{montage.LABEL_Y}"
    graph = (
        f"[0:v]select='{chosen}',{crop},format=yuv420p,split[seen][base];"
        "[base][1:v]overlay=x=0:y=0:format=auto,format=yuv420p[labelled];"
        "[seen][labelled]psnr=stats_file=-"
    )
    return [
        # The clips of the video differ a little in colour properties: without `-reinit_filter 0`
        # ffmpeg rebuilds the graph between them and loses a frame.
        "ffmpeg", "-hide_banner", "-nostdin", "-loglevel", "error", "-reinit_filter", "0",
        "-i", montage.file_arg(mp4),
        "-f", "image2", "-pattern_type", "none", "-i", montage.file_arg(label),
        "-filter_complex", graph, "-fps_mode", "passthrough", "-f", "null", "-",
    ]  # fmt: skip


def parse_psnr(text: str) -> list[float]:
    """The average PSNR per frame from the stats of the `psnr` filter (`inf` when equal)."""
    return [float(match.group(1)) for match in re.finditer(r"psnr_avg:(inf|-?[\d.]+)", text)]


def rule_3(mp4: Path, info: dict, label: Path) -> list[Failure]:
    seconds = _duration(info["video"], info["format"])
    try:
        frames = int(info["video"]["nb_frames"])
    except (KeyError, TypeError, ValueError):
        frames = round(seconds * shots.FPS)
    if frames <= 0:
        return [Failure(3, "de video heeft geen beelden om het label in te zoeken")]
    checked = _checked_frames(frames)
    scores = parse_psnr(_run(label_args(mp4, label, checked)).stdout)
    if len(scores) != len(checked):
        msg = f"ffmpeg vergeleek {len(scores)} van de {len(checked)} beelden met het label"
        raise VerifyError(msg)
    missing = []
    for frame, score in zip(checked, scores, strict=True):
        if score >= LABEL_MIN_PSNR:
            continue
        if frame == frames - 1:
            missing.append("het laatste beeld")
        elif frame == 0:
            missing.append("het eerste beeld (0 s)")
        else:
            missing.append(f"{frame // shots.FPS} s")
    if not missing:
        return []
    return [
        Failure(
            3, f"het AI-label ontbreekt rechtsboven op {', '.join(missing)}; draai build opnieuw"
        )
    ]


# --- rule 4: the streams --------------------------------------------------------------------


def rule_4(info: dict, silent: bool) -> list[Failure]:
    failures = []
    if len(info["videos"]) != 1:
        failures.append(
            Failure(4, f"de video heeft {len(info['videos'])} beeldsporen, er hoort er 1")
        )
    audio = len(info["audios"])
    if silent and audio:
        failures.append(
            Failure(4, "een stille video heeft toch een geluidsspoor; draai build opnieuw")
        )
    elif not silent and audio != 1:
        what = "geen geluidsspoor" if audio == 0 else f"{audio} geluidssporen"
        failures.append(Failure(4, f"een video met stem heeft {what}; draai build opnieuw"))
    subtitles = info["subtitles"]
    if len(subtitles) != len(LANGUAGES):
        failures.append(
            Failure(4, f"de video heeft {len(subtitles)} ondertitelsporen, er horen er 2")
        )
        return failures
    languages = [(s.get("tags") or {}).get("language") for s in subtitles]
    if languages[0] not in DUTCH_TAGS or languages[1] != "eng":
        shown = ", ".join(str(language) for language in languages)
        failures.append(
            Failure(
                4, f"de ondertitelsporen staan in de volgorde {shown}; eerst Nederlands, dan Engels"
            )
        )
    defaults = [(s.get("disposition") or {}).get("default") for s in subtitles]
    if defaults != [1, 0]:
        failures.append(
            Failure(
                4, "Nederlands is niet het standaardspoor (alleen het eerste spoor is standaard)"
            )
        )
    return failures


# --- rule 5: lengths and sentences ----------------------------------------------------------


def _windows(planned: list[shots.Shot]) -> list[tuple[float, float, shots.Shot]]:
    result = []
    offset = 0.0
    for shot in planned:
        result.append((offset, offset + shot.seconds, shot))
        offset += shot.seconds
    return result


def rule_5(
    info: dict,
    silent: bool,
    planned: list[shots.Shot] | None,
    srt: dict[str, list[captions.Cue]],
) -> list[Failure]:
    failures = []
    if not silent and info["audios"]:
        picture = _duration(info["video"], info["format"])
        sound = _duration(info["audios"][0], info["format"])
        if abs(picture - sound) > LENGTH_SLACK:
            failures.append(
                Failure(
                    5,
                    f"geluid ({sound:.2f} s) en beeld ({picture:.2f} s) verschillen meer dan 0,1 s",
                )
            )
    if planned is None:
        return failures
    windows = _windows(planned)
    for language, cues in srt.items():
        for number, cue in enumerate(cues, start=1):
            home = next(
                (w for w in windows if w[0] - TIME_SLACK <= cue.start < w[1] - TIME_SLACK), None
            )
            inside = (
                home is not None
                and home[2].sentence is not None
                and cue.end <= home[1] + TIME_SLACK
            )
            if not inside:
                where = (
                    home[2].sentence.where if home and home[2].sentence else "een beeld zonder zin"
                )
                failures.append(
                    Failure(
                        5,
                        f"{_where(language, 'srt', number)} ({cue.start:.2f}-{cue.end:.2f} s) "
                        f"valt buiten zijn stap ({where})",
                    )
                )
    return failures


# --- rule 6: loudness -----------------------------------------------------------------------


def loudness_args(mp4: Path) -> list[str]:
    return [
        "ffmpeg", "-hide_banner", "-nostdin", "-nostats", "-i", montage.file_arg(mp4), "-map", "0:a:0",
        "-af", "ebur128=peak=true", "-f", "null", "-",
    ]  # fmt: skip


def parse_ebur128(text: str) -> tuple[float, float]:
    """(integrated loudness in LUFS, true peak in dBTP) from the summary of `ebur128`."""
    summary = text[text.rfind("Summary:") :] if "Summary:" in text else ""
    integrated = re.search(r"I:\s+(-?[\d.]+|-inf)\s+LUFS", summary)
    peak = re.search(r"True peak:\s+Peak:\s+(-?[\d.]+|-inf)\s+dBFS", summary)
    if not integrated or not peak:
        msg = "ffmpeg gaf geen meting van het volume (ebur128)"
        raise VerifyError(msg)
    return float(integrated.group(1)), float(peak.group(1))


def loudness_problems(integrated: float, peak: float) -> list[str]:
    problems = []
    if abs(integrated - TARGET_LUFS) > LOUDNESS_SLACK + 1e-9:
        problems.append(
            f"het volume is {integrated:.1f} LUFS, het hoort {TARGET_LUFS:g} LUFS ± 1 LU"
        )
    if peak > PEAK_LIMIT + 1e-9:
        problems.append(f"een piek komt op {peak:.1f} dBTP, boven {PEAK_LIMIT:g} dBTP")
    return problems


def rule_6(mp4: Path) -> list[Failure]:
    integrated, peak = parse_ebur128(_run(loudness_args(mp4)).stderr)
    return [
        Failure(6, f"{problem}; draai build opnieuw")
        for problem in loudness_problems(integrated, peak)
    ]


# --- rule 7: the viewing page ---------------------------------------------------------------

_TRACKS_JS = """async () => {
  const video = document.querySelector("video");
  if (!video) { return {error: "geen video op de pagina"}; }
  const deadline = Date.now() + %d;
  const shown = () => Array.from(video.textTracks).find((t) => t.mode === "showing");
  while (Date.now() < deadline) {
    const track = shown();
    if (track && track.cues && track.cues.length > 0) { break; }
    await new Promise((r) => setTimeout(r, 100));
  }
  const track = shown();
  if (!track || !track.cues || track.cues.length === 0) {
    return {error: track ? "het getoonde spoor heeft geen tekst" : "geen spoor staat aan"};
  }
  const first = track.cues[0];
  const at = (first.startTime + first.endTime) / 2;
  // A server without range requests (python -m http.server) cannot seek: then the loaded,
  // showing track is the proof; else the cue must be active midway through it.
  const seekable = video.seekable.length > 0 && video.seekable.end(0) >= at;
  if (seekable) {
    await new Promise((resolve) => {
      video.addEventListener("seeked", resolve, {once: true});
      video.currentTime = at;
      setTimeout(resolve, 3000);
    });
    await new Promise((r) => setTimeout(r, 200));
  }
  return {
    language: track.language,
    tracks: Array.from(video.textTracks).map((t) => t.language),
    cues: track.cues.length,
    active: seekable ? (track.activeCues ? track.activeCues.length : 0) : null,
  };
}"""


@contextlib.contextmanager
def _server(directory: Path) -> Iterator[str]:
    """A local web server for `directory`, on a free port; yields its address."""

    class Quiet(http.server.SimpleHTTPRequestHandler):
        def log_message(self, *args: object) -> None:
            pass

    handler = functools.partial(Quiet, directory=str(directory))
    server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), handler)
    thread = threading.Thread(target=server.serve_forever, daemon=True)
    thread.start()
    try:
        yield f"http://127.0.0.1:{server.server_address[1]}/"
    finally:
        server.shutdown()
        server.server_close()


def page_problem(browser, url: str) -> str | None:  # noqa: ANN001
    """Why the Dutch subtitles on the page at `url` do not show without a click; None if they do."""
    page = browser.new_page()
    try:
        page.goto(url)
        seen = page.evaluate(_TRACKS_JS % PAGE_TIMEOUT_MS)
    except Exception as error:  # noqa: BLE001 - any browser failure means: not shown
        return f"de pagina laadt niet: {str(error).splitlines()[0]}"
    finally:
        page.close()
    if seen.get("error"):
        return seen["error"]
    if seen.get("language") != "nl":
        return f"het spoor dat aan staat is {seen.get('language')!r}, niet het Nederlands"
    if sorted(seen.get("tracks") or []) != ["en", "nl"]:
        return f"de pagina heeft de sporen {seen.get('tracks')}, er horen nl en en te zijn"
    if seen.get("active") == 0:
        return "midden in de eerste ondertitel is geen tekst te zien"
    return None


def rule_7(outdir: Path, browser) -> list[Failure]:  # noqa: ANN001
    failures = []
    page = Path(outdir) / viewer.PAGE
    with _server(Path(outdir)) as address:
        problem = page_problem(browser, address + viewer.PAGE)
    if problem:
        failures.append(
            Failure(7, f"via een lokale server verschijnt de ondertiteling niet: {problem}")
        )
    problem = page_problem(browser, page.resolve().as_uri())
    if problem:
        failures.append(Failure(7, f"vanaf schijf verschijnt de ondertiteling niet: {problem}"))
    return failures


# --- rule 8: what is out of date ------------------------------------------------------------


def rule_8(
    workdir: Path,
    story: story_module.Story,
    prepared: montage.Inputs | None,
    stored: dict | None,
    problems: list[str],
) -> list[Failure]:
    if stored is None:
        return [
            Failure(
                8,
                "work/hashes.json ontbreekt: het resultaat is niet door build gemaakt; draai build",
            )
        ]
    if prepared is None:
        return [
            Failure(8, f"de invoer van het resultaat klopt niet meer: {problem}")
            for problem in problems
        ]
    now = hashing.current(workdir, story, prepared)
    failures = []
    if now["engine_version"] != stored.get("engine_version"):
        failures.append(Failure(8, "de motor is gewijzigd na build; draai build opnieuw"))
    stored_audio = stored.get("audio") or {}
    for name, value in now["audio"].items():
        if stored_audio.get(name) != value:
            failures.append(
                Failure(8, f"de audio van zin {name.strip()} is verouderd; draai voice en build")
            )
    stored_parts = stored.get("parts") or {}
    for key, value in now["parts"].items():
        if stored_parts.get(key) != value:
            failures.append(
                Failure(
                    8,
                    f"de opname van deel {key} is verouderd; draai record --part {key} en daarna build",
                )
            )
    if now["output"] != stored.get("output") and not failures:
        failures.append(
            Failure(
                8,
                "story.md, record.py, audio of opnamen zijn gewijzigd na build; draai build opnieuw",
            )
        )
    return failures


# --- rule 9: the final sentence -------------------------------------------------------------


def _flat(text: str) -> str:
    return " ".join(text.split())


def rule_9(timeline: dict, srt: dict[str, list[captions.Cue]]) -> list[Failure]:
    if not timeline.get("cut"):
        return []
    total = float(timeline.get("total_seconds") or 0.0)
    failures = []
    for language, cues in srt.items():
        sentence = stage.final_sentence(total, language)
        said = _flat(" ".join(cue.text for cue in cues))
        if _flat(sentence) not in said:
            failures.append(
                Failure(
                    9,
                    f"er is wachttijd geknipt, maar de zin met de totale duur ontbreekt in de "
                    f'{LANGUAGES[language]}e ondertitels ("{sentence}"); draai voice en build opnieuw',
                )
            )
    return failures


# --- the whole check ------------------------------------------------------------------------


def _check_tools() -> None:
    missing = [tool for tool in ("ffmpeg", "ffprobe") if shutil.which(tool) is None]
    if missing:
        msg = f"{' en '.join(missing)} ontbreekt; installeer het met: {montage.install_command()}"
        raise VerifyError(msg)


def _story(workdir: Path) -> story_module.Story:
    try:
        return story_module.parse((workdir / "story.md").read_text(encoding="utf-8"))
    except story_module.StoryError as error:
        msg = f"story.md is niet te lezen ({error.message}); draai check"
        raise VerifyError(msg) from None
    except (OSError, UnicodeDecodeError) as error:
        msg = f"story.md is niet te lezen: {error}"
        raise VerifyError(msg) from None


@contextlib.contextmanager
def _browser() -> Iterator[object]:
    # Playwright hands its driver, and so the browser, a copy of os.environ.
    os.environ.pop(voice.KEY_VARIABLE, None)
    try:
        from playwright.sync_api import sync_playwright  # noqa: PLC0415
    except ImportError:
        msg = "playwright ontbreekt; start de motor met uv run --script"
        raise VerifyError(msg) from None
    with sync_playwright() as playwright:
        try:
            browser = recorder.launch_browser(playwright.chromium)
        except recorder.BrowserMissing as error:
            raise VerifyError(str(error)) from None
        try:
            yield browser
        finally:
            browser.close()


def run(outdir: Path, workdir: Path) -> list[Failure]:
    """Check the result in `outdir` of the video directory `workdir`; every failure, by rule.

    Raises `VerifyError` when there is nothing to check or a tool is missing (exit 3).
    """
    outdir, workdir = Path(outdir), Path(workdir)
    files = result_files(outdir, video_name(workdir))
    absent = [path.name for path in files.values() if not path.is_file()]
    if absent:
        msg = f"het resultaat is niet compleet ({', '.join(absent)} ontbreekt); draai eerst build"
        raise VerifyError(msg)
    _check_tools()
    story = _story(workdir)
    stored = hashing.read(workdir)
    silent = stored.get("state") == "silent" if stored else montage.silent_state(workdir)
    timeline = recorder.read_timeline(workdir)
    cue_files = {
        (kind, language): captions.read_cues(files[f"{kind} {language}"])
        for kind in ("srt", "vtt")
        for language in LANGUAGES
    }
    srt = {language: cue_files[("srt", language)] for language in LANGUAGES}
    prepared, problems = None, []
    try:
        prepared = montage.inputs(story, workdir, silent=silent)
    except montage.MontageError as error:
        problems = error.messages

    info = probe(files["mp4"])
    failures = rule_1(cue_files)
    failures += rule_2(cue_files, _duration(info["video"], info["format"]))
    with _browser() as browser, tempfile.TemporaryDirectory() as scratch:
        label = Path(scratch) / "label.png"
        stage.render_label_png(label, browser)
        failures += rule_3(files["mp4"], info, label)
        failures += rule_7(outdir, browser)
    failures += rule_4(info, silent)
    failures += rule_5(info, silent, prepared.shots if prepared else None, srt)
    if not silent and info["audios"]:
        failures += rule_6(files["mp4"])
    failures += rule_8(workdir, story, prepared, stored, problems)
    failures += rule_9(timeline, srt)
    return sorted(failures, key=lambda failure: failure.code)
