"""Tests for `voice.py`: ElevenLabs synthesis with cache and fallback. Never the real API."""

import base64
import json
import os
import stat

import httpx
import pytest
import story
import voice

KEY = "sk-test-123"
MP3 = b"fake-mp3-bytes"
ALIGNMENT = {
    "characters": ["H", "i"],
    "character_start_times_seconds": [0.0, 0.5],
    "character_end_times_seconds": [0.5, 1.0],
}


def make_story(*sentences):
    steps = [
        story.Step(f"s{i}", "deel", nl=text, en=f"English {i}")
        for i, text in enumerate(sentences, 1)
    ]
    return story.Story(parts=[story.Part("deel", "Deel", steps)])


def ok(alignment=ALIGNMENT, **extra):
    body = {"audio_base64": base64.b64encode(MP3).decode()}
    if alignment is not ...:
        body["alignment"] = alignment
    return httpx.Response(200, json={**body, **extra})


class Api:
    """A MockTransport that records the requests and answers with `respond(request)`."""

    def __init__(self, respond=None):
        self.requests = []
        self.respond = respond or (lambda request: ok())
        self.client = httpx.Client(
            transport=httpx.MockTransport(self.handle), base_url="https://api.test"
        )

    def handle(self, request):
        self.requests.append(request)
        return self.respond(request)


def run(api, tmp_path, *sentences, key=KEY, **kwargs):
    options = {
        "estimate": False,
        "key": key,
        "voice_id": "voice-1",
        "model_id": "eleven_v4",
        "sleep": lambda seconds: None,
    }
    options.update(kwargs)
    return voice.run(
        make_story(*sentences or ("Eerste zin.",)), tmp_path, api.client, **options
    )


def body(request):
    return json.loads(request.content)


# --- synthesize ---


@pytest.mark.parametrize(
    ("model", "path"),
    [
        ("eleven_v4", "/v1/text-to-dialogue/with-timestamps"),
        ("eleven_v3", "/v1/text-to-dialogue/with-timestamps"),
        ("eleven_multilingual_v2", "/v1/text-to-speech/voice-1/with-timestamps"),
    ],
)
def test_endpoint_per_model(model, path):
    api = Api()
    audio = voice.synthesize(api.client, "Hallo.", "voice-1", model, KEY)
    (request,) = api.requests
    assert request.url.path == path
    assert request.url.params["output_format"] == "mp3_44100_128"
    assert request.headers["xi-api-key"] == KEY
    assert audio.mp3 == MP3
    assert audio.alignment == [("H", 0.0, 0.5), ("i", 0.5, 1.0)]


def test_dialogue_request_has_one_line_and_one_voice():
    api = Api()
    voice.synthesize(api.client, "Hallo.", "voice-1", "eleven_v4", KEY)
    sent = body(api.requests[0])
    assert sent["inputs"] == [{"text": "Hallo.", "voice_id": "voice-1"}]
    assert sent["model_id"] == "eleven_v4"
    assert sent["language_code"] == "nl"


def test_no_language_code_for_multilingual_v2():
    api = Api()
    voice.synthesize(api.client, "Hallo.", "voice-1", "eleven_multilingual_v2", KEY)
    sent = body(api.requests[0])
    assert "language_code" not in sent
    assert sent["text"] == "Hallo."
    assert sent["model_id"] == "eleven_multilingual_v2"


def test_unknown_model_refused():
    api = Api()
    with pytest.raises(voice.VoiceError) as caught:
        voice.synthesize(api.client, "Hallo.", "voice-1", "eleven_turbo_v2", KEY)
    assert caught.value.kind == "model"
    assert api.requests == []


# --- cache ---


def test_cache_key_depends_on_text_lang_voice_model():
    base = voice.cache_key("a", "nl", "v", "m")
    assert len(base) == 64
    assert base == voice.cache_key("a", "nl", "v", "m")
    for other in (
        ("b", "nl", "v", "m"),
        ("a", "en", "v", "m"),
        ("a", "nl", "w", "m"),
        ("a", "nl", "v", "n"),
    ):
        assert voice.cache_key(*other) != base


def test_cache_hit_makes_no_request(tmp_path):
    api = Api()
    assert run(api, tmp_path) == 0
    assert len(api.requests) == 1
    assert run(api, tmp_path) == 0
    assert len(api.requests) == 1
    key = voice.cache_key("Eerste zin.", "nl", "voice-1", "eleven_v4")
    assert (tmp_path / "work" / "audio" / f"{key}.mp3").read_bytes() == MP3
    assert (tmp_path / "work" / "audio" / f"{key}.json").is_file()


def test_changed_sentence_costs_one_request(tmp_path):
    api = Api()
    run(api, tmp_path, "Een.", "Twee.", "Drie.")
    assert len(api.requests) == 3
    run(api, tmp_path, "Een.", "Twee anders.", "Drie.")
    assert len(api.requests) == 4


def test_changed_voice_remakes_all(tmp_path):
    api = Api()
    run(api, tmp_path, "Een.", "Twee.")
    run(api, tmp_path, "Een.", "Twee.", voice_id="voice-2")
    assert len(api.requests) == 4
    # The audio of the old voice is gone, not left behind.
    assert len(list((tmp_path / "work" / "audio").glob("*.mp3"))) == 2


def test_changed_model_remakes_all(tmp_path):
    api = Api()
    run(api, tmp_path, "Een.")
    run(api, tmp_path, "Een.", model_id="eleven_v3")
    assert len(api.requests) == 2
    assert len(list((tmp_path / "work" / "audio").glob("*.mp3"))) == 1


# --- no key, silent state ---


def test_no_key_writes_silent_state_exit_0(tmp_path, capsys):
    api = Api()
    assert run(api, tmp_path, key=None) == 0
    assert api.requests == []
    state = json.loads((tmp_path / "work" / "state.json").read_text())
    assert state["voice"] == "silent-no-key"
    assert "sleutel" in capsys.readouterr().out


def test_key_success_clears_silent_state(tmp_path):
    state_path = tmp_path / "work" / "state.json"
    state_path.parent.mkdir(parents=True)
    state_path.write_text(json.dumps({"voice": "silent-no-key", "other": 1}))
    assert run(Api(), tmp_path) == 0
    assert json.loads(state_path.read_text()) == {"other": 1}


def test_key_failure_keeps_silent_state(tmp_path):
    state_path = tmp_path / "work" / "state.json"
    state_path.parent.mkdir(parents=True)
    state_path.write_text(json.dumps({"voice": "silent-no-key"}))
    assert run(Api(lambda r: httpx.Response(401)), tmp_path) == 3
    assert json.loads(state_path.read_text())["voice"] == "silent-no-key"


# --- answers ---


@pytest.mark.parametrize(
    ("status", "word"),
    [(401, "geweigerd"), (402, "credits"), (403, "endpoint"), (404, "demo_video.voice,")],
)
def test_error_status_stops_without_retry(tmp_path, capsys, status, word):
    api = Api(lambda r: httpx.Response(status, json={"detail": {"status": "x"}}))
    assert run(api, tmp_path, "Een.", "Twee.") == 3
    assert len(api.requests) == 1
    out = capsys.readouterr()
    assert word in out.out + out.err
    assert KEY not in out.out + out.err


def test_5xx_retries_three_times_then_stops(tmp_path, capsys):
    waits = []
    api = Api(lambda r: httpx.Response(503))
    assert run(api, tmp_path, sleep=waits.append) == 3
    assert len(api.requests) == 4
    assert len(waits) == 3
    assert waits == sorted(waits)
    assert len(set(waits)) == 3
    assert "--silent" in capsys.readouterr().out


def test_429_then_success(tmp_path):
    answers = iter([httpx.Response(429), ok()])
    api = Api(lambda r: next(answers))
    assert run(api, tmp_path) == 0
    assert len(api.requests) == 2


def test_5xx_second_attempt_succeeds(tmp_path):
    answers = iter([httpx.Response(500), ok()])
    api = Api(lambda r: next(answers))
    waits = []
    assert run(api, tmp_path, sleep=waits.append) == 0
    assert len(api.requests) == 2
    assert len(waits) == 1


def test_cache_stays_after_stop(tmp_path):
    answers = iter([ok(), httpx.Response(402)])
    api = Api(lambda r: next(answers))
    assert run(api, tmp_path, "Een.", "Twee.") == 3
    assert len(list((tmp_path / "work" / "audio").glob("*.mp3"))) == 1


# --- alignment ---


@pytest.mark.parametrize("alignment", [..., None, {}, {"characters": []}])
def test_missing_or_empty_alignment_continues(tmp_path, alignment):
    api = Api(lambda r: ok(alignment))
    assert run(api, tmp_path, probe_duration=lambda path: 2.0) == 0
    key = voice.cache_key("Eerste zin.", "nl", "voice-1", "eleven_v4")
    saved = json.loads((tmp_path / "work" / "audio" / f"{key}.json").read_text())
    assert saved["alignment"] is None
    assert saved["duration"] is None


def test_missing_alignment_without_probe_uses_estimate(tmp_path):
    api = Api(lambda r: ok(...))
    assert run(api, tmp_path) == 0


def test_alignment_ragged_lists_are_ignored():
    bad = {
        "characters": ["a", "b"],
        "character_start_times_seconds": [0.0],
        "character_end_times_seconds": [],
    }
    audio = voice.synthesize(Api(lambda r: ok(bad)).client, "x", "v", "eleven_v4", KEY)
    assert audio.alignment is None


def test_alignment_survives_cache_roundtrip(tmp_path):
    api = Api()
    run(api, tmp_path)
    loaded = voice.load_cached(
        tmp_path / "work" / "audio", "Eerste zin.", "nl", "voice-1", "eleven_v4"
    )
    assert loaded.alignment == [("H", 0.0, 0.5), ("i", 0.5, 1.0)]
    assert (
        voice.load_cached(
            tmp_path / "work" / "audio", "andere", "nl", "voice-1", "eleven_v4"
        )
        is None
    )


# --- the key never leaks ---


def test_key_never_in_output_or_files(tmp_path, capsys):
    api = Api(lambda r: ok(note=KEY))  # even an answer that echoes the key
    run(api, tmp_path)
    run(Api(lambda r: httpx.Response(401, text=KEY)), tmp_path, "Nieuw.")
    captured = capsys.readouterr()
    assert KEY not in captured.out + captured.err
    for path in (tmp_path / "work").rglob("*"):
        if path.is_file():
            assert KEY.encode() not in path.read_bytes()


def test_key_found_in_own_file_fails(tmp_path, capsys):
    leaking = base64.b64encode(MP3 + KEY.encode()).decode()
    api = Api(lambda r: httpx.Response(200, json={"audio_base64": leaking}))
    assert run(api, tmp_path) == 1
    captured = capsys.readouterr()
    assert KEY not in captured.out + captured.err
    assert list((tmp_path / "work" / "audio").glob("*.mp3")) == []


def test_key_scan_runs_when_the_run_stops_early(tmp_path, capsys):
    leaking = base64.b64encode(MP3 + KEY.encode()).decode()
    answers = iter(
        [httpx.Response(200, json={"audio_base64": leaking}), httpx.Response(429)]
    )
    api = Api(lambda r: next(answers) if len(api.requests) < 3 else httpx.Response(503))
    assert run(api, tmp_path, "Een.", "Twee.") == 1
    out = capsys.readouterr()
    assert KEY not in out.out + out.err
    assert "verwijderd" in out.out
    assert list((tmp_path / "work" / "audio").glob("*.mp3")) == []


def test_key_scan_removes_every_leaking_file_of_the_run(tmp_path):
    leaking = base64.b64encode(MP3 + KEY.encode()).decode()
    api = Api(lambda r: httpx.Response(200, json={"audio_base64": leaking}))
    assert run(api, tmp_path, "Een.", "Twee.", "Drie.") == 1
    assert list((tmp_path / "work" / "audio").glob("*.mp3")) == []


def test_key_scan_leaves_other_files_alone(tmp_path, monkeypatch):
    other = tmp_path / "work" / "rec" / "x.webm"
    other.parent.mkdir(parents=True)
    other.write_bytes(b"video " + KEY.encode())
    reads = []
    original = voice.Path.read_bytes
    monkeypatch.setattr(
        voice.Path, "read_bytes", lambda self: reads.append(self) or original(self)
    )
    assert run(Api(), tmp_path) == 0
    assert other.is_file()
    assert other not in reads


def test_safe_env_removes_key():
    env = {"ELEVENLABS_API_KEY": KEY, "PATH": "/bin"}
    assert voice.safe_env(env) == {"PATH": "/bin"}
    assert "ELEVENLABS_API_KEY" in env


# --- load_key ---


def write_key_file(home, mode, text=f"ELEVENLABS_API_KEY={KEY}\n"):
    path = home / ".config" / "lighthouse" / "elevenlabs.env"
    path.parent.mkdir(parents=True)
    path.write_text(text)
    path.chmod(mode)
    return path


def test_load_key_prefers_environment(tmp_path):
    write_key_file(tmp_path, 0o600)
    assert voice.load_key({"ELEVENLABS_API_KEY": "from-env"}, tmp_path) == "from-env"


def test_load_key_reads_private_file(tmp_path):
    write_key_file(tmp_path, 0o600, f'export ELEVENLABS_API_KEY="{KEY}"\n')
    assert voice.load_key({}, tmp_path) == KEY


def test_load_key_none_when_absent(tmp_path):
    assert voice.load_key({}, tmp_path) is None
    assert voice.load_key({"ELEVENLABS_API_KEY": ""}, tmp_path) is None


@pytest.mark.skipif(os.name == "nt", reason="no POSIX modes on Windows")
@pytest.mark.parametrize("mode", [0o640, 0o604, 0o644])
def test_key_file_group_readable_refused(tmp_path, mode):
    path = write_key_file(tmp_path, mode)
    with pytest.raises(voice.VoiceError) as caught:
        voice.load_key({}, tmp_path)
    assert KEY not in str(caught.value)
    assert str(path) in str(caught.value)
    assert stat.S_IMODE(path.stat().st_mode) == mode


@pytest.mark.parametrize(
    "bad", ["sk-tëst-123", "sk-test\t123", "sk test 123", "sk-test\x00123"]
)
def test_key_with_unusable_characters_refused_without_echo(tmp_path, bad):
    # a key goes into a request header: only printable ASCII without spaces can go there
    with pytest.raises(voice.VoiceError) as caught:
        voice.load_key({"ELEVENLABS_API_KEY": bad}, tmp_path)
    assert caught.value.kind == "keyfile"
    assert bad not in str(caught.value)
    assert "ELEVENLABS_API_KEY" in str(caught.value)

    write_key_file(tmp_path, 0o600, f"ELEVENLABS_API_KEY={bad}\n")
    with pytest.raises(voice.VoiceError) as caught:
        voice.load_key({}, tmp_path)
    assert caught.value.kind == "keyfile"
    assert bad not in str(caught.value)
    assert "elevenlabs.env" in str(caught.value)


def test_key_file_not_checked_on_windows(tmp_path, monkeypatch, capsys):
    if os.name != "nt":
        write_key_file(tmp_path, 0o644)
    else:  # pragma: no cover
        write_key_file(tmp_path, 0o666)
    monkeypatch.setattr(voice.os, "name", "nt")
    assert voice.load_key({}, tmp_path) == KEY
    assert capsys.readouterr().err != ""


# --- estimate ---


def test_estimate_range(tmp_path, capsys):
    api = Api()
    assert run(api, tmp_path, "Twaalf teken", "Zes.", estimate=True, key=None) == 0
    assert api.requests == []
    out = capsys.readouterr().out
    assert "16" in out  # 12 + 4 characters
    assert "8" in out  # 0.5 credit per character
    assert not (tmp_path / "work" / "state.json").exists()


def test_estimate_counts_only_new_sentences(tmp_path, capsys):
    api = Api()
    run(api, tmp_path, "Twaalf teken")
    capsys.readouterr()
    run(api, tmp_path, "Twaalf teken", "Zes.", estimate=True)
    out = capsys.readouterr().out
    assert len(api.requests) == 1
    assert "4 tekens" in out
    assert "2" in out


# --- rule 7 after voice ---


def test_real_duration_violation_names_step(tmp_path, capsys):
    sentence = "Dit is een zin van normale lengte voor de test."
    api = Api(lambda r: ok(None))
    code = run(
        api,
        tmp_path,
        "Kort.",
        sentence,
        probe_duration=lambda path: 1.0 if "Kort" in path.name else 1.5,
    )
    out = capsys.readouterr().out
    assert code == 1
    assert "regel 7" in out
    assert "stap s2" in out
    assert "regel 7 stap s1" not in out


def test_real_duration_within_limits_passes(tmp_path):
    api = Api()
    assert run(api, tmp_path, "Een korte zin.", probe_duration=lambda path: 2.0) == 0


def test_duration_from_alignment_end_when_no_probe(tmp_path, capsys):
    sentence = "Dit is een zin van normale lengte voor de test."
    slow = {
        "characters": ["a"],
        "character_start_times_seconds": [0.0],
        "character_end_times_seconds": [1.5],
    }
    api = Api(lambda r: ok(slow))
    assert run(api, tmp_path, sentence) == 1
    assert "regel 7" in capsys.readouterr().out


# --- the sentences of the engine ---


PLATFORM = """---
title: Titel
title_en: Title
summary: Samenvatting.
summary_en: Summary.
type: platform
data: fictional
overview: a "Formulier" -> b "Database"
---

## a: Het formulier

### a1
nl: Het formulier wordt ingevuld.
en: The form is filled in.

## b: De database

### b1
nl: De rij staat in de database.
en: The row is in the database.
"""


def spoken_texts(api):
    return [body(request)["inputs"][0]["text"] for request in api.requests]


def test_voice_makes_the_overview_sentences_of_a_platform_story(tmp_path):
    api = Api(lambda request: ok(alignment=None))
    parsed = story.parse(PLATFORM)
    options = {
        "estimate": False,
        "key": KEY,
        "voice_id": "voice-1",
        "model_id": "eleven_v4",
    }
    assert voice.run(parsed, tmp_path, api.client, sleep=lambda s: None, **options) == 0
    texts = spoken_texts(api)
    assert texts[0] == "In deze video zie je Formulier en Database."
    assert texts[1].startswith("Dit deel gaat over Formulier.")
    assert len(texts) == 5


def test_voice_makes_the_closing_sentence_only_after_a_cut(tmp_path):
    api = Api(lambda request: ok(alignment=None))
    parsed = story.parse(PLATFORM)
    options = {
        "estimate": False,
        "key": KEY,
        "voice_id": "voice-1",
        "model_id": "eleven_v4",
    }
    voice.run(parsed, tmp_path, api.client, sleep=lambda s: None, **options)
    assert not any("7 minuten" in text for text in spoken_texts(api))
    timeline = {"total_seconds": 420.0, "cut": True, "parts": {}, "moments": {}}
    (tmp_path / "work" / "timeline.json").write_text(json.dumps(timeline))
    assert voice.run(parsed, tmp_path, api.client, sleep=lambda s: None, **options) == 0
    assert len(api.requests) == 6, "the cache keeps every other sentence"
    assert "7 minuten" in spoken_texts(api)[-1]


def test_a_step_named_overview_keeps_its_own_audio(tmp_path):
    api = Api(lambda request: ok(alignment=None))
    parsed = story.parse(PLATFORM.replace("### a1", "### overview"))
    options = {
        "estimate": False,
        "key": KEY,
        "voice_id": "voice-1",
        "model_id": "eleven_v4",
    }
    assert voice.run(parsed, tmp_path, api.client, sleep=lambda s: None, **options) == 0
    texts = spoken_texts(api)
    assert "Het formulier wordt ingevuld." in texts
    assert "In deze video zie je Formulier en Database." in texts
    assert len(texts) == 5


# --- voice choice ---

ID1 = "a" * 20


def voices_respond(request, voices=None):
    """Answer GET /v2/voices with `voices`; everything else is a synthesis."""
    if request.url.path == "/v2/voices":
        listed = (
            voices if voices is not None else [{"voice_id": "id1", "name": "Corneel A"}]
        )
        return httpx.Response(200, json={"voices": listed, "has_more": False})
    return ok()


def synth_requests(api):
    return [r for r in api.requests if "text-to-" in r.url.path]


def lookups(api):
    return [r for r in api.requests if r.url.path == "/v2/voices"]


def test_run_without_choice_uses_bart_and_names_it(tmp_path, capsys):
    api = Api()
    assert run(api, tmp_path, voice_id=voice.BART_ID) == 0
    assert f"stem: Bart ({voice.BART_ID})" in capsys.readouterr().out
    assert voice.BART_ID in str(synth_requests(api)[0].content) or voice.BART_ID in str(
        synth_requests(api)[0].url
    )
    assert lookups(api) == []


def test_run_names_voice_by_name_in_output(tmp_path, capsys):
    api = Api(voices_respond)
    assert run(api, tmp_path, voice_choice="Corneel A") == 0
    assert "stem: Corneel A (id1)" in capsys.readouterr().out
    assert "id1" in synth_requests(api)[0].content.decode()


def test_run_choice_by_id_prints_id_only(tmp_path, capsys):
    api = Api(voices_respond)
    assert run(api, tmp_path, voice_choice=ID1) == 0
    out = capsys.readouterr().out
    assert f"stem: {ID1}\n" in out
    assert lookups(api) == []


def test_run_other_voice_by_name_invalidates_audio(tmp_path):
    api = Api(voices_respond)
    assert run(api, tmp_path, "Een.", "Twee.", voice_id=voice.BART_ID) == 0
    bart_files = set((tmp_path / "work" / "audio").glob("*"))
    assert run(api, tmp_path, "Een.", "Twee.", voice_choice="Corneel A") == 0
    now = set((tmp_path / "work" / "audio").glob("*"))
    assert len(now) == len(bart_files)
    assert not (now & bart_files)
    before = len(synth_requests(api))
    assert run(api, tmp_path, "Een.", "Twee.", voice_choice="Corneel A") == 0
    assert len(synth_requests(api)) == before
    assert len(lookups(api)) == 2


def test_run_unknown_name_stops_without_synthesis_exit_1(tmp_path, capsys):
    api = Api(voices_respond)
    assert run(api, tmp_path, voice_choice="Onbekend") == 1
    assert synth_requests(api) == []
    assert not (tmp_path / "work" / "audio").exists()
    assert "id1" in capsys.readouterr().out


def test_run_missing_permission_exit_3_and_bart_still_works(tmp_path, capsys):
    def respond(request):
        if request.url.path == "/v2/voices":
            return httpx.Response(
                401, json={"detail": {"status": "missing_permissions"}}
            )
        return ok()

    api = Api(respond)
    assert run(api, tmp_path, voice_choice="Corneel A") == 3
    assert "voices_read" in capsys.readouterr().out
    assert run(api, tmp_path, voice_id=voice.BART_ID) == 0


def test_run_name_without_key_stays_silent(tmp_path):
    api = Api(voices_respond)
    assert run(api, tmp_path, key=None, voice_choice="Corneel A") == 0
    assert api.requests == []
    state = json.loads((tmp_path / "work" / "state.json").read_text())
    assert state["voice"] == voice.SILENT_STATE


def test_estimate_with_name_missing_permission_exit_3(tmp_path, capsys):
    api = Api(
        lambda r: httpx.Response(
            401, json={"detail": {"status": "missing_permissions"}}
        )
    )
    assert run(api, tmp_path, estimate=True, voice_choice="Corneel A") == 3
    assert "voices_read" in capsys.readouterr().out


def test_estimate_with_unknown_name_exit_1(tmp_path, capsys):
    api = Api(voices_respond)
    assert run(api, tmp_path, estimate=True, voice_choice="Onbekend") == 1
    assert "Onbekend" in capsys.readouterr().out


def test_estimate_with_name_and_no_key_counts_everything(tmp_path, capsys):
    api = Api(voices_respond)
    run(api, tmp_path, "Twaalf teken")
    capsys.readouterr()
    assert (
        run(
            api,
            tmp_path,
            "Twaalf teken",
            estimate=True,
            key=None,
            voice_choice="Corneel A",
        )
        == 0
    )
    out = capsys.readouterr().out
    assert "niet opgezocht" in out
    assert "Corneel A" in out
    assert "12 tekens te maken" in out
    assert len(api.requests) == 1  # only the first run's synthesis


def test_key_not_in_any_output_or_file_when_resolving(tmp_path, capsys):
    api = Api(voices_respond)
    assert run(api, tmp_path, voice_choice="Corneel A") == 0
    assert KEY not in capsys.readouterr().out
    assert voice.files_holding_key(tmp_path, KEY) == []
