// A fake of the browser API that `api` (src/browser-api.js) resolves to.
// Tests build one with createFakeBrowser, hand it to loadScripts as `browser`
// (Firefox) or `chrome`, and drive it: fire an event with `dispatch`, or seed
// and inspect `storage`, `cookies`, `permissions`, `scripting`, `tabs` and `windows`.
// Like the browser, the fake answers asynchronously: a test awaits `settle()`
// before it looks at what happened. Add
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

/**
 * Lets every pending promise, microtask and port message run, as the browser
 * would between two events.
 */
export async function settle() {
  for (let round = 0; round < 20; round++) await new Promise((resolve) => setImmediate(resolve));
}

/**
 * An in-memory storage area with the promise API both browsers offer. `set`
 * fires `storage.onChanged` as the browser does.
 */
class FakeStorageArea {
  /** @type {Map<string, unknown>} */
  #items = new Map();
  #areaName;
  /** @type {FakeEvent<[Record<string, { oldValue?: unknown, newValue?: unknown }>, string]>} */
  #onChanged;

  /**
   * @param {string} areaName
   * @param {FakeEvent<[Record<string, { oldValue?: unknown, newValue?: unknown }>, string]>} onChanged
   */
  constructor(areaName, onChanged) {
    this.#areaName = areaName;
    this.#onChanged = onChanged;
  }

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
    /** @type {Record<string, { oldValue?: unknown, newValue?: unknown }>} */
    const changes = {};
    for (const [key, value] of Object.entries(items)) {
      changes[key] = { oldValue: this.#items.get(key), newValue: structuredClone(value) };
      this.#items.set(key, structuredClone(value));
    }
    setImmediate(() => this.#onChanged.dispatch(structuredClone(changes), this.#areaName));
  }
}

/**
 * Whether a match pattern of the form `scheme://host/*` matches a URL. The
 * helper uses no other form.
 *
 * @param {string} pattern
 * @param {string} url
 */
function matches(pattern, url) {
  const { protocol, hostname } = new URL(url);
  return pattern === `${protocol}//${hostname}/*`;
}

/**
 * `permissions`: `granted` holds the host permissions the helper has,
 * `answer` is what the user says to the next `request`, and `requested`
 * records each `request` as it is called.
 */
class FakePermissions {
  /** @type {Set<string>} */
  granted = new Set();
  answer = true;

  /** @type {string[][]} each `request` call's origins */
  requested = [];

  /** @param {{ origins?: string[] }} permissions */
  async request({ origins = [] }) {
    this.requested.push([...origins]);
    if (!this.answer) return false;
    for (const origin of origins) this.granted.add(origin);
    return true;
  }

  /** @param {{ origins?: string[] }} permissions */
  async contains({ origins = [] }) {
    return origins.every((origin) => this.granted.has(origin));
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

/** @typedef {{ id: number, url: string, windowId?: number, cookieStoreId?: string, active?: boolean, status?: string }} FakeTab */

/**
 * `tabs`: `list` holds the open tabs, `created` each `create` call's
 * properties, `updated` each `update` call, and `sent` each `sendMessage`.
 * `remove` fires `onRemoved`, as the browser does.
 */
class FakeTabs {
  /** @type {FakeTab[]} */
  list = [];
  /** @type {Record<string, unknown>[]} */
  created = [];
  /** @type {{ tabId: number, properties: Record<string, unknown> }[]} */
  updated = [];
  /** @type {{ tabId: number, message: unknown, options?: unknown }[]} */
  sent = [];
  /** @type {FakeEvent<[number, Record<string, unknown>, FakeTab]>} */
  onUpdated = new FakeEvent();
  /** @type {FakeEvent<[number, { windowId?: number, isWindowClosing: boolean }]>} */
  onRemoved = new FakeEvent();
  #nextId = 100;

  /** @param {{ url?: string }} query */
  async query({ url }) {
    return this.list.filter((tab) => !url || matches(url, tab.url)).map((tab) => ({ ...tab }));
  }

  /** @param {number} tabId */
  async get(tabId) {
    const tab = this.list.find((open) => open.id === tabId);
    if (!tab) throw new Error(`Invalid tab ID: ${tabId}`);
    return { ...tab };
  }

  /** @param {{ url: string, windowId?: number, cookieStoreId?: string, active?: boolean }} properties */
  async create(properties) {
    this.created.push(structuredClone(properties));
    const tab = { ...structuredClone(properties), id: this.#nextId++ };
    this.list.push(tab);
    return { ...tab };
  }

  /**
   * @param {number} tabId
   * @param {Record<string, unknown>} properties
   */
  async update(tabId, properties) {
    const tab = this.list.find((open) => open.id === tabId);
    if (!tab) throw new Error(`Invalid tab ID: ${tabId}`);
    this.updated.push({ tabId, properties: structuredClone(properties) });
    Object.assign(tab, structuredClone(properties));
    return { ...tab };
  }

  /** @param {number} tabId */
  async remove(tabId) {
    const tab = this.list.find((open) => open.id === tabId);
    if (!tab) throw new Error(`Invalid tab ID: ${tabId}`);
    this.list = this.list.filter((open) => open !== tab);
    this.onRemoved.dispatch(tabId, { windowId: tab.windowId, isWindowClosing: false });
  }

  /**
   * @param {number} tabId
   * @param {unknown} message
   * @param {unknown} [options]
   */
  async sendMessage(tabId, message, options) {
    if (!this.list.some((open) => open.id === tabId)) throw new Error(`Invalid tab ID: ${tabId}`);
    this.sent.push({ tabId, message: structuredClone(message), options: structuredClone(options) });
  }
}

/**
 * `windows`: `list` holds the open windows and `focused` each window
 * `update` focused. `remove` fires `onRemoved`, as the browser does.
 */
class FakeWindows {
  /** @type {{ id: number, url?: string, type?: string }[]} */
  list = [];
  /** @type {number[]} */
  focused = [];
  /** @type {FakeEvent<[number]>} */
  onRemoved = new FakeEvent();
  #nextId = 50;

  async getAll() {
    return this.list.map((window) => ({ ...window }));
  }

  /** @param {{ url: string, type?: string }} properties */
  async create({ url, type }) {
    const window = { id: this.#nextId++, url, type };
    this.list.push(window);
    return { ...window };
  }

  /**
   * @param {number} windowId
   * @param {{ focused?: boolean }} properties
   */
  async update(windowId, { focused }) {
    if (focused) this.focused.push(windowId);
    return { id: windowId };
  }

  /** @param {number} windowId */
  async remove(windowId) {
    if (!this.list.some((window) => window.id === windowId)) throw new Error(`Invalid window ID: ${windowId}`);
    this.list = this.list.filter((window) => window.id !== windowId);
    this.onRemoved.dispatch(windowId);
  }
}

/**
 * A cookie in the fake's jar. `storeId` defaults to "0" (Chrome's one store);
 * `partitionKey` marks a partitioned cookie; no `expirationDate` is a session
 * cookie.
 *
 * @typedef {{ name: string, value: string, domain: string, storeId?: string, expirationDate?: number, partitionKey?: { topLevelSite?: string } }} FakeCookie
 */

/**
 * `cookies`: `jar` holds the cookies and `queried` each `getAll` call's
 * filter. `getAll` honours `name`, `domain` (the domain or a subdomain of
 * it), `storeId` (Chrome's "0" when absent) and `partitionKey`: like the
 * browser, it leaves out partitioned cookies unless `partitionKey` is given.
 */
class FakeCookies {
  /** @type {FakeCookie[]} */
  jar = [];
  /** @type {Record<string, unknown>[]} */
  queried = [];
  /** @type {FakeEvent<[{ cookie: { name: string, domain: string, storeId: string }, removed: boolean }]>} */
  onChanged = new FakeEvent();

  /** @param {{ name?: string, domain?: string, storeId?: string, partitionKey?: object }} filter */
  async getAll(filter) {
    this.queried.push(structuredClone(filter));
    const { name, domain, storeId = "0", partitionKey } = filter;
    return this.jar
      .filter((cookie) => name === undefined || cookie.name === name)
      .filter((cookie) => {
        if (domain === undefined) return true;
        const host = cookie.domain.replace(/^\./, "");
        return host === domain || host.endsWith(`.${domain}`);
      })
      .filter((cookie) => (cookie.storeId ?? "0") === storeId)
      .filter((cookie) => partitionKey !== undefined || cookie.partitionKey === undefined)
      .map((cookie) => ({ storeId: "0", ...structuredClone(cookie) }));
  }
}

/**
 * One end of a `runtime.connect` port. A message posted on one end reaches
 * the other end's `onMessage` later, as a copy; disconnecting one end fires
 * the other end's `onDisconnect`, never its own.
 */
export class FakePort {
  /** @type {FakeEvent<[unknown, FakePort]>} */
  onMessage = new FakeEvent();
  /** @type {FakeEvent<[FakePort]>} */
  onDisconnect = new FakeEvent();
  connected = true;
  /** @type {FakePort} */
  other = this;

  /**
   * @param {string} name
   * @param {Partial<chrome.runtime.MessageSender>} [sender]
   */
  constructor(name, sender) {
    this.name = name;
    this.sender = sender;
  }

  /** @param {unknown} message */
  postMessage(message) {
    if (!this.connected) throw new Error("Attempt to postMessage on disconnected port");
    const other = this.other;
    const copy = structuredClone(message);
    setImmediate(() => {
      if (other.connected) other.onMessage.dispatch(copy, other);
    });
  }

  disconnect() {
    if (!this.connected) return;
    this.connected = false;
    this.other.connected = false;
    const other = this.other;
    setImmediate(() => other.onDisconnect.dispatch(other));
  }
}

/**
 * A connected pair of ports: the first end is the one `runtime.connect`
 * returns, the second the one `runtime.onConnect` gets, carrying the sender.
 *
 * @param {string} name
 * @param {Partial<chrome.runtime.MessageSender>} [sender]
 */
function portPair(name, sender) {
  const connecting = new FakePort(name);
  const connected = new FakePort(name, sender);
  connecting.other = connected;
  connected.other = connecting;
  return { connecting, connected };
}

/**
 * Builds a fresh fake browser API. `manifest` is what
 * `runtime.getManifest()` returns.
 *
 * @param {{ manifest?: Record<string, unknown> }} [options]
 */
export function createFakeBrowser({ manifest = {} } = {}) {
  /** @type {FakeEvent<[Record<string, { oldValue?: unknown, newValue?: unknown }>, string]>} */
  const storageChanged = new FakeEvent();
  /** @type {FakeEvent<[FakePort]>} */
  const onConnect = new FakeEvent();
  /** @type {FakePort[]} */
  const connections = [];
  return {
    runtime: {
      id: "helper@test",
      getManifest: () => structuredClone(manifest),
      /** @param {string} path */
      getURL: (path) => `moz-extension://helper/${path}`,
      /**
       * Connects from a content script: the test holds the other end, in
       * `connections`.
       *
       * @param {{ name: string }} info
       */
      connect({ name }) {
        const { connecting, connected } = portPair(name);
        connections.push(connected);
        return connecting;
      },
      connections,
      /**
       * What the background answers a content script's `sendMessage`; a test
       * replaces it.
       *
       * @type {(message: unknown) => unknown}
       */
      answerMessage: () => undefined,
      /** @param {unknown} message */
      async sendMessage(message) {
        return structuredClone(this.answerMessage(structuredClone(message)));
      },
      /**
       * Connects to the background from a sender, as a content script would,
       * and returns the content script's end.
       *
       * @param {string} name
       * @param {Partial<chrome.runtime.MessageSender>} sender
       */
      connectFrom(name, sender) {
        const { connecting, connected } = portPair(name, { id: "helper@test", ...structuredClone(sender) });
        onConnect.dispatch(connected);
        return connecting;
      },
      onConnect,
      /** @type {FakeEvent<[{ reason: string }]>} */
      onInstalled: new FakeEvent(),
      /** @type {FakeEvent<[unknown, chrome.runtime.MessageSender, (response: unknown) => void]>} */
      onMessage: new FakeEvent(),
    },
    storage: {
      local: new FakeStorageArea("local", storageChanged),
      onChanged: storageChanged,
    },
    cookies: new FakeCookies(),
    permissions: new FakePermissions(),
    scripting: new FakeScripting(),
    tabs: new FakeTabs(),
    windows: new FakeWindows(),
  };
}
