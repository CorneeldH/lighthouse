export function pick(n, flag) {
  if (n > 0) {
    if (flag) {
      return "positive-flag";
    }
    while (n > 10) {
      n -= 1;
      if (n % 2 === 0 || flag) {
        return "even";
      }
    }
    return "positive";
  }
  return "other";
}
