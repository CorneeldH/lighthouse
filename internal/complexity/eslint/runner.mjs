// The runner of lighthouse complexity check for a Node root: one eslint run that measures
// complexity, cognitive complexity (with --cognitive) and the lighthouse/repeated-strings rule.
// It runs in the Node root and prints eslint's JSON on stdout. Exit 3 with one line on stderr
// means this eslint is too old for the runner; any other failure exits 2.
import { createRequire } from "node:module";
import { pathToFileURL } from "node:url";
import path from "node:path";

process.on("uncaughtException", (error) => {
  console.error(String(error?.message ?? error).split("\n")[0]);
  process.exit(2);
});

const MIN_ESLINT = "8.57";
const root = process.cwd();
// Resolve from the root's own package.json, so eslint and sonarjs are the modules of the adopter:
// the same sonarjs instance as in the adopter's config, no "Cannot redefine plugin".
const req = createRequire(path.join(root, "package.json"));
// A bare path breaks on Windows (a drive letter reads as a URL scheme); import() wants a file URL.
const load = async (id) => import(pathToFileURL(req.resolve(id)).href);

const eslintModule = await load("eslint");
if (typeof eslintModule.loadESLint !== "function") {
  console.error(`eslint ${eslintModule.ESLint?.version ?? "of unknown version"} is too old for the repeated-strings measurement: needs ${MIN_ESLINT} or newer`);
  process.exit(3);
}

const rule = (await import(new URL("./repeated-strings.mjs", import.meta.url).href)).default;
const lighthouse = { rules: { "repeated-strings": rule } };

const rules = { complexity: ["error", 10], "lighthouse/repeated-strings": "error" };
const plugins = { lighthouse };
if (process.argv.includes("--cognitive")) {
  const sonarModule = await load("eslint-plugin-sonarjs");
  plugins.sonarjs = sonarModule.default ?? sonarModule;
  rules["sonarjs/cognitive-complexity"] = ["error", 15];
}

const ESLintClass = await eslintModule.loadESLint();
const options = { cwd: root, allowInlineConfig: false };
if (ESLintClass.configType === "flat") {
  options.overrideConfig = [{ plugins, rules }];
} else {
  options.plugins = plugins;
  options.overrideConfig = { plugins: Object.keys(plugins), rules };
}
const results = await new ESLintClass(options).lintFiles(["."]);
process.stdout.write(JSON.stringify(results.map((r) => ({ filePath: r.filePath, messages: r.messages }))));
