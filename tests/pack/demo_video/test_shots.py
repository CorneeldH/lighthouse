"""Tests for `shots.py`: the order, length, sentence and subtitles of every shot.

No ffmpeg or browser: the plan is plain data.
"""

import math

import captions
import pytest
import shots
import story

APPLICATION = """---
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
visual: Een groene knop licht op
visual_en: A green button lights up
"""

PLATFORM = """---
title: Titel
title_en: Title
summary: Samenvatting.
summary_en: Summary.
type: platform
data: fictional
overview: a "Formulier" (n8n) -> b "Database" (Postgres)
---

## a: Het formulier

### a1
nl: Het formulier wordt ingevuld.
en: The form is filled in.

## b: De database

### b0
nl: Hier gaat iets mis.
en: Something goes wrong here.
kind: fault-notice

### b1
nl: De rij staat niet in de database.
en: The row is not in the database.
kind: fault
"""


def step_entry(sentence_at, seconds, files=None):
    files = files or [("rec/x.webm", sentence_at + seconds)]
    return {
        "video": files[0][0],
        "segments": [{"video": f, "recorded": r} for f, r in files],
        "start": sentence_at,
        "sentence_at": sentence_at,
        "seconds": seconds,
    }


def timeline(parts, cut=False, moments=None, total=12.0):
    return {
        "total_seconds": total,
        "cut": cut,
        "parts": {
            key: {"elapsed": 5.0, "cuts": [[1.0, 2.0]] if cut else [], "steps": steps}
            for key, steps in parts.items()
        },
        "moments": moments or {},
    }


def app_timeline(**kwargs):
    return timeline({"deel": {"s1": step_entry(0.5, 2.2), "s2": step_entry(0.4, 5.0)}}, **kwargs)


def platform_timeline(**kwargs):
    return timeline({"a": {"a1": step_entry(0.5, 3.0)}, "b": {"b1": step_entry(0.5, 3.5)}}, **kwargs)


def frames(seconds):
    return math.ceil(seconds * shots.FPS - 1e-6)


def test_application_video_is_title_then_steps():
    plan = shots.plan(story.parse(APPLICATION), app_timeline(), None)
    assert [shot.name for shot in plan] == [shots.TITLE, "s1", "s2"]
    assert plan[0].frames == frames(shots.TITLE_SECONDS)
    assert plan[0].sentence is None


def test_platform_video_has_overview_then_one_per_part_and_fault_notice_image():
    parsed = story.parse(PLATFORM)
    plan = shots.plan(parsed, platform_timeline(), None)
    assert [shot.name for shot in plan] == [
        shots.TITLE, shots.OVERVIEW, shots.part_overview("a"), "a1", shots.part_overview("b"), "b0", "b1"
    ]
    assert 'aria-current="step"' in plan[2].html
    assert "Hier gaat iets mis." in plan[5].html
    assert plan[5].segments == ()
    assert plan[3].segments == ("rec/x.webm",)


def test_final_image_and_total_only_after_a_cut():
    parsed = story.parse(PLATFORM)
    plain = shots.plan(parsed, platform_timeline(), None)
    assert shots.FINAL not in [shot.name for shot in plain]
    assert "Totale duur" not in plain[1].html
    moments = {"b1": {"seconds": 420.0, "nl": "na 7 minuten", "en": "after 7 minutes"}}
    cut = shots.plan(parsed, platform_timeline(cut=True, moments=moments, total=420.0), None)
    assert cut[-1].name == shots.FINAL
    assert "7 minuten" in cut[-1].html
    assert "7 minuten" in cut[-1].sentence.nl
    assert "7 minutes" in cut[-1].sentence.en
    assert "Totale duur" in cut[1].html


def test_sentences_include_engine_sentences_in_video_order():
    parsed = story.parse(PLATFORM)
    names = [s.name for s in shots.sentences(parsed, platform_timeline(cut=True, total=420.0))]
    assert names == [
        shots.OVERVIEW, shots.part_overview("a"), "a1", shots.part_overview("b"), "b0", "b1", shots.FINAL
    ]
    assert shots.FINAL not in [s.name for s in shots.sentences(parsed, platform_timeline())]
    assert [s.name for s in shots.sentences(story.parse(APPLICATION), {})] == ["s1", "s2"]


def test_recorded_step_keeps_sentence_at_plus_seconds():
    plan = shots.plan(story.parse(APPLICATION), app_timeline(), None)
    assert plan[1].frames == frames(0.5 + 2.2)
    assert plan[1].lead == 0
    assert plan[1].speech_at == pytest.approx(0.5)
    assert plan[2].frames == frames(0.4 + 5.0)


def test_silent_image_lasts_estimate_plus_rest():
    parsed = story.parse(PLATFORM)
    plan = shots.plan(parsed, platform_timeline(), None)
    sentence = plan[1].sentence
    expected = shots.timing.estimate_seconds(sentence.nl) + shots.timing.REST_SECONDS
    assert plan[1].frames == frames(expected)


def test_voiced_image_lasts_audio_plus_rest():
    parsed = story.parse(PLATFORM)
    spoken = {s.name: 1.5 for s in shots.sentences(parsed, platform_timeline())}
    plan = shots.plan(parsed, platform_timeline(), spoken)
    assert plan[1].frames == frames(1.5 + shots.timing.REST_SECONDS)
    assert plan[1].spoken == 1.5


def test_sentence_cue_starts_at_sentence_at_and_en_uses_the_nl_slot():
    plan = shots.plan(story.parse(APPLICATION), app_timeline(), None)
    title = plan[0].frames / shots.FPS
    nl = shots.cues(plan, "nl")
    en = shots.cues(plan, "en")
    assert nl[0].start == pytest.approx(title + 0.5, abs=0.001)
    assert en[0].start == nl[0].start
    assert en[-1].end == nl[-1].end
    assert nl[0].text == "Hier opent het scherm."
    assert en[0].text == "Here the screen opens."


def test_visual_cue_comes_before_the_sentence_in_brackets():
    plan = shots.plan(story.parse(APPLICATION), app_timeline(), None)
    nl = shots.cues(plan, "nl")
    en = shots.cues(plan, "en")
    s2_start = (plan[0].frames + plan[1].frames) / shots.FPS + 0.4
    visual = next(cue for cue in nl if cue.text.startswith("["))
    assert visual.text == "[Een groene knop licht op]"
    assert visual.start == pytest.approx(s2_start, abs=0.001)
    sentence = next(cue for cue in nl if cue.text.startswith("Daarna"))
    assert sentence.start == pytest.approx(visual.end, abs=0.001)
    assert plan[2].speech_at == pytest.approx(0.4 + shots.timing.estimate_seconds("Een groene knop licht op"))
    assert any(cue.text == "[A green button lights up]" for cue in en)


def test_cues_keep_the_limits_and_end_inside_the_video():
    plan = shots.plan(story.parse(PLATFORM), platform_timeline(cut=True, total=420.0), None)
    total = sum(shot.frames for shot in plan) / shots.FPS
    for language in ("nl", "en"):
        cues = shots.cues(plan, language)
        assert captions.violations(cues) == []
        assert cues[-1].end <= total + 1e-9


def test_moment_cue_holds_the_first_image_when_the_action_is_short():
    moments = {"s1": {"seconds": 420.0, "nl": "na 7 minuten", "en": "after 7 minutes"}}
    tl = timeline({"deel": {"s1": step_entry(0.2, 2.2), "s2": step_entry(0.4, 5.0)}}, cut=True, moments=moments)
    plan = shots.plan(story.parse(APPLICATION), tl, None)
    shot = plan[1]
    assert shot.moment == moments["s1"]
    # One second, plus the millisecond that survives rounding in the subtitle files.
    assert shot.lead == pytest.approx(0.801)
    assert shot.frames == frames(0.801 + 0.2 + 2.2)
    nl = shots.cues(plan, "nl")
    title = plan[0].frames / shots.FPS
    moment = next(cue for cue in nl if cue.text == "(na 7 minuten)")
    assert moment.start == pytest.approx(title, abs=0.001)
    assert moment.end == pytest.approx(title + 1.001, abs=0.0005)
    assert any(cue.text == "(after 7 minutes)" for cue in shots.cues(plan, "en"))
    assert shots.cues(plan, "nl")[1].start == pytest.approx(title + 1.001, abs=0.0005)


def test_no_moment_no_lead():
    tl = timeline({"deel": {"s1": step_entry(0.2, 2.2), "s2": step_entry(0.4, 5.0)}})
    plan = shots.plan(story.parse(APPLICATION), tl, None)
    assert plan[1].lead == 0
    assert plan[1].moment is None


def test_voiced_sentence_longer_than_its_recording_names_the_part():
    parsed = story.parse(APPLICATION)
    spoken = {"s1": 3.0, "s2": 1.0}
    with pytest.raises(shots.ShotError) as error:
        shots.plan(parsed, app_timeline(), spoken)
    text = " ".join(error.value.messages)
    assert "stap s1" in text
    assert "record --part deel" in text
    assert "s2" not in text


def test_voiced_sentence_that_fits_its_recording_passes():
    plan = shots.plan(story.parse(APPLICATION), app_timeline(), {"s1": 1.7, "s2": 1.0})
    assert plan[1].spoken == 1.7


def test_missing_part_or_step_names_record():
    parsed = story.parse(APPLICATION)
    with pytest.raises(shots.ShotError) as error:
        shots.plan(parsed, timeline({}), None)
    assert error.value.messages == ["deel deel is niet opgenomen: draai record --part deel"]
    with pytest.raises(shots.ShotError) as error:
        shots.plan(parsed, timeline({"deel": {"s1": step_entry(0.5, 2.2)}}), None)
    assert error.value.messages == ["stap s2 is niet opgenomen: draai record --part deel"]


def test_audio_placements_follow_the_shots():
    parsed = story.parse(APPLICATION)
    plan = shots.plan(parsed, app_timeline(), {"s1": 1.2, "s2": 1.0})
    placed = shots.placements(plan)
    title = plan[0].frames / shots.FPS
    assert [name for name, _start, _slot in placed] == ["s1", "s2"]
    assert placed[0][1] == pytest.approx(title + 0.5)
    assert placed[0][1] + placed[0][2] == pytest.approx(title + plan[1].frames / shots.FPS)


def test_alignment_drives_the_nl_cue_times():
    text = "Hier opent het scherm met alle gegevens van de medewerker. En daarna komt er nog een stuk bij."
    parsed = story.parse(APPLICATION.replace("nl: Hier opent het scherm.", f"nl: {text}"))
    times = [(c, i * 0.05, i * 0.05 + 0.05) for i, c in enumerate(text)]
    tl = timeline({"deel": {"s1": step_entry(0.5, 6.0), "s2": step_entry(0.4, 5.0)}})
    plan = shots.plan(parsed, tl, {"s1": len(text) * 0.05, "s2": 1.0})
    cues = shots.cues(plan, "nl", {"s1": times})
    title = plan[0].frames / shots.FPS
    second = next(cue for cue in cues if cue.text.startswith("En daarna"))
    assert second.start == pytest.approx(title + 0.5 + text.index("En daarna") * 0.05, abs=0.001)


@pytest.mark.parametrize(
    ("moment_en", "seconds"),
    [("after 10 minutes", 420.0), ("after 45 seconds", 45.0), ("after 120 minutes", 7200.0)],
)
def test_moment_cue_keeps_17_characters_per_second_in_both_languages(moment_en, seconds):
    nl = moment_en.replace("after", "na").replace("minutes", "minuten").replace("seconds", "seconden")
    moments = {"s1": {"seconds": seconds, "nl": nl, "en": moment_en}}
    tl = timeline({"deel": {"s1": step_entry(0.2, 2.2), "s2": step_entry(0.4, 5.0)}}, cut=True, moments=moments)
    plan = shots.plan(story.parse(APPLICATION), tl, None)
    for language in ("nl", "en"):
        cues = shots.cues(plan, language)
        assert captions.violations(cues) == [], language
    longest = max(len(f"({nl})"), len(f"({moment_en})"))
    needed = longest / captions.MAX_CHARS_PER_SECOND
    assert plan[1].visual_at == pytest.approx((math.ceil(needed * 1000) + 1) / 1000)


STEPS_NAMED_LIKE_THE_ENGINE = PLATFORM.replace("### a1", "### overview").replace("### b1", "### final")


def test_steps_named_like_engine_sentences_do_not_collide():
    parsed = story.parse(STEPS_NAMED_LIKE_THE_ENGINE)
    tl = timeline(
        {"a": {"overview": step_entry(0.5, 3.0)}, "b": {"final": step_entry(0.5, 3.5)}},
        cut=True,
        total=420.0,
    )
    said = shots.sentences(parsed, tl)
    names = [s.name for s in said]
    assert len(names) == len(set(names)) == 7
    by_name = {s.name: s for s in said}
    assert by_name["overview"].nl == "Het formulier wordt ingevuld."
    assert by_name["final"].nl == "De rij staat niet in de database."
    assert by_name[shots.OVERVIEW].nl.startswith("In deze video zie je")
    assert "7 minuten" in by_name[shots.FINAL].nl
    plan = shots.plan(parsed, tl, None)
    recorded = [shot for shot in plan if shot.segments]
    assert [shot.sentence.nl for shot in recorded] == [
        "Het formulier wordt ingevuld.",
        "De rij staat niet in de database.",
    ]
    assert plan[-1].sentence.name == shots.FINAL


def test_engine_names_cannot_be_step_names():
    for name in (shots.TITLE, shots.OVERVIEW, shots.part_overview("a"), shots.FINAL):
        text = APPLICATION.replace("### s1", f"### {name}")
        # an engine name starts with a space: a heading strips it, or the slug rule refuses it
        try:
            steps = story.parse(text).steps()
        except story.StoryError:
            continue
        assert name not in [step.name for step in steps]


def test_silent_build_accepts_a_slot_recorded_for_shorter_real_audio():
    # `record` planned s2 from real audio (1.6 s + rest), shorter than the estimate (2.0 s)
    tl = timeline({"deel": {"s1": step_entry(0.5, 2.2), "s2": step_entry(0.4, 2.1)}})
    plan = shots.plan(story.parse(APPLICATION.replace("visual: Een groene knop licht op\nvisual_en: A green button lights up\n", "")), tl, None)
    shot = plan[2]
    assert shot.frames == frames(0.4 + 2.1)
    assert shot.spoken == pytest.approx(1.6)
    for language in ("nl", "en"):
        cues = shots.cues(plan, language)
        assert captions.violations(cues) == []
        assert cues[-1].end <= sum(s.frames for s in plan) / shots.FPS + 1e-9


def test_silent_build_still_stops_when_the_cue_cannot_fit_the_slot():
    tl = timeline({"deel": {"s1": step_entry(0.5, 0.9), "s2": step_entry(0.4, 5.0)}})
    with pytest.raises(shots.ShotError) as error:
        shots.plan(story.parse(APPLICATION), tl, None)
    assert "stap s1" in error.value.messages[0]
    assert "record --part deel" in error.value.messages[0]


@pytest.mark.parametrize("frames", range(30))
def test_moment_cue_keeps_17_characters_per_second_after_rounding_to_milliseconds(frames):
    # "(after 21 seconds)" needs 18/17 s; the shot before it ends on any frame of a second,
    # and the subtitle files keep milliseconds: the rounded cue must still be slow enough.
    moments = {"s2": {"seconds": 21.0, "nl": "na 21 seconden", "en": "after 21 seconds"}}
    first = step_entry(0.2, 2.0 + frames / shots.FPS)
    tl = timeline({"deel": {"s1": first, "s2": step_entry(0.2, 5.0)}}, cut=True, moments=moments)
    plan = shots.plan(story.parse(APPLICATION), tl, None)
    for language in ("nl", "en"):
        assert captions.violations(shots.cues(plan, language)) == [], language
