// The approval window: the helper's own window that asks the user to approve
// one Handoff, naming the Storefront and the Nexorious origin that asks. It
// runs after browser-api.js and page.js. The background opens it with the
// Handoff's number in the URL and closes it once the user answers; closing it
// declines.

/** The number of the Handoff this window asks about. */
const approvalHandoffId = Number(new URLSearchParams(location.search).get("handoff"));

/**
 * What the background tells the window about the Handoff.
 *
 * @typedef {{ storefront: string, origin: string, hosts: string[], needsPermission: boolean }} ApprovalDetails
 */

/**
 * Tells the background the user's answer.
 *
 * @param {boolean} allowed
 */
function answerApproval(allowed) {
  return api.runtime.sendMessage({ type: "approval-answer", handoff: approvalHandoffId, allowed });
}

/**
 * Allows the Handoff. The first time for a Storefront it also asks the
 * browser for the Storefront's host permission; call it straight from the
 * click handler: it asks before any await, because Firefox drops the user
 * gesture after one. A refused permission declines.
 *
 * @param {ApprovalDetails} details
 */
function allowHandoff(details) {
  const granted = details.needsPermission ? api.permissions.request({ origins: details.hosts }) : Promise.resolve(true);
  return granted.then(
    (allowed) => answerApproval(allowed),
    () => answerApproval(false),
  );
}

/** @param {ApprovalDetails} details */
function showApproval(details) {
  pageElement("question").textContent = api.i18n.getMessage("approvalQuestion", [details.storefront]);
  pageElement("origin").textContent = details.origin;
  pageElement("how-it-works").textContent = api.i18n.getMessage("approvalHowItWorks", [details.storefront]);
  pageElement("permission-note").textContent = api.i18n.getMessage("approvalPermissionNote", [details.storefront]);
  pageElement("permission-note").hidden = !details.needsPermission;
  pageElement("allow-button").addEventListener("click", () => allowHandoff(details));
  pageElement("decline-button").addEventListener("click", () => answerApproval(false));
  pageElement("approval").hidden = false;
}

localizePage();
api.runtime.sendMessage({ type: "approval-details", handoff: approvalHandoffId }).then(
  (details) => {
    // The Handoff is over: there is nothing to approve.
    if (!details) window.close();
    else showApproval(/** @type {ApprovalDetails} */ (details));
  },
  () => window.close(),
);
