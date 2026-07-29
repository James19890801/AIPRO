import { readFile, readdir } from "node:fs/promises";
import { extname, join, relative } from "node:path";

const root = process.cwd();
const contentRoots = [
  "apps/docs/content",
  "apps/web/features/landing/i18n",
  "packages/views/locales",
];
const uiRoots = [
  "apps/desktop/src/renderer",
  "apps/mobile/app",
  "apps/web/app",
  "apps/web/features/landing/components",
  "packages/views/onboarding",
];
const textExtensions = new Set([
  ".css",
  ".html",
  ".json",
  ".md",
  ".mdx",
  ".ts",
  ".tsx",
]);
const internalComponentNames =
  /Multica(?:Icon|Landing|Logo|Mark|Side)(?![A-Za-z0-9_])/g;

async function filesUnder(directory) {
  const absolute = join(root, directory);
  const entries = await readdir(absolute, { withFileTypes: true });
  const files = [];

  for (const entry of entries) {
    if (entry.name === "node_modules" || entry.name === ".next") continue;
    const path = join(absolute, entry.name);
    if (entry.isDirectory()) {
      files.push(...(await filesUnder(relative(root, path))));
    } else if (textExtensions.has(extname(entry.name))) {
      files.push(path);
    }
  }

  return files;
}

function lineNumber(text, index) {
  return text.slice(0, index).split("\n").length;
}

const violations = [];

for (const directory of contentRoots) {
  for (const file of await filesUnder(directory)) {
    const text = await readFile(file, "utf8");
    for (const pattern of [/Multica/g, /MCA-/g]) {
      for (const match of text.matchAll(pattern)) {
        violations.push(
          `${relative(root, file)}:${lineNumber(text, match.index)}`,
        );
      }
    }
  }
}

for (const directory of uiRoots) {
  for (const file of await filesUnder(directory)) {
    const text = (await readFile(file, "utf8")).replaceAll(
      internalComponentNames,
      "",
    );
    for (const pattern of [/Multica/g, /MCA-/g]) {
      for (const match of text.matchAll(pattern)) {
        violations.push(
          `${relative(root, file)}:${lineNumber(text, match.index)}`,
        );
      }
    }
  }
}

if (violations.length > 0) {
  console.error("AIPRO brand audit failed. Legacy visible branding found:");
  for (const violation of [...new Set(violations)]) {
    console.error(`- ${violation}`);
  }
  process.exit(1);
}

console.log("AIPRO brand audit passed.");
