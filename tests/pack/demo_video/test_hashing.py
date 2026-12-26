"""Tests for `hashing.py`: the hashes of the spec table *Wat verouderd is*."""

import json
import shutil

import hashing
import story
import voice

TEXT = """---
title: Titel
title_en: Title
summary: Samenvatting.
summary_en: Summary.
type: application
data: fictional
---

## a: Deel a

### a1
nl: Een zin.
en: A sentence.

## b: Deel b

### b1
nl: Nog een zin.
en: One more sentence.
"""


def part(parsed, key):
    return next(p for p in parsed.parts if p.key == key)


def test_audio_hash_is_the_cache_name_of_the_sentence():
    assert hashing.audio_hash("Een zin.", "nl", "v", "m") == voice.cache_key("Een zin.", "nl", "v", "m")
    assert hashing.audio_hash("Een zin.", "nl", "v", "m") != hashing.audio_hash("Een zin.", "nl", "v", "m2")


def test_engine_version_follows_the_engine_files(tmp_path, engine_dir):
    copy = tmp_path / "engine"
    shutil.copytree(engine_dir, copy, ignore=shutil.ignore_patterns("__pycache__"))
    before = hashing.engine_version(copy)
    assert before == hashing.engine_version(copy)
    (copy / "assets" / "eu-ai-label.svg").write_text("<svg/>")
    assert hashing.engine_version(copy) == before, "only the .py files count"
    path = copy / "timing.py"
    path.write_text(path.read_text() + "\n# changed\n")
    assert hashing.engine_version(copy) != before


def test_part_hash_follows_its_steps_record_py_durations_and_engine():
    parsed = story.parse(TEXT)
    base = hashing.part_hash(part(parsed, "a"), b"record", {"a1": 1.0, "b1": 2.0}, "e1")
    assert base == hashing.part_hash(part(parsed, "a"), b"record", {"a1": 1.0, "b1": 2.0}, "e1")
    assert base != hashing.part_hash(part(parsed, "a"), b"record2", {"a1": 1.0}, "e1")
    assert base != hashing.part_hash(part(parsed, "a"), b"record", {"a1": 1.5}, "e1")
    assert base != hashing.part_hash(part(parsed, "a"), b"record", {"a1": 1.0}, "e2")
    # a duration of another part does not touch this part
    assert base == hashing.part_hash(part(parsed, "a"), b"record", {"a1": 1.0, "b1": 9.0}, "e1")
    changed = story.parse(TEXT.replace("nl: Een zin.", "nl: Een andere zin."))
    assert base != hashing.part_hash(part(changed, "a"), b"record", {"a1": 1.0}, "e1")
    assert hashing.part_hash(part(parsed, "b"), b"record", {}, "e1") == hashing.part_hash(
        part(changed, "b"), b"record", {}, "e1"
    )


def test_output_hash_follows_every_input(tmp_path):
    audio = tmp_path / "a.mp3"
    audio.write_bytes(b"mp3")
    rec = tmp_path / "s.webm"
    rec.write_bytes(b"webm")
    args = (b"story", b"record", [audio], [rec], "voice", "e1")
    base = hashing.output_hash(*args)
    assert base == hashing.output_hash(*args)
    assert base != hashing.output_hash(b"story2", *args[1:])
    assert base != hashing.output_hash(b"story", b"record2", *args[2:])
    assert base != hashing.output_hash(*args[:4], "silent", "e1")
    assert base != hashing.output_hash(*args[:5], "e2")
    audio.write_bytes(b"other mp3")
    assert base != hashing.output_hash(*args)
    audio.write_bytes(b"mp3")
    rec.write_bytes(b"other webm")
    assert base != hashing.output_hash(*args)


def test_write_hashes_to_work(tmp_path):
    path = hashing.write(tmp_path, {"output": "x"})
    assert path == tmp_path / "work" / "hashes.json"
    assert json.loads(path.read_text()) == {"output": "x"}
