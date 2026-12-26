"""Tests for `story.py`: reading `story.md` and the `check` rules 1-7."""

import pytest
import story

HEAD = """---
title: Titel
title_en: Title
summary: Samenvatting.
summary_en: Summary.
type: application
data: fictional
---
"""

STEP = """
## deel: Het deel

### s1
nl: Dit is een zin.
en: This is a sentence.
"""


def rules(text, **kwargs):
    return [p.rule for p in story.check(story.parse(text), **kwargs)]


def platform(body):
    head = HEAD.replace("type: application", "type: platform")
    return (
        head.replace(
            "---\n",
            '---\noverview: db "Database" (Postgres) -> dash "Dashboard" (Superset)\n',
            1,
        )
        + body
    )


def test_valid_application_story_has_no_problems():
    assert rules(HEAD + STEP) == []


def test_parse_reads_fields():
    text = (
        HEAD
        + """
## deel: Het deel

### s1
nl: De fte is 0,6.
en: The FTE is 0.6.
kind: show
frame: fte-cell | fte is nu 0,6
frame: other
visual: Een tabel.
visual_en: A table.
"""
    )
    s = story.parse(text)
    assert (s.title, s.title_en, s.summary, s.summary_en) == (
        "Titel",
        "Title",
        "Samenvatting.",
        "Summary.",
    )
    assert (s.type, s.data, s.overview) == ("application", "fictional", None)
    (part,) = s.parts
    assert (part.key, part.title) == ("deel", "Het deel")
    (step,) = part.steps
    assert step.name == "s1"
    assert step.part == "deel"
    assert step.kind == "show"
    assert step.frames == [("fte-cell", "fte is nu 0,6"), ("other", "")]
    assert (step.visual, step.visual_en) == ("Een tabel.", "A table.")
    assert step.no_frame is None


def test_parse_overview_nodes():
    s = story.parse(platform("\n## db: D\n\n### s1\nnl: Een.\nen: One.\n"))
    assert [(n.key, n.label, n.tool) for n in s.overview] == [
        ("db", "Database", "Postgres"),
        ("dash", "Dashboard", "Superset"),
    ]


# Rule 1: a required field is missing or an unknown field occurs.
@pytest.mark.parametrize("field", ["title", "title_en", "summary", "summary_en", "type", "data"])
def test_rule1_missing_frontmatter_field(field):
    head = "\n".join(line for line in HEAD.splitlines() if not line.startswith(f"{field}:"))
    assert rules(head + "\n" + STEP) == [1]


def test_rule1_missing_step_field():
    assert rules(HEAD + "\n## deel: D\n\n### s1\nnl: Een zin.\n") == [1]


def test_rule1_unknown_frontmatter_key():
    assert rules(HEAD.replace("data: fictional", "data: fictional\nextra: x") + STEP) == [1]


def test_rule1_unknown_step_field():
    assert rules(HEAD + STEP + "colour: red\n") == [1]


def test_rule1_invalid_value_of_type_data_kind():
    assert rules(HEAD.replace("fictional", "fake") + STEP) == [1]
    assert rules(HEAD.replace("application", "game") + STEP) == [1]
    assert rules(HEAD + STEP + "kind: boom\n") == [1]


# Rule 2: overview missing for platform, present for application.
def test_rule2_platform_without_overview():
    assert rules(HEAD.replace("application", "platform") + STEP) == [2]


def test_rule2_application_with_overview():
    text = HEAD.replace("---\n", '---\noverview: a "A" (T)\n', 1)
    assert rules(text + STEP) == [2]


# Rule 3: a part of a platform is not a node of the overview.
def test_rule3_part_not_in_overview():
    body = "\n## zzz: Onbekend\n\n### s1\nnl: Een zin.\nen: A sentence.\n"
    assert rules(platform(body)) == [3]


def test_rule3_part_in_overview_is_fine():
    body = "\n## dash: Dashboard\n\n### s1\nnl: Een zin.\nen: A sentence.\n"
    assert rules(platform(body)) == []


# Rule 4: a `fault` step needs a `fault-notice` step directly before it.
FAULT = "\n### s2\nnl: Het gaat mis.\nen: It goes wrong.\nkind: fault\n"


def test_rule4_fault_without_notice():
    assert rules(HEAD + STEP + FAULT) == [4]


def test_rule4_fault_as_first_step():
    text = HEAD + "\n## deel: D\n" + FAULT
    assert rules(text) == [4]


def test_rule4_fault_after_notice_is_fine():
    notice = "\n### s1b\nnl: Let op.\nen: Careful.\nkind: fault-notice\n"
    assert rules(HEAD + STEP + notice + FAULT) == []


def test_rule4_notice_must_be_the_previous_step():
    notice = "\n### s1b\nnl: Let op.\nen: Careful.\nkind: fault-notice\n"
    between = "\n### s1c\nnl: Nog iets.\nen: Something.\n"
    assert rules(HEAD + STEP + notice + between + FAULT) == [4]


# Rule 5: a number in a sentence needs a frame or `no_frame`.
def test_rule5_number_without_frame():
    text = HEAD + "\n## deel: D\n\n### s1\nnl: De fte is 0,6.\nen: The FTE is 0.6.\n"
    assert rules(text) == [5]


def test_rule5_number_in_translation_only():
    text = HEAD + "\n## deel: D\n\n### s1\nnl: Er zijn twee.\nen: There are 2.\n"
    assert rules(text) == [5]


def test_rule5_frame_or_no_frame_satisfies():
    base = HEAD + "\n## deel: D\n\n### s1\nnl: De fte is 0,6.\nen: The FTE is 0.6.\n"
    assert rules(base + "frame: cel | 0,6\n") == []
    assert rules(base + "no_frame: telt de delen\n") == []


def test_number_with_comma_or_dot():
    assert story.number_values("is 0,6") == story.number_values("is 0.6") == ["0.6"]
    assert story.number_values("de 1.000 rijen") == ["1000"]
    assert story.number_values("de 1,000 rijen") == ["1000"]
    assert story.number_values("1.5 en 12,25") == ["1.5", "12.25"]
    assert story.number_values("0,600") == ["0.600"]
    assert story.number_values("stap 7 en 1.234.567") == ["7", "1234567"]
    assert story.number_values("geen getal") == []


# Rule 6: forbidden words; "fictief" is the word.
@pytest.mark.parametrize("word", ["nep", "Neppe", "verzonnen", "mock", "MOCKDATA"])
def test_fictief_allowed_and_nep_rejected(word):
    ok = HEAD + "\n## deel: D\n\n### s1\nnl: Dit is fictief.\nen: This is fictional.\n"
    assert rules(ok) == []
    bad = ok.replace("Dit is fictief.", f"Dit is {word} spul.")
    assert rules(bad) == [6]


def test_rule6_checks_frontmatter_and_visual():
    assert rules(HEAD.replace("Samenvatting.", "Een mock demo.") + STEP) == [6]
    assert rules(HEAD + STEP + "visual: Een nep tabel.\n") == [6]


def test_rule6_is_word_based():
    text = HEAD + "\n## deel: D\n\n### s1\nnl: Nepal en mocktail.\nen: Nepal.\n"
    assert rules(text) == []


# Rule 7: the injected fit check.
def test_rule7_fit_check_called_per_language_with_duration():
    seen = []

    def fit(text, seconds):
        seen.append((text, seconds))
        return "te lang" if text.startswith("This") else None

    problems = story.check(story.parse(HEAD + STEP), {"s1": 4.0}, fit_check=fit)
    assert [(p.rule, p.step) for p in problems] == [(7, "s1")]
    assert seen == [("Dit is een zin.", 4.0), ("This is a sentence.", 4.0)]


def test_rule7_uses_estimate_without_durations():
    seen = []
    story.check(story.parse(HEAD + STEP), fit_check=lambda text, seconds: seen.append(seconds))
    assert seen == [1.6, 1.6]  # 4 words / 2.5


def test_rule7_skipped_without_fit_check():
    assert rules(HEAD + STEP) == []


# Edge cases of reading.
def test_metadata_field_ignored():
    block = 'metadata:\n  lighthouse: "demo-video@dev"\n'
    closing = HEAD.replace("data: fictional\n", "data: fictional\n" + block)
    assert rules(closing + STEP) == []
    assert story.parse(closing + STEP).type == "application"


def test_metadata_block_does_not_swallow_next_field():
    text = HEAD.replace(
        "title: Titel\n", 'metadata:\n  lighthouse: "demo-video@dev"\ntitle: Titel\n'
    )
    assert story.parse(text + STEP).title == "Titel"


def test_crlf_story():
    text = (HEAD + STEP).replace("\n", "\r\n")
    s = story.parse(text)
    assert s.title == "Titel"
    assert s.parts[0].steps[0].nl == "Dit is een zin."
    assert story.check(s) == []


def test_story_without_steps_is_error_not_traceback():
    with pytest.raises(story.StoryError, match="no steps"):
        story.parse(HEAD)
    with pytest.raises(story.StoryError, match="no steps"):
        story.parse(HEAD + "\n## deel: D\n")


def test_story_error_names_the_step():
    with pytest.raises(story.StoryError) as error:
        story.parse(HEAD + STEP + "\n### s1\nnl: Dubbel.\nen: Twice.\n")
    assert error.value.step == "s1"


def test_story_without_frontmatter_is_error():
    with pytest.raises(story.StoryError):
        story.parse("## deel: D\n\n### s1\nnl: x\nen: y\n")
    with pytest.raises(story.StoryError):
        story.parse("---\ntitle: x\n")


def test_malformed_overview_is_error():
    with pytest.raises(story.StoryError, match="overview"):
        story.parse(HEAD.replace("---\n", "---\noverview: no arrows here\n", 1) + STEP)


# --- names that reach the filesystem -------------------------------------------------------

UNSAFE_NAMES = ["/tmp/dv-escape", "..", "../../../x", "a/b", "a\\b", ".hidden", "a\x00b", "a b"]


@pytest.mark.parametrize("name", UNSAFE_NAMES)
def test_unsafe_part_key_is_error(name):
    with pytest.raises(story.StoryError, match="part key") as error:
        story.parse(HEAD + f"\n## {name}: Het deel\n\n### s1\nnl: Een zin.\nen: A sentence.\n")
    assert repr(name) in error.value.message


@pytest.mark.parametrize("name", UNSAFE_NAMES)
def test_unsafe_step_name_is_error(name):
    with pytest.raises(story.StoryError, match="step name") as error:
        story.parse(HEAD + f"\n## deel: Het deel\n\n### {name}\nnl: Een zin.\nen: A sentence.\n")
    assert repr(name) in error.value.message


@pytest.mark.parametrize("name", [n for n in UNSAFE_NAMES if " " not in n])
def test_unsafe_overview_key_is_error(name):
    text = platform(STEP).replace("overview: db ", f"overview: {name} ", 1)
    with pytest.raises(story.StoryError, match="overview") as error:
        story.parse(text)
    assert repr(name) in error.value.message


@pytest.mark.parametrize("name", ["db", "plan-done", "s1b", "Part_2", "0"])
def test_slug_names_are_accepted(name):
    text = HEAD + f"\n## {name}: Het deel\n\n### {name}\nnl: Een zin.\nen: A sentence.\n"
    assert story.check(story.parse(text)) == []

