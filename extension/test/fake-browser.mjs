// A fake of the browser API that `api` (src/browser-api.js) resolves to.
// Tests build one with createFakeBrowser, hand it to loadScripts as `browser`
// (Firefox) or `chrome`, and drive it: fire an event with `dispatch`, or seed
// and inspect `storage`, `cookies`, `permissions`, `scripting`, `tabs`,
// `windows` and (Firefox only) `webRequest`.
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

  removeAllListeners() {
    this.#listeners.clear();
  }
}

/**
 * Stops the scripts loaded against a fake browser from hearing its events, as
 * when the browser stops the background: every listener on every event is
 * dropped, and the browser's state (storage, permissions, …) stays.
 *
 * @param {object} browser
 */
export function removeAllListeners(browser) {
  const seen = new Set();
  /** @param {unknown} value */
  const visit = (value) => {
    if (typeof value !== "object" || value === null || seen.has(value)) return;
    seen.add(value);
    if (value instanceof FakeEvent) {
      value.removeAllListeners();
      return;
    }
    for (const child of Object.values(value)) visit(child);
  };
  visit(browser);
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

  /** @param {string | string[]} keys */
  async remove(keys) {
    /** @type {Record<string, { oldValue?: unknown, newValue?: unknown }>} */
    const changes = {};
    for (const key of [keys].flat()) {
      if (!this.#items.has(key)) continue;
      changes[key] = { oldValue: this.#items.get(key) };
      this.#items.delete(key);
    }
    if (Object.keys(changes).length > 0) {
      setImmediate(() => this.#onChanged.dispatch(structuredClone(changes), this.#areaName));
    }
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
 * records each `request` as it is called. With `answer` set to "later" a
 * `request` waits in `waiting` until the test calls `answerWaiting`. A grant
 * fires `onAdded`, unless `firesOnAdded` is false, as in Firefox.
 */
class FakePermissions {
  /** @type {Set<string>} */
  granted = new Set();
  /** @type {boolean | "later"} */
  answer = true;
  firesOnAdded = true;

  /** @type {string[][]} each `request` call's origins */
  requested = [];
  /** @type {{ origins: string[], resolve: (granted: boolean) => void }[]} the requests the user has not answered */
  waiting = [];
  /** @type {FakeEvent<[{ origins?: string[] }]>} */
  onAdded = new FakeEvent();

  /** @param {{ origins?: string[] }} permissions */
  request({ origins = [] }) {
    this.requested.push([...origins]);
    if (this.answer === "later") {
      return new Promise((resolve) => this.waiting.push({ origins: [...origins], resolve }));
    }
    const granted = this.answer;
    if (granted) this.#grant(origins);
    return Promise.resolve(granted);
  }

  /**
   * The user answers every waiting request. With `askerGone`, the page that
   * asked has closed (as Firefox closes the popup when the prompt takes
   * focus), so no request resolves: only the grant and `onAdded` remain.
   *
   * @param {boolean} granted
   * @param {{ askerGone?: boolean }} [options]
   */
  answerWaiting(granted, { askerGone = false } = {}) {
    const waiting = this.waiting;
    this.waiting = [];
    for (const { origins, resolve } of waiting) {
      if (granted) this.#grant(origins);
      if (!askerGone) resolve(granted);
    }
  }

  /** @param {string[]} origins */
  #grant(origins) {
    for (const origin of origins) this.granted.add(origin);
    if (this.firesOnAdded) setImmediate(() => this.onAdded.dispatch({ origins: [...origins] }));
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
  /**
   * The pages a `func` injection runs against, by tab id: the text of the
   * page's `<pre>`, if it has one, and the content of its
   * `<meta name="application-name">` (Nexorious's marker), if it has one.
   * A tab missing here refuses the injection, as Firefox's JSON viewer does.
   * The fake keeps, per page, the globals of the extension's script world and
   * the click listeners the injections add. `responses` holds what the page's
   * own site answers a `fetch` from the injection, by path; a path missing
   * there fails as a network error does, and `fetched` lists the paths asked.
   *
   * @type {Map<number, { pre?: string, applicationName?: string, world?: Record<string, unknown>, listeners?: ((event: unknown) => void)[], responses?: Record<string, { status: number, body: string }>, fetched?: string[] }>}
   */
  pages = new Map();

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

  /**
   * Injects files, recorded in `injected`, or runs a function in the tab's
   * page from `pages`. The function is rebuilt from its source, as the
   * browser serializes it, so it cannot reach the caller's variables.
   *
   * @param {{ target: { tabId: number }, files?: string[], func?: (...args: any[]) => unknown, args?: unknown[] }} injection
   */
  async executeScript({ target, files, func, args = [] }) {
    if (!func) {
      this.injected.push({ tabId: target.tabId, files: [...(files ?? [])] });
      return [];
    }
    const page = this.pages.get(target.tabId);
    if (!page) throw new Error("Missing host permission for the tab");
    const document = {
      /** @param {string} selector */
      querySelector: (selector) => {
        if (selector === "pre" && page.pre !== undefined) return { textContent: page.pre };
        if (selector === 'meta[name="application-name"]' && page.applicationName !== undefined) {
          const content = page.applicationName;
          return { getAttribute: (/** @type {string} */ name) => (name === "content" ? content : null) };
        }
        return null;
      },
    };
    /** @type {{ addEventListener: (type: string, listener: (event: unknown) => void) => void }} */
    const window = {
      addEventListener: (type, listener) => {
        if (type === "click") (page.listeners ??= []).push(listener);
      },
    };
    /** @param {string} path */
    const fetch = async (path) => {
      (page.fetched ??= []).push(path);
      const response = page.responses?.[path];
      if (!response) throw new TypeError("NetworkError when attempting to fetch resource.");
      return { status: response.status, text: async () => response.body };
    };
    page.world ??= {};
    // Like the browser, an injection that answers a promise answers what it resolves to.
    const result = await new Function("document", "window", "globalThis", "fetch", "args", `return (${func.toString()})(...args);`)(
      document,
      window,
      page.world,
      fetch,
      structuredClone(args),
    );
    return [{ frameId: 0, result: structuredClone(result) }];
  }

  /**
   * Clicks an anchor on a tab's page: each click listener an injection added
   * gets the event. Returns whether one prevented the default (the browser
   * following the link).
   *
   * @param {number} tabId
   * @param {string} href
   */
  click(tabId, href) {
    let prevented = false;
    let stopped = false;
    const event = {
      composedPath: () => [{ tagName: "SPAN", getAttribute: () => null }, anchorElement(href), { tagName: "BODY" }],
      preventDefault: () => {
        prevented = true;
      },
      stopImmediatePropagation: () => {
        stopped = true;
      },
    };
    for (const listener of this.pages.get(tabId)?.listeners ?? []) {
      if (stopped) break;
      listener(event);
    }
    return prevented;
  }
}

/**
 * An anchor element as a page script sees it.
 *
 * @param {string} href
 */
function anchorElement(href) {
  return { tagName: "A", getAttribute: (/** @type {string} */ name) => (name === "href" ? href : null) };
}

/** @typedef {{ id: number, url: string, windowId?: number, cookieStoreId?: string, active?: boolean, openerTabId?: number, lastAccessed?: number }} FakeTab */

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

  /**
   * Honours `url` and `active`; the fake has one window, so `currentWindow`
   * matches every tab.
   *
   * @param {{ url?: string, active?: boolean, currentWindow?: boolean }} query
   */
  async query({ url, active }) {
    return this.list
      .filter((tab) => (!url || matches(url, tab.url)) && (active === undefined || Boolean(tab.active) === active))
      .map((tab) => ({ ...tab }));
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
 * Whether a match pattern matches a URL, `*` standing for any run of
 * characters. Enough for the patterns the helper's rules name.
 *
 * @param {string} pattern
 * @param {string} url
 */
function globMatches(pattern, url) {
  const source = pattern.split("*").map((part) => part.replace(/[.+?^${}()|[\]\\]/g, "\\$&")).join(".*");
  return new RegExp(`^${source}$`).test(url);
}

/**
 * One response's `StreamFilter`, which a test feeds through `FakeWebRequest`'s
 * `load`: `written` holds the chunks the helper passed through, `closed`
 * whether it closed the filter.
 */
class FakeStreamFilter {
  /** @type {((event: { data: ArrayBuffer }) => void) | null} */
  ondata = null;
  /** @type {(() => void) | null} */
  onstop = null;
  /** @type {(() => void) | null} */
  onerror = null;
  /** @type {Uint8Array[]} */
  written = [];
  closed = false;

  /** @param {ArrayBuffer} data */
  write(data) {
    this.written.push(new Uint8Array(data));
  }

  close() {
    this.closed = true;
  }
}

/**
 * Firefox's `webRequest`, for the one use the helper has: a blocking
 * `onBeforeRequest` listener that filters a response's body. `listeners`
 * holds the registered listeners with their filter and extra info, and
 * `filtered` each `filterResponseData` call's request id. A test loads a page
 * with `load`, which runs the matching listeners and streams the body
 * through the filters they made.
 */
class FakeWebRequest {
  /**
   * @typedef {{ url: string, tabId: number, type: string, requestId: string }} RequestDetails
   * @typedef {{ urls: string[], types?: string[], tabId?: number }} RequestFilter
   */
  /** @type {{ listener: (details: RequestDetails) => unknown, filter: RequestFilter, extraInfoSpec?: string[] }[]} */
  listeners = [];
  /** @type {string[]} */
  filtered = [];
  /** @type {Map<string, FakeStreamFilter>} */
  #filters = new Map();
  #nextRequestId = 1;

  onBeforeRequest = {
    /**
     * @param {(details: RequestDetails) => unknown} listener
     * @param {RequestFilter} filter
     * @param {string[]} [extraInfoSpec]
     */
    addListener: (listener, filter, extraInfoSpec) => {
      this.listeners.push({ listener, filter: structuredClone(filter), extraInfoSpec: extraInfoSpec && [...extraInfoSpec] });
    },
    /** @param {(details: RequestDetails) => unknown} listener */
    removeListener: (listener) => {
      this.listeners = this.listeners.filter((entry) => entry.listener !== listener);
    },
  };

  /** @param {string} requestId */
  filterResponseData(requestId) {
    this.filtered.push(requestId);
    const filter = new FakeStreamFilter();
    this.#filters.set(requestId, filter);
    return filter;
  }

  /**
   * Loads a page in a tab: runs the listeners whose filter matches, then
   * streams the body, in chunks of `chunkSize` bytes, through any filter a
   * listener made. Returns the bytes the filter passed through (the whole
   * body when no filter was made).
   *
   * @param {{ tabId: number, url: string, body: string, type?: string, chunkSize?: number }} request
   */
  async load({ tabId, url, body, type = "main_frame", chunkSize = 16 }) {
    const requestId = String(this.#nextRequestId++);
    for (const { listener, filter } of [...this.listeners]) {
      if (!filter.urls.some((pattern) => globMatches(pattern, url))) continue;
      if (filter.types && !filter.types.includes(type)) continue;
      if (filter.tabId !== undefined && filter.tabId !== tabId) continue;
      listener({ url, tabId, type, requestId });
    }
    const bytes = new TextEncoder().encode(body);
    const filter = this.#filters.get(requestId);
    if (!filter) return bytes;
    for (let start = 0; start < bytes.length; start += chunkSize) {
      filter.ondata?.({ data: bytes.slice(start, start + chunkSize).buffer });
      await new Promise((resolve) => setImmediate(resolve));
    }
    filter.onstop?.();
    return Uint8Array.from(filter.written.flatMap((chunk) => [...chunk]));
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
 * `runtime.getManifest()` returns; `webRequest` adds Firefox's `webRequest`
 * with response filters, which Chrome lacks.
 *
 * @param {{ manifest?: Record<string, unknown>, webRequest?: boolean }} [options]
 */
export function createFakeBrowser({ manifest = {}, webRequest = false } = {}) {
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
       * What the background answers a page's or content script's
       * `sendMessage`, or a promise of it; a test replaces it.
       *
       * @type {(message: unknown) => unknown}
       */
      answerMessage: () => undefined,
      /** @param {unknown} message */
      async sendMessage(message) {
        return structuredClone(await this.answerMessage(structuredClone(message)));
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
      session: new FakeStorageArea("session", storageChanged),
      onChanged: storageChanged,
    },
    cookies: new FakeCookies(),
    permissions: new FakePermissions(),
    scripting: new FakeScripting(),
    tabs: new FakeTabs(),
    windows: new FakeWindows(),
    ...(webRequest ? { webRequest: new FakeWebRequest() } : {}),
  };
}
