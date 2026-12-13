export type Theme = 'light' | 'dark'
export type Token = { name: string; raw: string; light: string; dark: string; themed: boolean }

function stripComments(css: string): string {
  return css.replace(/\/\*[\s\S]*?\*\//g, '')
}

// Splits on commas outside parentheses.
function splitTopLevel(text: string): string[] {
  const parts: string[] = []
  let depth = 0
  let start = 0
  for (let i = 0; i < text.length; i++) {
    const ch = text[i]
    if (ch === '(') depth++
    else if (ch === ')') depth--
    else if (ch === ',' && depth === 0) {
      parts.push(text.slice(start, i).trim())
      start = i + 1
    }
  }
  parts.push(text.slice(start).trim())
  return parts
}

function toToken(name: string, raw: string): Token {
  const m = /^light-dark\(([\s\S]*)\)$/.exec(raw)
  const parts = m ? splitTopLevel(m[1]) : []
  if (parts.length === 2) return { name, raw, light: parts[0], dark: parts[1], themed: true }
  return { name, raw, light: raw, dark: raw, themed: false }
}

// Reads every `--name: value;` declaration; a later declaration of a name wins.
export function parseTokens(css: string): Map<string, Token> {
  const text = stripComments(css)
  const tokens = new Map<string, Token>()
  const decl = /(?:^|[;{}\s])(--[\w-]+)\s*:/g
  let m: RegExpExecArray | null
  while ((m = decl.exec(text))) {
    let depth = 0
    let i = decl.lastIndex
    for (; i < text.length; i++) {
      const ch = text[i]
      if (ch === '(') depth++
      else if (ch === ')') depth--
      else if ((ch === ';' && depth === 0) || ch === '}') break
    }
    const raw = text.slice(decl.lastIndex, i).trim()
    tokens.set(m[1], toToken(m[1], raw))
    decl.lastIndex = i
  }
  return tokens
}

const VAR = /^var\(\s*(--[\w-]+)\s*\)$/

// Resolves a token to its value for a theme, following var(--y) chains.
export function resolve(tokens: Map<string, Token>, name: string, theme: Theme): string {
  const seen = new Set<string>()
  let current = name.startsWith('--') ? name : `--${name}`
  for (;;) {
    if (seen.has(current)) throw new Error(`cycle in token chain at ${current}`)
    seen.add(current)
    const token = tokens.get(current)
    if (!token) throw new Error(`unknown token ${current}`)
    const value = token[theme]
    const ref = VAR.exec(value)
    if (!ref) return value
    current = ref[1]
  }
}
