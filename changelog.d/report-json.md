---
type: added
---
`lighthouse report --json` geeft het periodeverslag (periode, gemergde PR's, gesloten issues, open PR's, roadmap en mislukte geplande runs) als één regel JSON op stdout, uit hetzelfde bronmodel als de markdown. De sink is dan niet van belang en er wordt geen bestand geschreven; een uitgeschakeld verslag en een forgefout houden hun exitcode.
