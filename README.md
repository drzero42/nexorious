# Nexorious

> [!IMPORTANT]
> Nexorious v0.90.0+ is a **beta** stabilizing toward v1.0.0. It is usable, but
> expect rough edges while the schema and features are hardened before 1.0.
>
> **Upgrade contract:** you must be on **v0.17.1** (let it migrate fully) before
> upgrading to **v0.90.0 or later**. v0.90.0 adopts a fully-migrated v0.17.1
> database in place with zero data loss. Installs older than v0.17.1, or in an
> inconsistent state, are refused — step through v0.17.1 first, or use the
> export → fresh install → import fallback (see the admin guide).

A self-hosted web application for managing personal video game collections with comprehensive IGDB integration for tracking, organizing, and discovering games across multiple platforms and storefronts.

Nexorious was inspired by [Darkadia](https://darkadia.com) (RIP), a beloved game collection tracker that is no longer operating.

## What Nexorious is — and isn't

Nexorious is a self-hosted catalog and tracker for the games you own across many platforms and storefronts — Steam, Epic, GOG, PlayStation, Xbox, Nintendo, physical media, and more — gathered into one searchable source of truth and enriched automatically with metadata from IGDB. Increasingly, it is also a place to track play status and work through your backlog.

It is **not** a launcher or a library manager. Nexorious never installs, downloads, launches, or plays your games, and it does not touch your save files or game files. If that is what you are after, look at [Playnite](https://playnite.link/), [Heroic](https://heroicgameslauncher.com/), or [Lutris](https://lutris.net/).

## Reasons to use Nexorious

- **Your library is scattered across storefronts.** If you buy games on Steam *and* Epic *and* GOG *and* PlayStation *and* pick up the odd physical copy, Nexorious gives you one consolidated, searchable view of everything you own. This is its core value.
- **Stop buying games you already own.** Before grabbing that bundle or sale, check Nexorious to see whether — and on which storefront — you already own the game.
- **Search, don't type.** Add a game by searching for it — Nexorious pulls everything from IGDB automatically: cover art, descriptions, release dates, genres, ratings, and time-to-beat estimates. Your collection looks complete without manual data entry.
- **Own your data.** Self-hosted, a single server binary, no third-party cloud, MIT-licensed.
- **Automatic library sync** from Steam, PlayStation Network, GOG, Epic Games Store, Humble Bundle, and Amazon Games today, with more sources on the way.
- **Migrating from another tracker?** Whether you're leaving Darkadia (RIP), vglist, Grouvee, or Completionator, your collection doesn't have to stay behind. Export your library and import it straight into Nexorious — games, platforms, ratings, notes, and the date you added each game come across. Known formats are recognised automatically, and any other tracker's CSV can be mapped column-by-column.
- **You want to know how bad your pile of shame is.** Nexorious counts the games you own but have never played, so you can confront — and maybe finally shrink — your backlog.
- **You can't decide what to play next.** Planning pools turn your backlog into ordered queues — one per play partner, mood, or genre — and suggest games from your library and wishlist that fit.
- **You live in the terminal or work with AI agents.** Everything in the web UI is reachable from the `nexctl` command-line client, and AI chats and agents can browse and manage your collection over MCP.

## Reasons not to use Nexorious

- **You want to launch or play your games.** Nexorious is a catalog, not a launcher — use a launcher like Playnite, Heroic, or Lutris instead.
- **You only use a single storefront.** If everything you own is on Steam (or only PlayStation, or only Xbox), that storefront already shows you your whole library — cross-platform consolidation will not buy you much.
- **You want zero-ops or a hosted service.** There is no SaaS. You run the server and a PostgreSQL database yourself.
- **You're uncomfortable with AI-assisted code.** Nexorious is built extensively with it — see [AI-Assisted Development](#ai-assisted-development).
- **You do not want to be confronted by your pile of shame.** Seeing every unplayed game you own tallied up in one place can be sobering — if blissful ignorance suits you better, look away.

## Alternatives

- **Hosted web trackers** — [Backloggd](https://www.backloggd.com/), [Grouvee](https://www.grouvee.com/), [Completionator](https://www.completionator.com/), and [HowLongToBeat](https://howlongtobeat.com/) are the closest peers in what they do. They are zero-ops and often social, but they are cloud-hosted rather than self-hosted, and you do not own the data. Already on Grouvee or Completionator? Export your library from either and import it straight into Nexorious.
- **[Playnite](https://playnite.link/)** — an open-source desktop library aggregator, similar in spirit, but it *is* a launcher and runs only on the Windows desktop rather than as a self-hosted web app.
- **Spreadsheets / Notion** — the DIY default. Total control, but everything is manual: no library sync and no metadata enrichment.

## Features

- **Multi-Platform Game Tracking**: Support for Steam, Epic Games Store, PlayStation, Xbox, Nintendo, GOG, and physical media
- **Sync Integrations**: Automatic library sync from Steam, PlayStation Network (PSN), GOG, Humble Bundle, Epic Games Store (via legendary-gl), and Amazon Games (via nile)
- **Rich Game Discovery**: Search and import games from IGDB's extensive database with automatic metadata population
- **Progress Tracking**: Track play status, personal ratings, time played, and detailed notes
- **Wishlist**: Keep the games you want but don't own yet, with price-and-deal links; a game moves to your library when you buy it or a storefront sync finds it
- **Tags**: Your own coloured labels for organising games, usable in library filters
- **Planning**: Pools of games you plan to play, ordered into queues, with filter-driven suggestions; wishlisted games sit alongside owned ones, and finished games drop out automatically
- **Library Health**: Checks that flag inconsistent or out-of-date data in your collection, with one-click fixes
- **Notifications**: Hear about failing syncs, expired storefront sign-ins, finished jobs and more on any service [Shoutrrr](https://shoutrrr.nickfedor.com/latest/) supports — Telegram, Discord, Slack, Matrix, email, webhooks
- **Import & Export**: Export your collection to JSON or CSV; import from Nexorious's own JSON or CSV, a vglist JSON export, a Darkadia, Grouvee, or Completionator CSV, or any other tracker's CSV via column mapping
- **Command-line client**: `nexctl`, a separate optional download, covers cataloguing, pools, tags, syncs, import/export, and administration — handy for scripting and bulk edits
- **AI agent access (MCP)**: AI chats and agents connect with a read- or write-scoped API key to look up, add, and edit games, plan pools, review sync matches, and fix library issues
- **Multi-user**: One server hosts several users, each with their own collection; admins manage accounts in the web UI or with `nexctl`
- **Easy to self-host**: single Go server binary with the React SPA embedded — run the container image, the Helm chart, native `.deb`/`.rpm` packages, or the raw binary

## Documentation

- **[User Guide](https://nexorious.org/user/)** — using Nexorious day to day: adding and tracking games, finding things in your library, syncing your storefronts, and importing or exporting your collection.
- **[Admin Guide](https://nexorious.org/admin/)** — running a server: deployment (Docker, Helm, NixOS, single binary), configuration, IGDB setup, user management, backups, maintenance, the command-line tools, and upgrades.
- **[Development Guide](DEV.md)** — for contributors: building from source, the development environment, and the project layout.
- **[Contributing](CONTRIBUTING.md)** — before you start on an issue: how to check it is free and claim it with `/assign`, and what a pull request needs.

## AI-Assisted Development

Nexorious was built with extensive use of AI coding tools. AI assistance was used throughout the project for code generation, architecture decisions, debugging, and documentation.

This is an intentional choice — Nexorious is partly an experiment in what AI-assisted software development can produce. If you have strong objections to AI-generated or AI-assisted code, Nexorious may not be the right project for you.

## Trademarks and Copyright

All mentioned trademarks, brand names, and logos for gaming platforms and storefronts (including but not limited to PlayStation, Xbox, Nintendo, Steam, Epic Games Store, GOG, Apple App Store, Google Play Store, and others) are the property of their respective owners. These trademarks are used solely for identification and compatibility purposes.

The use of these trademarks and brand names does not imply any affiliation, endorsement, or partnership with the respective companies. All rights to these trademarks remain with their original owners.

The logos and icons used in this application are sourced from SVG Repo and other public repositories under various open-source licenses (MIT, CC0, Logo License, etc.).

## License

MIT License — see LICENSE file for details.

---

**Self-hosted game collection management made simple.**
