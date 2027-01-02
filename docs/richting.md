# Direction documents

A repository can keep three short documents that say where it is going: a **strategy**, a set of
**tenets** and one file per **area**. They record direction, never status: no dates, no issue lists,
no "in progress". The skills read them to judge whether new work fits, and `lighthouse direction
check` checks their shape.

They are optional. A repository that sets none of them notices nothing: `init` seeds nothing,
the skills skip the step silently and `lighthouse direction check` prints nothing and exits 0.

## The three documents

- **Strategy**: a diagnosis of the problem the product answers, the audiences in order of priority,
  the guiding policy, what is deliberately not done (*deliberately not*), what is deliberately left
  open (*deliberately open*) and one sentence on where the roadmap lives. A point in *deliberately
  not* has an ID in bold, `S1`, `S2`, ..., cited as `strategy/S1`; a point in *deliberately open*
  has `O1`, `O2`, ....
- **Tenets**: beliefs that make a decision faster, each in the form "X over Y" with an opposite
  that someone could reasonably choose, and at least two decisions as evidence. The order in the
  file is the precedence: when two tenets conflict, the higher one wins. A hard rule (a hook, a gate,
  `AGENTS.md`) always wins over a tenet. Cited as `tenet A`.
- **Areas**: one file per area label, named after the label without its prefix. Each has a crux (the
  one problem of the area), a leading policy and its deliberate no's with IDs `N1`, `N2`, ..., cited
  as `<area>/N1`. A no names the neighbour area with an arrow (`→ <area>`) when the work belongs
  there.

## Turn them on

Either of these opts the repository in:

- `lighthouse init --direction` (with `--upgrade` on a repository that already has lighthouse), or
- set one of `strategy`, `tenets` or `areas` under `[paths]` in `lighthouse.toml` and run
  `lighthouse init --upgrade`.

`init` then proposes the missing `[paths]` keys and seeds the missing documents from the templates of
the core package, on the diff and under the same approval as the rest. Details:

- Setting one `[paths]` key is enough: `init` adds the other two keys it misses.
- Without keys, the defaults are `docs/developer/strategie.md`, `docs/developer/uitgangspunten.md`
  and `docs/developer/areas/`. Set the keys yourself to put them elsewhere. A path must be relative
  and stay inside the repository.
- The area files come from the label taxonomy (`[paths] labels`): one file per label with the
  `[labels] area_prefix`, named after the label without the prefix (`area/api` gives `api.md`).
  Without a taxonomy or without area labels, `init` makes only the areas folder, with a
  `.gitkeep`, and with `--direction` prints one line saying why no area files were seeded.
- The headings of the seeded files are in your `[project] language` (English when it is not set).
  The templates carry guidance as HTML comments in English.

## `init` only seeds what is missing

An existing file is never overwritten, and the seeded files are yours: they are not in the
manifest, so `--upgrade` never touches them or reports them as changed. Once a repository has opted
in, every `lighthouse init --upgrade` prints, on stderr, one line for the documents that already exist:

```text
direction: 3 documents present
```

That is expected, not a problem. A document you delete is seeded again at the next `--upgrade`.

## Fill them in

Replace the placeholder text in each template and keep its headings. For the strategy and the area
files the check wants exactly those headings, in that order, and no other second-level heading; the
tenets file has one heading per tenet instead.

- Strategy: write the diagnosis as one paragraph, the audiences as a numbered list, three to five
  bullets of policy, and under *deliberately not* one bullet per deliberate no, each starting with a bold
  unique ID (`**S1** No hosted service: the tool runs where the code is.`). A dropped point keeps its
  ID out of use. Under *deliberately open* one bullet per question left open on purpose, with the
  condition under which it gets answered (`**O1** Which harness runs reviews: open until the review
  data shows a difference.`); an answered point keeps its ID out of use too.
- Tenets: one second-level heading per tenet, `## A. <X> over <Y>`, one sentence why, and an
  evidence line with at least two links to specs or milestones.
- Areas: a crux paragraph, three to five bullets of policy, and the no's with IDs `N1`... that name
  a neighbour area with an arrow when the work belongs there.

## What reads them

- `write-issue`: step 3f tests an issue that may go on the map against the tenets, the leading
  policy and the no's of its area and the strategy, and names the ID that carries the judgement.
  A milestone pitch names under *Problem / Opportunity* the crux of the areas it touches.
- `close-issue`: step 5 updates the near goal of an area only when its file has that heading. The
  seeded template has none and `lighthouse direction check` rejects it as an extra heading, so by
  default this step does nothing.
- The scheduled job `map-planned` reads the area files when it asks whether a planned issue belongs
  on the map.

Each skill skips the step silently when the key is not set.

Two readers show them to you:

- `lighthouse direction show` prints the strategy and one block per area: the first sentence of the
  diagnosis and of each crux, and every item in full with its ID. `--json` prints all of it. It says
  so when the repository has no direction documents.
- The *Intent* tab of `lighthouse serve` shows the strategy and the areas of one repository in the
  panel *Course*, read from the checkout on the machine that runs `serve`.

Both read the files as they are in the working tree, uncommitted changes included. Neither shows the
tenets.

## Check the shape

```text
lighthouse direction check
```

It prints each finding as `path:line: message`. It checks form only, never whether the content is
wise: the headings, the IDs (unique per file), the "X over Y" form and its evidence links, the
arrows to area labels, the column of every direction point (see [Columns](#columns)) and that every
relative link exists. Exit codes:

| Exit | Meaning |
| ---- | ------- |
| 0 | No finding, or the repository opted out (none of the three keys is set) |
| 1 | At least one finding |
| 3 | `COULD NOT CHECK`: no repository root, or an unparsable `lighthouse.toml` |

Once at least one key is set, a missing or unreadable document of the other two is a finding.

## Check the references in a spec or plan

```text
lighthouse direction refs <file>
```

It checks the direction IDs a spec or plan cites: `strategie/S<n>`, `<area> N<n>` or
`<area>/N<n>`, and `uitgangspunt <letter>`. An ID that does not exist, or a tenet that has lapsed,
is a finding printed as `path:line: message`; a direction path that is not set is reported as
skipped. It checks that the ID exists, never whether the work fits it: the reviewer judges that.
`review-spec` and `review-plan` run it before every round. It is not part of CI, because a spec
and a plan are gitignored work files. Exit codes: 0 no finding or skipped, 1 at least one finding,
3 `COULD NOT CHECK`.

## Columns

A direction point can say which column it stands in with a field `*Column: <value>*`, the value
being `intent`, `taste` or `context`. The label is in your language (`*Kolom: intent*` in Dutch;
`lighthouse headings column` prints it, and the check accepts every variant). Where the field goes:

- A strategy bullet (*policy*, *deliberately not*, *deliberately open*): right after its bold ID
  (`**S1** *Column: intent* No hosted service ...`); a bullet without an ID, such as a policy bullet,
  has it at the start.
- The field belongs where these lines say: one in the middle of a bullet is not at its start or
  after its ID, so the point is reported as having no column (`heeft geen kolom`).
- A tenet: on a line of its own under its `## A. <X> over <Y>` heading.
- An area: on a line under the `# Area: <name>` heading, before the first second-level heading.

The field turns on once any document carries one, see [Without columns](#without-columns). From
then on every point needs exactly one: no field, two fields or a value other than the three is a
finding. A lapsed tenet (`(vervallen)`) is exempt.

## Deliberately open

The strategy has one more section than before, *deliberately open* (`lighthouse headings
strategy_open`), between *deliberately not* and the roadmap. Each bullet starts with a bold ID
`O1`, `O2`, ..., unique in the file, and names the question and the condition under which it gets
answered. The check wants the heading in the strategy, in that place. The seeded template has it.

## Taste and context strategy

Two optional keys under `[paths]` point at a second and third strategy, one for the taste column
and one for the context column: `taste_strategy` and `context_strategy`. They have no default and
`init` seeds no file for them. They are read like `strategy`: the same headings, in that order,
and unique `S<n>` and `O<n>` IDs; a missing file is a finding once the key is set. They are
never column-checked: a point in such a strategy needs no field.

## Without columns

A repository where no point carries a column field gets no column finding, so an existing set of
documents keeps passing. Everything else still applies, *deliberately open* included.

## Transition

A strategy written before *deliberately open* existed lacks the heading, and the check reports it
with a hint that points here. Add `## Deliberately open` (or `## Bewust open` in Dutch) by hand
after *deliberately not*, with at least the ones you know as `**O1**` bullets. `init --upgrade`
never edits an existing strategy; it prints one line for the strategy (`paths.strategy`) when it lacks the heading:

```text
direction: docs/developer/strategie.md lacks ## Deliberately open; see docs/richting.md
```

To start with columns, add the field to every point in one commit: a half-filled set is a finding
for each point without one.

## The headings in your language

The check accepts the heading in every language variant. The keys are `strategy_diagnosis`,
`strategy_audience`, `policy`, `not_now`, `strategy_open`, `strategy_roadmap`, `area_crux`,
`tenet_over`, `tenet_evidence` and `column`. To see what one is in your language:

```text
lighthouse headings not_now
```

See also [Getting started](getting-started.md).
