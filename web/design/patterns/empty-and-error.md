# Pattern: empty and error

## When

A region that loaded but has nothing to show, and a region whose data could not be fetched or
rendered. Both happen on every panel and tab; neither may leave a blank area (UI-16).

## How

**Empty is onboarding.** Say what belongs here and what the reader can do next.

- One plain sentence naming the thing: "No open questions", "No trajectories".
- Then the next step, if there is one: what makes items appear, or where to look instead
  ("Runs show up here once the controller starts one").
- Text in `on-surface-variant` on the surface the region already has. An icon is fine; an
  illustration is not (UI-22).

**An error says what went wrong and what to do.**

- Name the cause in the reader's terms (the forge is not configured, the server cannot be reached),
  then the next step (set a token, start `lighthouse serve`, retry).
- Never only "Something went wrong" or a bare HTTP status.
- Put the message in an element with `role="alert"`, labelled with the `error` meaning: an
  `error-container` label with `on-error-container` text or an `error-mark` icon, always with the
  words next to it (UI-04). Do not tint the whole panel (UI-03).
- Keep what still works: an error in one panel does not hide the others, and data from an earlier
  successful fetch may stay visible next to the message.
- A tab that throws falls back to `TabErrorBoundary.tsx`, which must follow the same pattern.

## Example from lighthouse

`forgeErrorText` in `src/lib/api.ts` turns a failed request into a sentence with a cause and a
next step: a 503 becomes "Forge not configured — set GH_TOKEN, and --repo or [dispatch] repos in
host.toml", any other forge failure "Forge unreachable: …" with the detail and "— reload the page
to retry", and a network failure "Server unreachable — start `lighthouse serve` again, then reload
the page". `Panel.tsx` uses it as the default `errorText` and renders the result with
`role="alert"`. `EmptyState.tsx` renders an empty region as two lines, what belongs there and the
next step; `QuestionList.tsx`, `CleanupList.tsx`, the run blocks and the Priorities and Telemetry
tabs use it. `src/components/emptyError.test.tsx` checks both cases per panel and tab (UI-16).

## Rules touched

UI-03, UI-04, UI-16, UI-22.

Sources: the empty-state and error guidance in Material 3 and in the CEDA skill
`ontwerper-digitaal-product`; in our own words.
