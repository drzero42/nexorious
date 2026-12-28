# Prices come only from the seller

Price tracking (#2007) needs the current price of games a user wants to buy. Aggregators such as IsThereAnyDeal and psprices already collect prices from many stores, and the stores themselves answer price lookups with varying willingness.

We decided that a price comes only from the seller of the product, asked by the user's own server. An aggregator is never queried or scraped: its prices are its business, while a seller wants its prices seen. Asking the seller also keeps the list of games a user wants on their server; each Seller learns only which of its own products are looked up, and from which IP address.

A request says it is Nexorious and never poses as a browser. A seller that answers a server with a bot check is not worked around: until it offers another route, it is not a Seller. Each Seller has one rate limit shared by every user on the server, its published one where there is one.

## robots.txt

The API hosts of both first Sellers, `api.steampowered.com` and `api.gog.com`, disallow everything in `robots.txt`. That file addresses crawlers, which discover pages by following links. Price tracking discovers nothing: it asks an API for products a user chose, as the user's browser does when they open the store page. GOG [offers its price API for outside use](https://support.gog.com/hc/en-us/articles/4405004689297-How-to-join-the-GOG-Affiliate-Program) and limits it to 200 requests an hour per IP address, which the GOG Seller stays under.

The `robots.txt` of `www.nintendo.com` also reserves Nintendo's rights against web scraping and data mining. The same reasoning applies: the Nintendo eShop Seller looks up products of games a user tracks or searched for, and collects nothing else.

## The search key of Nintendo's store page

Nintendo's catalogue for the Americas is a hosted search that answers only with a key. We ask it with the one Nintendo's store page gives every visitor. It is public and only allows searching, and requests still say they are Nexorious. Nintendo can change it without notice: the Nintendo eShop then isn't answering in the Americas, nor for products looked up there from elsewhere, until Nexorious is updated.

## Considered options

- **IsThereAnyDeal's API.** One integration would cover most PC stores. Rejected: it would hand one company every user's wishlist and make price tracking depend on its terms.
- **Posing as a browser** where a store blocks servers. Rejected: it is dishonest and breaks whenever the check changes.

## Consequences

- Each Seller is its own work, and some may never be trackable.
- What a Seller doesn't say, we don't know. GOG quotes a price for a product its catalogue hides in a region, and nothing it answers by product ID says so: such a Listing shows a price the user may not be able to buy at.
- Steam doesn't say that a product is sold nowhere. One that has a page and nothing for sale is taken to be Gone when it is also not for sale in a second country.
- Steam's price answer has no currency, so the Steam Seller asks for the currency of each Deal region through one app that is priced in all of them.
- Nintendo's Japanese catalogue doesn't tell a season pass from a game sold as a set with its DLC. Neither is found there, since DLC must never pass for the game.
- Nintendo's price API still quotes prices for Russia, where its eShop has stopped selling. It is treated as a country without an eShop.
