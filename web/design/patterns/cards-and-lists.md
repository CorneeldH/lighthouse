# Pattern: cards and lists

## When

Showing more than one item. The choice is between a card per thing, a list, and a table.

## How

- **A card is one thing** (UI-17): a panel with its own title and its own content, such as one
  run, one question, or one panel of the controller. Use the shadcn `Card` from
  `src/components/ui/card.tsx`, on `surface-raised`, without a border or a shadow: the card separates from the page by its surface. A card inside a panel takes `surface`, a recess in
  the raised panel, as the Priorities cards do.
- **A list** for many items of the same kind: rows inside one card, separated by
  `outline-variant` or by space. Do not wrap each row in its own card.
- **A table** when the items share columns the reader compares (see [`data.md`](data.md)), and for
  a ranking.
- **Stacks with a meaning** (the *Doen* and *Denken* stacks): the meaning sits in the stack's header
  as a mark, a dot in `act-mark` or `think-mark` or an inked title, never as a tinted card or
  section (UI-03). The items in the stack are an ordinary list.
- A count next to a title is `neutral` (`neutral-container` with `on-neutral-container`), even
  when the items need attention: a count is not a call to action.
- Titles that may be long (issue titles, repo names, 40-character SHAs) wrap or clip with
  `truncate` and keep the full text in `title` (UI-20).

## Example from lighthouse

`Panel.tsx` is the card of the Controller tab: one panel, one subject (open questions, returned
issues, running runs). Inside it, `QuestionList.tsx` and `ReturnedList.tsx` are lists, not cards
per item. Today the panel carries a coloured icon tile from `tone.ts`; that tile is decoration and
becomes `neutral` (UI-22), and the count pill becomes `neutral`. The Backlog view in Priorities is
a ranking, so it is a table of rows.

## Rules touched

UI-02, UI-03, UI-17, UI-20, UI-22.

Sources: Material 3 cards and lists, the card guidance in the CEDA skill
`ontwerper-digitaal-product`; in our own words.
