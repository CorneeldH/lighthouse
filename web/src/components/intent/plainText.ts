// Markdown of the direction documents as plain text: a link shows its text, code and emphasis lose
// their marks. No renderer: this is the only markdown the panel meets.
const LINK = /\[([^\]]*)\]\([^)]*\)/g
const CODE = /`([^`]*)`/g
const EMPHASIS = [/\*\*(?=\S)(.+?)(?<=\S)\*\*(?!\*)/g, /\*(?=[^\s*])([^*]*[^\s*])\*/g, /(?<!\w)_(?=\S)([^_]*[^\s_])_(?!\w)/g]

export function plainText(md: string): string {
  // Code is set aside first, so the marks inside it stay as written.
  const codes: string[] = []
  let text = md.replace(CODE, (_all, code: string) => `\u0000${codes.push(code) - 1}\u0000`).replace(LINK, '$1')
  for (const re of EMPHASIS) text = text.replace(re, '$1')
  // eslint-disable-next-line no-control-regex -- the placeholder of a code span
  return text.replace(/\u0000(\d+)\u0000/g, (_all, i: string) => codes[Number(i)] ?? '')
}
