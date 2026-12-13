export type Role = 'act' | 'think' | 'done' | 'wait' | 'error' | 'neutral'

const NEUTRAL = 'bg-surface-container-high text-on-surface-variant'

// The one place that turns a state role into classes (spec 5.2). A meaning is never colour alone:
// the caller always puts text or an icon with a name next to it (UI-04).
export function roleClass(role: Role): string {
  return role === 'neutral' ? NEUTRAL : `bg-${role}-container text-on-${role}-container`
}
