"""The contract between `record.py` and the engine: names of parts, steps and frames.

`record.py` registers its parts and steps with the decorators `part` and `step`. `check` loads
it without a browser (`load_record`) and compares the registered names with `story.md`
(`compare`, rule 8).

The recording (`record_part`, `record_story`) runs each part in a fresh browser context and
records each step with `page.screencast` to `work/rec/<part>/<step>.webm`. A step runs in a
fixed order, all of it filmed: the action of `record.py`, then (after the frame checks) the
frames, the sentence and half a second of rest. A cut wait (`Stage.wait_cut`) stops the
screencast and starts a new segment afterwards (`<step>.1.webm`, `<step>.2.webm`, ...), so
the wait is in no file; the montage joins the segments of a step in order. The real duration,
the segments, where the sentence starts and the cut waits go to `work/timeline.json`.

`record.py` must not do anything at load: only imports, functions, and constants. That is
checked on the syntax tree before the file runs, so a `print`, `open` or network call at the
top level is reported and never executed.
"""

import ast
import contextlib
import importlib.util
import json
import re
import shutil
import sys
import time
from collections.abc import Callable
from dataclasses import dataclass, field
from pathlib import Path

import stage as images
import timing
from story import Problem, Step, Story, number_values

MODULE_NAME = "video_record"
# How long an action or a frame element may take before the recording stops.
ACTION_TIMEOUT_MS = 10_000
VIEWPORT = {"width": images.WIDTH, "height": images.HEIGHT}
# Tried in this order: the Chromium of Playwright, then an installed Chrome, then Edge.
CHANNELS = (None, "chrome", "msedge")


class RecordError(Exception):
    """`record.py` cannot be loaded or breaks the contract, or the recording stops."""


class BrowserMissing(Exception):  # noqa: N818 - the name says what is missing
    """No browser can start; the message names the install command."""


class EnvironmentUnreachable(RecordError):  # noqa: N818 - the name says what is wrong
    """The application under demo cannot be reached: the recording stops (exit 3)."""


# What Chromium says when a page cannot be reached at all (not a page that answers an error).
_UNREACHABLE = re.compile(
    r"net::ERR_(CONNECTION_(REFUSED|RESET|CLOSED|TIMED_OUT|FAILED)|NAME_NOT_RESOLVED"
    r"|ADDRESS_UNREACHABLE|INTERNET_DISCONNECTED|TIMED_OUT|NETWORK_CHANGED)"
)

_CHANNEL_NAMES = {"chrome": "Chrome", "msedge": "Edge"}


@dataclass(frozen=True)
class StepDecl:
    fn: Callable
    frames: list[str]


PARTS: dict[str, Callable] = {}
STEPS: dict[str, StepDecl] = {}


def part(name: str) -> Callable[[Callable], Callable]:
    """Register the function that puts the browser in the start state of a part."""

    def register(fn: Callable) -> Callable:
        if name in PARTS:
            raise RecordError(f"part {name!r} is registered twice")
        PARTS[name] = fn
        return fn

    return register


def step(name: str, frames: list[str] | tuple[str, ...] = ()) -> Callable[[Callable], Callable]:
    """Register the function that performs a step and returns the elements to frame."""

    def register(fn: Callable) -> Callable:
        if name in STEPS:
            raise RecordError(f"step {name!r} is registered twice")
        STEPS[name] = StepDecl(fn, list(frames))
        return fn

    return register


def _is_constant(node: ast.AST) -> bool:
    try:
        ast.literal_eval(node)
    except (ValueError, TypeError, SyntaxError, MemoryError, RecursionError):
        return False
    return True


def _decorator_ok(node: ast.expr) -> bool:
    """A decorator is a name or attribute, or a call of one with constant arguments."""
    if isinstance(node, ast.Call):
        arguments = [*node.args, *(k.value for k in node.keywords)]
        return _decorator_ok(node.func) and all(_is_constant(a) for a in arguments)
    if isinstance(node, ast.Attribute):
        return _decorator_ok(node.value)
    return isinstance(node, ast.Name)


def _top_level_problem(node: ast.stmt) -> str | None:
    if isinstance(node, ast.Import | ast.ImportFrom):
        return None
    if isinstance(node, ast.FunctionDef | ast.AsyncFunctionDef):
        if not all(_decorator_ok(d) for d in node.decorator_list):
            return "a decorator does more than name a function"
        defaults = [*node.args.defaults, *(d for d in node.args.kw_defaults if d is not None)]
        if not all(_is_constant(d) for d in defaults):
            return "a default value runs code"
        return None
    if isinstance(node, ast.Assign | ast.AnnAssign):
        value = node.value
        if value is not None and _is_constant(value):
            return None
        return "an assignment is not a constant"
    if isinstance(node, ast.Expr) and isinstance(node.value, ast.Constant):
        return None  # a docstring
    return "top-level code that is not an import, a function or a constant"


def _check_top_level(source: str, path: Path) -> None:
    try:
        tree = ast.parse(source, filename=str(path))
    except SyntaxError as error:
        raise RecordError(f"{path.name} line {error.lineno}: {error.msg}") from error
    for node in tree.body:
        reason = _top_level_problem(node)
        if reason:
            raise RecordError(
                f"{path.name} line {node.lineno}: {reason}; record.py must not run anything "
                "at load, only import, define functions and constants"
            )


def load_record(path: Path) -> None:
    """Load `record.py` as `video_record` and fill `PARTS` and `STEPS`; no browser starts."""
    PARTS.clear()
    STEPS.clear()
    path = Path(path)
    try:
        source = path.read_text(encoding="utf-8")
    except (OSError, UnicodeDecodeError) as error:
        raise RecordError(f"{path.name} cannot be read: {error}") from error
    _check_top_level(source, path)
    spec = importlib.util.spec_from_file_location(MODULE_NAME, path)
    if spec is None:
        raise RecordError(f"{path.name} cannot be loaded")
    module = importlib.util.module_from_spec(spec)
    sys.modules[MODULE_NAME] = module
    try:
        # Run the text that was just checked: the bytecode cache (keyed on mtime and size)
        # can serve an older record.py that was edited within the same second.
        exec(compile(source, str(path), "exec"), module.__dict__)  # noqa: S102
    except RecordError:
        sys.modules.pop(MODULE_NAME, None)
        raise
    except Exception as error:  # noqa: BLE001 - whatever record.py raises is a finding
        sys.modules.pop(MODULE_NAME, None)
        raise RecordError(f"{path.name} fails at load: {type(error).__name__}: {error}") from error


def compare(story: Story) -> list[Problem]:
    """Rule 8: steps and frames of `story.md` and `record.py` agree both ways.

    A step of kind `fault-notice` is an image of the engine and is not in `record.py`.
    """
    problems = []
    story_steps = {s.name: s for s in story.steps()}
    for name, item in story_steps.items():
        if item.kind == "fault-notice":
            continue
        declared = STEPS.get(name)
        if declared is None:
            problems.append(Problem(8, name, "the step is not in record.py"))
            continue
        wanted = {frame for frame, _label in item.frames}
        if wanted != set(declared.frames):
            message = (
                f"the frames differ: story.md has {sorted(wanted)}, "
                f"record.py has {sorted(declared.frames)}"
            )
            problems.append(Problem(8, name, message))
    problems.extend(
        Problem(8, name, "the step is not in story.md") for name in STEPS if name not in story_steps
    )
    return problems


# --- recording ------------------------------------------------------------------------------


@dataclass
class Segment:
    video: Path
    recorded: float = 0.0  # wall-clock seconds between start and stop of the screencast


class Stage:
    """What a function of `record.py` gets: the page, and a wait that is cut from the video."""

    def __init__(self, page, part: str) -> None:  # noqa: ANN001
        self.page = page
        self.part = part
        self.segments: list[Segment] = []
        self._base: Path | None = None
        self._since: float | None = None  # start of the running segment, None when stopped

    def wait_cut(self, seconds: float) -> None:
        """Wait without recording; the start and end are kept for the part."""
        recording = self._since is not None
        if recording:
            self._stop()
        images.wait_cut(self.page, seconds, part=self.part)
        if recording:
            self._start()

    def begin_step(self, base: Path) -> None:
        """Start the first segment of a step at `base` (`<step>.webm`)."""
        self.segments = []
        self._base = base
        self._start()

    def end_step(self) -> None:
        """Stop the running segment, if any."""
        if self._since is not None:
            self._stop()

    def filmed(self) -> float:
        """Seconds of video recorded so far in this step, cut waits left out."""
        done = sum(segment.recorded for segment in self.segments if segment is not self._running())
        running = time.monotonic() - self._since if self._since is not None else 0.0
        return done + running

    def _running(self) -> Segment | None:
        return self.segments[-1] if self._since is not None and self.segments else None

    def _start(self) -> None:
        assert self._base is not None  # noqa: S101 - begin_step sets it
        n = len(self.segments)
        path = self._base if n == 0 else self._base.with_name(f"{self._base.stem}.{n}.webm")
        self.page.screencast.start(path=path, size=VIEWPORT)
        self.segments.append(Segment(path))
        self._since = time.monotonic()

    def _stop(self) -> None:
        since, self._since = self._since, None
        try:
            self.page.screencast.stop()
        finally:
            self.segments[-1].recorded = time.monotonic() - since


@dataclass(frozen=True)
class StepTiming:
    video: Path  # the first segment, `<step>.webm`
    start: float  # seconds from the first action of the part to the start of the sentence
    seconds: float  # the planned length: sentence plus rest
    sentence_at: float = 0.0  # seconds of video (segments joined) before the sentence starts
    segments: tuple[Segment, ...] = ()


@dataclass
class PartResult:
    videos: dict[str, Path]
    elapsed: float
    steps: dict[str, StepTiming] = field(default_factory=dict)
    cuts: list[tuple[float, float]] = field(default_factory=list)


def fallback_text(channel: str) -> str:
    """The fallback line for a recording or build in an installed browser."""
    return (
        f"de Chromium van Playwright ontbreekt: {_CHANNEL_NAMES.get(channel, channel)} gebruikt; "
        "installeer Chromium na toestemming"
    )


def launch_browser(chromium, on_fallback: Callable[[str], None] | None = None):  # noqa: ANN001, ANN201
    """Start Playwright's Chromium, else an installed Chrome or Edge; never install one.

    A start in Chrome or Edge is a fallback: `on_fallback` gets its line.
    """
    errors = []
    for channel in CHANNELS:
        try:
            browser = chromium.launch() if channel is None else chromium.launch(channel=channel)
        except Exception as error:  # noqa: BLE001 - every failure means: try the next one
            errors.append(f"{channel or 'chromium'}: {_first_line(error)}")
            continue
        if channel is not None and on_fallback is not None:
            on_fallback(fallback_text(channel))
        return browser
    try:
        from importlib.metadata import version  # noqa: PLC0415

        pinned = f"@{version('playwright')}"
    except Exception:  # noqa: BLE001 - the command without a version still works
        pinned = ""
    raise BrowserMissing(
        "geen browser om op te nemen: niet de Chromium van Playwright, niet Chrome en niet Edge "
        f"({'; '.join(errors)}). Installeer Chromium met: uvx playwright{pinned} install chromium"
    )


def step_seconds(step: Step, durations: dict[str, float]) -> float:
    """The length of a step in the video: the visual description, the sentence and the rest.

    The sentence lasts its audio when `durations` has it, else the estimate without a voice.
    """
    spoken = durations.get(step.name) or timing.estimate_seconds(step.nl)
    visual = timing.estimate_seconds(step.visual) if step.visual else 0.0
    return timing.step_seconds(visual + spoken)


def _first_line(error: Exception) -> str:
    text = str(error).strip()
    return f"{type(error).__name__}: {text.splitlines()[0]}" if text else type(error).__name__


def _action_error(message: str, error: Exception) -> RecordError:
    """`EnvironmentUnreachable` when the page could not be reached at all, else `RecordError`."""
    if _UNREACHABLE.search(str(error)):
        return EnvironmentUnreachable(message)
    return RecordError(message)


def _shown(values: list[str]) -> str:
    return ", ".join(value.replace(".", ",") if "." in value else value for value in values)


def _check_frames(step: Step, declared: list[str], returned, page) -> dict:  # noqa: ANN001, C901
    """The frames returned by the step function: the declared ones, in view, with its numbers."""
    if returned is None:
        returned = {}
    if not isinstance(returned, dict):
        msg = f"stap {step.name}: record.py geeft {type(returned).__name__} terug, geen kaders"
        raise RecordError(msg)
    if set(returned) != set(declared):
        msg = (
            f"stap {step.name}: record.py geeft kaders {sorted(returned)}, "
            f"aangekondigd zijn {sorted(declared)}"
        )
        raise RecordError(msg)
    view = page.viewport_size or VIEWPORT
    texts = []
    for name, locator in returned.items():
        try:
            locator.wait_for(state="visible", timeout=ACTION_TIMEOUT_MS)
            box = locator.bounding_box(timeout=ACTION_TIMEOUT_MS)
            text = locator.inner_text(timeout=ACTION_TIMEOUT_MS)
        except Exception as error:  # noqa: BLE001 - a missing element stops the recording
            msg = f"stap {step.name}: kader {name} ontbreekt of is niet zichtbaar ({_first_line(error)})"
            raise RecordError(msg) from error
        if box is None:
            msg = f"stap {step.name}: kader {name} ontbreekt of is niet zichtbaar"
            raise RecordError(msg)
        inside = (
            box["x"] >= 0
            and box["y"] >= 0
            and box["x"] + box["width"] <= view["width"]
            and box["y"] + box["height"] <= view["height"]
        )
        if not inside:
            msg = f"stap {step.name}: kader {name} staat niet volledig in beeld"
            raise RecordError(msg)
        texts.append(text)
    if step.no_frame is None:
        framed = {value for text in texts for value in number_values(text)}
        spoken = dict.fromkeys([*number_values(step.nl), *number_values(step.en)])
        missing = [value for value in spoken if value not in framed]
        if missing:
            msg = (
                f"stap {step.name}: de zin noemt {_shown(missing)}, "
                "maar dat staat in geen omkaderd element"
            )
            raise RecordError(msg)
    return returned


def _clear_frames(page) -> None:  # noqa: ANN001
    page.evaluate("() => document.querySelectorAll('.dv-frame, .dv-frame-label').forEach(e => e.remove())")


_BADGE_JS = """(css) => {
  if (document.getElementById("dv-fictional")) return;
  const style = document.createElement("style");
  style.id = "dv-fictional";
  style.textContent = css;
  (document.head || document.documentElement).append(style);
}"""


def _badge(story: Story, page) -> None:  # noqa: ANN001
    if story.data == "fictional":
        page.evaluate(_BADGE_JS, images.fictional_badge_css)


def _part_dir(workdir: Path, part_key: str) -> Path:
    """`work/rec/<part_key>`; refuses a key that names a path outside `work/rec`.

    `story.parse` already allows only slugs; this guard keeps `rmtree` inside `work/rec` for a
    story that was built another way.
    """
    rec = Path(workdir) / "work" / "rec"
    out_dir = rec / part_key
    if out_dir.resolve().parent != rec.resolve():
        msg = f"deel {part_key!r}: die naam valt buiten work/rec; gebruik letters, cijfers, - en _"
        raise RecordError(msg)
    return out_dir


def _video_path(out_dir: Path, step_name: str) -> Path:
    video = out_dir / f"{step_name}.webm"
    if video.resolve().parent != out_dir.resolve():
        msg = (
            f"stap {step_name!r}: die naam valt buiten work/rec/{out_dir.name}; "
            "gebruik letters, cijfers, - en _"
        )
        raise RecordError(msg)
    return video


def record_part(
    part_key: str,
    story: Story,
    workdir: Path,
    durations: dict[str, float],
    browser,  # noqa: ANN001
) -> PartResult:
    """Record one part in a fresh browser context; raise `RecordError` when a step fails."""
    part_item = next((p for p in story.parts if p.key == part_key), None)
    if part_item is None:
        msg = f"deel {part_key} staat niet in story.md"
        raise RecordError(msg)
    if part_key not in PARTS:
        msg = f"deel {part_key} staat niet in record.py"
        raise RecordError(msg)
    out_dir = _part_dir(workdir, part_key)
    videos = {step.name: _video_path(out_dir, step.name) for step in part_item.steps}
    shutil.rmtree(out_dir, ignore_errors=True)
    out_dir.mkdir(parents=True)
    images.CUTS.pop(part_key, None)
    labels = {step.name: dict(step.frames) for step in part_item.steps}

    context = browser.new_context(viewport=VIEWPORT)
    try:
        context.set_default_timeout(ACTION_TIMEOUT_MS)
        page = context.new_page()
        current = Stage(page, part_key)
        images.set_part(part_key)
        start = time.monotonic()
        try:
            PARTS[part_key](current)
        except Exception as error:  # noqa: BLE001 - whatever the action raises stops the recording
            msg = f"deel {part_key}: de handeling mislukt: {_first_line(error)}"
            raise _action_error(msg, error) from error
        result = PartResult(videos={}, elapsed=0.0)
        for step in part_item.steps:
            if step.kind == "fault-notice":
                continue  # an image of the engine, not a recording
            declared = STEPS.get(step.name)
            if declared is None:
                msg = f"stap {step.name} staat niet in record.py"
                raise RecordError(msg)
            video = videos[step.name]
            seconds = step_seconds(step, durations)
            try:
                _badge(story, page)
                current.begin_step(video)
                try:
                    returned = declared.fn(current)
                except RecordError:
                    raise
                except Exception as error:  # noqa: BLE001 - whatever the action raises stops the recording
                    msg = f"stap {step.name}: de handeling mislukt: {_first_line(error)}"
                    raise _action_error(msg, error) from error
                frames = _check_frames(step, declared.frames, returned, page)
                # A navigation or `set_content` in the action drops the badge: put it back.
                _badge(story, page)
                sentence_at = current.filmed()
                began = time.monotonic()
                for name, locator in frames.items():
                    locator.evaluate(images.frame_overlay_js(labels[step.name].get(name, name)))
                page.wait_for_timeout(seconds * 1000)
                current.end_step()
                _clear_frames(page)
            except RecordError:
                raise
            except Exception as error:  # noqa: BLE001 - a browser failure stops the recording
                msg = f"stap {step.name}: de opname mislukt: {_first_line(error)}"
                raise RecordError(msg) from error
            finally:
                with contextlib.suppress(Exception):
                    current.end_step()
            result.videos[step.name] = video
            result.steps[step.name] = StepTiming(
                video, began - start, seconds, sentence_at, tuple(current.segments)
            )
        result.elapsed = time.monotonic() - start
        result.cuts = [(a - start, b - start) for a, b in images.CUTS.get(part_key, [])]
        return result
    finally:
        images.set_part(None)
        context.close()


def timeline_path(workdir: Path) -> Path:
    """Where `record` keeps the real duration, the step times and the cut moments."""
    return Path(workdir) / "work" / "timeline.json"


def read_timeline(workdir: Path) -> dict:
    """`work/timeline.json`, or an empty dict when it is missing or broken."""
    try:
        data = json.loads(timeline_path(workdir).read_text(encoding="utf-8"))
    except (OSError, ValueError):
        return {}
    return data if isinstance(data, dict) else {}


def _moment(seconds: float) -> dict:
    return {
        "seconds": seconds,
        "nl": f"na {images.duration_text(seconds, 'nl')}",
        "en": f"after {images.duration_text(seconds, 'en')}",
    }


def _write_timeline(workdir: Path, story: Story, parts: dict[str, dict]) -> None:
    """Write the recorded parts in story order, the total and the moments after a cut.

    The total is the sum of the elapsed time per part, so time between two sessions does not
    count. A step after a cut, in that part or a later one, shows its moment in that count.

    Per step: `video` (the first segment, `rec/<part>/<step>.webm`), `segments` (every file in
    order, with the wall-clock seconds it `recorded`; join them for the step video),
    `sentence_at` (seconds into the joined video where the frames and the sentence start),
    `seconds` (planned length from there: sentence plus rest) and `start` (seconds from the
    first action of the part to the sentence, in real time). Per part: `elapsed` and `cuts`
    (start and end of each cut wait, seconds from the first action of the part).
    """
    ordered = {p.key: parts[p.key] for p in story.parts if p.key in parts}
    moments = {}
    offset = 0.0
    after_cut = False
    for data in ordered.values():
        cut_ends = [offset + end for _start, end in data["cuts"]]
        for name, item in data["steps"].items():
            at = offset + item["start"]
            after_cut = after_cut or any(end <= at for end in cut_ends)
            if after_cut:
                moments[name] = _moment(round(at, 3))
        offset += data["elapsed"]
    total = sum(data["elapsed"] for data in ordered.values())
    data = {
        "total_seconds": total,
        "cut": any(data["cuts"] for data in ordered.values()),
        "parts": ordered,
        "moments": moments,
    }
    path = timeline_path(workdir)
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(data, ensure_ascii=False, indent=2), encoding="utf-8")


def _part_entry(workdir: Path, result: PartResult) -> dict:
    work = Path(workdir) / "work"
    return {
        "elapsed": result.elapsed,
        "cuts": [list(cut) for cut in result.cuts],
        "steps": {
            name: {
                "video": item.video.relative_to(work).as_posix(),
                "segments": [
                    {"video": seg.video.relative_to(work).as_posix(), "recorded": seg.recorded}
                    for seg in item.segments
                ],
                "start": item.start,
                "sentence_at": item.sentence_at,
                "seconds": item.seconds,
            }
            for name, item in result.steps.items()
        },
    }


def stale_parts(story: Story, workdir: Path, hashes: dict[str, str]) -> list[str]:
    """The parts, in story order, whose recording is missing or out of date.

    A part is current when the timeline holds it with the hash in `hashes` (see
    `hashing.part_hashes`) and every segment file of its steps is still there.
    """
    recorded = read_timeline(workdir).get("parts", {})
    work = Path(workdir) / "work"
    stale = []
    for item in story.parts:
        entry = recorded.get(item.key)
        current = (
            isinstance(entry, dict)
            and entry.get("hash") == hashes.get(item.key)
            and all(
                (work / segment["video"]).is_file()
                for step in entry.get("steps", {}).values()
                for segment in step.get("segments", [])
            )
        )
        if not current:
            stale.append(item.key)
    return stale


def record_story(  # noqa: PLR0913
    story: Story,
    workdir: Path,
    durations: dict[str, float],
    browser,  # noqa: ANN001
    parts: list[str] | None = None,
    report: Callable[[str], None] | None = None,
    hashes: dict[str, str] | None = None,
    browser_fallback: str | None = None,
) -> None:
    """Record `parts` (default: all) in story order; `work/timeline.json` after each part.

    A failing part raises `RecordError`; the parts recorded before it stay, the failed part
    leaves no entry in the timeline. Each new entry keeps its hash from `hashes` and, when the
    browser was a fallback, the line of that fallback (`browser`), for the report of `build`.
    """
    keys = [p.key for p in story.parts]
    wanted = parts if parts is not None else keys
    for key in wanted:
        if key not in keys:
            msg = f"deel {key} staat niet in story.md"
            raise RecordError(msg)
    for key in [k for k in keys if k in wanted]:
        out_dir = _part_dir(workdir, key)
        recorded = read_timeline(workdir).get("parts", {})
        recorded.pop(key, None)
        try:
            result = record_part(key, story, workdir, durations, browser)
        except RecordError:
            shutil.rmtree(out_dir, ignore_errors=True)
            _write_timeline(workdir, story, recorded)
            raise
        entry = _part_entry(workdir, result)
        if hashes is not None and key in hashes:
            entry["hash"] = hashes[key]
        if browser_fallback:
            entry["browser"] = browser_fallback
        recorded[key] = entry
        _write_timeline(workdir, story, recorded)
        if report is not None:
            report(f"deel {key} opgenomen: {len(result.videos)} stappen, {result.elapsed:.1f} s")
