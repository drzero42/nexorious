// The approval window, driven through its buttons against the fake browser.
import assert from "node:assert/strict";
import { test } from "node:test";

import { createFakeBrowser, settle } from "./fake-browser.mjs";
import { loadScripts } from "./load-scripts.mjs";

const STORE_HOSTS = ["https://store.example/*"];

/** An element of the window's page, with the few properties the script uses. */
class FakeElement {
  textContent = "";
  hidden = true;
  /** @type {(() => void)[]} */
  #clickListeners = [];

  /**
   * @param {string} type
   * @param {() => void} listener
   */
  addEventListener(type, listener) {
    if (type === "click") this.#clickListeners.push(listener);
  }

  click() {
    for (const listener of this.#clickListeners) listener();
  }
}

/**
 * Opens the approval window for Handoff 3. The background answers its
 * details request with `details`; `answers` collects the user's answers it
 * sends.
 *
 * @param {{ needsPermission: boolean, handsOver?: string } | null} details
 */
async function openApprovalWindow(details) {
  const browser = createFakeBrowser();
  /** @type {unknown[]} */
  const answers = [];
  browser.runtime.answerMessage = (message) => {
    const { type, handoff } = /** @type {{ type: string, handoff: number }} */ (message);
    assert.equal(handoff, 3);
    if (type === "approval-details") {
      return details && { storefront: "Test Store", handsOver: "sign-in", origin: "http://nas.home.arpa:8000", hosts: STORE_HOSTS, ...details };
    }
    answers.push(message);
    return true;
  };
  const i18n = {
    /** @param {string} key @param {string[]} [substitutions] */
    getMessage: (key, substitutions = []) => [key, ...substitutions].join("|"),
    getUILanguage: () => "en",
  };
  /** @type {Map<string, FakeElement>} */
  const elements = new Map();
  const document = {
    documentElement: { lang: "" },
    querySelectorAll: () => [],
    /** @param {string} id */
    getElementById: (id) => elements.get(id) ?? elements.set(id, new FakeElement()).get(id),
  };
  let closed = false;
  const window = { close: () => (closed = true) };
  loadScripts(["browser-api.js", "page.js", "approval.js"], {
    browser: { ...browser, i18n },
    document,
    window,
    location: { search: "?handoff=3" },
    URLSearchParams,
  });
  await settle();
  return {
    browser,
    answers,
    /** @param {string} id */
    element: (id) => /** @type {FakeElement} */ (document.getElementById(id)),
    get title() {
      return /** @type {{ title?: string }} */ (document).title;
    },
    get closed() {
      return closed;
    },
  };
}

test("the window names the Storefront and the Nexorious that asks", async () => {
  const approval = await openApprovalWindow({ needsPermission: false });

  assert.equal(approval.element("approval").hidden, false);
  assert.equal(approval.element("question").textContent, "approvalQuestion|Test Store");
  assert.equal(approval.element("origin").textContent, "http://nas.home.arpa:8000");
  assert.equal(approval.element("permission-note").hidden, true);
});

test("a Handoff for a sign-in asks for a sign-in", async () => {
  const approval = await openApprovalWindow({ needsPermission: true });

  assert.equal(approval.title, "approvalTitle");
  assert.equal(approval.element("title").textContent, "approvalTitle");
  assert.equal(approval.element("how-it-works").textContent, "approvalHowItWorks|Test Store");
  assert.equal(approval.element("permission-note").textContent, "approvalPermissionNote|Test Store");
});

test("a Handoff for a list of games asks for the games, in every text of the window", async () => {
  const approval = await openApprovalWindow({ needsPermission: true, handsOver: "games" });

  assert.equal(approval.title, "approvalTitleGames");
  assert.equal(approval.element("title").textContent, "approvalTitleGames");
  assert.equal(approval.element("question").textContent, "approvalQuestionGames|Test Store");
  assert.equal(approval.element("how-it-works").textContent, "approvalHowItWorksGames|Test Store");
  assert.equal(approval.element("permission-note").textContent, "approvalPermissionNoteGames|Test Store");
});

test("the first Handoff for a Storefront asks for its host permission in the Allow click itself, then allows", async () => {
  const approval = await openApprovalWindow({ needsPermission: true });
  assert.equal(approval.element("permission-note").hidden, false);

  approval.element("allow-button").click();
  assert.deepEqual(approval.browser.permissions.requested, [STORE_HOSTS], "asked before anything is awaited");
  await settle();

  assert.deepEqual(approval.answers, [{ type: "approval-answer", handoff: 3, allowed: true }]);
});

test("a later Handoff for the Storefront allows without asking for the permission", async () => {
  const approval = await openApprovalWindow({ needsPermission: false });

  approval.element("allow-button").click();
  await settle();

  assert.deepEqual(approval.browser.permissions.requested, []);
  assert.deepEqual(approval.answers, [{ type: "approval-answer", handoff: 3, allowed: true }]);
});

test("refusing the browser's permission prompt declines", async () => {
  const approval = await openApprovalWindow({ needsPermission: true });
  approval.browser.permissions.answer = false;

  approval.element("allow-button").click();
  await settle();

  assert.deepEqual(approval.answers, [{ type: "approval-answer", handoff: 3, allowed: false }]);
});

test("Don't allow declines", async () => {
  const approval = await openApprovalWindow({ needsPermission: false });

  approval.element("decline-button").click();
  await settle();

  assert.deepEqual(approval.answers, [{ type: "approval-answer", handoff: 3, allowed: false }]);
});

test("a window for a Handoff that is over closes itself", async () => {
  const approval = await openApprovalWindow(null);

  assert.equal(approval.closed, true);
  assert.equal(approval.element("approval").hidden, true);
});
