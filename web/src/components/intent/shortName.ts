import { plainText } from './plainText'

// The leading bold ID and the column field ("*Kolom: <value>*") are not part of the text of a point.
const LEAD = /^\s*(?:\*\*[SN]\d+\*\*\s*)?(?:\*(?:Kolom|Column): [^*]+\*\s*)?/

// The text of a direction point as it is shown.
export function pointText(md: string): string {
  return plainText(md.replace(LEAD, ''))
}

// The short name of a direction point, for the overview: up to the first ":", else up to the first
// " (", or "." or ";" before a space or the end, else the whole text.
export function shortName(text: string): string {
  const plain = pointText(text).replace(/\s+/g, ' ').trim()
  const colon = plain.indexOf(':')
  if (colon >= 0) return plain.slice(0, colon)
  const end = plain.search(/ \(|[.;](?= |$)/)
  return end < 0 ? plain : plain.slice(0, end)
}
