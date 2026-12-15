// A Handoff: the user approves it in the helper's own window, the helper opens
// the Storefront in a tab, waits until the Storefront's rule finds the sign-in
// and hands it back to the page that asked. The background loads this file
// after protocol.js and storefronts.js; background.js passes it the requests
// from the content script's port.
//
// One Handoff runs at a time. It ends exactly once, with a value or an error,
// or without an answer when the page that asked has gone away. It never
// stores or logs the sign-in, only its length.

/** How often the waiting Handoff checks the rule without an event, in ms. */
const HANDOFF_CHECK_INTERVAL_MS = 3000;

/** The approval window's page. */
const APPROVAL_PAGE = "approval.html";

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

class Handoff {
  /** @type {"approval" | "opening" | "waiting" | "over"} */
  stage = "approval";
  /** @type {number | undefined} */
  approvalWindowId;
  /** @type {number | undefined} */
  storefrontTabId;
  /** @type {ReturnType<typeof setInterval> | undefined} */
  timer;
  checking = false;
  checkAgain = false;
  /** The URLs the rule has sent the Storefront tab to. */
  steered = new Set();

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

  /** Opens the approval window. */
  async askApproval() {
    try {
      // Firefox for Android has no windows, so no approval window.
      if (!api.windows) throw new Error("no windows API");
      const approvalWindow = await api.windows.create({
        url: api.runtime.getURL(`${APPROVAL_PAGE}?handoff=${this.id}`),
        type: "popup",
        width: 440,
        height: 360,
      });
      // The Handoff may have ended, or been approved, while the window opened.
      if (this.stage !== "approval") {
        if (approvalWindow?.id !== undefined) await api.windows.remove(approvalWindow.id);
        return;
      }
      this.approvalWindowId = approvalWindow?.id;
    } catch (error) {
      this.log(`the approval window did not open (${errorName(error)})`);
      await this.end({ error: "failed" });
    }
  }

  /** What the approval window shows, and whether its Allow asks for host permission. */
  async approvalDetails() {
    return {
      storefront: this.rule.name,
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
    const windowId = this.approvalWindowId;
    // Forget the window first: its closing would otherwise decline.
    this.approvalWindowId = undefined;
    if (windowId !== undefined) api.windows.remove(windowId).catch(() => {});

    const cookieStoreId = this.cookieStoreId;
    let tab;
    try {
      const requestTab = await this.requestTab();
      tab = await api.tabs.create({
        url: this.startUrl,
        windowId: requestTab.windowId,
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
    this.stage = "waiting";
    this.requester.answer({ type: "progress", state: "waiting" });
    this.timer = setInterval(() => this.check(), HANDOFF_CHECK_INTERVAL_MS);
    await this.check();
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
    let found;
    try {
      found = await this.rule.check({ tab, cookieStoreId: this.cookieStoreId });
    } catch (error) {
      this.log(`the rule failed (${errorName(error)})`);
      await this.end({ error: "failed" });
      return;
    }
    if (this.stage !== "waiting" || !found) return;

    if ("value" in found && typeof found.value === "string" && found.value !== "") {
      await this.end({ value: found.value }, { focus: true });
    } else if ("navigate" in found && !this.steered.has(found.navigate)) {
      this.steered.add(found.navigate);
      this.log("sending the Storefront tab to the rule's URL");
      await api.tabs.update(tabId, { url: found.navigate }).catch(() => {});
    }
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
    const { approvalWindowId, storefrontTabId } = this;
    this.approvalWindowId = undefined;
    this.storefrontTabId = undefined;

    if (!result) this.log("the page went away");
    else if ("value" in result) this.log(`got a sign-in of ${result.value.length} characters`);
    else this.log(`ended: ${result.error}`);

    await Promise.allSettled([
      approvalWindowId !== undefined ? api.windows?.remove(approvalWindowId) : undefined,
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
});

api.cookies.onChanged.addListener(({ cookie }) => {
  const handoff = runningHandoff;
  if (handoff?.stage !== "waiting") return;
  // Chrome's profile has one cookie store; Firefox has one per container.
  if (handoff.cookieStoreId === undefined || cookie.storeId === handoff.cookieStoreId) handoff.check();
});

api.windows?.onRemoved.addListener((windowId) => {
  const handoff = runningHandoff;
  if (handoff && handoff.approvalWindowId === windowId) handoff.end({ error: "declined" });
});
