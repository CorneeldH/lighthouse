# /// script
# requires-python = ">=3.11"
# dependencies = [
#     "httpx",
#     "playwright>=1.59",
# ]
# ///
"""Make a demo video: `demo_video.py <check|voice|record|build|verify> <video dir>`.

Exit codes: 0 good, 1 rejected, 2 wrong usage, 3 could not be run.
"""

import argparse
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).parent))

import captions  # noqa: E402
import recorder  # noqa: E402
import story  # noqa: E402

# The `lighthouse config` keys the engine reads (the config reference lists this file as reader).
CONFIG_KEYS = ("demo_video.dir", "demo_video.voice_id", "demo_video.model_id")

COMMANDS = ("check", "voice", "record", "build", "verify")


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(prog="demo_video.py", description=__doc__)
    parser.add_argument("command", choices=COMMANDS)
    parser.add_argument("video_dir", type=Path)
    return parser


def _line(problem: story.Problem) -> str:
    where = f" stap {problem.step}" if problem.step else ""
    return f"regel {problem.rule}{where}: {problem.message}"


def command_check(video_dir: Path) -> int:
    story_path = video_dir / "story.md"
    if not story_path.is_file():
        print(f"story.md ontbreekt in {video_dir}", file=sys.stderr)
        return 3
    try:
        parsed = story.parse(story_path.read_text(encoding="utf-8"))
    except story.StoryError as error:
        where = f" stap {error.step}" if error.step else ""
        print(f"regel 1{where}: {error.message}")
        return 1
    except (OSError, UnicodeDecodeError) as error:
        print(f"story.md is niet te lezen: {error}", file=sys.stderr)
        return 3
    problems = story.check(parsed, fit_check=captions.fit_reason)
    record_path = video_dir / "record.py"
    if record_path.is_file():
        try:
            recorder.load_record(record_path)
        except recorder.RecordError as error:
            print(f"record.py: {error}")
            return 1
        problems.extend(recorder.compare(parsed))
    for problem in problems:
        print(_line(problem))
    return 1 if problems else 0


def main(argv: list[str] | None = None) -> int:
    args = build_parser().parse_args(argv)
    if not args.video_dir.is_dir():
        print(f"geen map: {args.video_dir}", file=sys.stderr)
        return 2
    if args.command == "check":
        return command_check(args.video_dir)
    return 3


if __name__ == "__main__":
    sys.exit(main())
