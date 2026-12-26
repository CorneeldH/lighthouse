"""Tests for `viewer.py`: the viewing page and the report.

Whether the page shows its subtitles in a browser, over a server and from disk, is rule 7 of
`verify`; `test_verify.py` checks that with Chromium. These tests read the written files.
"""

import json
import re

import captions
import story
import viewer

STORY = """---
title: Titel <met> & teken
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
"""

NL = [captions.Cue(3.0, 5.0, "Hier opent het scherm."), captions.Cue(5.0, 6.5, "Sluit </script> af")]
EN = [captions.Cue(3.0, 5.0, "Here the screen opens."), captions.Cue(5.0, 6.5, "Close it")]


def page(tmp_path, name="261225_demo"):
    path = viewer.write_index(story.parse(STORY), tmp_path, name, NL, EN)
    assert path == tmp_path / "index.html"
    return path.read_text(encoding="utf-8")


def embedded(text):
    found = re.search(r'<script type="application/json" id="cues">(.*?)</script>', text, re.DOTALL)
    assert found, "the page embeds its texts"
    return json.loads(found.group(1))


def test_dutch_track_is_the_default_and_english_is_the_second(tmp_path):
    text = page(tmp_path)
    tracks = re.findall(r"<track [^>]*>", text)
    assert len(tracks) == 2
    assert 'srclang="nl"' in tracks[0]
    assert tracks[0].endswith(" default>")
    assert 'srclang="en"' in tracks[1]
    assert "default" not in tracks[1]
    assert 'src="261225_demo.vtt"' in tracks[0]
    assert 'src="261225_demo.en.vtt"' in tracks[1]
    assert 'src="261225_demo.mp4"' in text


def test_title_and_summary_on_the_page_escaped(tmp_path):
    text = page(tmp_path)
    assert "<title>Titel &lt;met&gt; &amp; teken</title>" in text
    assert "Een korte samenvatting." in text
    assert "A short summary." in text
    assert 'lang="nl"' in text


def test_texts_are_embedded_for_a_page_opened_from_disk(tmp_path):
    text = page(tmp_path)
    data = embedded(text)
    assert data["nl"] == [[3.0, 5.0, "Hier opent het scherm."], [5.0, 6.5, "Sluit </script> af"]]
    assert data["en"][0] == [3.0, 5.0, "Here the screen opens."]
    assert "</script> af" not in text, "a cue cannot close the script element"
    assert 'location.protocol === "file:"' in text


def test_page_needs_no_external_files(tmp_path):
    text = page(tmp_path)
    sources = re.findall(r'(?:src|href)="([^"]*)"', text)
    assert sources
    assert all("//" not in source for source in sources)


def test_name_with_spaces_is_quoted_in_the_urls(tmp_path):
    text = page(tmp_path, "demo met spatie")
    assert 'src="demo%20met%20spatie.mp4"' in text


def test_report_names_duration_cues_voice_fallback_and_hashes(tmp_path):
    path = viewer.write_report(
        tmp_path,
        story=story.parse(STORY),
        duration=12.34,
        cues_nl=NL,
        cues_en=EN,
        voice="ElevenLabs, stem `v`, model `m`",
        fallbacks=["stille video met ondertitels (--silent)"],
        hashes={"output": "a" * 64, "engine_version": "b" * 64},
    )
    text = path.read_text(encoding="utf-8")
    assert path == tmp_path / "report.md"
    assert "12,3 s" in text
    assert "# Rapport: Titel <met> & teken" in text
    assert "| Samenvatting | Een korte samenvatting. |" in text
    assert "| Title | Title of the demo |" in text
    assert "| Summary | A short summary. |" in text
    assert "2 Nederlands, 2 Engels" in text
    assert "stem `v`" in text
    assert "stille video met ondertitels (--silent)" in text
    assert "a" * 64 in text
    assert "b" * 64 in text
    assert "Nog niet gekeurd" in text


def test_report_without_fallback_says_none(tmp_path):
    text = viewer.write_report(
        tmp_path, story=story.parse(STORY), duration=1.0, cues_nl=NL, cues_en=EN, voice="v", fallbacks=[], hashes={}
    ).read_text(encoding="utf-8")
    assert "| Terugval | geen |" in text


def test_checks_replace_the_section_and_keep_the_rest(tmp_path):
    viewer.write_report(
        tmp_path, story=story.parse(STORY), duration=1.0, cues_nl=NL, cues_en=EN, voice="v", fallbacks=[], hashes={}
    )
    viewer.write_checks(tmp_path, ["regel 8: verouderd"])
    viewer.write_checks(tmp_path, ["regel 3: label ontbreekt"])
    text = (tmp_path / "report.md").read_text(encoding="utf-8")
    assert "Nog niet gekeurd" not in text
    assert "regel 8" not in text
    assert "- regel 3: label ontbreekt" in text
    assert "| Duur |" in text
    assert text.count("## Controles") == 1


def test_checks_without_report_write_nothing(tmp_path):
    viewer.write_checks(tmp_path, ["regel 1: x"])
    assert not (tmp_path / "report.md").exists()


def test_report_escapes_a_pipe_in_a_table_value(tmp_path):
    piped = story.parse(STORY.replace("summary: Een korte samenvatting.", "summary: A | B"))
    text = viewer.write_report(
        tmp_path, story=piped, duration=1.0, cues_nl=NL, cues_en=EN, voice="v", fallbacks=[], hashes={}
    ).read_text(encoding="utf-8")
    assert "| Samenvatting | A \\| B |" in text
