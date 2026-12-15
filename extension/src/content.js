// The content script on a paired host. It runs after browser-api.js, in every
// page on the host, and also in open tabs when the user pairs, so it may run
// more than once in a page; it keeps no state of its own.
//
// It asks the background whether this page's exact origin is paired for its
// tab, and only then announces itself. The message protocol with the page is
// not defined yet; for now the announcement is an attribute on <html>.

function announceIfPaired() {
  api.runtime.sendMessage({ type: "pairing-status" }).then(
    (paired) => {
      if (paired === true) document.documentElement.dataset.nexoriousBrowserHelper = "paired";
    },
    () => {},
  );
}

announceIfPaired();
