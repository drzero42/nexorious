# Changelog

## [0.4.0](https://github.com/drzero42/nexorious/compare/browser-helper-v0.3.0...browser-helper-v0.4.0) (2027-01-02)


### Features

* sync the Epic Games Store without legendary ([#2218](https://github.com/drzero42/nexorious/issues/2218)) ([a101de6](https://github.com/drzero42/nexorious/commit/a101de6b9a7d35231438b08d1479b7a766f2a2f5))

## [0.3.0](https://github.com/drzero42/nexorious/compare/browser-helper-v0.2.0...browser-helper-v0.3.0) (2026-12-25)

### Summary

This release teaches the helper about Steam. It is a slightly different case from the other stores: you still connect Steam to Nexorious with a Web API key, but that key can't show which DLC you own. For that, Nexorious 0.118.0 can use a second, optional sign-in to the Steam store, and getting it by hand means digging a cookie out of the browser's developer tools. The helper now does that part for you.

Whether you want it is worth a moment's thought, because this sign-in gives close to full access to your Steam account. The helper hands it only to your own Nexorious, only when you allow it, and keeps no copy. If you don't need your Steam DLC in Nexorious, you can leave it out, and nothing changes for the stores you already use.

* **To use it,** connect Steam in Nexorious first, then choose **Get sign-in from this browser** under **DLC (optional)**.
* **Sign in to Steam with Remember me ticked.** Without it, there is nothing for the helper to hand over. If you are already signed in without it, sign out of Steam first.
* **The first time,** your browser asks you to give the helper access to `login.steampowered.com`.


### Features

* hand over the Steam store sign-in with the Browser helper ([#2145](https://github.com/drzero42/nexorious/issues/2145)) ([9ee4a7f](https://github.com/drzero42/nexorious/commit/9ee4a7f23189e82a6a9e79011aa29abb3d1445d5))

## [0.2.0](https://github.com/drzero42/nexorious/compare/browser-helper-v0.1.0...browser-helper-v0.2.0) (2026-12-19)

### Summary

* The helper now works in Firefox for Android. Pair from the helper's popup; when a Handoff asks for your approval, it opens as a tab instead of a window.
* The helper can now hand over the Nintendo eShop sign-in, so you no longer copy the "Select this person" link by hand. The first Nintendo Handoff asks for access to accounts.nintendo.com.
* Pages you have paired keep working after the helper updates. Before, an update left them silent until you paired again. This update already restores your Pairings, so you don't need to pair again.


### Features

* hand over the Nintendo eShop sign-in link with the Browser helper ([#2047](https://github.com/drzero42/nexorious/issues/2047)) ([820fa0a](https://github.com/drzero42/nexorious/commit/820fa0a48bc9c65ed9d10e96fd333f3dac5ff225))
* support Firefox for Android in the Browser helper ([#2049](https://github.com/drzero42/nexorious/issues/2049)) ([bdab861](https://github.com/drzero42/nexorious/commit/bdab861ca2bdf85fa29c4658719f1a1db69e8a08))


### Bug Fixes

* **extension:** keep paired pages working after a Browser helper update ([#2050](https://github.com/drzero42/nexorious/issues/2050)) ([361766d](https://github.com/drzero42/nexorious/commit/361766de61c396292d0115a81d9138938b314aa5))

## 0.1.0 (2026-12-16)


### Features

* **extension:** Handoff for Epic Games Store ([#1940](https://github.com/drzero42/nexorious/issues/1940)) ([7b84530](https://github.com/drzero42/nexorious/commit/7b84530bce513fdd71d39bb7bfa0da1660c9075d))
* **extension:** Handoffs for GOG and Amazon Games ([#1941](https://github.com/drzero42/nexorious/issues/1941)) ([1f65ccd](https://github.com/drzero42/nexorious/commit/1f65ccd9722fe9304878a59abdce263f9cd83edc))
* **extension:** Handoffs for Humble Bundle and PlayStation ([#1939](https://github.com/drzero42/nexorious/issues/1939)) ([79ea7c0](https://github.com/drzero42/nexorious/commit/79ea7c04ccf254ccd672890b8c68eab083a465ba))
* **extension:** Nexorious look and icon for the Browser helper ([#1942](https://github.com/drzero42/nexorious/issues/1942)) ([d01d687](https://github.com/drzero42/nexorious/commit/d01d68709228f46f24be56c61d3a491ef4a11791))
* **extension:** pair a Nexorious from the toolbar button ([#1933](https://github.com/drzero42/nexorious/issues/1933)) ([4afe844](https://github.com/drzero42/nexorious/commit/4afe844b4abb2784c67c0c6295f2a876fac3829d))
* **extension:** pair http:// origins only on local and private addresses ([#1948](https://github.com/drzero42/nexorious/issues/1948)) ([62a3486](https://github.com/drzero42/nexorious/commit/62a3486c23b32164053155ff608903c1f304e287))
* **extension:** run a Handoff with an approval window and a Storefront tab ([#1937](https://github.com/drzero42/nexorious/issues/1937)) ([ec34105](https://github.com/drzero42/nexorious/commit/ec34105d0d0b50062cf3c7edeb5379b2b6452049))
* **extension:** scaffold the Browser helper with Firefox and Chrome builds and CI ([#1932](https://github.com/drzero42/nexorious/issues/1932)) ([0e82ba6](https://github.com/drzero42/nexorious/commit/0e82ba65906b7f7ff23fd58e924490d79cee8f19))
* **extension:** stop running in private windows and drop Private Pairings ([#1935](https://github.com/drzero42/nexorious/issues/1935)) ([1a0012c](https://github.com/drzero42/nexorious/commit/1a0012c99d5701582fa9b4b54838bb6759fb9a78))


### Bug Fixes

* **extension:** finish a Pairing from the popup in the background ([#1946](https://github.com/drzero42/nexorious/issues/1946)) ([0f6f4f8](https://github.com/drzero42/nexorious/commit/0f6f4f8c049268812ff23bbac9519c68b62e3373))
