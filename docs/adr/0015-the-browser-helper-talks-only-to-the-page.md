# The Browser helper talks only to the Nexorious page

Several Storefronts need a sign-in that the user can only get out of their browser: a cookie from DevTools, a JSON page, a landing URL. The Browser helper, an add-on for Firefox and Chrome, makes a Handoff of that sign-in one click ([research](../research/browser-extension-sign-ins.md)). It needs a way to get the value into Nexorious.

We decided that the helper talks only to a paired Nexorious page in the user's browser, never to Nexorious's API. A content script on the paired origin passes messages between the page and the helper with `window.postMessage`. The page asks for a Handoff. The helper asks the user to approve it in its own window, gets the sign-in from the Storefront in a tab, and hands the value back. The SPA then makes or renews the Connection through its normal endpoint with the user's own session. The helper holds no Nexorious credential and sends nothing over the network itself, with one exception added later: a Battle.net Handoff asks Battle.net's account site for two lists of games from inside the page in its tab, and hands those over instead of a sign-in, to start a Sync ([ADR 0027](0027-a-battle-net-sync-has-no-connection.md)). The only thing it stores is the list of Pairings.

## Considered options

- **The helper as an API client.** The helper stores the server URL and an API key and calls `PUT /api/sync/<storefront>/connection` itself. Rejected. Today an API key is either read-only or full access, so the browser would hold a key that can change and delete everything in the user's account. A Connection-only key scope would narrow that, but it is a new key type to mint, show and revoke. Holding the key also makes the helper a second client with its own errors, retries and validation. With the bridge, the SPA keeps all of that, and a stolen browser profile or a malicious helper update gets no Nexorious access from the helper.
- **Filling in the page's form from a content script.** Rejected. React ignores a value set from outside, so it takes the native-setter workaround, and it breaks without a sound whenever the form changes. The page also cannot tell that the helper exists, so it cannot offer the button.

## Consequences

- The Handoff starts on the Connection card (for Battle.net, on its card on the Sync page), because the page has to be open to receive the value. Nothing happens in the background.
- The message protocol is shared by the SPA and the helper, which ship on their own schedules. It carries a version and the list of Storefronts the helper supports, and the SPA shows the button only where both agree.
- The helper needs host permission for each paired Nexorious origin, asked for when the user pairs it.
