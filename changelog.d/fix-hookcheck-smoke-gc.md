---
type: internal
---
De fixture van de hookcheck-tests zet `maintenance.auto` en `gc.auto` uit: een losgekoppelde `git maintenance run --auto` na de fixture-commit herpakte `.git/objects` tijdens `TestSmokeLeavesStateUntouched` (git 2.55).
