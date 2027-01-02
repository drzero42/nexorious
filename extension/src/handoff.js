// A Handoff: the user approves it in the helper's own window (a tab in Firefox
// for Android, which has no windows), the helper opens
// the Storefront in a tab, waits until the Storefront's rule finds the value to
// hand over (a sign-in, or Battle.net's list of games) and hands it back to the
// page that asked. The background loads this file
// after protocol.js and storefronts.js; background.js passes it the requests
// from the content script's port.
//
// One Handoff runs at a time. It ends exactly once, with a value or an error,
// or without an answer when the page that asked has gone away. It never
// stores or logs the value, only its length.

/** How often the waiting Handoff checks the rule without an event, in ms. */
const HANDOFF_CHECK_INTERVAL_MS = 3000;

/** The approval window's page. */
const APPROVAL_PAGE = "approval.html";

/**
 * Where the user approves a Handoff: the helper's own window, or a tab in a
 * browser without windows (Firefox for Android).
 *
 * @typedef {{ windowId: number } | { tabId: number }} ApprovalSurface
 */

/**
 * Opens the approval page: in a window of its own, or as a tab where the
 * browser has no windows. Resolves to undefined when the browser gave no id.
 *
 * @param {string} url
 * @returns {Promise<ApprovalSurface | undefined>}
 */
async function openApproval(url) {
  if (!api.windows) {
    const tab = await api.tabs.create({ url, active: true });
    return tab.id !== undefined ? { tabId: tab.id } : undefined;
  }
  const approvalWindow = await api.windows.create({ url, type: "popup", width: 440, height: 360 });
  return approvalWindow?.id !== undefined ? { windowId: approvalWindow.id } : undefined;
}

/**
 * Whether two approval surfaces are the same window or the same tab.
 *
 * @param {ApprovalSurface} a
 * @param {ApprovalSurface} b
 */
function sameApproval(a, b) {
  return "windowId" in a ? "windowId" in b && a.windowId === b.windowId : "tabId" in b && a.tabId === b.tabId;
}

/** @param {ApprovalSurface} surface */
function closeApproval(surface) {
  return "windowId" in surface ? api.windows?.remove(surface.windowId) : api.tabs.remove(surface.tabId);
}

/**
 * The Handoff that is running, if any.
 *
 * @type {Handoff | null}
 */
let runningHandoff = null;

/** The last Handoff's number; each Handoff gets the next one. */
let lastHandoffId = 0;

/**
 * The page that asked for a Handoff: its origin, its tab, and how to answer it.
 *
 * @typedef {{ origin: string, tab: chrome.tabs.Tab, answer: (message: Record<string, unknown>) => void }} Requester
 */

/**
 * What a log line may say about an error: its name. Its message may hold a
 * URL or a sign-in.
 *
 * @param {unknown} error
 */
function errorName(error) {
  return typeof error === "object" && error !== null && "name" in error ? String(error.name) : typeof error;
}

/** @param {chrome.tabs.Tab} tab Firefox's container of a tab, or undefined in Chrome. */
function tabCookieStoreId(tab) {
  return /** @type {{ cookieStoreId?: string }} */ (tab).cookieStoreId;
}

/**
 * Firefox's filter on one response's body: it gets the bytes as they arrive
 * and passes on what it writes.
 *
 * @typedef {object} StreamFilter
 * @property {((event: { data: ArrayBuffer }) => void) | null} ondata
 * @property {(() => void) | null} onstop
 * @property {(() => void) | null} onerror
 * @property {(data: ArrayBuffer) => void} write
 * @property {() => void} close
 */

/**
 * @typedef {{ url: string, tabId: number, requestId: string }} RequestDetails
 * @typedef {(details: RequestDetails) => object} RequestListener
 */

/**
 * Firefox's `webRequest` with response filters, or undefined in Chrome, which
 * has no `filterResponseData`.
 */
function responseFilters() {
  const webRequest = /** @type {{
   *   filterResponseData: (requestId: string) => StreamFilter,
   *   onBeforeRequest: {
   *     addListener: (listener: RequestListener, filter: { urls: string[], types: string[], tabId: number }, extraInfoSpec: string[]) => void,
   *     removeListener: (listener: RequestListener) => void,
   *   },
   * } | undefined} */ (/** @type {unknown} */ (api.webRequest));
  return typeof webRequest?.filterResponseData === "function" ? webRequest : undefined;
}

/**
 * A URL without its fragment, which the tab may show and the request lacks.
 *
 * @param {string | undefined} url
 */
function withoutFragment(url) {
  return url?.split("#", 1)[0];
}

class Handoff {
  /** @type {"approval" | "opening" | "waiting" | "over"} */
  stage = "approval";
  /**
   * The open approval window or tab; forgotten before the helper closes it,
   * so only the user's closing it declines.
   *
   * @type {ApprovalSurface | undefined}
   */
  approval;
  /** @type {number | undefined} */
  storefrontTabId;
  /** @type {ReturnType<typeof setInterval> | undefined} */
  timer;
  checking = false;
  checkAgain = false;
  /** The URLs the rule has sent the Storefront tab to. */
  steered = new Set();
  /**
   * Firefox: the body of the last JSON page the rule named that loaded in the
   * Storefront tab, until the rule's check gets it. Kept in memory only.
   *
   * @type {{ url: string, body: string } | undefined}
   */
  heldBody;
  /**
   * Firefox: the listener reading the rule's JSON pages in the Storefront tab.
   *
   * @type {RequestListener | undefined}
   */
  jsonPageListener;

  /**
   * @param {StorefrontRule} rule
   * @param {string} startUrl
   * @param {Requester} requester
   */
  constructor(rule, startUrl, requester) {
    this.id = ++lastHandoffId;
    this.rule = rule;
    this.startUrl = startUrl;
    this.requester = requester;
  }

  /** Whether the Handoff has ended; a method, so a check after an await is not narrowed away. */
  isOver() {
    return this.stage === "over";
  }

  get origin() {
    return this.requester.origin;
  }

  get cookieStoreId() {
    return tabCookieStoreId(this.requester.tab);
  }

  /** @param {string} event */
  log(event) {
    console.info(`Handoff ${this.id} for ${this.rule.storefront}: ${event}`);
  }

  /**
   * The requesting tab as it is now: the user may have moved it to another
   * window since it asked.
   */
  async requestTab() {
    const { tab } = this.requester;
    if (tab.id === undefined) return tab;
    return api.tabs.get(tab.id).catch(() => tab);
  }

  /** Opens the approval window, or tab. */
  async askApproval() {
    try {
      const approval = await openApproval(api.runtime.getURL(`${APPROVAL_PAGE}?handoff=${this.id}`));
      // The Handoff may have ended, or been approved, while the window opened.
      if (this.stage !== "approval") {
        if (approval) await closeApproval(approval);
        return;
      }
      this.approval = approval;
    } catch (error) {
      this.log(`the approval window did not open (${errorName(error)})`);
      await this.end({ error: "failed" });
    }
  }

  /**
   * What the approval window shows, what the Handoff hands over, which the
   * window words its question by, and whether its Allow asks for host
   * permission.
   */
  async approvalDetails() {
    return {
      storefront: this.rule.name,
      handsOver: this.rule.handsOver ?? "sign-in",
      origin: this.origin,
      hosts: this.rule.hosts,
      needsPermission: !(await api.permissions.contains({ origins: this.rule.hosts })),
    };
  }

  /**
   * The user's answer in the approval window.
   *
   * @param {boolean} allowed
   */
  async answerApproval(allowed) {
    if (this.stage !== "approval") return;
    if (!allowed) {
      await this.end({ error: "declined" });
      return;
    }
    this.log("approved");
    this.stage = "opening";
    const approval = this.approval;
    // Forget the window first: its closing would otherwise decline.
    this.approval = undefined;
    if (approval) closeApproval(approval)?.catch(() => {});

    // The tab opens blank and becomes the Handoff's before the start URL
    // loads, or Firefox could read no body from the first response.
    const cookieStoreId = this.cookieStoreId;
    let tab;
    try {
      const requestTab = await this.requestTab();
      tab = await api.tabs.create({
        url: "about:blank",
        // Firefox for Android has no windows to choose from.
        ...(api.windows ? { windowId: requestTab.windowId } : {}),
        active: true,
        // Firefox: a Handoff from a container tab signs in within that container.
        ...(cookieStoreId !== undefined ? { cookieStoreId } : {}),
      });
    } catch (error) {
      this.log(`the Storefront tab did not open (${errorName(error)})`);
      await this.end({ error: "failed" });
      return;
    }
    if (this.isOver()) {
      if (tab.id !== undefined) api.tabs.remove(tab.id).catch(() => {});
      return;
    }
    this.storefrontTabId = tab.id;
    try {
      this.readJsonPages();
      await api.tabs.update(/** @type {number} */ (tab.id), { url: this.startUrl });
    } catch (error) {
      this.log(`the Storefront tab did not load (${errorName(error)})`);
      await this.end({ error: "failed" });
      return;
    }
    if (this.isOver()) return;
    this.stage = "waiting";
    this.requester.answer({ type: "progress", state: "waiting" });
    this.timer = setInterval(() => this.check(), HANDOFF_CHECK_INTERVAL_MS);
    await this.check();
  }

  /**
   * Firefox: reads the bodies of the JSON pages the rule names as they load
   * in the Storefront tab, and only there, passing the bytes through
   * unchanged. Chrome has no response filters; its rules read the page.
   */
  readJsonPages() {
    const webRequest = responseFilters();
    const urls = this.rule.jsonPages ?? [];
    const tabId = this.storefrontTabId;
    if (!webRequest || urls.length === 0 || tabId === undefined) return;
    this.jsonPageListener = (details) => {
      if (!this.isOver() && details.tabId === this.storefrontTabId) this.readBody(webRequest.filterResponseData(details.requestId), details.url);
      return {};
    };
    webRequest.onBeforeRequest.addListener(this.jsonPageListener, { urls, types: ["main_frame"], tabId }, ["blocking"]);
  }

  /**
   * Passes a response's bytes through and holds its text for the rule.
   *
   * @param {StreamFilter} filter
   * @param {string} url
   */
  readBody(filter, url) {
    const decoder = new TextDecoder();
    let body = "";
    filter.ondata = ({ data }) => {
      filter.write(data);
      if (!this.isOver()) body += decoder.decode(data, { stream: true });
    };
    filter.onstop = () => {
      filter.close();
      if (this.isOver()) return;
      body += decoder.decode();
      this.heldBody = { url, body };
      this.log(`read a JSON page of ${body.length} characters`);
      this.check();
    };
    filter.onerror = () => {
      this.log("could not read a JSON page");
    };
  }

  /**
   * The held body when the tab is on the page it came from; the rule gets it
   * once.
   *
   * @param {chrome.tabs.Tab} tab
   */
  takeBody(tab) {
    const held = this.heldBody;
    if (!held || withoutFragment(held.url) !== withoutFragment(tab.url)) return undefined;
    this.heldBody = undefined;
    return held.body;
  }

  /**
   * Checks the rule against the Storefront tab, once at a time: a check asked
   * for while one runs makes that one check again.
   */
  async check() {
    if (this.stage !== "waiting") return;
    if (this.checking) {
      this.checkAgain = true;
      return;
    }
    this.checking = true;
    try {
      do {
        this.checkAgain = false;
        await this.checkOnce();
      } while (this.checkAgain && this.stage === "waiting");
    } finally {
      this.checking = false;
    }
  }

  async checkOnce() {
    const tabId = /** @type {number} */ (this.storefrontTabId);
    let tab;
    try {
      tab = await api.tabs.get(tabId);
    } catch {
      // The tab is gone: the user closed it.
      await this.end({ error: "cancelled" });
      return;
    }
    const body = this.takeBody(tab);
    let found;
    try {
      found = await this.rule.check({
        tab,
        cookieStoreId: this.cookieStoreId,
        steered: this.steered.size > 0,
        ...(body !== undefined ? { body } : {}),
      });
    } catch (error) {
      this.log(`the rule failed (${errorName(error)})`);
      await this.end({ error: "failed" });
      return;
    }
    if (this.stage !== "waiting" || !found) return;

    if ("failed" in found) {
      this.log("the Storefront answered something the rule cannot hand over");
      await this.end({ error: "failed" });
    } else if ("value" in found && typeof found.value === "string" && found.value !== "") {
      await this.end({ value: found.value }, { focus: true });
    } else if ("navigate" in found && !this.steered.has(found.navigate)) {
      this.steered.add(found.navigate);
      this.log("sending the Storefront tab to the rule's URL");
      await api.tabs.update(tabId, { url: found.navigate }).catch(() => {});
    }
  }

  /**
   * A window or tab closed: when it is the approval's, the user closed it,
   * which declines.
   *
   * @param {ApprovalSurface} closed
   */
  noticeClosed(closed) {
    if (this.approval && sameApproval(this.approval, closed)) this.end({ error: "declined" });
  }

  /**
   * Ends the Handoff, once: closes what it opened and answers the page. With
   * no result the page has gone away, and nothing is answered.
   *
   * @param {HandoffResult | null} result
   * @param {{ focus?: boolean }} [options] whether to bring back the page's tab
   */
  async end(result, { focus = false } = {}) {
    if (this.stage === "over") return;
    this.stage = "over";
    if (runningHandoff === this) runningHandoff = null;
    if (this.timer !== undefined) clearInterval(this.timer);
    const { approval, storefrontTabId } = this;
    this.approval = undefined;
    this.storefrontTabId = undefined;
    this.heldBody = undefined;
    if (this.jsonPageListener) responseFilters()?.onBeforeRequest.removeListener(this.jsonPageListener);
    this.jsonPageListener = undefined;

    if (!result) this.log("the page went away");
    else if ("value" in result) this.log(`got a value of ${result.value.length} characters`);
    else this.log(`ended: ${result.error}`);

    await Promise.allSettled([
      approval ? closeApproval(approval) : undefined,
      storefrontTabId !== undefined ? api.tabs.remove(storefrontTabId) : undefined,
    ]);
    if (focus) {
      const tab = await this.requestTab();
      await Promise.allSettled([
        tab.id !== undefined ? api.tabs.update(tab.id, { active: true }) : undefined,
        tab.windowId !== undefined ? api.windows?.update(tab.windowId, { focused: true }) : undefined,
      ]);
    }
    if (result) this.requester.answer({ type: "result", ...result });
  }
}

/**
 * Starts a Handoff for a page on a paired origin, unless one is running:
 * then the page is answered `busy` and nothing opens.
 *
 * @param {{ storefront: string, signInUrl?: string }} request
 * @param {Requester} requester
 * @returns {Handoff | null} the Handoff, or null when it did not start
 */
function startHandoff(request, requester) {
  if (runningHandoff) {
    requester.answer({ type: "result", error: "busy" });
    return null;
  }
  const rule = storefrontRule(request.storefront);
  let startUrl = null;
  try {
    startUrl = rule?.startUrl(request) ?? null;
  } catch {
    startUrl = null;
  }
  if (!rule || !startUrl) {
    console.info(`Handoff for ${request.storefront}: refused, no rule or no URL to open`);
    requester.answer({ type: "result", error: "failed" });
    return null;
  }
  const handoff = new Handoff(rule, startUrl, requester);
  runningHandoff = handoff;
  handoff.log(`asked by ${requester.origin}`);
  handoff.askApproval();
  return handoff;
}

/**
 * The running Handoff the approval window with this number belongs to.
 *
 * @param {unknown} id
 */
function handoffAwaitingApproval(id) {
  const handoff = runningHandoff;
  return handoff && handoff.id === id && handoff.stage === "approval" ? handoff : null;
}

// The browser's events, registered when the background loads so they wake it.

api.tabs.onUpdated.addListener((tabId) => {
  const handoff = runningHandoff;
  if (handoff && handoff.storefrontTabId === tabId) handoff.check();
});

api.tabs.onRemoved.addListener((tabId) => {
  const handoff = runningHandoff;
  if (handoff && handoff.storefrontTabId === tabId) handoff.end({ error: "cancelled" });
  else handoff?.noticeClosed({ tabId });
});

api.cookies.onChanged.addListener(({ cookie }) => {
  const handoff = runningHandoff;
  if (handoff?.stage !== "waiting") return;
  // Chrome's profile has one cookie store; Firefox has one per container.
  if (handoff.cookieStoreId === undefined || cookie.storeId === handoff.cookieStoreId) handoff.check();
});

api.windows?.onRemoved.addListener((windowId) => {
  runningHandoff?.noticeClosed({ windowId });
});
