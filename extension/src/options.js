// The options page: lists the Pairings with Remove, and pairs by typed URL
// when the toolbar button cannot. It lists private Pairings only when it is
// open in a private context itself; Chrome opens it in a normal window, so
// there a private Pairing is shown and removed only from the popup.

const inPrivateContext = api.extension.inIncognitoContext;

/** @param {string} id */
function optionsElement(id) {
  return /** @type {HTMLElement} */ (document.getElementById(id));
}

async function renderPairings() {
  const pairings = await loadPairings();
  const entries = [
    ...pairings.normal.map((origin) => ({ origin, isPrivate: false })),
    ...(inPrivateContext ? pairings.private.map((origin) => ({ origin, isPrivate: true })) : []),
  ];

  optionsElement("no-pairings").hidden = entries.length > 0;
  optionsElement("pairings").replaceChildren(
    ...entries.map(({ origin, isPrivate }) => {
      const item = document.createElement("li");
      const name = document.createElement("span");
      name.textContent = isPrivate ? `${origin} (${message("privateLabel")})` : origin;
      const remove = document.createElement("button");
      remove.type = "button";
      remove.textContent = message("removeButton");
      remove.addEventListener("click", () => {
        removePairing(origin, isPrivate).then(renderPairings);
      });
      item.append(name, remove);
      return item;
    }),
  );
}

/** @param {string | null} key the message to show, or null to hide it */
function showPairError(key) {
  const error = optionsElement("pair-error");
  error.hidden = key === null;
  error.textContent = key === null ? "" : message(key);
}

optionsElement("pair-form").addEventListener("submit", (event) => {
  event.preventDefault();
  const input = /** @type {HTMLInputElement} */ (optionsElement("pair-url"));
  const origin = pairingOrigin(input.value);
  if (!origin) {
    showPairError("invalidUrl");
    return;
  }
  // Ask in the submit handler itself, before any await: Firefox drops the
  // user gesture after one.
  api.permissions
    .request({ origins: [hostPattern(origin)] })
    .then(async (granted) => {
      if (!granted) {
        showPairError("pairDenied");
        return;
      }
      await pairOrigin(origin, inPrivateContext);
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
