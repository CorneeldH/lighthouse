// Local ESLint plugin: design-system rules UI-01, UI-08 and UI-09 (web/DESIGN.md).
// `classify` is pure and works per string value; the rule visitors only find the strings.

const PALETTE =
  '(?:red|amber|yellow|green|emerald|sky|blue|violet|purple|slate|gray|zinc|neutral|orange|rose|pink|indigo|cyan|teal|lime|fuchsia|stone)-\\d+|white|black'
const COLOUR_PREFIX =
  'bg|text|border|ring|fill|stroke|from|to|via|outline|divide|shadow|decoration|accent|caret'
const COLOUR_FN = '(?:rgba?|hsla?|oklch|oklab|lab|lch|hwb|color-mix)\\('

const PALETTE_CLASS = new RegExp(`^(?:${COLOUR_PREFIX})-(?:${PALETTE})(?:/.+)?$`)
const COLOUR_LITERAL = new RegExp(`#[0-9a-f]{3,8}\\b|\\b${COLOUR_FN}`, 'i')
const ARBITRARY_SCALE = /^(?:rounded(?:-[a-z]{1,2})?|p[xytrblse]?|gap(?:-[xy])?)-\[/
const SHADOW = /^shadow(?:-(?:2xs|xs|sm|md|lg|xl|2xl|inner|none|\[.*))?$/

const MESSAGES = {
  'UI-01': (m) => `[UI-01] loose colour \`${m}\`; use a token from web/src/styles/tokens.css`,
  'UI-08': (m) => `[UI-08] arbitrary radius or spacing \`${m}\`; use the scale from web/DESIGN.md`,
  'UI-09': (m) => `[UI-09] shadow \`${m}\`; depth comes from surface levels (web/DESIGN.md)`,
}

const SLOT_ATTRIBUTES = new Set(['fill', 'stroke', 'color', 'stopColor'])
const SLOT_STYLE_KEY = /^(?:color|background|fill|stroke|stopColor|accentColor|caretColor)$|Color$/
const ALLOWED_SLOT_VALUE = /^(?:var\(--[\w-]+(?:\s*,.*)?\)|currentColor|none|transparent|url\(#[^)]+\))$/i
const SHADOW_OK_PATH = /(?:^|\/)src\/components\/ui\/(?:popover|dialog|dropdown-menu|select|tooltip)\.tsx$/

// Index just after the last `:` outside square brackets (so `[&>svg]:` and `group-hover/x:` count as variants).
function variantEnd(token) {
  let depth = 0
  let end = 0
  for (let i = 0; i < token.length; i++) {
    const c = token[i]
    if (c === '[') depth++
    else if (c === ']') depth--
    else if (c === ':' && depth === 0) end = i + 1
  }
  return end
}

// Drop all `variant:` prefixes and the `!` modifier.
function utility(token) {
  return token.slice(variantEnd(token)).replace(/^!|!$/g, '')
}

function ruleOf(token) {
  const u = utility(token)
  if (PALETTE_CLASS.test(u) || COLOUR_LITERAL.test(u)) return 'UI-01'
  if (ARBITRARY_SCALE.test(u)) return 'UI-08'
  if (SHADOW.test(u)) return 'UI-09'
  return null
}

export function classify(text) {
  const found = []
  for (const token of text.split(/\s+/)) {
    const rule = token ? ruleOf(token) : null
    if (rule) found.push({ rule, match: token })
  }
  return found
}

function isAllowedSlotValue(value) {
  return ALLOWED_SLOT_VALUE.test(value.trim())
}

// The colour slot a string literal sits in, if any: an svg/colour JSX attribute or a style colour property.
function inSlot(node) {
  const parent = node.parent
  if (parent.type === 'JSXExpressionContainer') return parent.parent.type === 'JSXAttribute' && SLOT_ATTRIBUTES.has(parent.parent.name.name)
  if (parent.type === 'JSXAttribute') return SLOT_ATTRIBUTES.has(parent.name.name)
  if (parent.type !== 'Property' || parent.value !== node) return false
  return isStyleProperty(parent)
}

function isStyleProperty(property) {
  const key = property.key
  const name = key.type === 'Identifier' ? key.name : key.value
  if (!SLOT_STYLE_KEY.test(String(name))) return false
  const container = property.parent.parent
  return container.type === 'JSXExpressionContainer' && container.parent.name?.name === 'style'
}

function check(context, node, text) {
  const exempt = SHADOW_OK_PATH.test(context.filename.replaceAll('\\', '/'))
  for (const { rule, match } of classify(text)) {
    if (rule === 'UI-09' && exempt) continue
    context.report({ node, message: MESSAGES[rule](match) })
  }
}

function checkLiteral(context, node) {
  if (typeof node.value !== 'string') return
  if (!inSlot(node)) return check(context, node, node.value)
  if (!isAllowedSlotValue(node.value)) {
    context.report({ node, message: MESSAGES['UI-01'](node.value) })
  }
}

const rule = {
  meta: {
    type: 'suggestion',
    schema: [],
    docs: { description: 'UI-01, UI-08 and UI-09: loose colours, arbitrary scale values and shadows' },
  },
  create(context) {
    return {
      Literal: (node) => checkLiteral(context, node),
      TemplateElement: (node) => check(context, node, node.value.cooked ?? ''),
    }
  },
}

export default { rules: { 'no-loose-style': rule } }
