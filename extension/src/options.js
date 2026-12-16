// The options page: lists the Pairings with Remove, and pairs by typed URL
// when the toolbar button cannot.

async function renderPairings() {
  const origins = await loadPairings();

  pageElement("no-pairings").hidden = origins.length > 0;
  pageElement("pairings").replaceChildren(
    ...origins.map((origin) => {
      const item = document.createElement("li");
      item.className = "panel";
      const name = document.createElement("span");
      name.className = "origin";
      name.textContent = origin;
      const remove = document.createElement("button");
      remove.type = "button";
      remove.className = "outline";
      remove.textContent = message("removeButton");
      remove.addEventListener("click", () => {
        unpairOrigin(origin).then(renderPairings);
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
  if (!pairingAllowed(origin)) {
    showPairError("pairRefusedHttp");
    return;
  }
  requestAndPair(origin)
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
