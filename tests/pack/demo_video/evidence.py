"""Evidence folder of a demo video run: the video, its subtitles, three frames and a summary.

Standalone on purpose: it imports nothing from `test_end_to_end.py`.
"""

import shutil
import subprocess
from pathlib import Path

FRAMES = (("frame-begin.png", 0.0), ("frame-midden.png", 0.5), ("frame-einde.png", None))


def summary(cues: int, seconds: float) -> str:
    whole = int(seconds)
    return f"duur: {whole // 60}:{whole % 60:02d} ({seconds:.1f} s)\nondertitels: {cues}\n"


def duration(mp4: Path) -> float:
    done = subprocess.run(
        ["ffprobe", "-v", "error", "-show_entries", "format=duration", "-of", "csv=p=0", str(mp4)],
        capture_output=True,
        text=True,
        check=True,
    )
    return float(done.stdout.strip())


def write(video: Path, target: Path) -> Path:
    """Copy `output/<name>.mp4` and `.srt` to `target`, with three frames and `summary.md`."""
    name = video.resolve().name
    mp4 = video / "output" / f"{name}.mp4"
    srt = video / "output" / f"{name}.srt"
    target.mkdir(parents=True, exist_ok=True)
    shutil.copy2(mp4, target / mp4.name)
    shutil.copy2(srt, target / srt.name)
    seconds = duration(mp4)
    for filename, fraction in FRAMES:
        moment = max(seconds - 0.1, 0.0) if fraction is None else seconds * fraction
        subprocess.run(
            ["ffmpeg", "-v", "error", "-y", "-ss", f"{moment:.3f}", "-i", str(mp4)]
            + ["-frames:v", "1", str(target / filename)],
            check=True,
        )
    cues = sum("-->" in line for line in srt.read_text(encoding="utf-8").splitlines())
    (target / "summary.md").write_text(summary(cues, seconds), encoding="utf-8")
    return target
