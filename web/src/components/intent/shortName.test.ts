// Class: pure-logic (the short name of a direction point). At risk: the text the overview shows.
import { describe, expect, it } from 'vitest'
import { pointText, shortName } from './shortName'

// The first lines of the points as they stand in docs/developer/strategie.md and areas/server.md.
const S3 = `**S3** *Kolom: taste* Een tweede database naast \`lighthouse.db\`
  ([romp van serve](https://github.com/CorneeldH/lighthouse/pull/76),
  [M2](https://github.com/CorneeldH/lighthouse/pull/123)).`
const SERVER_N1 = `**N1** Een tweede database of Postgres naast SQLite
  ([romp van serve](https://github.com/CorneeldH/lighthouse/pull/76),
  [M1](https://github.com/CorneeldH/lighthouse/milestone/2)).`
const S1 = `**S1** *Kolom: intent* Productmonitoring: gebruik, tevredenheid en product-SLO's blijven bij het ontwikkelde
  product; lighthouse meet zijn eigen leverproces.`

describe('shortName', () => {
  it.each([
    ['S3 of the strategy', S3, 'Een tweede database naast lighthouse.db'],
    ['N1 of area server', SERVER_N1, 'Een tweede database of Postgres naast SQLite'],
    ['S1 of the strategy', S1, 'Productmonitoring'],
    ['a full stop before a space', 'Corneel. En meer', 'Corneel'],
    ['a semicolon at the end', 'Eerst dit;', 'Eerst dit'],
    ['no separator', 'Een derde forge naast GitHub', 'Een derde forge naast GitHub'],
    ['underscores in code', 'Het label `needs_action` weghalen', 'Het label needs_action weghalen'],
    ['an empty text', '', ''],
  ])('%s', (_name, text, want) => {
    expect(shortName(text)).toBe(want)
  })
})

describe('pointText', () => {
  it.each([
    ['a Dutch column field', '*Kolom: taste* Vertrouwen **bouwen**.', 'Vertrouwen bouwen.'],
    ['an English column field', '*Column: intent* Ship it.', 'Ship it.'],
    ['a field further on', 'Eerst. *Kolom: taste*', 'Eerst. Kolom: taste'],
  ])('%s', (_name, md, want) => {
    expect(pointText(md)).toBe(want)
  })
})
