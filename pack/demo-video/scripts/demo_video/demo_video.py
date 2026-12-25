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

# The `lighthouse config` keys the engine reads (the config reference lists this file as reader).
CONFIG_KEYS = ("demo_video.dir", "demo_video.voice_id", "demo_video.model_id")

COMMANDS = ("check", "voice", "record", "build", "verify")


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(prog="demo_video.py", description=__doc__)
    parser.add_argument("command", choices=COMMANDS)
    parser.add_argument("video_dir", type=Path)
    return parser


def main(argv: list[str] | None = None) -> int:
    build_parser().parse_args(argv)
    return 3


if __name__ == "__main__":
    sys.exit(main())
