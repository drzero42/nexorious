// A fake of the browser API that `api` (src/browser-api.js) resolves to.
// Tests build one with createFakeBrowser, hand it to loadScripts as `browser`
// (Firefox) or `chrome`, and drive it: fire an event with `dispatch`, or seed
// and inspect `storage.local`. Add the namespaces a test needs as it needs
// them; keep each as small as the code under test requires.

/**
 * A browser event (`onInstalled`, `onMessage`, …) a test can fire.
 *
 * @template {unknown[]} A
 */
export class FakeEvent {
  /** @type {Set<(...args: A) => unknown>} */
  #listeners = new Set();

  /** @param {(...args: A) => unknown} listener */
  addListener(listener) {
    this.#listeners.add(listener);
  }

  /** @param {(...args: A) => unknown} listener */
  removeListener(listener) {
    this.#listeners.delete(listener);
  }

  /** @param {(...args: A) => unknown} listener */
  hasListener(listener) {
    return this.#listeners.has(listener);
  }

  /**
   * Calls every listener with the arguments, as the browser would, and
   * returns what each listener returned.
   *
   * @param {A} args
   */
  dispatch(...args) {
    return [...this.#listeners].map((listener) => listener(...args));
  }
}

/** An in-memory `storage.local` with the promise API both browsers offer. */
class FakeStorageArea {
  /** @type {Map<string, unknown>} */
  #items = new Map();

  /** @param {string | string[] | null} [keys] */
  async get(keys) {
    const wanted =
      keys == null ? [...this.#items.keys()] : [keys].flat();
    /** @type {Record<string, unknown>} */
    const result = {};
    for (const key of wanted) {
      if (this.#items.has(key)) result[key] = structuredClone(this.#items.get(key));
    }
    return result;
  }

  /** @param {Record<string, unknown>} items */
  async set(items) {
    for (const [key, value] of Object.entries(items)) {
      this.#items.set(key, structuredClone(value));
    }
  }

  /** @param {string | string[]} keys */
  async remove(keys) {
    for (const key of [keys].flat()) this.#items.delete(key);
  }

  async clear() {
    this.#items.clear();
  }
}

/**
 * Builds a fresh fake browser API. `manifest` is what
 * `runtime.getManifest()` returns.
 *
 * @param {{ manifest?: Record<string, unknown> }} [options]
 */
export function createFakeBrowser({ manifest = {} } = {}) {
  return {
    runtime: {
      getManifest: () => structuredClone(manifest),
      /** @type {FakeEvent<[{ reason: string }]>} */
      onInstalled: new FakeEvent(),
    },
    storage: {
      local: new FakeStorageArea(),
    },
  };
}
