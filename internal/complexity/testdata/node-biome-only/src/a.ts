// Over complexity 10 and cognitive complexity 15, with "open" in three counted positions.
export function classify(state: string, n: number, flags: boolean[]): string {
  let out = "";
  for (const f of flags) {
    if (f) {
      if (n > 1) {
        if (state === "open") {
          out += "a";
        } else if (state === "open" || n > 5) {
          out += "b";
        } else {
          out += "c";
        }
      } else if (n < -1 && state !== "open") {
        out += "d";
      }
    } else {
      while (n > 0) {
        n -= 1;
        if (n % 2 === 0) {
          out += "e";
        }
      }
    }
  }
  return out;
}
