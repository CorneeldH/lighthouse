export type Rgb = [number, number, number]

const HEX = /^#([0-9a-f]{3}|[0-9a-f]{6})$/i
const OKLCH = /^oklch\(\s*([\d.]+)(%?)\s+([\d.]+)\s+([\d.]+)(?:deg)?\s*(?:\/\s*[\d.%]+\s*)?\)$/i

function parseHex(value: string): Rgb | null {
  const m = HEX.exec(value)
  if (!m) return null
  const h = m[1].length === 3 ? [...m[1]].map((c) => c + c).join('') : m[1]
  const n = parseInt(h, 16)
  return [(n >> 16) & 255, (n >> 8) & 255, n & 255]
}

function encode(linear: number): number {
  const c = Math.min(1, Math.max(0, linear))
  const s = c <= 0.0031308 ? 12.92 * c : 1.055 * c ** (1 / 2.4) - 0.055
  return Math.round(s * 255)
}

function parseOklch(value: string): Rgb | null {
  const m = OKLCH.exec(value)
  if (!m) return null
  const l = m[2] ? parseFloat(m[1]) / 100 : parseFloat(m[1])
  const c = parseFloat(m[3])
  const h = (parseFloat(m[4]) * Math.PI) / 180
  const a = c * Math.cos(h)
  const b = c * Math.sin(h)
  const l_ = (l + 0.3963377774 * a + 0.2158037573 * b) ** 3
  const m_ = (l - 0.1055613458 * a - 0.0638541728 * b) ** 3
  const s_ = (l - 0.0894841775 * a - 1.291485548 * b) ** 3
  return [
    encode(4.0767416621 * l_ - 3.3077115913 * m_ + 0.2309699292 * s_),
    encode(-1.2684380046 * l_ + 2.6097574011 * m_ - 0.3413193965 * s_),
    encode(-0.0041960863 * l_ - 0.7034186147 * m_ + 1.707614701 * s_),
  ]
}

// Parses #rgb, #rrggbb and oklch() to sRGB channels (0-255); anything else throws.
export function parseColor(value: string): Rgb {
  const v = value.trim()
  const rgb = parseHex(v) ?? parseOklch(v)
  if (!rgb) throw new Error(`cannot parse colour "${value}"`)
  return rgb
}

function luminance(value: string): number {
  const ch = parseColor(value).map((v) => {
    const c = v / 255
    return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4
  })
  return 0.2126 * ch[0] + 0.7152 * ch[1] + 0.0722 * ch[2]
}

// WCAG contrast ratio of two colours.
export function contrastRatio(fg: string, bg: string): number {
  const [a, b] = [luminance(fg), luminance(bg)].sort((x, y) => y - x)
  return (a + 0.05) / (b + 0.05)
}
