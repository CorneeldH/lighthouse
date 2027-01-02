"""The voice of a demo video: one ElevenLabs audio file per sentence, with a cache.

The API key is read here and nowhere else. It goes into one request header and never into an
error message, an output line or a written file.
"""

import base64
import binascii
import hashlib
import json
import os
import re
import shutil
import sys
import time
from collections.abc import Callable, Mapping
from dataclasses import dataclass
from pathlib import Path

import captions
import httpx
import recorder
import shots
import story as story_module

KEY_VARIABLE = "ELEVENLABS_API_KEY"
KEY_FILE = Path(".config") / "lighthouse" / "elevenlabs.env"
OUTPUT_FORMAT = "mp3_44100_128"
LANGUAGE = "nl"
DIALOGUE_MODELS = ("eleven_v4", "eleven_v3")
SPEECH_MODELS = ("eleven_multilingual_v2",)
RETRIES = 3
RETRY_WAITS = (2.0, 4.0, 8.0)
CREDITS_PER_CHAR = (0.5, 1.0)
SILENT_STATE = "silent-no-key"
# A failure that is the engine's own verdict (exit 1); every other failure means ElevenLabs
# could not be used (exit 3: could not be run).
REJECTED_KINDS = ("model", "keyfile", "voicename")
BART_ID = "gCJROUe9eMZaWlhNj1z0"
BART_NAME = "Bart"
VOICES_PAGE_SIZE = 100
MAX_CANDIDATES = 20
NO_CHAR_TIMES = "geen tijden per teken van ElevenLabs: ondertitels verdeeld naar lengte"

_KEY_LINE = re.compile(rf"^\s*(?:export\s+)?{KEY_VARIABLE}\s*=\s*(.*?)\s*$")
# The key goes into a request header: printable ASCII without spaces only.
_KEY_CHARS = re.compile(r"[\x21-\x7e]+")


class VoiceError(Exception):
    """The voice cannot be made. `kind` tells why: model, key, credits, forbidden, voice, ..."""

    def __init__(self, kind: str, message: str) -> None:
        super().__init__(message)
        self.kind = kind
        self.message = message


@dataclass(frozen=True)
class Voice:
    """A voice of the ElevenLabs account: its ID, and the name and kind when they are known."""

    voice_id: str
    name: str | None
    category: str | None


def list_voices(client: httpx.Client, key: str, *, search: str | None = None) -> list[Voice]:
    """The voices of the account, page by page; `search` narrows them on the API side."""
    voices: list[Voice] = []
    token: str | None = None
    while True:
        params: dict[str, str | int] = {"page_size": VOICES_PAGE_SIZE}
        if search:
            params["search"] = search
        if token:
            params["next_page_token"] = token
        try:
            response = client.get("/v2/voices", params=params, headers={"xi-api-key": key})
        except httpx.TransportError:
            raise VoiceError(
                "unavailable",
                "ElevenLabs is niet bereikbaar of overbelast; probeer het later opnieuw, of gebruik --silent",
            ) from None
        if response.status_code == 401 and "missing_permissions" in _body_text(response):  # noqa: PLR2004
            raise VoiceError(
                "permission",
                "de sleutel mag stemmen niet opvragen (401, missing_permissions); geef hem het recht voices_read, of zet de ID van de stem in demo_video.voice (een ID vraagt dat recht niet), of haal demo_video.voice weg en gebruik demo_video.voice_id",
            )
        stop = _failure(response.status_code)
        if stop:
            raise stop
        if response.status_code >= 400:  # noqa: PLR2004
            raise VoiceError("request", f"ElevenLabs weigerde het verzoek ({response.status_code})")
        try:
            data = response.json()
            for raw in data["voices"]:
                name, category = raw.get("name"), raw.get("category")
                voices.append(
                    Voice(
                        raw["voice_id"],
                        name if isinstance(name, str) else None,
                        category if isinstance(category, str) else None,
                    )
                )
            more = bool(data.get("has_more"))
            token = data.get("next_page_token")
        except (ValueError, KeyError, TypeError, AttributeError):
            raise VoiceError(
                "request", "het antwoord van ElevenLabs bevat geen bruikbare lijst met stemmen"
            ) from None
        if more and not token:
            raise VoiceError(
                "request", "het antwoord van ElevenLabs meldt meer stemmen maar geeft geen volgende pagina"
            )
        if not more:
            return voices


def _body_text(response: httpx.Response) -> str:
    try:
        return str(response.json())
    except ValueError:
        return response.text


_VOICE_ID = re.compile(r"[A-Za-z0-9]{20}")


def needs_lookup(choice: str) -> bool:
    """True when `choice` is a name to look up: neither Bart nor an ID of 20 characters."""
    choice = choice.strip()
    return choice.lower() != BART_NAME.lower() and not _VOICE_ID.fullmatch(choice)


def _describe(found: Voice) -> str:
    return f"{found.name} ({found.category or 'onbekend'}) — {found.voice_id}"


def resolve_voice(client: httpx.Client, choice: str, key: str | None) -> Voice:
    """`demo_video.voice` to one voice: Bart and an ID need no request, a name is looked up."""
    choice = choice.strip()
    if choice.lower() == BART_NAME.lower():
        return Voice(BART_ID, BART_NAME, None)
    if not needs_lookup(choice):
        return Voice(choice, None, None)
    if key is None:
        raise VoiceError(
            "key",
            f"een stemnaam ({choice!r}) opzoeken vraagt een sleutel van ElevenLabs; zonder sleutel werkt demo_video.voice met de ID van de stem",
        )
    found = [
        v for v in list_voices(client, key, search=choice) if (v.name or "").lower() == choice.lower()
    ]
    if len(found) == 1:
        return found[0]
    if found:
        raise VoiceError(
            "voicename",
            f"de stemnaam {choice!r} is dubbelzinnig: " + "; ".join(_describe(v) for v in found)
            + "; zet de ID van de gewenste stem in demo_video.voice",
        )
    everything = list_voices(client, key)
    shown = "; ".join(_describe(v) for v in everything[:MAX_CANDIDATES])
    rest = len(everything) - MAX_CANDIDATES
    more = f"; en nog {rest}" if rest > 0 else ""
    raise VoiceError(
        "voicename",
        f"geen stem met de naam {choice!r}; beschikbaar: {shown}{more}",
    )


@dataclass(frozen=True)
class Audio:
    """An answer of the API: the mp3 and, if the API gave them, the times per character."""

    mp3: bytes
    alignment: list[tuple[str, float, float]] | None


def cache_key(text: str, language: str, voice_id: str, model_id: str) -> str:
    """The cache name of a sentence: it changes with the text, language, voice and model."""
    raw = json.dumps([text, language, voice_id, model_id], ensure_ascii=False)
    return hashlib.sha256(raw.encode("utf-8")).hexdigest()


def safe_env(env: Mapping[str, str]) -> dict[str, str]:
    """A copy of `env` without the ElevenLabs key, for every subprocess outside `voice`."""
    return {name: value for name, value in env.items() if name != KEY_VARIABLE}


def _usable_key(key: str, source: str) -> str:
    """`key`, or a `VoiceError` that names `source` and never the key itself."""
    if not _KEY_CHARS.fullmatch(key):
        raise VoiceError(
            "keyfile",
            f"de sleutel in {source} bevat tekens die niet in een verzoek passen (alleen ASCII "
            "zonder spaties of stuurtekens); kopieer hem opnieuw uit ElevenLabs",
        )
    return key


def load_key(env: Mapping[str, str], home: Path) -> str | None:
    """The key from the environment, else from `~/.config/lighthouse/elevenlabs.env`."""
    value = env.get(KEY_VARIABLE, "").strip()
    if value:
        return _usable_key(value, KEY_VARIABLE)
    path = home / KEY_FILE
    if not path.is_file():
        return None
    if os.name == "nt":
        print(
            f"let op: de rechten van {path} worden op Windows niet gecontroleerd", file=sys.stderr
        )
    elif path.stat().st_mode & 0o077:
        raise VoiceError(
            "keyfile",
            f"{path} is leesbaar voor andere gebruikers; zet de rechten op 600 (chmod 600 {path})",
        )
    try:
        text = path.read_text(encoding="utf-8")
    except (OSError, UnicodeDecodeError) as error:
        raise VoiceError(
            "keyfile", f"{path} is niet te lezen: {error.__class__.__name__}"
        ) from None
    for line in text.splitlines():
        match = _KEY_LINE.match(line)
        if match:
            key = match.group(1).strip("'\"")
            return _usable_key(key, str(path)) if key else None
    return None


def _parse_alignment(raw: object) -> list[tuple[str, float, float]] | None:
    """The times per character, or None when missing, empty or inconsistent."""
    if not isinstance(raw, dict):
        return None
    chars = raw.get("characters")
    starts = raw.get("character_start_times_seconds")
    ends = raw.get("character_end_times_seconds")
    if not (isinstance(chars, list) and isinstance(starts, list) and isinstance(ends, list)):
        return None
    if not chars or not len(chars) == len(starts) == len(ends):
        return None
    try:
        return [(str(c), float(s), float(e)) for c, s, e in zip(chars, starts, ends, strict=True)]
    except (TypeError, ValueError):
        return None


def _failure(status: int) -> VoiceError | None:
    """The error of a status code that stops at once; None for a status that retries or passes."""
    if status == 401:  # noqa: PLR2004
        return VoiceError(
            "key",
            "de sleutel van ElevenLabs is geweigerd (401); controleer ELEVENLABS_API_KEY, of gebruik --silent",
        )
    if status == 402:  # noqa: PLR2004
        return VoiceError(
            "credits",
            "de credits van ElevenLabs zijn op (402); vul het tegoed aan, of gebruik --silent",
        )
    if status == 403:  # noqa: PLR2004
        return VoiceError(
            "forbidden",
            "de sleutel mag dit endpoint niet gebruiken (403); geef hem het recht op text-to-speech, of gebruik --silent",
        )
    if status == 404:  # noqa: PLR2004
        return VoiceError(
            "voice",
            "de stem of het model bestaat niet meer (404); kies een andere demo_video.voice, voice_id of model_id in de tabel [demo_video] van lighthouse.toml",
        )
    return None


def synthesize(  # noqa: PLR0913
    client: httpx.Client,
    text: str,
    voice_id: str,
    model_id: str,
    key: str,
    *,
    sleep: Callable[[float], None] = time.sleep,
) -> Audio:
    """One sentence to audio. Retries a 429, a 5xx or a network error three times."""
    params = {"output_format": OUTPUT_FORMAT}
    if model_id in DIALOGUE_MODELS:
        path = "/v1/text-to-dialogue/with-timestamps"
        payload: dict[str, object] = {
            "inputs": [{"text": text, "voice_id": voice_id}],
            "model_id": model_id,
            "language_code": LANGUAGE,
        }
    elif model_id in SPEECH_MODELS:
        path = f"/v1/text-to-speech/{voice_id}/with-timestamps"
        payload = {"text": text, "model_id": model_id}
    else:
        known = ", ".join(DIALOGUE_MODELS + SPEECH_MODELS)
        raise VoiceError("model", f"model {model_id!r} wordt niet ondersteund; kies uit {known}")

    unavailable = VoiceError(
        "unavailable",
        "ElevenLabs is niet bereikbaar of overbelast; probeer het later opnieuw, of gebruik --silent",
    )
    for attempt in range(RETRIES + 1):
        try:
            response = client.post(path, params=params, json=payload, headers={"xi-api-key": key})
        except httpx.TransportError:
            response = None
        if response is not None:
            stop = _failure(response.status_code)
            if stop:
                raise stop
            retryable = response.status_code == 429 or response.status_code >= 500  # noqa: PLR2004
            if not retryable and response.status_code >= 400:  # noqa: PLR2004
                raise VoiceError(
                    "request", f"ElevenLabs weigerde het verzoek ({response.status_code})"
                )
            if not retryable:
                break
        if attempt == RETRIES:
            raise unavailable
        sleep(RETRY_WAITS[attempt])
    try:
        data = response.json()
        mp3 = base64.b64decode(data["audio_base64"], validate=True)
    except (ValueError, KeyError, TypeError, binascii.Error):
        raise VoiceError(
            "request", "het antwoord van ElevenLabs bevat geen bruikbare audio"
        ) from None
    return Audio(mp3, _parse_alignment(data.get("alignment")))


def _paths(audio_dir: Path, name: str) -> tuple[Path, Path]:
    return audio_dir / f"{name}.mp3", audio_dir / f"{name}.json"


def load_cached(
    audio_dir: Path, text: str, language: str, voice_id: str, model_id: str
) -> Audio | None:
    """The cached audio of a sentence, or None."""
    mp3_path, json_path = _paths(audio_dir, cache_key(text, language, voice_id, model_id))
    try:
        meta = json.loads(json_path.read_text(encoding="utf-8"))
        mp3 = mp3_path.read_bytes()
    except (OSError, ValueError):
        return None
    return Audio(mp3, _parse_alignment(meta.get("alignment")))


def _store(audio_dir: Path, name: str, audio: Audio) -> list[Path]:
    """Write the audio and its times; return the files written."""
    mp3_path, json_path = _paths(audio_dir, name)
    audio_dir.mkdir(parents=True, exist_ok=True)
    mp3_path.write_bytes(audio.mp3)
    raw = None
    duration = None
    if audio.alignment:
        raw = {
            "characters": [c for c, _, _ in audio.alignment],
            "character_start_times_seconds": [s for _, s, _ in audio.alignment],
            "character_end_times_seconds": [e for _, _, e in audio.alignment],
        }
        duration = audio.alignment[-1][2]
    meta = {"alignment": raw, "duration": duration}
    json_path.write_text(json.dumps(meta, ensure_ascii=False), encoding="utf-8")
    return [mp3_path, json_path]


def _read_state(path: Path) -> dict[str, object]:
    try:
        data = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, ValueError):
        return {}
    return data if isinstance(data, dict) else {}


def _write_state(path: Path, state: dict[str, object]) -> None:
    if state:
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(json.dumps(state), encoding="utf-8")
    else:
        path.unlink(missing_ok=True)


def _credits(chars: float) -> str:
    return f"{chars:g}".replace(".", ",")


def _scan_for_key(paths: list[Path], key: str) -> list[str]:
    """Remove every file of `paths` that holds `key`; return the names removed."""
    needle = key.encode("utf-8")
    removed = []
    for path in paths:
        if path.is_file() and needle in path.read_bytes():
            path.unlink()
            removed.append(path.name)
    return removed


def files_holding_key(root: Path, key: str) -> list[str]:
    """Relative paths of every file under `root` that holds `key`; reads only."""
    if not key:
        raise ValueError("key is empty")
    if not root.is_dir():
        raise ValueError(f"not a directory: {root}")
    needle = key.encode("utf-8")
    return sorted(
        path.relative_to(root).as_posix()
        for path in root.rglob("*")
        if path.is_file() and needle in path.read_bytes()
    )


def _leak_message(names: list[str]) -> str:
    return (
        f"de sleutel stond in bestanden die voice schreef ({', '.join(names)}); "
        "de bestanden zijn verwijderd"
    )


def _duration(
    audio_dir: Path, name: str, probe_duration: Callable[[Path], float | None] | None
) -> float | None:
    """The real length: measured with `probe_duration`, else the one saved at synthesis."""
    mp3_path, json_path = _paths(audio_dir, name)
    measured = probe_duration(mp3_path) if probe_duration is not None else None
    if measured:
        return measured
    saved = _read_state(json_path).get("duration")
    return float(saved) if isinstance(saved, int | float) else None


def run(  # noqa: PLR0913, PLR0911
    parsed: story_module.Story,
    workdir: Path,
    client: httpx.Client,
    *,
    estimate: bool,
    key: str | None,
    voice_id: str,
    model_id: str,
    voice_choice: str | None = None,
    sleep: Callable[[float], None] = time.sleep,
    probe_duration: Callable[[Path], float | None] | None = None,
) -> int:
    """Make the audio of every sentence of `parsed` in `workdir/work/audio`; return the exit code.

    The sentences of the engine count too (`shots.sentences`): the overview sentences, and
    after a recording with a cut wait the closing sentence with the total duration.
    """
    work = workdir / "work"
    audio_dir = work / "audio"
    steps = parsed.steps()
    spoken = shots.sentences(parsed, recorder.read_timeline(workdir))
    settings_path = work / "voice.json"
    chosen = Voice(voice_id, BART_NAME if voice_id == BART_ID else None, None)
    unresolved = False
    if estimate and voice_choice is not None:
        if key or not needs_lookup(voice_choice):
            try:
                chosen = resolve_voice(client, voice_choice, key)
            except VoiceError as error:
                print(error.message)
                return 1 if error.kind in REJECTED_KINDS else 3
        else:
            unresolved = True
            print(
                f'de stem "{voice_choice}" is niet opgezocht (geen sleutel): de schatting telt alle zinnen'
            )

    def names_for(voice: Voice) -> dict[str, str]:
        return {
            item.name: cache_key(item.nl, LANGUAGE, voice.voice_id, model_id) for item in spoken
        }

    names = names_for(chosen)
    settings = {"voice_id": chosen.voice_id, "model_id": model_id}

    if estimate:
        remade = unresolved or (
            audio_dir.is_dir() and _read_state(settings_path) not in ({}, settings)
        )
        chars = sum(
            len(item.nl)
            for item in spoken
            if remade or not all(path.is_file() for path in _paths(audio_dir, names[item.name]))
        )
        low, high = (chars * rate for rate in CREDITS_PER_CHAR)
        print(f"{sum(len(item.nl) for item in spoken)} tekens in totaal")
        print(
            f"{chars} tekens te maken, ongeveer {_credits(low)} tot {_credits(high)} credits (0,5 tot 1 credit per teken)"
        )
        return 0

    state_path = work / "state.json"
    if not key:
        state = _read_state(state_path)
        state["voice"] = SILENT_STATE
        _write_state(state_path, state)
        print(
            "de sleutel van ElevenLabs ontbreekt: de video wordt stil, met ondertitels (stand vastgelegd in work/state.json)"
        )
        return 0

    written: list[Path] = [settings_path]
    stopped: VoiceError | None = None
    try:
        if voice_choice is not None:
            chosen = resolve_voice(client, voice_choice, key)
            names = names_for(chosen)
            settings = {"voice_id": chosen.voice_id, "model_id": model_id}
        if audio_dir.is_dir() and _read_state(settings_path) not in ({}, settings):
            shutil.rmtree(audio_dir)
        work.mkdir(parents=True, exist_ok=True)
        settings_path.write_text(json.dumps(settings), encoding="utf-8")
        print(f"stem: {chosen.name} ({chosen.voice_id})" if chosen.name else f"stem: {chosen.voice_id}")
        for item in spoken:
            name = names[item.name]
            if all(path.is_file() for path in _paths(audio_dir, name)):
                continue
            audio = synthesize(client, item.nl, chosen.voice_id, model_id, key, sleep=sleep)
            written.extend(_store(audio_dir, name, audio))
            print(f"{item.where}: audio gemaakt")
            if not audio.alignment:
                print(f"terugval: {NO_CHAR_TIMES} ({item.where})")
    except VoiceError as error:
        stopped = error
    # Every exit path scans exactly the files this run wrote, nothing else.
    leaked = _scan_for_key(written, key)
    if leaked:
        print(_leak_message(leaked))
        return 1
    if stopped is not None:
        print(stopped.message)
        return 1 if stopped.kind in REJECTED_KINDS else 3

    state = _read_state(state_path)
    if state.pop("voice", None) is not None or state_path.exists():
        _write_state(state_path, state)
        leaked = _scan_for_key([state_path], key)
        if leaked:
            print(_leak_message(leaked))
            return 1

    durations: dict[str, float] = {}
    for step in steps:
        seconds = _duration(audio_dir, names[step.name], probe_duration)
        if seconds:
            durations[step.name] = seconds
    problems = [
        problem
        for problem in story_module.check(parsed, durations, captions.fit_reason)
        if problem.rule == 7  # noqa: PLR2004
    ]
    for problem in problems:
        print(f"regel {problem.rule} stap {problem.step}: {problem.message}")
    return 1 if problems else 0


def spoken_durations(
    parsed: story_module.Story,
    workdir: Path,
    probe_duration: Callable[[Path], float | None] | None = None,
) -> dict[str, float]:
    """The audio length per step from the cache of the last `voice` run.

    Empty in the silent state or before any `voice` run; a step without audio is left out, so
    the recorder uses the estimate for it.
    """
    work = workdir / "work"
    if _read_state(work / "state.json").get("voice") == SILENT_STATE:
        return {}
    settings = _read_state(work / "voice.json")
    voice_id, model_id = settings.get("voice_id"), settings.get("model_id")
    if not isinstance(voice_id, str) or not isinstance(model_id, str):
        return {}
    durations = {}
    for step in parsed.steps():
        name = cache_key(step.nl, LANGUAGE, voice_id, model_id)
        if not _paths(work / "audio", name)[0].is_file():
            continue
        seconds = _duration(work / "audio", name, probe_duration)
        if seconds:
            durations[step.name] = seconds
    return durations
