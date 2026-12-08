# Error boundary per tab — implementatieplan

> **Voor agentic workers:** VERPLICHTE SUB-SKILL: gebruik superpowers:subagent-driven-development (aanbevolen) of superpowers:executing-plans om dit plan taak voor taak uit te voeren. Stappen gebruiken checkbox-syntax (`- [ ]`).

**Doel:** Een renderfout in één tab van `lighthouse serve` toont een melding op de plek van die tab, terwijl de tabbalk en de andere tabs bruikbaar blijven (#742).

**Architectuur:** Een klassecomponent `TabErrorBoundary` (React 19 kent nog geen hook hiervoor) wrapt de tabinhoud in `web/src/App.tsx`, onder `<Tabs>`. App geeft de boundary `key={tab}`: bij een tabwissel wordt de boundary opnieuw gemount en probeert de tab opnieuw te renderen. Geen wijziging in `main.tsx` of `Tabs.tsx`.

**Tech stack:** React 19, TypeScript, vitest 5 + jsdom + `@testing-library/react` (geen `user-event`, geen `jest-dom`: gebruik `fireEvent` en gewone `expect`).

**Spec:** geen; de acceptatiecriteria van #742 leggen het HOE vast.

## Globale randvoorwaarden

- UI-teksten in het Engels, zoals de rest van de UI (spec `2026-11-24-issue-379-telemetrie-ui-design.md`, regel 356-357). Artefacten (plan, commit, changelog-fragment is de uitzondering: bestaande fragmenten zijn Engels) volgen `[project] language`.
- Eén component per bestand in `web/src/components/`.
- Foutmelding krijgt `role="alert"` en de destructive-styling van `priorities/PrioritiesTab.tsx:160` (`text-sm font-medium text-destructive`).
- Geen element met `role="region"` + `id` toevoegen en de volgorde in `App.test.tsx:23` niet wijzigen.
- `web/src/api/` is gegenereerd: niet aanraken.
- Voorbereiding (eenmalig, vóór Taak 1): `web/node_modules` ontbreekt in een verse worktree. Activeer de Node-versie uit `web/.nvmrc` (`web/README.md:6-14`) en draai `cd web && npm ci`; zonder dat falen `npx vitest` en `npm run lint` met `not found`.
- Voor elke commit: `cd web && npm run lint && npm run typecheck && npm test` en `lighthouse imports check`.

## Review Focus

- Fout die geen `Error` is (`throw "tekst"`, `throw undefined`): de melding mag zelf niet crashen en toont een leesbare tekst.
- Fout in tab A, wissel naar B, weer terug naar A met inmiddels herstelde oorzaak: A rendert weer normaal (AC 3).
- Fout in `Header` of `UsagePanel` (boven de tabs) valt buiten de AC; niet wrappen.
- `console.error` van React is ruis in de test: stubben, en juist deze console-verwijzing blijft in de melding staan.

---

### Taak 1: `TabErrorBoundary`

**Bestanden:**
- Maak: `web/src/components/TabErrorBoundary.tsx`
- Test: `web/src/components/TabErrorBoundary.test.tsx`

**Interfaces:**
- Produceert: `export class TabErrorBoundary extends Component<{ children: ReactNode }, { hasError: boolean; error: unknown }>`; named export, geen default. State is `{ hasError: boolean; error: unknown }`; `hasError` is `false` zolang er niets misging; `static getDerivedStateFromError(error: unknown)` zet `hasError: true` en de fout (zo valt `throw null` niet samen met "geen fout").

- [ ] **Stap 1: schrijf de falende tests** in `TabErrorBoundary.test.tsx` (afterEach: `cleanup()` en `vi.restoreAllMocks()`; `vi.spyOn(console, 'error').mockImplementation(() => {})` in `beforeEach`). Hulpcomponent `Bomb({ message })` die `throw new Error(message)` gooit.
  - `it('shows the error message with a reload hint when a child throws')`: render `<TabErrorBoundary><Bomb message="kapot" /></TabErrorBoundary>`; verwacht `getByRole('alert')` met tekst die `kapot` bevat, `reload` (case-insensitive) en `console`.
  - `it('renders children untouched when nothing throws')`: render met `<p>ok</p>`; `getByText('ok')`, `queryByRole('alert')` is `null`.
  - `it('shows a readable message for a non-Error throw')`: kind gooit de string `'tekst'`; alert bevat `tekst`.
  - `it('shows a readable message for throw null')`: kind gooit `null`; alert aanwezig (geen leeg scherm).
  - `it('retries after remount')`: render `<TabErrorBoundary key="a"><Bomb/></TabErrorBoundary>`, `rerender` met `key="b"` en een niet-gooiend kind; alert is weg, kind zichtbaar.

- [ ] **Stap 2: draai ze, verwacht falen**: `cd web && npx vitest run src/components/TabErrorBoundary.test.tsx` → FAIL (module bestaat niet).

- [ ] **Stap 3: implementeer `TabErrorBoundary`** met `static getDerivedStateFromError(error: unknown): { hasError: true; error: unknown }`, en `render()` die bij `state.hasError` een `<div role="alert" className="text-sm font-medium text-destructive">` toont. Inhoud: de foutmelding (`error instanceof Error ? error.message : String(error)`), plus de zin "Reload the page to try again. See the browser console for the stack trace." Zonder fout: `this.props.children`. Gebruik `{ hasError: false, error: null }` als initiële state. Geen `componentDidCatch` nodig: React logt zelf naar `console.error`.

- [ ] **Stap 4: draai ze, verwacht slagen**: zelfde commando → PASS.

- [ ] **Stap 5: commit**: `feat(web): TabErrorBoundary voor renderfouten in één tab (#742)`.

---

### Taak 2: boundary in `App` + test dat de tabbalk blijft staan

**Bestanden:**
- Wijzig: `web/src/App.tsx:20-35`
- Test: `web/src/App.test.tsx`
- Maak: `changelog.d/issue-742-error-boundary-per-tab.md`

**Interfaces:**
- Verbruikt: `TabErrorBoundary` uit taak 1.

- [ ] **Stap 1: schrijf de falende test** in `App.test.tsx`. Mock `@/components/priorities/PrioritiesTab` met `vi.mock` zodat `PrioritiesTab` een gooiende component is (`throw new Error('priorities kapot')`); `vi.mock` is gehoist, dus gebruik een factory die de throw in de component zelf doet. Stub `console.error`. Hergebruik het patroon van de bestaande App-tests (`App.test.tsx:15-35`): `vi.stubGlobal('fetch', …)` met een nooit-resolvende promise en `QueryClientProvider` met `newQueryClient()`; zonder provider gooit `Header` meteen, zonder fetch-stub renderen Header/Panel eigen `role="alert"`-elementen. Laat de niet-gooiende mock een marker renderen (bijv. `<p>priorities ok</p>`). De mock werkt voor het hele bestand; laat hem daarom alleen gooien wanneer een module-variabele `let prioritiesBroken = false` aan staat (`vi.hoisted` voor die variabele), zodat bestaande tests onveranderd blijven.
  - `it('keeps the tab bar and other tabs when one tab throws')`: zet `prioritiesBroken = true`, `window.location.hash = '#priorities'`, render App. Verwacht: `getByRole('alert')` bevat `priorities kapot`; `getByRole('tab', { name: 'Telemetry' })` (controleer rol/naam tegen `Tabs.tsx`) is aanwezig; `fireEvent.click` op de Telemetry-tab toont de heading `Telemetry` en geen alert.
  - `it('retries the tab after switching away and back')`: zelfde start; klik Telemetry, zet `prioritiesBroken = false`, klik Priorities; geen alert meer én de marker `priorities ok` is zichtbaar. Reset hash en `prioritiesBroken` in `afterEach`.

- [ ] **Stap 2: draai, verwacht falen**: `cd web && npx vitest run src/App.test.tsx` → de nieuwe tests FAIL (geen alert; root unmount).

- [ ] **Stap 3: wijzig `App.tsx`**: wrap de bestaande ternary (regels 20-35) in `<TabErrorBoundary key={tab}>…</TabErrorBoundary>`, onder `<Tabs>`; geen andere wijziging, `Header` en `UsagePanel` blijven erbuiten. Voeg de import toe.

- [ ] **Stap 4: draai de volledige gate**: `cd web && npm run lint && npm run typecheck && npm test` → alles groen, inclusief de bestaande regio-volgorde-test.

- [ ] **Stap 5: changelog-fragment** `changelog.d/issue-742-error-boundary-per-tab.md`:
  ```
  ---
  type: fixed
  ---
  A render error in one tab of `lighthouse serve` now shows an error message in place of that tab instead of a blank page; the tab bar and the other tabs keep working (#742).
  ```
  Controleer dat `fixed` een geldig type is (`ls changelog.d`, `docs/releasing.md`); zo niet, neem het geldige type voor een bugfix.

- [ ] **Stap 6: check docs**: `grep -rn "TabErrorBoundary\|error boundary" docs/architecture`; alleen bijwerken als een architectuurdoc de webcomponenten op bestandsniveau beschrijft (`docs/architecture/server.md:34` noemt alleen `web/` als map: dan geen wijziging). Draai `lighthouse imports check`.

- [ ] **Stap 7: commit**: `feat(web): error boundary per tab in App (#742)`, inclusief changelog-fragment.
