export function classify(n: number, flag: boolean): string {
  if (n > 0) {
    if (flag) {
      return "positive-flag";
    }
    for (let i = 0; i < n; i++) {
      if (i % 2 === 0 && flag) {
        return "even";
      }
    }
    return "positive";
  }
  return "other";
}
