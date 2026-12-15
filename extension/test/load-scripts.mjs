// Runs extension sources the way the browser does: as classic scripts that
// share one global scope. The given globals stand in for the browser's, so a
// test passes a fake `browser` or `chrome` here.
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import vm from "node:vm";

const srcDir = new URL("../src/", import.meta.url);

/**
 * Loads source files (paths relative to `src/`, in load order) into a fresh
 * global scope and returns a function that evaluates an expression in it.
 *
 * @param {string[]} files
 * @param {Record<string, unknown>} globals
 * @returns {(expression: string) => unknown}
 */
export function loadScripts(files, globals) {
  const context = vm.createContext({ ...globals });
  for (const file of files) {
    const url = new URL(file, srcDir);
    vm.runInContext(readFileSync(url, "utf8"), context, {
      filename: fileURLToPath(url),
    });
  }
  return (expression) => vm.runInContext(expression, context);
}
