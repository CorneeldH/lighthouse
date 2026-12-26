// The runner of lighthouse complexity check for a Node root: one eslint run that measures
// complexity, cognitive complexity and the lighthouse/repeated-strings rule. It runs in the Node
// root with the eslint of the measurement set in --measure-dir, never with the linter or the
// config of the repository, and prints eslint's JSON on stdout. Any failure exits 2.
import { createRequire } from "node:module";
import { pathToFileURL } from "node:url";
import path from "node:path";

process.on("uncaughtException", (error) => {
  console.error(String(error?.message ?? error).split("\n")[0]);
  process.exit(2);
});

const flag = process.argv.indexOf("--measure-dir");
const measureDir = flag === -1 ? undefined : process.argv[flag + 1];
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
const results = await eslint.lintFiles(["."]);
process.stdout.write(JSON.stringify(results.map((r) => ({ filePath: r.filePath, messages: r.messages }))));
