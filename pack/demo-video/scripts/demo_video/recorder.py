"""The contract between `record.py` and the engine: names of parts, steps and frames.

`record.py` registers its parts and steps with the decorators `part` and `step`. `check` loads
it without a browser (`load_record`) and compares the registered names with `story.md`
(`compare`, rule 8). The recording itself is not here.

`record.py` must not do anything at load: only imports, functions, and constants. That is
checked on the syntax tree before the file runs, so a `print`, `open` or network call at the
top level is reported and never executed.
"""

import ast
import importlib.util
import sys
from collections.abc import Callable
from dataclasses import dataclass
from pathlib import Path

from story import Problem, Story

MODULE_NAME = "video_record"


class RecordError(Exception):
    """`record.py` cannot be loaded or breaks the contract."""


@dataclass(frozen=True)
class StepDecl:
    fn: Callable
    frames: list[str]


PARTS: dict[str, Callable] = {}
STEPS: dict[str, StepDecl] = {}


def part(name: str) -> Callable[[Callable], Callable]:
    """Register the function that puts the browser in the start state of a part."""

    def register(fn: Callable) -> Callable:
        if name in PARTS:
            raise RecordError(f"part {name!r} is registered twice")
        PARTS[name] = fn
        return fn

    return register


def step(name: str, frames: list[str] | tuple[str, ...] = ()) -> Callable[[Callable], Callable]:
    """Register the function that performs a step and returns the elements to frame."""

    def register(fn: Callable) -> Callable:
        if name in STEPS:
            raise RecordError(f"step {name!r} is registered twice")
        STEPS[name] = StepDecl(fn, list(frames))
        return fn

    return register


def _is_constant(node: ast.AST) -> bool:
    try:
        ast.literal_eval(node)
    except (ValueError, TypeError, SyntaxError, MemoryError, RecursionError):
        return False
    return True


def _decorator_ok(node: ast.expr) -> bool:
    """A decorator is a name or attribute, or a call of one with constant arguments."""
    if isinstance(node, ast.Call):
        arguments = [*node.args, *(k.value for k in node.keywords)]
        return _decorator_ok(node.func) and all(_is_constant(a) for a in arguments)
    if isinstance(node, ast.Attribute):
        return _decorator_ok(node.value)
    return isinstance(node, ast.Name)


def _top_level_problem(node: ast.stmt) -> str | None:
    if isinstance(node, ast.Import | ast.ImportFrom):
        return None
    if isinstance(node, ast.FunctionDef | ast.AsyncFunctionDef):
        if not all(_decorator_ok(d) for d in node.decorator_list):
            return "a decorator does more than name a function"
        defaults = [*node.args.defaults, *(d for d in node.args.kw_defaults if d is not None)]
        if not all(_is_constant(d) for d in defaults):
            return "a default value runs code"
        return None
    if isinstance(node, ast.Assign | ast.AnnAssign):
        value = node.value
        if value is not None and _is_constant(value):
            return None
        return "an assignment is not a constant"
    if isinstance(node, ast.Expr) and isinstance(node.value, ast.Constant):
        return None  # a docstring
    return "top-level code that is not an import, a function or a constant"


def _check_top_level(source: str, path: Path) -> None:
    try:
        tree = ast.parse(source, filename=str(path))
    except SyntaxError as error:
        raise RecordError(f"{path.name} line {error.lineno}: {error.msg}") from error
    for node in tree.body:
        reason = _top_level_problem(node)
        if reason:
            raise RecordError(
                f"{path.name} line {node.lineno}: {reason}; record.py must not run anything "
                "at load, only import, define functions and constants"
            )


def load_record(path: Path) -> None:
    """Load `record.py` as `video_record` and fill `PARTS` and `STEPS`; no browser starts."""
    PARTS.clear()
    STEPS.clear()
    path = Path(path)
    try:
        source = path.read_text(encoding="utf-8")
    except (OSError, UnicodeDecodeError) as error:
        raise RecordError(f"{path.name} cannot be read: {error}") from error
    _check_top_level(source, path)
    spec = importlib.util.spec_from_file_location(MODULE_NAME, path)
    if spec is None:
        raise RecordError(f"{path.name} cannot be loaded")
    module = importlib.util.module_from_spec(spec)
    sys.modules[MODULE_NAME] = module
    try:
        # Run the text that was just checked: the bytecode cache (keyed on mtime and size)
        # can serve an older record.py that was edited within the same second.
        exec(compile(source, str(path), "exec"), module.__dict__)  # noqa: S102
    except RecordError:
        sys.modules.pop(MODULE_NAME, None)
        raise
    except Exception as error:  # noqa: BLE001 - whatever record.py raises is a finding
        sys.modules.pop(MODULE_NAME, None)
        raise RecordError(f"{path.name} fails at load: {type(error).__name__}: {error}") from error


def compare(story: Story) -> list[Problem]:
    """Rule 8: steps and frames of `story.md` and `record.py` agree both ways.

    A step of kind `fault-notice` is an image of the engine and is not in `record.py`.
    """
    problems = []
    story_steps = {s.name: s for s in story.steps()}
    for name, item in story_steps.items():
        if item.kind == "fault-notice":
            continue
        declared = STEPS.get(name)
        if declared is None:
            problems.append(Problem(8, name, "the step is not in record.py"))
            continue
        wanted = {frame for frame, _label in item.frames}
        if wanted != set(declared.frames):
            message = (
                f"the frames differ: story.md has {sorted(wanted)}, "
                f"record.py has {sorted(declared.frames)}"
            )
            problems.append(Problem(8, name, message))
    problems.extend(
        Problem(8, name, "the step is not in story.md") for name in STEPS if name not in story_steps
    )
    return problems
