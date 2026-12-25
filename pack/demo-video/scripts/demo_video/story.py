"""Read and check `story.md`, the one source of all text of a demo video.

The format is frontmatter (`key: value` lines), parts (`## key: Title`) and steps (`### name`
with `nl:`, `en:` and optional fields). Reading is lenient about content that `check` reports
(missing or unknown fields, invalid values) and strict about structure that cannot be read at
all (no frontmatter, no steps, a malformed overview): that raises `StoryError`.

No browser, network or ffmpeg is used here.
"""

import re
from collections.abc import Callable
from dataclasses import dataclass, field

import timing

FRONT_FIELDS = (
    "title",
    "title_en",
    "summary",
    "summary_en",
    "type",
    "data",
    "overview",
)
REQUIRED_FRONT = ("title", "title_en", "summary", "summary_en", "type", "data")
# `lighthouse init` writes this block (`metadata:` plus indented lines) into every Markdown
# file of a pack; it is not part of the story.
IGNORED_FRONT = "metadata"
STEP_FIELDS = ("nl", "en", "kind", "frame", "no_frame", "visual", "visual_en")
REQUIRED_STEP = ("nl", "en")
TYPES = ("platform", "application")
DATA = ("real", "fictional")
KINDS = ("show", "fault-notice", "fault", "recovery")
FORBIDDEN_WORDS = ("nep", "neppe", "verzonnen", "mock", "mockdata")

_FORBIDDEN = re.compile(r"\b(" + "|".join(FORBIDDEN_WORDS) + r")\b", re.IGNORECASE)
_NUMBER = re.compile(r"\d+(?:[.,]\d+)*")
_THOUSANDS = re.compile(r"[1-9]\d{0,2}(?:[.,]\d{3})+")
_KEY_LINE = re.compile(r"^([A-Za-z_][\w-]*):[ \t]*(.*)$")
_NODE = re.compile(r'^(\S+)\s+"([^"]*)"(?:\s+\(([^)]*)\))?$')
# Part keys, step names and overview keys become directory and file names under `work/`:
# a slug, so `story.md` can never name a path outside it.
NAME = re.compile(r"[A-Za-z0-9][A-Za-z0-9_-]*")
NAME_RULE = "letters, digits, `-` and `_`, starting with a letter or digit"


def _check_name(what: str, name: str) -> None:
    if not NAME.fullmatch(name):
        msg = f"{what} {name!r} is not allowed: use only {NAME_RULE}"
        raise StoryError(msg)


class StoryError(Exception):
    """The story cannot be read; `step` names the step it is about, if any."""

    def __init__(self, message: str, step: str | None = None) -> None:
        super().__init__(message)
        self.message = message
        self.step = step


@dataclass(frozen=True)
class Problem:
    """A finding of `check`: the rule (1-8), the step it is about and a message."""

    rule: int
    step: str | None
    message: str


@dataclass(frozen=True)
class Node:
    """A component of the overview of a platform demo."""

    key: str
    label: str
    tool: str | None


@dataclass
class Step:
    name: str
    part: str
    nl: str = ""
    en: str = ""
    kind: str = "show"
    frames: list[tuple[str, str]] = field(default_factory=list)
    no_frame: str | None = None
    visual: str | None = None
    visual_en: str | None = None


@dataclass
class Part:
    key: str
    title: str
    steps: list[Step] = field(default_factory=list)


@dataclass
class Story:
    title: str = ""
    title_en: str = ""
    summary: str = ""
    summary_en: str = ""
    type: str = ""
    data: str = ""
    overview: list[Node] | None = None
    parts: list[Part] = field(default_factory=list)
    # Rule 1 findings found while reading: unknown or missing fields and invalid values.
    read_problems: list[Problem] = field(default_factory=list)

    def steps(self) -> list[Step]:
        """All steps in story order."""
        return [step for part in self.parts for step in part.steps]


def number_values(text: str) -> list[str]:
    """Numbers in `text`, normalised so a comma and a dot count the same.

    `0,6` and `0.6` are both `0.6`; a thousands group as in `1.000` or `1,000` is `1000`.
    """
    values = []
    for token in _NUMBER.findall(text):
        if _THOUSANDS.fullmatch(token):
            values.append(re.sub(r"[.,]", "", token))
        else:
            values.append(token.replace(",", "."))
    return values


def _unquote(value: str) -> str:
    value = value.strip()
    if len(value) >= 2 and value[0] == value[-1] and value[0] in "\"'":  # noqa: PLR2004
        return value[1:-1]
    return value


def _split_frontmatter(lines: list[str]) -> tuple[list[str], list[str]]:
    if not lines or lines[0].strip() != "---":
        msg = "story.md must start with frontmatter between two `---` lines"
        raise StoryError(msg)
    for index in range(1, len(lines)):
        if lines[index].strip() == "---":
            return lines[1:index], lines[index + 1 :]
    msg = "the frontmatter of story.md is not closed with `---`"
    raise StoryError(msg)


def _read_frontmatter(lines: list[str]) -> tuple[dict[str, str], list[str]]:
    values: dict[str, str] = {}
    unknown: list[str] = []
    skipping = False
    for line in lines:
        if not line.strip():
            continue
        if line[0] in " \t":
            if skipping:
                continue
            msg = f"unexpected indented line in the frontmatter: {line.strip()!r}"
            raise StoryError(msg)
        match = _KEY_LINE.match(line)
        if not match:
            msg = f"frontmatter line is not `key: value`: {line.strip()!r}"
            raise StoryError(msg)
        key, value = match.group(1), _unquote(match.group(2))
        skipping = key == IGNORED_FRONT
        if skipping:
            continue
        if key in values:
            msg = f"frontmatter field {key!r} occurs twice"
            raise StoryError(msg)
        values[key] = value
        if key not in FRONT_FIELDS:
            unknown.append(key)
    return values, unknown


def _parse_overview(value: str) -> list[Node]:
    nodes = []
    for chunk in value.split("->"):
        match = _NODE.match(chunk.strip())
        if not match:
            msg = f'overview: cannot read {chunk.strip()!r}, expected `key "Label" (Tool)`'
            raise StoryError(msg)
        _check_name("overview: component key", match.group(1))
        nodes.append(Node(match.group(1), match.group(2), match.group(3)))
    keys = [node.key for node in nodes]
    if len(set(keys)) != len(keys):
        msg = "overview: a component key occurs twice"
        raise StoryError(msg)
    return nodes


def _read_step_field(step: Step, key: str, value: str) -> None:
    if key == "frame":
        name, _, label = value.partition("|")
        step.frames.append((name.strip(), label.strip()))
    elif key == "no_frame":
        step.no_frame = value
    elif key == "visual":
        step.visual = value
    elif key == "visual_en":
        step.visual_en = value
    else:  # the plain text fields and kind
        setattr(step, key, value)


def parse(text: str) -> Story:  # noqa: C901, PLR0912
    """Read `story.md`. Accepts `\\r\\n`; raises `StoryError` when it cannot be read."""
    front_lines, body = _split_frontmatter(text.lstrip("﻿").splitlines())
    values, unknown = _read_frontmatter(front_lines)
    story = Story(
        **{key: values.get(key, "") for key in REQUIRED_FRONT},
    )
    if "overview" in values:
        story.overview = _parse_overview(values["overview"])
    for key in unknown:
        story.read_problems.append(Problem(1, None, f"unknown frontmatter field {key!r}"))
    for key in REQUIRED_FRONT:
        if not values.get(key):
            story.read_problems.append(Problem(1, None, f"frontmatter field {key!r} is missing"))
    for key, allowed in (("type", TYPES), ("data", DATA)):
        if values.get(key) and values[key] not in allowed:
            message = f"{key} is {values[key]!r}, expected one of {', '.join(allowed)}"
            story.read_problems.append(Problem(1, None, message))

    part: Part | None = None
    step: Step | None = None
    names: set[str] = set()
    for line in body:
        if not line.strip():
            continue
        if line.startswith("### "):
            if part is None:
                msg = "a step (`###`) comes before any part (`##`)"
                raise StoryError(msg)
            name = line[4:].strip()
            if not name or name in names:
                msg = f"step name {name!r} is empty or occurs twice"
                raise StoryError(msg, name or None)
            _check_name("step name", name)
            names.add(name)
            step = Step(name, part.key)
            part.steps.append(step)
        elif line.startswith("## "):
            key, _, title = line[3:].partition(":")
            _check_name("part key", key.strip())
            part = Part(key.strip(), title.strip() or key.strip())
            story.parts.append(part)
            step = None
        else:
            match = _KEY_LINE.match(line)
            if step is None or not match:
                msg = f"line outside a step or not `key: value`: {line.strip()!r}"
                raise StoryError(msg, step.name if step else None)
            key, value = match.group(1), match.group(2).strip()
            if key not in STEP_FIELDS:
                message = f"unknown step field {key!r}"
                story.read_problems.append(Problem(1, step.name, message))
                continue
            _read_step_field(step, key, value)

    if not story.steps():
        msg = "story.md has no steps (`### name` under a `## key: Title` part)"
        raise StoryError(msg)
    for part in story.parts:
        if not part.steps:
            msg = f"part {part.key!r} has no steps"
            raise StoryError(msg)
    for item in story.steps():
        for key in REQUIRED_STEP:
            if not getattr(item, key):
                message = f"step field {key!r} is missing"
                story.read_problems.append(Problem(1, item.name, message))
        if item.kind not in KINDS:
            message = f"kind is {item.kind!r}, expected one of {', '.join(KINDS)}"
            story.read_problems.append(Problem(1, item.name, message))
    return story


def _texts(story: Story) -> list[tuple[str | None, str]]:
    texts: list[tuple[str | None, str]] = [
        (None, story.title),
        (None, story.title_en),
        (None, story.summary),
        (None, story.summary_en),
    ]
    for step in story.steps():
        for text in (step.nl, step.en, step.visual, step.visual_en):
            if text:
                texts.append((step.name, text))
    return texts


def check(
    story: Story,
    durations: dict[str, float] | None = None,
    fit_check: Callable[[str, float], str | None] | None = None,
) -> list[Problem]:
    """Rules 1-7 of `check`. Rule 8 needs `record.py` and is not checked here.

    `durations` maps a step name to the spoken seconds (the audio); a step without an entry
    uses the estimate. `fit_check(text, seconds)` returns why a text does not fit the subtitle
    limits, or `None`; without it rule 7 is not checked.
    """
    problems = list(story.read_problems)
    steps = story.steps()

    if story.type == "platform" and story.overview is None:
        problems.append(Problem(2, None, "a platform story needs an overview"))
    if story.type == "application" and story.overview is not None:
        problems.append(Problem(2, None, "an application story must not have an overview"))
    if story.type == "platform" and story.overview is not None:
        keys = {node.key for node in story.overview}
        problems.extend(
            Problem(3, None, f"part {part.key!r} is not a component of the overview")
            for part in story.parts
            if part.key not in keys
        )

    previous: Step | None = None
    for step in steps:
        if step.kind == "fault" and (previous is None or previous.kind != "fault-notice"):
            message = "a fault step needs a fault-notice step directly before it"
            problems.append(Problem(4, step.name, message))
        previous = step
        if (
            not step.frames
            and step.no_frame is None
            and (number_values(step.nl) or number_values(step.en))
        ):
            message = "the sentence has a number but the step has no `frame` or `no_frame`"
            problems.append(Problem(5, step.name, message))

    for name, text in _texts(story):
        match = _FORBIDDEN.search(text)
        if match:
            message = f"the text uses {match.group(0)!r}; the word is 'fictief'"
            problems.append(Problem(6, name, message))

    if fit_check is not None:
        for step in steps:
            seconds = (durations or {}).get(step.name) or timing.estimate_seconds(step.nl)
            for text in (step.nl, step.en):
                reason = fit_check(text, seconds)
                if reason:
                    problems.append(Problem(7, step.name, reason))
    return problems
