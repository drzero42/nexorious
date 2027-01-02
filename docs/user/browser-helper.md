---
sidebar:
  order: 6
---

# Browser helper

You install the Browser helper in Firefox (on the desktop or on Android) or Chrome, and it connects a storefront for you: instead of copying a token, code or address from the store into Nexorious, you sign in at the store in a tab the helper opens, and it hands the sign-in to Nexorious. Each time it does this is a **Handoff**.

It covers **Humble Bundle**, **PlayStation Store**, **Epic Games Store**, **GOG**, **Amazon Games** and the **Nintendo eShop**, and it gets **Steam**'s optional [store sign-in](sync.md#what-a-steam-connection-stores), which brings in your DLC. Connecting Steam itself stays manual: its Web API key is a one-time value from a Valve page you visit yourself, so there is no sign-in for the helper to hand over.

For **Battle.net**, which you do not connect, it reads the list of your games instead of a sign-in: see [Syncing Battle.net with it](#syncing-battlenet-with-it).

## Installing it

The helper is on [addons.mozilla.org](https://addons.mozilla.org/firefox/addon/nexorious-browser-helper/) for Firefox, including Firefox for Android, and in the [Chrome Web Store](https://chromewebstore.google.com/detail/hpnmjelgjhlbkndcpiickgloidjmpfno) for Chrome. While no helper is paired, each supported storefront's connection form links to both.

## Pairing it with your Nexorious

The helper only answers a Nexorious you have paired it with:

1. Open your Nexorious in the browser.
2. Click the helper's button in the toolbar and choose **Use this Nexorious**.
3. Allow the browser's prompt to let the helper use that address.

In Firefox for Android, open your Nexorious, then choose the helper under **Extensions** in Firefox's menu. Its popup opens as a page of its own and looks for your Nexorious in the tab you came from; if it offers no **Use this Nexorious**, pair by address as below.

If the toolbar button cannot pair your Nexorious, open the helper's settings (**Pair by address or manage Pairings** in the same popup) and type its address under **Pair by address**. The settings page also lists your Pairings: **Remove** ends one, and **Unpair** in the popup does the same for the Nexorious you are on.

A Nexorious at an `https://` address can always be paired. One at an `http://` address can be paired only on your own machine or network (`localhost`, a private IP address, or a name ending in `.localhost`, `.local`, `.home.arpa` or `.internal`), because anywhere else the sign-in would cross the internet unencrypted.

## Connecting a storefront with it

On a storefront's connection form, choose **Get sign-in from this browser**:

1. The helper opens its own small window naming the storefront and the Nexorious that asks (in Firefox for Android, a tab). Choose **Allow**. The first time for each storefront, the browser also asks you to let the helper use that store's site.
2. The helper opens the store in a new tab. Sign in there if you aren't already.
3. Once the helper finds the sign-in, it closes the tab, hands the sign-in to Nexorious and brings you back; Nexorious connects the storefront.

While it waits, the form shows **Cancel**, which stops the Handoff and closes the store's tab, and **I have signed in**, which makes the helper look for the sign-in again straight away if it hasn't noticed you finished. Closing the store's tab or the helper's window (or tab, in Firefox for Android) also stops it. The helper runs one Handoff at a time.

**Amazon Games** signs in through an attempt Nexorious starts. If you already chose **Sign in with Amazon**, the Handoff uses that attempt; otherwise it starts a new one.

The **Nintendo eShop** works the same way with **Sign in with Nintendo**. After you sign in, Nintendo asks which person to use: click **Select this person** on yours, and the helper takes that choice instead of you copying the button's link.

For **Steam**, connect it with your Web API key first; the button is then under **DLC (optional)** on its connection. In the tab that opens, sign in with **Remember me** ticked: without it Steam gives the browser no sign-in the helper can hand over, and the helper keeps waiting. If you are already signed in to Steam without it, sign out of Steam first.

The helper doesn't run in private windows. To connect a second account on the same store, keep it apart from your usual one: in Firefox on the desktop, start the Handoff from a tab in another container, and the store's tab opens in that container too; in Chrome, use another browser profile.

## Syncing Battle.net with it

Nexorious keeps no Battle.net sign-in ([why](sync.md#syncing-battlenet)), so here the helper hands over the list of your games, and no sign-in. On **Battle.net** on the **Sync** page, choose **Get my games from this browser**:

1. Choose **Allow** in the helper's window, which asks for the list of your games on Battle.net. The first time, the browser also asks you to let the helper use account.battle.net.
2. The helper opens your Battle.net account page in a new tab. Sign in there if it asks you to.
3. The helper reads the two pages the card would have you copy, closes the tab and hands them to Nexorious, which starts the sync.

The classic games page lists your CD keys. The helper removes them before the list leaves the tab. If Battle.net does not answer with the two lists, the helper stops and Nexorious says so; try again, or paste the pages as the card describes. The button is there once your helper is new enough to know Battle.net.

## What it sees and keeps

The helper reads only the store's sign-in, or on Battle.net the list of your games, only during a Handoff you allowed, and only in the tab it opened, and it hands it to nothing but the paired Nexorious page that asked. It keeps only your list of Pairings, never a sign-in or a list of games; the full details are in its [privacy policy](../browser-helper-privacy.md).
