// A fake of the browser API that `api` (src/browser-api.js) resolves to.
// Tests build one with createFakeBrowser, hand it to loadScripts as `browser`
// (Firefox) or `chrome`, and drive it: fire an event with `dispatch`, or seed
// and inspect `storage`, `permissions`, `scripting`, `tabs` and `windows`. Add
// the namespaces a test needs as it needs them; keep each as small as the code
// under test requires.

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

/** An in-memory storage area with the promise API both browsers offer. */
class FakeStorageArea {
  /** @type {Map<string, unknown>} */
  #items = new Map();

  /** @param {string | string[]} keys */
  async get(keys) {
    /** @type {Record<string, unknown>} */
    const result = {};
    for (const key of [keys].flat()) {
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

  /** Empties the area, as the browser does to `storage.session` on restart. */
  clear() {
    this.#items.clear();
  }
}

/**
 * Whether a match pattern of the form `scheme://host/*` (or `*://host/*`)
 * matches a URL. The helper uses no other form.
 *
 * @param {string} pattern
 * @param {string} url
 */
function matches(pattern, url) {
  const [, scheme, host] = /** @type {RegExpMatchArray} */ (pattern.match(/^([^:]+):\/\/([^/]+)\/\*$/));
  const { protocol, hostname } = new URL(url);
  return (scheme === "*" ? ["http:", "https:"] : [`${scheme}:`]).includes(protocol) && hostname === host;
}

/**
 * `permissions`: `granted` holds the host permissions the helper has, and
 * `answer` is what the user says to the next `request`.
 */
class FakePermissions {
  /** @type {Set<string>} */
  granted = new Set();
  answer = true;

  /** @param {{ origins?: string[] }} permissions */
  async request({ origins = [] }) {
    if (!this.answer) return false;
    for (const origin of origins) this.granted.add(origin);
    return true;
  }

  /** @param {{ origins?: string[] }} permissions */
  async remove({ origins = [] }) {
    for (const origin of origins) this.granted.delete(origin);
    return true;
  }
}

/**
 * `scripting`: `registered` holds the registered content scripts by id, and
 * `injected` records each `executeScript` call. Like Chrome, registering an id
 * twice or unregistering an unknown id rejects.
 */
class FakeScripting {
  /** @type {Map<string, { id: string, matches: string[], js: string[] }>} */
  registered = new Map();
  /** @type {{ tabId: number, files: string[] }[]} */
  injected = [];

  /** @param {{ ids?: string[] }} [filter] */
  async getRegisteredContentScripts({ ids } = {}) {
    return [...this.registered.values()]
      .filter((script) => !ids || ids.includes(script.id))
      .map((script) => structuredClone(script));
  }

  /** @param {{ id: string, matches: string[], js: string[] }[]} scripts */
  async registerContentScripts(scripts) {
    for (const { id } of scripts) {
      if (this.registered.has(id)) throw new Error(`Duplicate script ID '${id}'`);
    }
    for (const script of scripts) this.registered.set(script.id, structuredClone(script));
  }

  /** @param {{ ids: string[] }} filter */
  async unregisterContentScripts({ ids }) {
    for (const id of ids) {
      if (!this.registered.has(id)) throw new Error(`Nonexistent script ID '${id}'`);
    }
    for (const id of ids) this.registered.delete(id);
  }

  /** @param {{ target: { tabId: number }, files: string[] }} injection */
  async executeScript({ target, files }) {
    this.injected.push({ tabId: target.tabId, files: [...files] });
    return [];
  }
}

/** `tabs`: `list` holds the open tabs. */
class FakeTabs {
  /** @type {{ id: number, url: string, incognito: boolean }[]} */
  list = [];

  /** @param {{ url?: string }} query */
  async query({ url }) {
    return this.list.filter((tab) => !url || matches(url, tab.url)).map((tab) => ({ ...tab }));
  }
}

/** `windows`: `list` holds the open windows; a test fires `onRemoved` itself. */
class FakeWindows {
  /** @type {{ id: number, incognito: boolean }[]} */
  list = [];
  /** @type {FakeEvent<[number]>} */
  onRemoved = new FakeEvent();

  async getAll() {
    return this.list.map((window) => ({ ...window }));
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
      id: "helper@test",
      getManifest: () => structuredClone(manifest),
      /** @type {FakeEvent<[{ reason: string }]>} */
      onInstalled: new FakeEvent(),
      /** @type {FakeEvent<[]>} */
      onStartup: new FakeEvent(),
      /** @type {FakeEvent<[unknown, chrome.runtime.MessageSender, (response: unknown) => void]>} */
      onMessage: new FakeEvent(),
    },
    storage: {
      local: new FakeStorageArea(),
      session: new FakeStorageArea(),
    },
    permissions: new FakePermissions(),
    scripting: new FakeScripting(),
    tabs: new FakeTabs(),
    windows: new FakeWindows(),
  };
}
