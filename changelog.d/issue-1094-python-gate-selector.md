---
type: changed
---
The Python pack now sets `[test_gate] command` to `python3 .lighthouse/scripts/gate_python.py -- uv run pytest -q`, so the test gate runs only the tests that belong to the commit and skips a commit without Python. `init --upgrade` rewrites exactly the old default `uv run pytest -q` and shows old and new; a custom command stays untouched.
