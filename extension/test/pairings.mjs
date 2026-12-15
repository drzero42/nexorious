// Helpers for tests that drive Pairings through the sources loaded with
// loadScripts (pairing.js and what loads it).

/**
 * The stored Pairings, copied out of the scripts' realm so they compare with
 * plain objects.
 *
 * @param {(expression: string) => unknown} evaluate
 * @returns {Promise<{ normal: string[], private: string[] }>}
 */
export async function storedPairings(evaluate) {
  return JSON.parse(/** @type {string} */ (await evaluate("loadPairings().then(JSON.stringify)")));
}

/**
 * Pairs an origin the way the popup and the options page do: the user grants
 * the host permission, then the origin is paired.
 *
 * @param {(expression: string) => unknown} evaluate
 * @param {string} origin
 * @param {boolean} incognito
 */
export async function grantAndPair(evaluate, origin, incognito) {
  const granted = await evaluate(`requestAndPair(${JSON.stringify(origin)}, ${incognito})`);
  if (granted !== true) throw new Error(`pairing ${origin} was not granted`);
}
