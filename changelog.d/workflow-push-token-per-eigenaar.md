---
type: added
---
De workflow-pusher kiest een token per repo-eigenaar uit `[dispatch.workflow_push.token_files]` in `host.toml`, zodat repo's van een persoon en van een organisatie elk een eigen fine-grained token gebruiken (#1128). Een eigenaar zonder regel gebruikt `token_file`. Een oudere binary weigert een `host.toml` met deze tabel.
