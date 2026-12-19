# Het rapport van `init --upgrade`

Een `init --upgrade` op een repo die al bij is, is kort: wat afwijkt blijft zichtbaar, de rest is
één regel. De laatste regel van de uitvoer is `No changes.`

- **Hookcheck.** Na init draait de hookcheck stil: een afwijking blijft een eigen regel (`FAIL`,
  met het aantal bevindingen), de rest wordt één regel
  `ok    N checks passed (hooks, registration, line endings)`. Is de smoke-stap overgeslagen, dan
  staat er `ok    N checks passed (registration, line endings)`. N telt onder meer
  deze checks, maar ook andere. `lighthouse check-hooks` zelf toont
  nog elke check,
  `internal/hookcheck/hookcheck_test.go:TestRunQuietPrintsOneSummaryLine`,
  `internal/hookcheck/hookcheck_test.go:TestRunQuietKeepsFailAndFindingCount`,
  `internal/hookcheck/hookcheck_test.go:TestRunNotQuietUnchanged`,
  `internal/cli/checkhooks_test.go:TestCheckHooksAfterInitIsQuiet` en
  `internal/cli/checkhooks_test.go:TestCheckHooksCommandIsNotQuiet`.
- **Pakkethints.** Passen meerdere pakketten niet geïnstalleerd, dan is er één regel
  `packages: <a>, <b> fit this repository but are not installed; add one with: lighthouse init --upgrade --pack <name>`.
  Eén pakket houdt zijn eigen hint met het pad waar het iets vond,
  `internal/initcmd/select_test.go:TestUpgradeFitHintsCollapseToOneLine` en
  `internal/initcmd/select_test.go:TestUpgradeSingleFitHintKeepsFoundPath`.
- **Secret-scan-blok.** Een ongewijzigd blok zegt niets; alleen `installed` en `removed` komen op
  stderr, `internal/initcmd/prepushhook_test.go:TestReconcilePrePushUnchangedIsSilent`. Zie
  [secret-scan.md](secret-scan.md).
- **`No changes.`** komt als laatste regel van de gecombineerde uitvoer en ontbreekt zodra
  het plan bestanden schrijft (het secret-scan-blok staat buiten het plan en laat `No changes.`
  bestaan),
  `internal/initcmd/initcmd_test.go:TestNoChangesIsLastLineOfCombinedOutput` en
  `internal/initcmd/initcmd_test.go:TestNoChangesAbsentWhenFilesChange`.

Niet aangepast: de regels `direction: … left as it is`, `glossary: … left as it is` en
`dependabot: … left as it is` blijven staan; ze zijn een eigen vervolg.
