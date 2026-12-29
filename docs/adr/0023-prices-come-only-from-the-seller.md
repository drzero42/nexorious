# Prices come only from the seller

Price tracking (#2007) needs the current price of games a user wants to buy. Aggregators such as IsThereAnyDeal and psprices already collect prices from many stores, and the stores themselves answer price lookups with varying willingness.

We decided that a price comes only from the seller of the product, asked by the user's own server. An aggregator is never queried or scraped: its prices are its business, while a seller wants its prices seen. Asking the seller also keeps the list of games a user wants on their server; each Seller learns only which of its own products are looked up, and from which IP address.

A request says it is Nexorious wherever the seller answers one that does. Where a seller's API answers only its own client, the request names that client. It never poses as a browser. A seller that answers a server with a bot check is not worked around: until it offers another route, it is not a Seller. Each Seller has one rate limit shared by every user on the server, its published one where there is one.

## robots.txt

The API hosts of both first Sellers, `api.steampowered.com` and `api.gog.com`, disallow everything in `robots.txt`. That file addresses crawlers, which discover pages by following links. Price tracking discovers nothing: it asks an API for products a user chose, as the user's browser does when they open the store page. GOG [offers its price API for outside use](https://support.gog.com/hc/en-us/articles/4405004689297-How-to-join-the-GOG-Affiliate-Program) and limits it to 200 requests an hour per IP address, which the GOG Seller stays under.

The `robots.txt` of `www.nintendo.com` also reserves Nintendo's rights against web scraping and data mining. The same reasoning applies: the Nintendo eShop Seller looks up products of games a user tracks or searched for, and collects nothing else.

## The search key of Nintendo's store page

Nintendo's catalogue for the Americas is a hosted search that answers only with a key. We ask it with the one Nintendo's store page gives every visitor. It is public and only allows searching, and requests still say they are Nexorious. Nintendo can change it without notice: the Nintendo eShop then isn't answering in the Americas, nor for products looked up there from elsewhere, until Nexorious is updated.

## The PlayStation Store's terms and request IDs

Sony's website terms forbid automated access to its site and services. The PlayStation Store Seller asks the public API behind the store's own pages all the same, without a sign-in. It looks up only products a user tracks or searched for, collects nothing else, and says it is Nexorious. We accept the risk that Sony objects or blocks it.

That API answers only to request IDs on Sony's allowlist. Those of the four requests we make are built into Nexorious. When Sony retires one, the PlayStation Store isn't answering until Nexorious is updated; its products are never taken to be Gone.

## The Epic Games Store's launcher

The service behind the Epic Games Store answers its own launcher; a request that says it is Nexorious gets a bot check. That service is another route than the store's website, whose bot check we don't pass or answer. The Epic Games Store Seller asks through [`go-epicgames`](https://github.com/drzero42/go-epicgames), which names the launcher, as library sync does (ADR 0025). It uses no sign-in, and looks up only products a user tracks or searched for. When Epic stops answering it, the Epic Games Store isn't answering until Nexorious is updated; its products are never taken to be Gone.

## itch.io's pages and search box

itch.io offers each game's `data.json` for reading its price, and asks apps to read that and not its pages. But `data.json` doesn't name the currency ([itchio/itch.io#2000](https://github.com/itchio/itch.io/issues/2000)), and a price in Canadian or Australian dollars looks the same there as one in US dollars. So the itch.io Seller reads the game's page as well, for the currency and the platforms only.

It finds products through the search box of itch.io's own site, which is undocumented. When that changes, nothing new is found at itch.io until Nexorious is updated; products already followed keep their prices. `robots.txt` allows it, the pages and `data.json`. Every request says it is Nexorious, and none uses a sign-in.

## Humble Bundle's site

Humble's `robots.txt` forbids reading its site by automated means without written permission from Ziff Davis, its owner, and disallows the search page. The Humble Bundle Seller asks all the same, without a sign-in: as with the others above, it discovers nothing, looks up only products a user tracks or searched for, collects nothing else, and says it is Nexorious. We accept the risk that Humble objects or blocks it, and remove the Seller if it does.

On 2026-12-29 Humble's search answered some requests with a bot check, and others not. That is not worked around: a refused search is Humble not answering. By the rule above it would not be a Seller, but it is kept as one the admin has to switch on (#2232), since the risk is the server's: a block concerns its IP address, which all its users share. Until then neither of its Sellers is asked or shown. If it refuses most requests, both are removed.

The store API Humble used to serve answers with a bot check, so it is not asked. Prices come from a product's page and from the search of Humble's own site. That search is an action whose ID changes when Humble deploys, so it is read from the site's scripts, as library sync does. When it can't be read, Humble Bundle isn't answering until Nexorious is updated; its products are never taken to be Gone.

A mature game's page is behind an age check. It is never requested or answered: such a product is priced from the search, asked for by its name.

Humble's Steam keys are a Seller of their own, the first key seller: they redeem on Steam, so they are offered to who wants a game from Steam. Humble is the seller of the key, so its price comes from Humble as any other. The two Humble Sellers ask one site, so they share one rate limit.

## Considered options

- **IsThereAnyDeal's API.** One integration would cover most PC stores. Rejected: it would hand one company every user's wishlist and make price tracking depend on its terms.
- **Posing as a browser** where a store blocks servers. Rejected: it is dishonest and breaks whenever the check changes.

## Consequences

- Each Seller is its own work, and some may never be trackable.
- What a Seller doesn't say, we don't know. GOG quotes a price for a product its catalogue hides in a region, and nothing it answers by product ID says so: such a Listing shows a price the user may not be able to buy at.
- Steam doesn't say that a product is sold nowhere. One that has a page and nothing for sale is taken to be Gone when it is also not for sale in a second country.
- Steam's price answer has no currency, so the Steam Seller asks for the currency of each Deal region through one app that is priced in all of them.
- Nintendo's Japanese catalogue doesn't tell a season pass from a game sold as a set with its DLC. Neither is found there, since DLC must never pass for the game. Single DLC is found there. An upgrade pack is told from it only by its title.
- Nintendo's European catalogue has some season passes only in the entry of their game, where nothing says what they are. Those aren't found.
- The PlayStation Store has the prices of DLC apart from the game's, by the title ID in the product ID, so a DLC's product ID has no concept. The store names no Platforms for some older season passes, which aren't found.
- The Microsoft Store and GOG file DLC sold together as they file a set with the game. What such a product includes is looked up to tell the two apart.
- Nintendo's price API still quotes prices for Russia, where its eShop has stopped selling. It is treated as a country without an eShop.
- The PlayStation Store has prices only for a concept, a game with all its editions, so a product ID there carries its concept. A search names no concepts, so it looks up only the best matches with the words of the search in their title.
- The PlayStation Store's API still quotes prices for Russia, where Sony has stopped selling. It is treated as a country without a store.
- A PlayStation Store product is taken to be Gone when it is for sale neither in the user's Deal region nor in one country of each area known to have products of its own. One sold only in a few other countries looks Gone too.
- IGDB has an Epic offer's ID without its namespace, and a lookup needs both. An Epic Games Store product ID is the two together, and products are found by title only.
- Epic keeps a withdrawn game's offer, sometimes only with a sale date far in the future, as it does for a game whose launch slipped. Both show as not yet released, without the price Epic quotes, since nobody can buy at it.
- No Seller tells packs of in-game items from other DLC, so they are reported as DLC too. Only their title tells them apart (ADR 0024).
- IGDB has itch.io's numeric game IDs, but nothing public leads from one to a page. An itch.io product ID is the creator and the game in its page's address, and products are found by title only. A renamed game is found for as long as itch.io redirects its old address.
- A pre-order at itch.io answers exactly like a released game, so it shows as priced, not as not yet released.
- itch.io doesn't mark DLC, so its DLC counts as a game: a wishlisted game can be offered its own DLC there, and a wishlisted DLC is never followed without asking.
- itch.io publishes no rate limit. We stay at 600 requests an hour, and a lookup takes two.
- The search box of itch.io doesn't list every game there. One it leaves out, often a small one, can't be found.
- Humble prices a request for the country it comes from, and nothing in a request chooses another. Its products have prices only when the user's Deal region is that country, which the store's pages name; in any other they are not sold in the region. When the country can't be read, Humble Bundle isn't answering.
- Humble can price a product's download and its Steam key differently, and its page shows the key's price unless asked for the download. Each of the two Humble Sellers asks for what it sells. A few products come with a download that has no price of its own; those have one price.
- Humble's search shows one price for a product. Searched for downloads it is the download's, but searched for Steam keys it can be that of the download, or of the key for another store. So the search prices only products that are a Steam key and nothing else; any other's key is priced from its page, a request for each, which a search makes only for products with all its words in their title. When that page is behind the age check, the key's price can't be known: a search leaves the product out, and Humble isn't answering for one already followed.
- A Deal region other than the server's country has no Steam keys of Humble's to find, so that Humble isn't offered to everyone who buys from Steam. A key already followed is not sold in the region.
- Humble's search doesn't say that a product isn't sold in the country it answers for, or is permanently out of stock. One found there, or behind the age check, shows its price all the same.
- Humble marks some of its DLC, and only on their pages, so its DLC counts as a game, as itch.io's does.
- Humble publishes no rate limit. We stay at 600 requests an hour, for both Humble Sellers together. Finding the ID of its search takes up to one request for each script of the search page, so it is kept until Humble no longer knows it.
