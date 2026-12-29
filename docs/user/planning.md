---
sidebar:
  order: 3
---

# Planning

A library tells you what you *have*; the **Planning** page helps you decide what to play *next*. It's built around **pools** — named collections of games you're planning to play, that you can put in whatever order you like.

How you organise them is up to you. Keep one running "up next" list, or split your plans into as many pools as suit you — one per play partner ("co-op with Sam"), one per mood or genre ("RPGs," "quick shooters"), whatever fits how you decide. The same game can sit in several pools at once, and a pool can hold games you don't own yet alongside ones you do, so a pool is as much a plan for what to buy and play as for what to play next.

Create a pool from the Planning page — give it a name and, if you like, a colour — and drag your pools there to set the order they're listed in. From the keyboard, press Space on a pool's handle, move it with the arrow keys, and press Space again to drop it.

## A pool, and its queue

Open a pool and you get three stacked sections:

- **Queue** — the ordered list of games you plan to play. Drag cards to reorder them; the game at the top is marked **Play Next**, your on-deck pick. A pool you never reorder is just a flat list; a pool you do reorder is a proper queue. Either way it's the same thing — a queue is only a pool with an order you care about.
- **Candidates** — games you've earmarked for the pool but haven't placed in the queue yet. Promote a candidate into the **Queue** when you're ready to commit to an order, or demote one back out if you change your mind.
- **Suggestions** — games from your library and wishlist that match the pool's filter but aren't in the pool yet, each with an **Add** button. This is the "matches this pool — add?" list.

## Filling a pool

You can add a game to a pool from four places: the **Add** button in a pool's Suggestions list, the **Add to pool** action on a game's own page, **Pools…** in the [Command menu](getting-started.md#acting-on-a-game), and the bulk **Add to pool** control on the [Library](library.md#finding-games-in-your-library) page once you've selected several games at once. The first is for working through what a pool's filter turns up; the others are for dropping in a specific game wherever you happen to be looking.

## Seeing pools from the library

In the [Library](library.md#finding-games-in-your-library) and on the [wishlist](library.md#wishlist), a game that's in a pool shows a small pool icon at the end of its platform icons (next to its title in the list view). Click or tap the icon to see which pools the game is in, in your pool order, and its place in each: **Play Next**, its spot in the queue (**Queue #2**, …), or **Candidate**. Each pool name opens that pool. A game in no pool shows no icon.

The library's **Pools** filter narrows the list to games in the pools you pick, or to games that are **Not in any pool**, the ones you haven't planned yet. Like the other filters, picking several shows games in *any* of them. "Not in any pool" includes finished games, which leave every pool; add a play-status filter to leave them out. The filter only appears once you have a pool. In [nexctl](nexctl.md), `nexctl game list --in-pool <name>` (repeatable) and `--no-pool` filter the same way.

## The pool filter

Each pool can have one saved filter — **Add filter** (or **Edit filter**) at the top of the pool. It drives the Suggestions list: owned and wishlisted games matching it, minus whatever's already in the pool. The filter speaks the same facets as library search — play status, genre, theme, platform, storefront, tags, rating, game mode, perspective, time-to-beat, and [achievements](library.md#finding-games-in-your-library) — and you can stack several filter cards, where a game counts if it matches *any* of them.

Suggestions are simply this filter applied to your collection — nothing more. There's no hidden ranking or "for you" guesswork: a game shows up because it matches the filter you set, so the suggestions are entirely yours to shape. One thing worth knowing is that a game with no genre or theme recorded can't match a filter built on those, so the more complete your metadata, the more useful the suggestions. Finished games are left out automatically (see below), so you're never pointed at something you've already played.

## Wishlist games in a pool

A pool can include games you don't own yet, not just ones you do. A game you've [wishlisted](library.md#wishlist) shows a **Buy first** badge instead of the usual play controls, so you can tell at a glance which games you'd need to buy before playing. When you get one — either by [moving it to your library](library.md#wishlist) yourself or through a storefront sync — it turns into a normal owned game and keeps its place in the pool and queue, so you don't have to add it again.

## When you finish a game

When you set a game's [play status](library.md#tracking-your-progress) to **Completed**, **Mastered**, **Dominated**, **Dropped**, or **Not Interested**, it's automatically removed from every pool and queue it belongs to, and the queue moves on to the next game. This keeps your pools focused on what's still ahead of you, rather than games you're already done with. If you want to play one again later, just add it back.
