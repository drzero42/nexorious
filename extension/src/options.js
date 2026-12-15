// The options page: lists the Pairings with Remove, and pairs by typed URL
// when the toolbar button cannot. It lists private Pairings only when it is
// open in a private context itself; Chrome opens it in a normal window, so
// there a private Pairing is shown and removed only from the popup.

const inPrivateContext = api.extension.inIncognitoContext;

async function renderPairings() {
  const pairings = await loadPairings();
  /** @type {{ origin: string, kind: PairingKind }[]} */
  const entries = [
    ...pairings.normal.map((origin) => ({ origin, kind: /** @type {const} */ ("normal") })),
    ...(inPrivateContext ? pairings.private.map((origin) => ({ origin, kind: /** @type {const} */ ("private") })) : []),
  ];

  pageElement("no-pairings").hidden = entries.length > 0;
  pageElement("pairings").replaceChildren(
    ...entries.map((pairing) => {
      const item = document.createElement("li");
      const name = document.createElement("span");
      name.textContent =
        pairing.kind === "private" ? `${pairing.origin} (${message("privateLabel")})` : pairing.origin;
      const remove = document.createElement("button");
      remove.type = "button";
      remove.textContent = message("removeButton");
      remove.addEventListener("click", () => {
        removePairing(pairing).then(renderPairings);
      });
      item.append(name, remove);
      return item;
    }),
  );
}

/** @param {string | null} key the message to show, or null to hide it */
function showPairError(key) {
  const error = pageElement("pair-error");
  error.hidden = key === null;
  error.textContent = key === null ? "" : message(key);
}

pageElement("pair-form").addEventListener("submit", (event) => {
  event.preventDefault();
  const input = /** @type {HTMLInputElement} */ (pageElement("pair-url"));
  const origin = pairingOrigin(input.value);
  if (!origin) {
    showPairError("invalidUrl");
    return;
  }
  requestAndPair(origin, inPrivateContext)
    .then((granted) => {
      if (!granted) {
        showPairError("pairDenied");
        return;
      }
      input.value = "";
      showPairError(null);
    })
    .catch(() => showPairError("pairFailed"));
});

// The popup may pair or unpair while this page is open.
api.storage.onChanged.addListener(() => {
  renderPairings();
});

localizePage();
renderPairings();
