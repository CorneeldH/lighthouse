"""The montage: ffmpeg turns the shots of `shots.plan` into the video in `output/`.

Per shot one clip of exactly its frames, with the AI label top right, so the label is on every
frame of the video, silent or not. A recorded step joins its segments, holds its first picture
for `lead` and is trimmed or padded to its length. The clips are joined without encoding again.

With a voice, the sentences go on one track at their start; the whole track gets one gain to
`TARGET_LUFS`, and a limiter only when that gain would lift the true peak above `PEAK_CEILING`.
The track is AAC; a silent video has no audio stream at all. The Dutch and English subtitles
are two `mov_text` streams, Dutch the default, and also files next to the video.

Every ffmpeg call is a list of arguments, never a shell command, and runs without the
ElevenLabs key in its environment. The argument builders are plain functions, so they are
tested without ffmpeg.
"""

import json
import os
import platform
import re
import shutil
import subprocess
from collections.abc import Callable
from dataclasses import dataclass, field
from pathlib import Path

import captions
import recorder
import shots
import stage
import voice
from story import Story

FPS = shots.FPS
RATE = 44100
TARGET_LUFS = -16.0
PEAK_CEILING = -1.5  # dBTP; `verify` allows up to -1
LIMIT_DB = -2.0  # sample peak of the limiter, below the ceiling for the peaks between samples
AUDIO_BITRATE = "160k"
# One ffmpeg call never takes this long for a demo; a broken graph on an endless input would.
TIMEOUT_SECONDS = 1800
LABEL_X = stage.WIDTH - stage.LABEL_W - 20
LABEL_Y = 14
FILTERS = ("loudnorm", "tpad", "apad", "alimiter", "aevalsrc", "overlay")
_SCALE = (
    f"scale={stage.WIDTH}:{stage.HEIGHT}:force_original_aspect_ratio=decrease,"
    f"pad={stage.WIDTH}:{stage.HEIGHT}:(ow-iw)/2:(oh-ih)/2,setsar=1"
)
_BASE = ["ffmpeg", "-hide_banner", "-nostdin", "-loglevel", "error", "-y"]


class MontageError(Exception):
    """The video cannot be made from what is there; every message says what to do."""

    def __init__(self, messages: list[str]) -> None:
        super().__init__("; ".join(messages))
        self.messages = messages


class FfmpegError(Exception):
    """An ffmpeg or ffprobe call failed."""


# --- preflight ------------------------------------------------------------------------------


def _os_ids(os_release: str) -> set[str]:
    ids: set[str] = set()
    for line in os_release.splitlines():
        key, _, value = line.partition("=")
        if key in ("ID", "ID_LIKE"):
            ids.update(value.strip().strip("'\"").split())
    return ids


def install_command(system: str | None = None, os_release: str | None = None) -> str:
    """The command that installs ffmpeg (with ffprobe) on this system."""
    system = system or platform.system()
    if system == "Darwin":
        return "brew install ffmpeg"
    if system == "Windows":
        return "winget install --id Gyan.FFmpeg"
    if os_release is None:
        try:
            os_release = Path("/etc/os-release").read_text(encoding="utf-8")
        except OSError:
            os_release = ""
    ids = _os_ids(os_release)
    for family, command in (
        ({"debian", "ubuntu"}, "sudo apt-get install ffmpeg"),
        ({"fedora", "rhel", "centos"}, "sudo dnf install ffmpeg"),
        ({"arch"}, "sudo pacman -S ffmpeg"),
        ({"suse", "opensuse"}, "sudo zypper install ffmpeg"),
        ({"alpine"}, "sudo apk add ffmpeg"),
    ):
        if ids & family:
            return command
    return "de pakketbeheerder van dit systeem (pakket ffmpeg)"


def _capture(args: list[str]) -> str:
    try:
        done = subprocess.run(  # noqa: S603
            args, capture_output=True, text=True, check=False, env=voice.safe_env(os.environ)
        )
    except OSError:
        return ""
    return done.stdout + done.stderr


def preflight(
    which: Callable[[str], str | None] = shutil.which,
    capture: Callable[[list[str]], str] = _capture,
) -> list[str]:
    """What is missing to make a video: ffmpeg, ffprobe, H.264 and the filters; empty when all is there."""
    command = install_command()
    problems = [
        f"{tool} ontbreekt; installeer het met: {command}"
        for tool in ("ffmpeg", "ffprobe")
        if which(tool) is None
    ]
    if problems:
        return problems
    if not re.search(r"\slibx264\s", capture(["ffmpeg", "-hide_banner", "-encoders"])):
        problems.append(
            f"ffmpeg heeft geen H.264-encoder (libx264); installeer een volledige ffmpeg met: {command}"
        )
    filters = capture(["ffmpeg", "-hide_banner", "-filters"])
    missing = [name for name in FILTERS if not re.search(rf"\s{name}\s", filters)]
    if missing:
        problems.append(
            f"ffmpeg mist de filters {', '.join(missing)}; installeer een volledige ffmpeg met: {command}"
        )
    return problems


# --- running --------------------------------------------------------------------------------


def _run(args: list[str]) -> subprocess.CompletedProcess:
    try:
        done = subprocess.run(  # noqa: S603
            args,
            capture_output=True,
            text=True,
            check=False,
            env=voice.safe_env(os.environ),
            timeout=TIMEOUT_SECONDS,
        )
    except OSError as error:
        msg = f"{args[0]} kan niet starten: {error}"
        raise FfmpegError(msg) from error
    except subprocess.TimeoutExpired:
        msg = f"{args[0]} reageert niet na {TIMEOUT_SECONDS} s en is gestopt"
        raise FfmpegError(msg) from None
    if done.returncode != 0:
        lines = [line for line in done.stderr.splitlines() if line.strip()]
        msg = f"{args[0]} faalde: {lines[-1] if lines else f'exit {done.returncode}'}"
        raise FfmpegError(msg)
    return done


def probe_seconds(path: Path) -> float | None:
    """The length of a media file by ffprobe, or None."""
    args = ["ffprobe", "-v", "error", "-show_entries", "format=duration"]
    args += ["-of", "default=noprint_wrappers=1:nokey=1", file_arg(path)]
    try:
        return float(_run(args).stdout.strip())
    except (FfmpegError, ValueError):
        return None


def has_frames(path: Path) -> bool:
    """Whether a recording holds at least one video frame (a segment may be nearly empty)."""
    args = ["ffprobe", "-v", "error", "-select_streams", "v:0", "-count_packets"]
    args += ["-show_entries", "stream=nb_read_packets", "-of", "csv=p=0", file_arg(path)]
    try:
        return int(_run(args).stdout.strip() or "0") > 0
    except (FfmpegError, ValueError):
        return False


# --- argument builders ----------------------------------------------------------------------


def file_arg(path: Path) -> str:
    """`path` absolute: ffmpeg reads a relative `a:b.png` as protocol `a`."""
    return str(Path(path).resolve())


def _encode(frames: int) -> list[str]:
    return [
        "-frames:v", str(frames), "-r", str(FPS), "-c:v", "libx264", "-preset", "veryfast",
        "-crf", "20", "-bf", "0", "-pix_fmt", "yuv420p", "-video_track_timescale", "15360", "-an",
    ]  # fmt: skip


def _still(path: Path) -> list[str]:
    """A PNG as an endless input; the path is taken literally, never as a pattern."""
    return ["-f", "image2", "-pattern_type", "none", "-loop", "1", "-framerate", str(FPS), "-i", file_arg(path)]


def _overlays(base: str, label_input: int, overlay: bool) -> str:
    graph = f"[{base}][{label_input}:v]overlay=x={LABEL_X}:y={LABEL_Y}:format=auto[labelled]"
    last = "labelled"
    if overlay:
        graph += f";[labelled][{label_input + 1}:v]overlay=x=0:y=0:format=auto[moment]"
        last = "moment"
    return graph + f";[{last}]format=yuv420p[v]"


def image_clip_args(
    png: Path, out: Path, frames: int, label: Path, overlay: Path | None = None
) -> list[str]:
    """A clip of `frames` frames of one engine image, with the label (and an overlay)."""
    args = [*_BASE, *_still(png), *_still(label)]
    if overlay is not None:
        args += _still(overlay)
    graph = f"[0:v]{_SCALE},fps={FPS},format=yuv420p[base];" + _overlays("base", 1, overlay is not None)
    return [*args, "-filter_complex", graph, "-map", "[v]", *_encode(frames), file_arg(out)]


def recording_clip_args(  # noqa: PLR0913
    segments: list[Path],
    out: Path,
    frames: int,
    lead: float,
    label: Path,
    overlay: Path | None = None,
) -> list[str]:
    """A clip of `frames` frames of a recorded step: its segments joined in order, the first
    picture held for `lead` seconds, the last held when the recording is too short, and cut
    off when it is too long."""
    args = list(_BASE)
    for segment in segments:
        args += ["-i", file_arg(segment)]
    args += _still(label)
    if overlay is not None:
        args += _still(overlay)
    count = len(segments)
    parts = [
        f"[{i}:v]setpts=PTS-STARTPTS,fps={FPS},{_SCALE},format=yuv420p[s{i}]" for i in range(count)
    ]
    joined = "s0"
    if count > 1:
        parts.append("".join(f"[s{i}]" for i in range(count)) + f"concat=n={count}:v=1:a=0[joined]")
        joined = "joined"
    hold = frames / FPS + 1.0
    parts.append(
        f"[{joined}]tpad=start_mode=clone:start_duration={lead:.3f}"
        f":stop_mode=clone:stop_duration={hold:.3f}[padded]"
    )
    graph = ";".join(parts) + ";" + _overlays("padded", count, overlay is not None)
    return [*args, "-filter_complex", graph, "-map", "[v]", *_encode(frames), file_arg(out)]


def audio_track_args(
    placed: list[tuple[float, Path, float]], total: float, out: Path
) -> list[str]:
    """One mono track of `total` seconds: each `(start, mp3, room)` at its start, cut to its
    room, silence in between."""
    args = list(_BASE)
    for _start, mp3, _room in placed:
        args += ["-i", file_arg(mp3)]
    fmt = f"aformat=sample_fmts=fltp:sample_rates={RATE}:channel_layouts=mono"
    pieces: list[str] = []
    labels: list[str] = []

    def silence(seconds: float) -> None:
        name = f"z{len(labels)}"
        pieces.append(f"aevalsrc=exprs=0:s={RATE}:c=mono:d={seconds:.6f},{fmt}[{name}]")
        labels.append(name)

    cursor = 0.0
    for index, (start, _mp3, room) in enumerate(placed):
        if start - cursor > 1e-6:  # noqa: PLR2004
            silence(start - cursor)
        name = f"a{index}"
        pieces.append(
            f"[{index}:a]aresample={RATE},{fmt},apad=whole_dur={room:.6f},"
            f"atrim=duration={room:.6f},asetpts=PTS-STARTPTS[{name}]"
        )
        labels.append(name)
        cursor = start + room
    if total - cursor > 1e-6 or not labels:  # noqa: PLR2004
        silence(max(total - cursor, 1 / FPS))
    graph = ";".join(pieces) + ";" + "".join(f"[{name}]" for name in labels)
    graph += f"concat=n={len(labels)}:v=0:a=1[a]"
    return [*args, "-filter_complex", graph, "-map", "[a]", "-c:a", "pcm_s16le", file_arg(out)]


def loudness_args(track: Path) -> list[str]:
    """Measure the loudness and true peak of `track` (the JSON of `loudnorm` on stderr)."""
    measure = f"loudnorm=I={TARGET_LUFS:g}:TP={PEAK_CEILING:g}:LRA=11:print_format=json"
    return ["ffmpeg", "-hide_banner", "-nostdin", "-nostats", "-i", file_arg(track), "-af", measure, "-f", "null", "-"]


def parse_loudnorm(text: str) -> tuple[float, float]:
    """(integrated loudness, true peak) from the output of `loudness_args`."""
    start = text.rfind("{")
    end = text.rfind("}")
    try:
        data = json.loads(text[start : end + 1])
        integrated, peak = float(data["input_i"]), float(data["input_tp"])
    except (ValueError, KeyError, TypeError):
        msg = "ffmpeg gaf geen meting van het volume"
        raise FfmpegError(msg) from None
    if integrated == float("-inf"):
        msg = "het geluidsspoor is stil: controleer de audio in work/audio"
        raise MontageError([msg])
    return integrated, peak


def loudness_filter(integrated: float, true_peak: float) -> str:
    """One gain to `TARGET_LUFS` for the whole track; a limiter only when the gain would lift
    the true peak above `PEAK_CEILING`."""
    gain = TARGET_LUFS - integrated
    chain = [f"volume={gain:.2f}dB"]
    if true_peak + gain > PEAK_CEILING:
        # Four times oversampled, so the limiter also catches the peaks between samples.
        limit = f"alimiter=limit={10 ** (LIMIT_DB / 20):.4f}:attack=5:release=50:level=0"
        chain += [f"aresample={RATE * 4}", limit, f"aresample={RATE}"]
    return ",".join(chain)


def mux_args(  # noqa: PLR0913
    clips: Path,
    track: Path | None,
    srt_nl: Path,
    srt_en: Path,
    out: Path,
    audio_filter: str | None,
) -> list[str]:
    """The video: the joined clips, the audio (AAC, only with a track) and two subtitle
    streams, Dutch first and default."""
    args = [*_BASE, "-f", "concat", "-safe", "0", "-i", file_arg(clips)]
    if track is not None:
        args += ["-i", file_arg(track)]
    first = 2 if track is not None else 1
    args += ["-i", file_arg(srt_nl), "-i", file_arg(srt_en), "-map", "0:v:0"]
    if track is not None:
        args += ["-map", "1:a:0"]
    args += ["-map", f"{first}:s:0", "-map", f"{first + 1}:s:0", "-c:v", "copy"]
    if track is not None:
        args += ["-af", audio_filter or "anull", "-c:a", "aac", "-b:a", AUDIO_BITRATE, "-ar", str(RATE)]
    else:
        args += ["-an"]
    args += [
        "-c:s", "mov_text",
        "-metadata:s:s:0", "language=dut", "-metadata:s:s:0", "title=Nederlands",
        "-metadata:s:s:1", "language=eng", "-metadata:s:s:1", "title=English",
        "-disposition:s:0", "default", "-disposition:s:1", "0",
        "-movflags", "+faststart", file_arg(out),
    ]  # fmt: skip
    return args


def frame_args(video: Path, at: float, out: Path) -> list[str]:
    """One JPEG of `video` at `at` seconds; the output path is taken literally."""
    return [*_BASE, "-ss", f"{at:.3f}", "-i", file_arg(video), "-frames:v", "1", "-q:v", "2", "-f", "mjpeg", file_arg(out)]


def concat_list_text(paths: list[Path]) -> str:
    """The list of the concat demuxer, every path quoted."""
    quoted = (str(Path(path).resolve()).replace("'", "'\\''") for path in paths)
    return "".join(f"file '{path}'\n" for path in quoted)


# --- what build needs -----------------------------------------------------------------------


@dataclass(frozen=True)
class Inputs:
    """What a build is made from, checked before anything is rendered."""

    timeline: dict
    shots: list[shots.Shot]
    silent: bool
    audio: dict[str, Path] = field(default_factory=dict)  # sentence name -> mp3
    char_times: dict[str, list] = field(default_factory=dict)
    recordings: list[Path] = field(default_factory=list)


def _read_json(path: Path) -> dict:
    try:
        data = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, ValueError):
        return {}
    return data if isinstance(data, dict) else {}


def silent_state(workdir: Path) -> bool:
    """Whether `voice` recorded the state "silent, no key" in `work/state.json`."""
    return _read_json(Path(workdir) / "work" / "state.json").get("voice") == voice.SILENT_STATE


def _audio_seconds(mp3: Path, meta: dict) -> float | None:
    measured = probe_seconds(mp3)
    if measured:
        return measured
    saved = meta.get("duration")
    return float(saved) if isinstance(saved, int | float) and saved > 0 else None


def _voice_inputs(
    story: Story, workdir: Path, timeline: dict
) -> tuple[dict[str, Path], dict[str, float], dict[str, list]]:
    work = Path(workdir) / "work"
    settings = _read_json(work / "voice.json")
    voice_id, model_id = settings.get("voice_id"), settings.get("model_id")
    if not isinstance(voice_id, str) or not isinstance(model_id, str):
        msg = "voice is nog niet gedraaid: draai voice, of maak een stille video met build --silent"
        raise MontageError([msg])
    said = shots.sentences(story, timeline)
    audio = {}
    missing = []
    for sentence in said:
        name = voice.cache_key(sentence.nl, voice.LANGUAGE, voice_id, model_id)
        mp3 = work / "audio" / f"{name}.mp3"
        if mp3.is_file():
            audio[sentence.name] = mp3
        else:
            missing.append(f"{sentence.where}: de zin heeft geen audio; draai voice opnieuw")
    if missing:
        raise MontageError([*missing, "een half ingesproken video bestaat niet; of maak een stille video met build --silent"])
    spoken, char_times, unmeasured = {}, {}, []
    for sentence in said:
        mp3 = audio[sentence.name]
        meta = _read_json(mp3.with_suffix(".json"))
        seconds = _audio_seconds(mp3, meta)
        if seconds is None:
            unmeasured.append(f"{sentence.where}: de lengte van de audio is niet te meten; draai voice opnieuw")
            continue
        spoken[sentence.name] = seconds
        cached = voice.load_cached(work / "audio", sentence.nl, voice.LANGUAGE, voice_id, model_id)
        if cached is not None and cached.alignment:
            char_times[sentence.name] = cached.alignment
    if unmeasured:
        raise MontageError(unmeasured)
    return audio, spoken, char_times


def inputs(story: Story, workdir: Path, *, silent: bool) -> Inputs:
    """Check that everything for a build is there and plan the shots.

    Without `silent`, every sentence needs its audio from the last `voice` run: a half voiced
    video does not exist. Raises `MontageError` with what to do.
    """
    workdir = Path(workdir)
    timeline = recorder.read_timeline(workdir)
    if not timeline.get("parts"):
        raise MontageError(["er is nog niets opgenomen: draai eerst record"])
    audio, spoken, char_times = ({}, None, {}) if silent else _voice_inputs(story, workdir, timeline)
    try:
        planned = shots.plan(story, timeline, spoken)
    except shots.ShotError as error:
        raise MontageError(error.messages) from None
    recordings = []
    missing = []
    for shot in planned:
        for segment in shot.segments:
            path = workdir / "work" / segment
            if path.is_file():
                recordings.append(path)
            else:
                missing.append(f"stap {shot.name}: de opname {segment} ontbreekt; draai record --part {shot.part}")
    if missing:
        raise MontageError(missing)
    return Inputs(timeline, planned, silent, audio, char_times, recordings)


# --- rendering ------------------------------------------------------------------------------


class BrowserRenderer:
    """Renders the engine images, overlays and the AI label with an open Chromium."""

    def __init__(self, browser) -> None:  # noqa: ANN001
        self.browser = browser

    def page(self, html: str, out: Path) -> None:
        stage.render_png(html, out, self.browser)

    def overlay(self, html: str, out: Path) -> None:
        stage.render_png(html, out, self.browser, transparent=True)

    def label(self, out: Path) -> None:
        stage.render_label_png(out, self.browser)


@dataclass(frozen=True)
class BuildResult:
    mp4: Path
    srt_nl: Path
    srt_en: Path
    vtt_nl: Path
    vtt_en: Path
    duration: float
    poster: Path
    frames: list[Path]
    silent: bool


def _clips(data: Inputs, workdir: Path, scratch: Path, renderer) -> list[Path]:  # noqa: ANN001
    label = scratch / "label.png"
    renderer.label(label)
    clips = []
    for index, shot in enumerate(data.shots):
        out = scratch / f"{index:03d}.mp4"
        overlay = None
        if shot.moment:
            overlay = scratch / f"{index:03d}-moment.png"
            renderer.overlay(stage.moment_html(str(shot.moment["nl"])), overlay)
        if shot.html is not None:
            png = scratch / f"{index:03d}.png"
            renderer.page(shot.html, png)
            _run(image_clip_args(png, out, shot.frames, label, overlay))
        else:
            segments = [workdir / "work" / segment for segment in shot.segments]
            segments = [segment for segment in segments if has_frames(segment)]
            if not segments:
                msg = f"stap {shot.name}: de opname heeft geen beeld; draai record --part {shot.part}"
                raise MontageError([msg])
            _run(recording_clip_args(segments, out, shot.frames, shot.lead, label, overlay))
        clips.append(out)
    return clips


def _subtitles(data: Inputs, outdir: Path, name: str) -> tuple[Path, Path, Path, Path]:
    paths = (
        outdir / f"{name}.srt",
        outdir / f"{name}.en.srt",
        outdir / f"{name}.vtt",
        outdir / f"{name}.en.vtt",
    )
    nl = shots.cues(data.shots, "nl", data.char_times)
    en = shots.cues(data.shots, "en")
    captions.write_srt(nl, paths[0])
    captions.write_srt(en, paths[1])
    captions.write_vtt(nl, paths[2])
    captions.write_vtt(en, paths[3])
    return paths


def _stills(data: Inputs, mp4: Path, outdir: Path, total: float) -> tuple[Path, list[Path]]:
    """`frames/`: start, middle, end and one per part (when its first sentence is spoken);
    `poster.jpg`: the title image."""
    folder = outdir / "frames"
    shutil.rmtree(folder, ignore_errors=True)
    folder.mkdir(parents=True)
    moments = {"start": 0.0, "middle": total / 2, "end": max(0.0, total - 2 / FPS)}
    offset = 0.0
    for shot in data.shots:
        name = f"part-{re.sub(r'[^A-Za-z0-9_-]', '_', shot.part)}" if shot.part else None
        if name and name not in moments and shot.segments:
            moments[name] = offset + shot.speech_at + shot.spoken / 2
        offset += shot.seconds
    frames = []
    for name, at in moments.items():
        out = folder / f"{name}.jpg"
        _run(frame_args(mp4, at, out))
        frames.append(out)
    poster = outdir / "poster.jpg"
    _run(frame_args(mp4, data.shots[0].seconds / 2, poster))
    return poster, frames


def build(  # noqa: PLR0913
    story: Story,
    workdir: Path,
    outdir: Path,
    *,
    silent: bool,
    renderer,  # noqa: ANN001
    prepared: Inputs | None = None,
) -> BuildResult:
    """Make `<name>.mp4`, the four subtitle files, `frames/` and `poster.jpg` in `outdir`.

    `name` is the name of the video directory. `prepared` is the result of `inputs`, when the
    caller already checked them. Raises `MontageError` (exit 1) or `FfmpegError` (exit 3).
    """
    workdir = Path(workdir)
    data = prepared or inputs(story, workdir, silent=silent)
    scratch = workdir / "work" / "build"
    shutil.rmtree(scratch, ignore_errors=True)
    scratch.mkdir(parents=True)
    outdir = Path(outdir)
    outdir.mkdir(parents=True, exist_ok=True)
    name = workdir.resolve().name

    clips = _clips(data, workdir, scratch, renderer)
    total = sum(shot.frames for shot in data.shots) / FPS
    clip_list = scratch / "clips.txt"
    clip_list.write_text(concat_list_text(clips), encoding="utf-8")
    srt_nl, srt_en, vtt_nl, vtt_en = _subtitles(data, outdir, name)

    track = None
    audio_filter = None
    if not data.silent:
        track = scratch / "voice.wav"
        placed = [
            (start, data.audio[sentence], room) for sentence, start, room in shots.placements(data.shots)
        ]
        _run(audio_track_args(placed, total, track))
        audio_filter = loudness_filter(*parse_loudnorm(_run(loudness_args(track)).stderr))

    mp4 = outdir / f"{name}.mp4"
    _run(mux_args(clip_list, track, srt_nl, srt_en, mp4, audio_filter))
    poster, frames = _stills(data, mp4, outdir, total)
    return BuildResult(mp4, srt_nl, srt_en, vtt_nl, vtt_en, total, poster, frames, data.silent)
