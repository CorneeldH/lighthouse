"""The edit of a demo video: every shot in order, with its length, sentence and subtitles.

A video is the title image; for a platform demo the overview with a spoken sentence, and per
part the overview with that part marked; then the steps, each a recording, or an engine image
for a `fault-notice` step; and, when a wait was cut, the final image with the real total
duration and a spoken sentence about it. Every shot lasts a whole number of frames, so the
picture, the audio and the subtitles run on one clock.

A recorded step keeps `sentence_at + seconds` of its joined segments (see `recorder`): the files
run a little longer than the clock, so the montage trims or pads to exactly that length, and the
sentence starts at `sentence_at`. A step after a cut wait shows its moment ("na 7 minuten") as a
cue in brackets before the sentence, at least `captions.MIN_SECONDS` long; when the action
before the sentence is shorter, the first picture is held for the difference (`lead`).

No ffmpeg, browser or network is used here: `montage` turns the shots into a video.
"""

import math
from dataclasses import dataclass

import captions
import stage
import timing
from captions import Cue
from story import Step, Story

FPS = 30
TITLE_SECONDS = 3.0
# How much longer a sentence (with its rest) may be than the length its recording planned.
SLACK = 0.05
# Names of the engine's own shots and sentences. They start with a space, which a step name
# (`### name`, stripped by `story.parse`) never does, so a step called `overview` or `final`
# cannot take their place.
TITLE = " title"
OVERVIEW = " overview"
FINAL = " final"


def part_overview(key: str) -> str:
    """The name of the overview sentence that opens part `key`."""
    return f" overview {key}"


class ShotError(Exception):
    """The video cannot be cut from what was recorded; every message names what to redo."""

    def __init__(self, messages: list[str]) -> None:
        super().__init__("; ".join(messages))
        self.messages = messages


@dataclass(frozen=True)
class Sentence:
    """A spoken sentence: of a step (its name), or of the engine (`OVERVIEW`, `part_overview`, `FINAL`)."""

    name: str
    nl: str
    en: str
    where: str  # how a message names it
    visual: str | None = None
    visual_en: str | None = None


@dataclass(frozen=True)
class Shot:
    """One piece of the video. An engine image has `html`; a recording has `segments`.

    `segments` are files under `work/`, joined in order; `lead` is how long the first picture
    of the recording is held. `visual_at` is the offset in the shot where the frames and the
    visual description start, `speech_at` the offset where the sentence starts, and `spoken`
    the length of the speech. `moment` is the entry of the timeline for a step after a cut.
    """

    name: str
    part: str | None
    frames: int
    html: str | None = None
    segments: tuple[str, ...] = ()
    lead: float = 0.0
    sentence: Sentence | None = None
    visual_at: float = 0.0
    speech_at: float = 0.0
    spoken: float = 0.0
    moment: dict | None = None

    @property
    def seconds(self) -> float:
        return self.frames / FPS


def to_frames(seconds: float) -> int:
    """The whole number of frames that holds `seconds`, at least one."""
    return max(1, math.ceil(seconds * FPS - 1e-6))


def _step_sentence(step: Step) -> Sentence:
    return Sentence(step.name, step.nl, step.en, f"stap {step.name}", step.visual, step.visual_en)


def _platform(story: Story) -> bool:
    return story.type == "platform" and story.overview is not None


def sentences(story: Story, timeline: dict) -> list[Sentence]:
    """Every spoken sentence of the video in order, the engine's own included.

    The final sentence exists only after a cut wait: it names the total duration, which is
    known after the recording.
    """
    result = []
    per_part: dict[str, tuple[str, str]] = {}
    if _platform(story):
        first, nl = stage.overview_sentences(story, "nl")
        first_en, en = stage.overview_sentences(story, "en")
        result.append(Sentence(OVERVIEW, first, first_en, "het schema"))
        per_part = {key: (nl[key], en[key]) for key in nl}
    for part in story.parts:
        if part.key in per_part:
            nl_text, en_text = per_part[part.key]
            where = f"het schema van deel {part.key}"
            result.append(Sentence(part_overview(part.key), nl_text, en_text, where))
        result.extend(_step_sentence(step) for step in part.steps)
    if timeline.get("cut"):
        total = float(timeline.get("total_seconds") or 0.0)
        result.append(
            Sentence(
                FINAL,
                stage.final_sentence(total, "nl"),
                stage.final_sentence(total, "en"),
                "stap slotbeeld (totale duur)",
            )
        )
    return result


def _visual_seconds(sentence: Sentence) -> float:
    return timing.estimate_seconds(sentence.visual) if sentence.visual else 0.0


def _spoken(sentence: Sentence, spoken: dict[str, float] | None) -> float:
    if spoken is None:
        return timing.estimate_seconds(sentence.nl)
    return spoken[sentence.name]


def _image(  # noqa: PLR0913
    name: str, part: str | None, html: str, sentence: Sentence, spoken: dict[str, float] | None
) -> Shot:
    visual = _visual_seconds(sentence)
    said = _spoken(sentence, spoken)
    return Shot(
        name,
        part,
        to_frames(visual + said + timing.REST_SECONDS),
        html=html,
        sentence=sentence,
        visual_at=0.0,
        speech_at=visual,
        spoken=said,
    )


def _number(seconds: float) -> str:
    return f"{seconds:.1f}".replace(".", ",")


def _moment_text(moment: dict, language: str) -> str:
    return f"({moment[language]})"


def _moment_seconds(moment: dict) -> float:
    """How long the moment cue must last: at least a second, and slow enough to read in both
    languages."""
    longest = max(len(_moment_text(moment, language)) for language in ("nl", "en"))
    needed = max(captions.MIN_SECONDS, longest / captions.MAX_CHARS_PER_SECOND)
    # The subtitle files keep milliseconds: rounding start and end can take up to 1 ms off a
    # cue, so round up to the millisecond and keep 1 ms more.
    return (math.ceil(needed * 1000 - 1e-6) + 1) / 1000


def _recording(  # noqa: PLR0913
    step: Step,
    sentence: Sentence,
    entry: dict,
    moment: dict | None,
    spoken: dict[str, float] | None,
    errors: list[str],
) -> Shot:
    visual = _visual_seconds(sentence)
    said = _spoken(sentence, spoken)
    sentence_at = float(entry.get("sentence_at") or 0.0)
    planned = float(entry.get("seconds") or 0.0)
    needed = visual + said + timing.REST_SECONDS
    if spoken is None and needed > planned + SLACK:
        # A silent build in a slot that `record` sized for real audio, shorter than the
        # estimate: keep the slot when the subtitles still fit in it.
        room = planned - visual - timing.REST_SECONDS
        if room > 0 and not any(captions.fit_reason(text, room) for text in (sentence.nl, sentence.en)):
            said, needed = room, planned
    if needed > planned + SLACK:
        errors.append(
            f"stap {step.name}: de zin duurt met rust {_number(needed)} s, de opname heeft er "
            f"{_number(planned)} s voor; neem deel {step.part} opnieuw op (record --part {step.part})"
        )
    lead = max(0.0, _moment_seconds(moment) - sentence_at) if moment else 0.0
    segments = tuple(
        str(segment["video"]) for segment in entry.get("segments") or [{"video": entry["video"]}]
    )
    return Shot(
        step.name,
        step.part,
        to_frames(lead + sentence_at + max(planned, needed)),
        segments=segments,
        lead=lead,
        sentence=sentence,
        visual_at=lead + sentence_at,
        speech_at=lead + sentence_at + visual,
        spoken=said,
        moment=moment,
    )


def plan(story: Story, timeline: dict, spoken: dict[str, float] | None) -> list[Shot]:
    """The shots of the video; `spoken` maps a sentence name to its audio, None when silent.

    Raises `ShotError` when a part or step is not recorded, or a sentence is longer than the
    recording planned for it.
    """
    by_name = {sentence.name: sentence for sentence in sentences(story, timeline)}
    cut = bool(timeline.get("cut"))
    total = float(timeline.get("total_seconds") or 0.0)
    recorded = timeline.get("parts") or {}
    moments = timeline.get("moments") or {}
    platform = _platform(story)
    errors: list[str] = []

    result = [Shot(TITLE, None, to_frames(TITLE_SECONDS), html=stage.title_html(story, "nl"))]
    if platform:
        html = stage.overview_html(story, None, total if cut else None, "nl")
        result.append(_image(OVERVIEW, None, html, by_name[OVERVIEW], spoken))
    for part in story.parts:
        if platform:
            html = stage.overview_html(story, part.key, None, "nl")
            name = part_overview(part.key)
            result.append(_image(name, part.key, html, by_name[name], spoken))
        needs_recording = any(step.kind != "fault-notice" for step in part.steps)
        if needs_recording and part.key not in recorded:
            errors.append(f"deel {part.key} is niet opgenomen: draai record --part {part.key}")
            continue
        steps = (recorded.get(part.key) or {}).get("steps") or {}
        for step in part.steps:
            sentence = by_name[step.name]
            if step.kind == "fault-notice":
                html = stage.fault_notice_html(step, "nl")
                result.append(_image(step.name, part.key, html, sentence, spoken))
                continue
            entry = steps.get(step.name)
            if entry is None:
                errors.append(f"stap {step.name} is niet opgenomen: draai record --part {part.key}")
                continue
            moment = moments.get(step.name)
            result.append(_recording(step, sentence, entry, moment, spoken, errors))
    if cut:
        html = stage.final_html(total, "nl")
        result.append(_image(FINAL, None, html, by_name[FINAL], spoken))
    if errors:
        raise ShotError(errors)
    return result


def placements(shots: list[Shot]) -> list[tuple[str, float, float]]:
    """Per spoken shot: the sentence name, its start in the video and the seconds until the
    shot ends (the room its audio has)."""
    result = []
    offset = 0.0
    for shot in shots:
        if shot.sentence is not None:
            start = offset + shot.speech_at
            result.append((shot.sentence.name, start, offset + shot.seconds - start))
        offset += shot.seconds
    return result


def cues(
    shots: list[Shot],
    language: str,
    char_times: dict[str, list[tuple[str, float, float]]] | None = None,
) -> list[Cue]:
    """The subtitles of `language` over the whole video.

    Per spoken shot: the moment in brackets, the `[visual]` description, then the sentence,
    which may run on into its rest. The English cues use the time slot of the Dutch sentence;
    `char_times` (the alignment of the Dutch audio) only times the Dutch cues.
    """
    result: list[Cue] = []
    offset = 0.0
    for shot in shots:
        sentence = shot.sentence
        if sentence is not None:
            if shot.moment:
                begin = offset + max(0.0, shot.visual_at - captions.MAX_SECONDS)
                text = _moment_text(shot.moment, language)
                result.append(Cue(begin, offset + shot.visual_at, text))
            visual = (sentence.visual_en or sentence.visual) if language == "en" else sentence.visual
            if visual:
                result.extend(
                    captions.split(
                        f"[{visual}]", offset + shot.visual_at, offset + shot.speech_at, None
                    )
                )
            text = sentence.en if language == "en" else sentence.nl
            times = (char_times or {}).get(sentence.name) if language == "nl" else None
            start = offset + shot.speech_at
            end = min(start + shot.spoken + timing.REST_SECONDS, offset + shot.seconds)
            result.extend(captions.split(text, start, end, times))
        offset += shot.seconds
    return [Cue(round(cue.start, 3), round(cue.end, 3), cue.text) for cue in result]
