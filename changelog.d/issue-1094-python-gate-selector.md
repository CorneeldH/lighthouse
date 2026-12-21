---
type: changed
---
Het Python-pakket zet `[test_gate] command` op `python3 .lighthouse/scripts/gate_python.py -- uv run pytest -q`: de testgate draait alleen de tests die bij de commit horen, en slaat een commit zonder Python over. `init --upgrade` herschrijft precies de oude standaard `uv run pytest -q` en toont oud en nieuw; een eigen commando blijft staan.
