// The runner of lighthouse complexity check for a Node root: one eslint run that measures
// complexity, cognitive complexity and the lighthouse/repeated-strings rule. It runs in the Node
// root with the eslint of the measurement set in --measure-dir, never with the linter or the
// config of the repository, and prints eslint's JSON on stdout. With --files <list.json> it measures
// only those files (relative to the root: what git tracks or does not ignore); without it, it walks
// the root. Any failure exits 2.
import { readFileSync } from "node:fs";
import { createRequire } from "node:module";
import { pathToFileURL } from "node:url";
import path from "node:path";

process.on("uncaughtException", (error) => {
  console.error(String(error?.message ?? error).split("\n")[0]);
  process.exit(2);
});

const arg = (name) => {
  const i = process.argv.indexOf(name);
  return i === -1 ? undefined : process.argv[i + 1];
};
const measureDir = arg("--measure-dir");
if (!measureDir) {
  console.error("usage: runner.mjs --measure-dir <dir>");
  process.exit(2);
}
const root = process.cwd();
// Resolve from the measurement set, so the modules are the pinned ones whatever the root has.
const req = createRequire(path.join(measureDir, "package.json"));
// A bare path breaks on Windows (a drive letter reads as a URL scheme); import() wants a file URL.
const load = async (id) => import(pathToFileURL(req.resolve(id)).href);
const unwrap = (m) => m.default ?? m;

const { ESLint } = await load("eslint");
const sonarjs = unwrap(await load("eslint-plugin-sonarjs"));
const tseslint = unwrap(await load("typescript-eslint"));
const rule = (await import(new URL("./repeated-strings.mjs", import.meta.url).href)).default;

const JS = "**/*.{js,jsx,mjs,cjs}";
const TS = "**/*.{ts,tsx,mts,cts}";
const eslint = new ESLint({
  cwd: root,
  overrideConfigFile: true,
  allowInlineConfig: false,
  // A root without any source is nothing to measure, not a failure of the run.
  errorOnUnmatchedPattern: false,
  // A listed file in an ignored directory is skipped without a warning.
  warnIgnored: false,
  overrideConfig: [
    { ignores: ["**/node_modules/**", "**/dist/**", "**/build/**", "**/coverage/**", "**/.next/**"] },
    // JSX in .js too: React and Expo write it there.
    { files: [JS], languageOptions: { parserOptions: { ecmaFeatures: { jsx: true } } } },
    { files: [TS], languageOptions: { parser: tseslint.parser } },
    {
      files: [JS, TS],
      plugins: { lighthouse: { rules: { "repeated-strings": rule } }, sonarjs },
      rules: {
        complexity: ["error", 10],
        "sonarjs/cognitive-complexity": ["error", 15],
        "lighthouse/repeated-strings": "error",
      },
    },
  ],
});
const listFile = arg("--files");
const files = listFile === undefined ? ["."] : JSON.parse(readFileSync(listFile, "utf8"));
const results = files.length === 0 ? [] : await eslint.lintFiles(files);
process.stdout.write(JSON.stringify(results.map((r) => ({ filePath: r.filePath, messages: r.messages }))));
