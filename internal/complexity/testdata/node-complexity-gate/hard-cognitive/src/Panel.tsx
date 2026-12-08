// Panel nests seven branches: cognitive 1+2+...+7 = 28, above the hard limit of 25. A .tsx
// component, as an Expo app has them.
type Flags = { a: boolean; b: boolean; c: boolean; d: boolean; e: boolean; f: boolean; g: boolean };

export function Panel({ a, b, c, d, e, f, g }: Flags) {
  if (a) {
    if (b) {
      if (c) {
        if (d) {
          if (e) {
            if (f) {
              if (g) {
                return <p>seven</p>;
              }
            }
          }
        }
      }
    }
  }
  return <p>none</p>;
}
