// A text link is always underlined, in the link colour; hover thickens the line (UI-11).
export const LINK_CLASS = 'text-link underline underline-offset-2 decoration-1 hover:decoration-2'

// A human is at turn: the underline takes the act colour and is already 2px, so only hover
// at 3px shows a change. Merge after LINK_CLASS with `cn` so the thinner decoration classes drop.
export const HUMAN_TURN_CLASS = 'underline underline-offset-2 decoration-2 decoration-act-mark hover:decoration-[3px]'
