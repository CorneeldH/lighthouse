// classify has 10 branches in a row: cyclomatic 11, above the counter threshold of 10.
export function classify(n: number): number {
  let total = 0;
  if (n === 1) {
    total += 1;
  }
  if (n === 2) {
    total += 2;
  }
  if (n === 3) {
    total += 3;
  }
  if (n === 4) {
    total += 4;
  }
  if (n === 5) {
    total += 5;
  }
  if (n === 6) {
    total += 6;
  }
  if (n === 7) {
    total += 7;
  }
  if (n === 8) {
    total += 8;
  }
  if (n === 9) {
    total += 9;
  }
  if (n === 10) {
    total += 10;
  }
  return total;
}
