# Nexorious Browser helper: privacy policy

This policy covers the Nexorious Browser helper for Firefox and Chrome, which hands a
storefront sign-in, or for Battle.net the list of your games, from your browser to your own
Nexorious. It does not cover Nexorious itself,
which you or your admin run.

## Who publishes it

The Browser helper is part of the open-source Nexorious project,
<https://github.com/drzero42/nexorious>. For questions about this policy or the helper, write to
<contact@nexorious.org>, or open an issue there.

## The short version

- The publisher receives no data from the helper. The helper has no analytics and no server of its
  own. The only requests it makes are two to Battle.net, from Battle.net's own page, during a
  Battle.net Handoff.
- The helper reads a storefront sign-in only during a Handoff you allowed, only in the tab it
  opened for it, and gives it only to the paired Nexorious page that asked.
- For Battle.net it hands over no sign-in. It reads the list of your games, removes the CD keys,
  and gives the list to the paired Nexorious page that asked, under the same rules.
- It keeps only the list of Nexorious addresses you paired it with, on your device. It never
  stores or logs a sign-in or a list of games.

## What it reads

A **Handoff** starts when a Nexorious page you paired asks for a storefront's sign-in, or for
Battle.net the list of your games. The helper
first asks you in its own window, which names the storefront and the address of the Nexorious that
asks. Only if you choose **Allow** does it open the storefront in a new tab and wait for you to
sign in there. It then reads, from that tab and its cookies only:

| Storefront | What the helper reads |
|---|---|
| Humble Bundle | The `ory_session_…` sign-in cookie on humblebundle.com. |
| PlayStation | The `npsso` sign-in cookie on ca.account.sony.com. |
| Epic Games Store | The `authorizationCode` in the body of Epic's sign-in redirect page. |
| GOG | The address of the page GOG's sign-in lands on (embed.gog.com), which carries a sign-in code. |
| Amazon Games | The address of the amazon.com page Amazon's sign-in lands on, which carries a sign-in code. |
| Nintendo eShop | The link of the **Select this person** button you click on accounts.nintendo.com, which carries a sign-in code. The helper keeps the browser from trying to open the link, which it cannot. |
| Steam | The `steamRefresh_steam` sign-in cookie on login.steampowered.com, which keeps you signed in to Steam. It is close to full access to your Steam account. |
| Battle.net | No sign-in and no cookie. The helper asks account.battle.net, from the page in that tab, for the list of your games and subscriptions and the list of your classic games. The classic games list holds your CD keys: the helper removes them inside the tab, so no CD key leaves it. |

Once it has the sign-in, or the two lists, it closes the tab and the Handoff ends. Closing the tab
or the helper's window, or choosing **Cancel** in Nexorious, ends it with nothing handed over.

In the stores' data categories, the sign-in is **Authentication information**, and the cookies,
page bodies and page addresses the helper reads to find it, and Battle.net's lists of games, are
**Website content**. The helper
declares both, in Firefox's add-on manifest and in the Chrome Web Store's privacy practices.

## What it handles on your device

Besides the Handoff, the helper handles some data that never leaves your browser:

- **Recognising a Nexorious.** When you click its toolbar button, the helper reads the open tab's
  address and checks the page for the marker every Nexorious carries
  (`<meta name="application-name" content="Nexorious">`). It reads nothing else on the page.
- **Pairings.** The addresses (scheme, host and port) of the Nexorious you paired it with are kept
  in the browser's extension storage on your device.
- **A Pairing you are asking for.** While the browser's permission prompt for a new Pairing is
  open, the address waits in the browser's session storage, which the browser clears when it
  closes.
- **Logs.** For troubleshooting, the helper writes to the browser's extension console which
  storefront a Handoff was for, the address of the Nexorious that asked, how it ended, and the
  length of what it hands over, never the sign-in or the list of games itself. These lines stay in your browser.

## Who gets the data

The sign-in, or the list of games, goes to one place: the paired Nexorious page that asked for the
Handoff, in the tab where you asked. That Nexorious then sends it to its server, which you or your
admin run. The server stores a sign-in to sync your library from that storefront; of Battle.net's
lists it stores the games. What that server does with it is set by
whoever runs it, not by the helper or its publisher.

The page also learns which storefronts the helper supports, and how a Handoff is going. Nothing
goes to the publisher or to anyone else.

The helper pairs a Nexorious at an `http://` address only when it is on your own machine or
network: `localhost`, a private IP address, or a name ending in `.localhost`, `.local`,
`.home.arpa` or `.internal`. Anywhere else it requires `https://`, so a sign-in or a list of games never crosses
the internet unencrypted. `https://` is recommended everywhere.

## How long it keeps data, and how to remove it

- A sign-in or a list of games is never kept: it lives in the helper's memory only until the
  Handoff ends.
- A Pairing is kept until you remove it: choose **Unpair** in the toolbar popup on that Nexorious,
  or **Remove** on the helper's settings page. Removing a Pairing also gives back the browser
  permission for its host, once no other Pairing uses that host (on another port).
- A storefront's site permission, granted at its first Handoff, stays until you remove it in the
  browser's add-on settings.
- Uninstalling the helper removes its Pairings and permissions.
- A sign-in already handed to Nexorious is removed by disconnecting that storefront in
  Nexorious. Steam's can also be removed on its own there.

## Permissions, and why it needs each

| Permission | Browser | Why |
|---|---|---|
| `activeTab` | both | When you click the toolbar button, to check whether the open tab is a Nexorious. |
| `scripting` | both | To check the open tab for the Nexorious marker; to run the helper's script on a paired Nexorious, which passes messages between the page and the helper; in Chrome, to read Epic's sign-in page in the Handoff's tab; to take the Nintendo sign-in link you click in the Handoff's tab; and to ask Battle.net for your lists of games from the page in the Handoff's tab. |
| `cookies` | both | To read the Humble Bundle, PlayStation and Steam sign-in cookies, and to notice when you have signed in. |
| `storage` | both | To keep your Pairings. |
| `webRequest`, `webRequestBlocking`, `webRequestFilterResponse` | Firefox | To read Epic's sign-in page as it loads, only in the Handoff's own tab, passing it through unchanged. Firefox shows that page in a viewer the helper cannot read otherwise. |
| Optional access to `http://*/*` and `https://*/*` | both | Your Nexorious can live at any address, so the store listing shows the widest range. The helper never asks for it all: it asks for the host of each Nexorious you pair, and for each storefront's site the first time you do a Handoff for it (`*.humblebundle.com`, `ca.account.sony.com`, `www.epicgames.com`, `embed.gog.com`, `www.amazon.com`, `accounts.nintendo.com`, `login.steampowered.com`, `account.battle.net`). |

The helper does not run in private windows.

## Chrome Web Store User Data Policy

The Browser helper's use of the data it handles complies with the
[Chrome Web Store User Data Policy](https://developer.chrome.com/docs/webstore/program-policies/policies),
including the [Limited Use](https://developer.chrome.com/docs/webstore/program-policies/limited-use)
requirements. It uses a sign-in only to hand it to your paired Nexorious
during a Handoff you allowed; it transfers no data to anyone else; it uses no data for
advertising; and no person, the publisher included, reads it.

## Changes to this policy

This policy lives in the Nexorious repository at `docs/browser-helper-privacy.md`. Every change to
it is recorded in that file's git history:
<https://github.com/drzero42/nexorious/commits/main/docs/browser-helper-privacy.md>.
