// PROTOTYPE for #1687, throw away. The question: can the Browser helper read
// Battle.net's two lists from inside the account page, in Firefox and Chrome,
// with the permissions the real helper has?

const api = globalThis.browser ?? chrome;
const HOST = "account.battle.net";
const ORIGINS = [`https://${HOST}/*`];
const START = `https://${HOST}/overview`;
const TIMEOUT_MS = 5 * 60 * 1000;

const logEl = /** @type {HTMLElement} */ (document.getElementById("log"));
const log = (/** @type {string} */ line) => {
  logEl.textContent += `${new Date().toLocaleTimeString()}  ${line}\n`;
};
const sleep = (/** @type {number} */ ms) => new Promise((resolve) => setTimeout(resolve, ms));

/**
 * Runs inside the Battle.net page. Self-contained: it is serialised into the tab.
 * Returns shapes, title ids, game names and statuses only.
 */
async function readLists() {
  const SAFE = new Set(["titleId", "localizedGameName", "gameAccountStatus", "regionalGameFranchiseIconFilename"]);
  /** @param {unknown} value @param {string} key @returns {unknown} */
  const shape = (value, key) => {
    if (value === null) return null;
    if (Array.isArray(value)) return { array: value.length, items: value.map((item) => shape(item, "")) };
    if (typeof value === "object") {
      return Object.fromEntries(Object.entries(/** @type {object} */ (value)).map(([k, v]) => [k, shape(v, k)]));
    }
    return SAFE.has(key) ? value : `<${typeof value}>`;
  };
  const out = /** @type {Record<string, unknown>} */ ({ pageUrl: location.origin + location.pathname });
  for (const path of ["/api/", "/api/games-and-subs", "/api/classic-games"]) {
    try {
      const response = await fetch(path, { credentials: "same-origin", headers: { Accept: "application/json" } });
      const text = await response.text();
      let body;
      try {
        body = shape(JSON.parse(text), "");
      } catch {
        body = `not JSON, ${text.length} characters, starts ${JSON.stringify(text.slice(0, 15))}`;
      }
      const final = new URL(response.url);
      out[path] = {
        status: response.status,
        redirected: response.redirected,
        finalUrl: final.origin + final.pathname,
        contentType: response.headers.get("content-type"),
        body,
      };
    } catch (error) {
      out[path] = { error: String(error) };
    }
  }
  return out;
}

/** @param {number} tabId @param {"ISOLATED" | "MAIN"} world */
async function readIn(tabId, world) {
  try {
    const [injection] = await api.scripting.executeScript({ target: { tabId }, world, func: readLists });
    log(`--- read in the ${world} world ---`);
    log(JSON.stringify(injection?.result ?? { nothing: "no result", error: injection?.error }, null, 2));
  } catch (error) {
    log(`--- read in the ${world} world FAILED: ${error}`);
  }
}

async function run() {
  logEl.textContent = "";
  log(`browser: ${navigator.userAgent}`);
  // Must be the first await of the click: the permission prompt needs the user's gesture.
  const granted = await api.permissions.request({ origins: ORIGINS });
  log(`host permission for ${ORIGINS.join(", ")}: ${granted ? "granted" : "REFUSED"}`);
  if (!granted) return;

  const tab = await api.tabs.create({ url: START, active: true });
  const tabId = /** @type {number} */ (tab.id);
  log(`opened tab ${tabId} at ${START}`);

  const started = Date.now();
  let seen = "";
  for (;;) {
    if (Date.now() - started > TIMEOUT_MS) return log("TIMED OUT waiting for the account page");
    await sleep(500);
    let now;
    try {
      now = await api.tabs.get(tabId);
    } catch {
      return log("the tab was closed");
    }
    // Without permission for a host (the sign-in pages), the tab has no URL we may read.
    let where = "(a page the prototype may not read: signing in?)";
    let ready = false;
    if (now.url) {
      const url = new URL(now.url);
      where = `${url.origin}${url.pathname} [${now.status}]`;
      ready = url.hostname === HOST && !url.pathname.startsWith("/login") && now.status === "complete";
    }
    if (where !== seen) {
      log(`tab: ${where}`);
      seen = where;
    }
    if (ready) break;
  }
  log(`on the account page after ${Math.round((Date.now() - started) / 100) / 10} s`);

  await readIn(tabId, "ISOLATED");
  await readIn(tabId, "MAIN");

  if (/** @type {HTMLInputElement} */ (document.getElementById("keep")).checked) {
    log("left the tab open");
  } else {
    await api.tabs.remove(tabId);
    log("closed the tab");
  }
  const self = await api.tabs.getCurrent();
  if (self?.id !== undefined) await api.tabs.update(self.id, { active: true });
  log("DONE");
}

document.getElementById("run")?.addEventListener("click", () => {
  run().catch((error) => log(`FAILED: ${error}`));
});
document.getElementById("copy")?.addEventListener("click", () => {
  navigator.clipboard.writeText(logEl.textContent ?? "");
});
