---
sidebar:
  order: 4
---

# Tracking prices

Nexorious can follow the price of a game on your [wishlist](library.md#wishlist) and [notify you](notifications.md) when it is cheap enough. It follows prices on Steam, GOG, the Microsoft Store, the Nintendo eShop, the PlayStation Store, the Epic Games Store, itch.io and, if whoever runs the server has [turned it on](../admin/admin-section.md#price-tracking), Humble Bundle, including its Steam keys. It asks those stores themselves, so [no price site learns what you want to buy](#where-prices-come-from).

If you don't see **Track prices** on a wishlisted game, whoever runs the server has [turned price tracking off](../admin/admin-section.md#price-tracking).

## Getting started

Open a wishlisted game and choose **Track prices**. The first time, a dialog asks for two things:

- your **deal region**, the country whose prices you see
- the **minimum discount** worth telling you about, which you can change for each game

Nexorious then looks for the game on the storefronts its page shows, for the platforms its page shows. Those are your defaults until you [choose others for that game](#platforms-and-storefronts).

To track your whole wishlist at once, use [**Track all**](#track-all) on the Wishlist page.

### Your defaults

You set your default platforms, storefronts and minimum discount in your profile, under **Price tracking**. The default platform is PC (Windows) and the default storefronts are all those Nexorious can follow prices on, including ones added later, until you choose your own. New defaults apply to the games you track from then on.

You also choose there how often prices are checked: every hour, daily, weekly or only by hand. Your deal region is in your profile too.

### Stopping

**Stop tracking** on the game's page drops the products you follow and their maximum prices. Tracking also ends when the game leaves your wishlist.

## Choosing products

When Nexorious is sure of the product, it follows it at once. Otherwise the game's page shows **Choose a product**: pick one or more, such as the standard and the deluxe edition. **Find a product** opens the same list at any time, and can search with other words. A storefront without the game is shown as **Not found**, with a **Search** in case it goes by another name there. **Not looked for yet** means that Nexorious learned to follow prices there after you started tracking the game: **Search** looks for it.

For each product the page shows the last price, the discount, when it was checked, and whether it is on target. Instead of a price, or next to one, it can say:

- **Not sold in your region** or **Not yet released** — the product is still followed, and pre-order prices count.
- **No longer sold** — the store has withdrawn the product. Remove it, or find another one.

### Platforms and storefronts

- **Wanted on** — the platforms you want this game on. They start as your default; **Change** chooses others for this game, tracked or not. Only products for one of them are followed. Which platforms a product counts for depends on the store: see [Notes per store](#notes-per-store).
- **Buy from** — the storefronts to follow this game on. They start as your default too, and **Change** chooses others for this game, tracked or not. Nexorious looks for the game first, and you can only choose a storefront that has it. If you leave one out, the products you followed there go, with their maximum prices.

### Products found by title

On Steam, GOG and the Microsoft Store, Nexorious goes by the products IGDB lists for the game. Where IGDB lists none, and always on the Nintendo eShop, the PlayStation Store, the Epic Games Store, itch.io and Humble Bundle, its Steam keys included, it goes by the title. It then follows a product at once when it has exactly the game's title, is sold in your deal region, and no other product for the platforms you want has a title that starts with the game's. If there are others, such as a bundle with the DLC, a deluxe edition or a Nintendo Switch 2 Edition, you choose.

A different game with the same name could be followed by mistake: its title and price are on the page, and you can remove it. In some countries the [PlayStation Store](#playstation-store) titles games so that you usually choose yourself.

### DLC

You can track a wishlisted DLC or expansion like any game. Nexorious looks for DLC with exactly its title, and also offers sets with the game whose title starts with the DLC's, such as "ELDEN RING Shadow of the Erdtree Edition". It never follows a set without asking. If a store titles the DLC differently, search for that title when you choose products.

Cosmetic packs aren't offered unless you search for their exact title, and for any other game on your wishlist DLC is never offered. [itch.io](#itchio) and [Humble Bundle](#humble-bundle) are the exceptions to these rules.

Some season passes can't be found: those of the Nintendo eShop in Japan, some in its European countries, and some older ones on the PlayStation Store.

## Targets and notifications

A product is on target when any of these holds:

- It has at least the game's **minimum discount**.
- It costs no more than the **maximum price** you set for it.
- It is free.

The minimum discount is for the whole game. A maximum price belongs to one product and is in the currency its store sells it in, so you can set it once the product has a price. Prices are never converted between currencies.

You're told once per sale, and again only if the price drops further. A price you've already seen on the page isn't notified. The **Wishlist** events on your [notification settings](notifications.md) decide what you hear about.

**Check now** checks all your tracked games, without a notification. It is on a tracked game's page, and on your Wishlist page once you track a game.

If you change your deal region, the prices are looked up again there. A maximum price you set in another currency is ignored until you set a new one.

## The Wishlist page

Your **Wishlist** page shows each tracked game's best price, with the discount, who sells it and, when it isn't the standard one, the edition. A product on target goes before one that isn't; after that the best price is a free one, then the lowest. Between prices in different currencies, the highest discount wins.

A game without a price says why, such as **Choose a product** or **Not sold in your region**: open it to sort that out. **Only games on target** shows just the games you can buy at your price.

### Track all

**Track all** starts tracking every game on your wishlist that isn't tracked yet, with your defaults, or the platforms and storefronts you chose for a game. If you haven't set up price tracking, you're asked for your defaults first. Games you already track are left as they are.

The stores limit how fast Nexorious may ask them, so a long wishlist can take hours. You can leave the page and come back to see how far it is, or cancel it, which keeps the games tracked so far. When it is done, you get one notification of the newly tracked games that are already on target, if there are any.

## Notes per store

### Steam and GOG

A game on either counts for Windows, Mac and Linux alike. A game you want only on a console isn't followed there.

### Microsoft Store

It sells games for Windows, Xbox One and Xbox Series X/S, some of them as separate products. Its PC games count for Windows only.

### Nintendo eShop

A Nintendo Switch game counts for Switch 2 as well, which plays it, but a Switch 2 game or Nintendo Switch 2 Edition counts for Switch 2 only.

It can be followed when your deal region is one of these. In any other, nothing is found there:

- Europe, except countries where Nintendo has no eShop or has stopped selling, such as Ukraine and Russia
- Australia, New Zealand, South Africa and Israel
- the US, Canada, Mexico, Brazil, Argentina, Chile, Colombia and Peru
- Japan, where season passes and games sold as a set with their DLC aren't found, and many games only by their Japanese title

### PlayStation Store

The store says of each product whether it is for PS4, PS5 or both; a PS4 product doesn't count for PS5.

It can be followed in every deal region with a store. Nothing is found there in China, Georgia, Iraq, Kazakhstan, Pakistan, the Philippines and Vietnam, which have none Nexorious can ask, or in Russia, where it has stopped selling. In some countries, such as Japan and South Korea, some games are found only by their local title. The store of Hong Kong, Taiwan, South Korea and parts of Southeast Asia puts a game's languages in its title, so there you usually choose the product yourself.

The price is the one anybody can buy at: prices that need PlayStation Plus, EA Play, Ubisoft+ or another subscription are ignored, and a game you can only get with one isn't found.

### Epic Games Store

A game there counts for Windows, Mac and Linux alike, and one you want only on a console isn't followed there. The store can be followed in every deal region. A game that isn't for sale yet shows no price, unless you can buy it in advance.

### itch.io

A game with a download for Windows, Mac or Linux counts for all three, and one you can play in the browser counts for Web browser. One with neither, such as an Android-only game, isn't offered.

It can be followed in every deal region. It has one price for everyone, in the currency the game's creator chose, so your deal region changes nothing there. A name-your-own-price game without a minimum shows as free, and one with a minimum at that minimum. A pre-order shows its price like a released game.

itch.io doesn't say what is DLC, so you always choose a DLC there yourself, and a game's DLC can be among the products offered for the game. Its own search leaves out some games, often small ones, and Nexorious can't find those.

### Humble Bundle

Humble Bundle is only there if whoever runs the server has [turned it on](../admin/admin-section.md#price-tracking). It sometimes refuses to answer, so looking for a game there can fail.

Humble sells games as a download and as a key for Steam. The two are followed apart, as each can have its own price:

- **Downloads** are followed when you buy from **Humble Bundle**.
- **Steam keys** are followed when you buy from **Steam**, next to Steam's own price. They show as **Humble Bundle (Steam key)**.

Humble Bundle is only worth choosing when your deal region is the country your Nexorious server is in. Humble always answers with the prices of the country it is asked from, so in any other deal region its downloads show as **Not sold in your region**, and its Steam keys aren't found. A Steam key you already follow shows as **Not sold in your region** too.

A game for Windows, Mac or Linux counts for all three, and one you want only on a console isn't followed there. A game sold only as a key for another store, such as Epic or Ubisoft, isn't found. Neither is the Steam key of a mature game that Humble also sells in another way, since Humble shows its price only after an age check. The Humble Choice member discount is ignored.

Humble doesn't reliably say what is DLC, so you always choose a DLC there yourself, and a game's DLC can be among the products offered for the game.

## Where prices come from

Every price comes from the store that sells the product. Sites that compare prices across stores could answer for many of them at once, but the one asked would then hold the list of games you want. Here that list stays on your Nexorious server.

### What the stores are told

Your server asks, not your browser, so a store sees the server's IP address. It is asked only about its own products:

- **To check a price**, it gets the IDs of the products and, where its prices depend on it, the deal region. To tell a withdrawn product from one that isn't sold in your region, some stores are asked about other countries as well.
- **To find a product**, it gets the game's title, or the words you search for, and again the deal region where it matters.

Humble Bundle is never told your deal region: it goes by the country of the server's IP address.

Nintendo's catalogue for the Americas runs at a search company, Algolia, so that company gets the titles, search words and product IDs looked up there.

A store can therefore see which of its products your server follows, but not which user follows them. IGDB, where the game's details come from, is also asked which store products it knows for the game.

No sign-in is used, even for a store you have [connected](sync.md).

## Storefronts that aren't followed

These have nothing to price:

- **Physical**, **Telltale Games** and **Amazon Games**
- **Stadia Store**, **Ouya Store**, **BlackBerry World** and **Zeebo**, which have closed

These aren't followed yet, and may never be: Apple App Store, Battle.net, EA app, GamersGate, Google Play Store, Meta Horizon Store, Playdate Catalog, Rockstar Store and Ubisoft Connect.
