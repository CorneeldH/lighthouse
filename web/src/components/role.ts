export type Role = 'act' | 'think' | 'done' | 'wait' | 'error' | 'neutral'

// Every class is written out in full: Tailwind finds classes by scanning the source for whole
// names, so a name built at runtime (`bg-${role}-container`) would generate no CSS.
const ROLE_CLASS: Record<Role, string> = {
  act: 'bg-act-container text-on-act-container',
  think: 'bg-think-container text-on-think-container',
  done: 'bg-done-container text-on-done-container',
  wait: 'bg-wait-container text-on-wait-container',
  error: 'bg-error-container text-on-error-container',
  neutral: 'bg-surface-container-high text-on-surface-variant',
}

// The one place that turns a state role into classes (spec 5.2). A meaning is never colour alone:
// the caller always puts text or an icon with a name next to it (UI-04).
export function roleClass(role: Role): string {
  return ROLE_CLASS[role]
}
