"""Tests for the voice lookup in `voice.py`: list the voices, resolve a choice. Never the real API."""

import httpx
import pytest
import voice

KEY = "sk-test-123"
ID_A = "A" * 20
ID_B = "B" * 20


def item(voice_id, name, category):
    return {"voice_id": voice_id, "name": name, "category": category}


class Api:
    """A MockTransport that records the requests and answers with `respond(request)`."""

    def __init__(self, respond):
        self.requests = []
        self.respond = respond
        self.client = httpx.Client(
            transport=httpx.MockTransport(self.handle), base_url="https://api.test"
        )

    def handle(self, request):
        self.requests.append(request)
        return self.respond(request)


def listing(*voices):
    return Api(lambda request: httpx.Response(200, json={"voices": list(voices), "has_more": False}))


def no_request(request):
    raise AssertionError(f"unexpected request: {request.url}")


def test_list_voices_returns_name_category_id():
    api = listing(item("id1", "Corneel A", "cloned"), item("id2", "Rachel", "premade"))
    result = voice.list_voices(api.client, KEY)
    assert result == [voice.Voice("id1", "Corneel A", "cloned"), voice.Voice("id2", "Rachel", "premade")]
    assert api.requests[0].headers["xi-api-key"] == KEY
    assert api.requests[0].url.path == "/v2/voices"


def test_list_voices_follows_next_page_token():
    def respond(request):
        if "next_page_token" in request.url.params:
            return httpx.Response(200, json={"voices": [item("id2", "B", "premade")], "has_more": False})
        return httpx.Response(
            200,
            json={"voices": [item("id1", "A", "cloned")], "has_more": True, "next_page_token": "tok"},
        )

    api = Api(respond)
    result = voice.list_voices(api.client, KEY)
    assert [v.voice_id for v in result] == ["id1", "id2"]
    assert len(api.requests) == 2
    assert api.requests[1].url.params["next_page_token"] == "tok"


def test_list_voices_missing_permissions_names_voices_read():
    api = Api(lambda r: httpx.Response(401, json={"detail": {"status": "missing_permissions"}}))
    with pytest.raises(voice.VoiceError) as caught:
        voice.list_voices(api.client, KEY)
    assert caught.value.kind == "permission"
    assert "voices_read" in caught.value.message
    assert "haal demo_video.voice weg en gebruik demo_video.voice_id" in caught.value.message
    assert KEY not in caught.value.message


def test_list_voices_plain_401_is_key_error():
    api = Api(lambda r: httpx.Response(401, json={"detail": {"status": "invalid_api_key"}}))
    with pytest.raises(voice.VoiceError) as caught:
        voice.list_voices(api.client, KEY)
    assert caught.value.kind == "key"


def test_resolve_bart_makes_no_request():
    api = Api(no_request)
    result = voice.resolve_voice(api.client, " bart ", None)
    assert result == voice.Voice(voice.BART_ID, "Bart", None)


def test_resolve_id_makes_no_request():
    api = Api(no_request)
    assert voice.resolve_voice(api.client, ID_A, None) == voice.Voice(ID_A, None, None)


def test_resolve_name_case_insensitive_and_trimmed():
    api = listing(item("id1", "Corneel A", "cloned"), item("id2", "Rachel", "premade"))
    result = voice.resolve_voice(api.client, " corneel a ", KEY)
    assert result.voice_id == "id1"


def test_resolve_unknown_name_lists_candidates_with_id():
    api = listing(item("id1", "Corneel A", "cloned"))
    with pytest.raises(voice.VoiceError) as caught:
        voice.resolve_voice(api.client, "Onbekend", KEY)
    assert caught.value.kind == "voicename"
    assert "Onbekend" in caught.value.message
    assert "id1" in caught.value.message
    assert all("text-to" not in str(r.url) for r in api.requests)


def test_resolve_ambiguous_name_names_both_ids():
    api = listing(item("id1", "Corneel A", "cloned"), item("id2", "corneel a", "premade"))
    with pytest.raises(voice.VoiceError) as caught:
        voice.resolve_voice(api.client, "Corneel A", KEY)
    assert caught.value.kind == "voicename"
    assert "id1" in caught.value.message
    assert "id2" in caught.value.message
    assert "demo_video.voice_id" not in caught.value.message


def test_list_voices_non_string_name_is_absent():
    api = listing({"voice_id": "id1", "name": 5, "category": ["x"]}, item("id2", "Rachel", "premade"))
    result = voice.list_voices(api.client, KEY)
    assert result == [voice.Voice("id1", None, None), voice.Voice("id2", "Rachel", "premade")]
    assert voice.resolve_voice(api.client, "Rachel", KEY).voice_id == "id2"


def test_list_voices_has_more_without_token_is_request_error():
    api = Api(lambda r: httpx.Response(200, json={"voices": [item("id1", "A", "cloned")], "has_more": True}))
    with pytest.raises(voice.VoiceError) as caught:
        voice.list_voices(api.client, KEY)
    assert caught.value.kind == "request"


def test_resolve_name_without_key_points_to_voice_id():
    api = Api(no_request)
    with pytest.raises(voice.VoiceError) as caught:
        voice.resolve_voice(api.client, "Corneel A", None)
    assert caught.value.kind == "key"
    assert "demo_video.voice_id" not in caught.value.message
    assert "demo_video.voice met de ID" in caught.value.message


def test_needs_lookup():
    assert not voice.needs_lookup("Bart")
    assert not voice.needs_lookup(" BART ")
    assert not voice.needs_lookup("bArT")
    assert not voice.needs_lookup(ID_A)
    assert voice.needs_lookup("Corneel A")


def test_resolve_partial_name_is_not_a_match():
    api = listing(item("id1", "Corneel A", "cloned"))
    with pytest.raises(voice.VoiceError) as caught:
        voice.resolve_voice(api.client, "Corneel", KEY)
    assert caught.value.kind == "voicename"
