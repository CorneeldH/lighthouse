---
type: fixed
---
`lighthouse init --upgrade --labels --create-labels` creates the missing labels on the forge also when the upgrade diff is declined (no tty), as the help says: the flag is the approval for the labels. This holds when the label taxonomy is already in the repository.
