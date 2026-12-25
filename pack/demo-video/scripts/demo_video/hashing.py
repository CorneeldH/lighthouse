"""The hashes that tell what is out of date (spec table *Wat verouderd is*).

| Result             | Input                                                              |
|--------------------|--------------------------------------------------------------------|
| audio of a sentence| text, language, voice and model                                    |
| recording of a part| the steps of that part, all of `record.py`, the duration of each  |
|                    | sentence and the engine version                                    |
| the final result   | `story.md`, `record.py`, all audio, all recordings, the state      |
|                    | (voice or silent) and the engine version                           |

The engine version is a sha256 over the engine's own `.py` files. `build` writes the hashes to
`work/hashes.json`; the commands compare them to skip work that still holds.
"""

import dataclasses
import hashlib
import json
from collections.abc import Iterable
from pathlib import Path

import voice
from story import Part

ENGINE_DIR = Path(__file__).resolve().parent


def _digest(value: object) -> str:
    raw = json.dumps(value, ensure_ascii=False, sort_keys=True)
    return hashlib.sha256(raw.encode("utf-8")).hexdigest()


def _bytes_digest(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


def engine_version(engine_dir: Path = ENGINE_DIR) -> str:
    """sha256 over the name and content of every `.py` file of the engine, in name order."""
    digest = hashlib.sha256()
    for path in sorted(Path(engine_dir).glob("*.py")):
        digest.update(path.name.encode("utf-8") + b"\0")
        digest.update(_bytes_digest(path.read_bytes()).encode("ascii"))
    return digest.hexdigest()


def audio_hash(text: str, language: str, voice_id: str, model_id: str) -> str:
    """The hash of the audio of a sentence: the name of its file in the voice cache."""
    return voice.cache_key(text, language, voice_id, model_id)


def part_hash(
    part: Part, record_py: bytes, durations: dict[str, float], engine: str
) -> str:
    """The hash of the recording of `part`.

    `durations` maps a step name to its spoken seconds; only the steps of this part count.
    """
    steps = [dataclasses.asdict(step) for step in part.steps]
    times = {step.name: round(durations[step.name], 3) for step in part.steps if step.name in durations}
    return _digest(
        {
            "part": part.key,
            "steps": steps,
            "record_py": _bytes_digest(record_py),
            "durations": times,
            "engine": engine,
        }
    )


def output_hash(  # noqa: PLR0913
    story_md: bytes,
    record_py: bytes,
    audio: Iterable[Path],
    recordings: Iterable[Path],
    state: str,
    engine: str,
) -> str:
    """The hash of the final result; `state` is `voice` or `silent`."""
    return _digest(
        {
            "story_md": _bytes_digest(story_md),
            "record_py": _bytes_digest(record_py),
            "audio": [_bytes_digest(Path(path).read_bytes()) for path in audio],
            "recordings": [_bytes_digest(Path(path).read_bytes()) for path in recordings],
            "state": state,
            "engine": engine,
        }
    )


def path(workdir: Path) -> Path:
    """Where the hashes of the last build are kept."""
    return Path(workdir) / "work" / "hashes.json"


def write(workdir: Path, hashes: dict) -> Path:
    """Write `hashes` to `work/hashes.json`; return the path."""
    target = path(workdir)
    target.parent.mkdir(parents=True, exist_ok=True)
    target.write_text(json.dumps(hashes, ensure_ascii=False, indent=2), encoding="utf-8")
    return target
