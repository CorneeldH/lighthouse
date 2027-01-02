import { plainText } from './plainText'

// The leading bold ID and the "*Kolom: <value>*" field are not part of the name.
const LEAD = /^\s*(?:\*\*[SN]\d+\*\*\s*)?(?:\*Kolom: [^*]+\*\s*)?/

// The short name of a direction point, for the overview: up to the first ":", else up to the first
// " (", or "." or ";" before a space or the end, else the whole text.
export function shortName(text: string): string {
  const plain = plainText(text.replace(LEAD, '')).replace(/\s+/g, ' ').trim()
  const colon = plain.indexOf(':')
  if (colon >= 0) return plain.slice(0, colon)
  const end = plain.search(/ \(|[.;](?= |$)/)
  return end < 0 ? plain : plain.slice(0, end)
}
