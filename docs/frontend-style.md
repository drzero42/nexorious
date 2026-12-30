# Frontend style

The rules the SPA's look follows, so a new screen matches the rest in both
themes. Token values live in `ui/frontend/src/styles/globals.css` and nowhere
else; this document says which token to use, not what it is. There are two
checked exceptions. The Browser helper's copy, `extension/src/tokens.css`: the
helper ships its source files, so it keeps the tokens its pages use, and
`extension/test/tokens.test.mjs` fails when a value there differs from
`globals.css`. The helper's pages follow the rules here too. And the public
site's copy, `site/src/styles/tokens.css`, which `site/test/tokens.test.mjs`
checks the same way: the SPA's stylesheet pulls in Tailwind, which the site
does not use.

## Colour

Every colour is a theme token (`bg-card`, `text-muted-foreground`,
`border-input`, `text-status-completed`, …), so both themes and the contrast
rules hold everywhere. `src/styles/palette-guard.test.ts` fails on a Tailwind
palette class (`text-green-600`) or a hex colour in app code. The one
exception is user-chosen tag colours (`color-picker.tsx`, `tag-selector.tsx`):
they are data.

| Need | Token |
|---|---|
| Page, panel, menu/dialog surface | `background`, `card`, `popover` |
| Text, secondary text | `foreground`, `muted-foreground` |
| Primary action, link, selection | `primary` |
| Hover row, highlighted menu item | `accent` |
| Divider, panel outline (decorative) | `border` |
| Input, checkbox, outline-button border (must reach 3:1) | `input` |
| Focus | `ring` |
| Success, warning, info, error | `success`, `warning`, `info`, `destructive`, each with a `-muted` fill |
| Play status (text, icon, spine) | `status-<status>`, through `StatusLabel` or `statusColor()` |
| Rating stars | `star`, `star-off` |
| No-cover tile | `tile`, `tile-foreground` |
| Sidebar and the game detail band | `sidebar-*` |

- Role colours (`text-success`, …) go on `background`, `card` or their own
  `-muted` fill, never on a saturated fill.
- Colour never carries meaning alone: a status has an icon and a label, the
  active nav item has a dot, a destructive button has a label.
- A new token is added to both `:root` (daylight) and `.dark` (night) and
  checked for contrast in both.

## Contrast

Text reaches 4.5:1 and UI parts (borders of controls, icons that carry
meaning, focus ring) reach 3:1, against every surface they sit on, in both
themes. Check daylight and night before calling a screen done.

## Type

| Utility | Use |
|---|---|
| `text-heading-xl` | the page title, the one h1 (`PageHeader` sets it) |
| `text-heading-lg` | section titles |
| `text-heading-md` | panel and dialog titles (`CardTitle`) |
| `text-display` | big figures (dashboard, game detail stats) |
| default, `text-body-sm`, `text-caption` | body, dense rows and meta, helper text |

- Archivo (`font-display`, used by the heading and display utilities) is for
  titles and figures only; everything else is Geist.
- Numbers that are compared (hours, ratings, counts) use `tabular-nums`.
- Sentence case. No all-caps or tracked-out labels.

## Shape and depth

- Radius: `rounded-sm` (2px) for chips and badges, `rounded-md` (4px) for
  buttons, inputs and menu items, `rounded-lg` (6px) for panels, covers and
  dialogs. Nothing larger.
- Panels show depth by surface colour (background → card → popover), not by
  shadow. Only floating layers (menus, popovers, dialogs, sheets, toasts) get
  `shadow-float`.
- Never put a `Card` inside a `Card`: a nested group is a `text-heading-md`
  title and a `border-t` divider.

## Components

Reuse these before building something new:

- **`PageHeader`** (`components/layout/page-header`): every page's title,
  optional count, description, back link and actions. It renders the page's
  only h1. `PageHeaderLinkAction` gives an action that turns icon-only below
  `sm`.
- **`StatusLabel`** (`components/games/status-label`): play status as icon and
  label in its status colour; `variant="chip"` in tables.
- **`GameCard`** (`components/games/game-card`): the cover tile. A game opens
  through a real link to `/games/$id`; checkboxes, drag handles and actions
  are siblings of the link, never inside it.
- **`Card`**: a panel.
- **`Alert`** (`info`, `success`, `warning`, `destructive`): any banner-like
  message. Don't build a coloured box by hand.
- **`Badge`** (`default`, `secondary`, `outline`, `destructive`, `muted`).

### Buttons

| Variant | Use |
|---|---|
| `default` | the primary action |
| `outline` | secondary actions |
| `ghost` | toolbar and icon buttons, back links |
| `overlay` | an icon button on top of an image, such as the pencil on a cover |
| `link` | inline links styled as buttons |
| `destructive` | a delete or remove action that opens a confirmation (red outline) |
| `destructive-solid` | only the confirm button of a dialog that deletes or removes data |

`AlertDialogAction` takes the same `variant` prop. A confirm that destroys
data uses `variant="destructive-solid"`; one that doesn't (disconnect, cancel
a job, reset to defaults) keeps the default. Don't style a button through
`className` colour classes.

Sizes: `sm` 32px, `default` 36px, `lg` 44px, `icon` 36×36, `icon-sm` 28×28. Icon-only buttons
need an `aria-label` from the i18n catalogs.

## Focus

One focus style for everything: the base `:focus-visible` outline in the ring
colour with its halo. Don't add `focus-visible:ring-*` classes or
`outline-none`. The exception is an element whose container draws the focus
instead (a game title link inside its row or card, through
`has-[a:focus-visible]`). The `overlay` button draws the same outline without
the gap, against its own solid background, so it shows on a light image too.

## Layout and responsive

- Breakpoints are Tailwind's: below `md` a top bar with a drawer, from `md` an
  icon rail whose button opens the same drawer, from `lg` the full sidebar.
  The drawer is the only place below `lg` with the labels and the version
  footer.
- Card-vs-table swaps use `useMediaQuery` and render one tree (see
  `AGENTS.md`). CSS `hidden md:block` toggles are for presentational details.
- Below `sm` page actions go icon-only; nothing may scroll horizontally at
  390px wide.
- Space under the page header is 16px; between sections 32px.
- Touch targets are at least 24×24px.
- Nothing animates on its own; motion follows a user action and respects
  `prefers-reduced-motion`.

## Theme gotchas

- The rail and the game detail band carry a `dark` class so their contents
  use night colours in both themes. Sidebar tokens are therefore set on
  `:root` and `html.dark`, not `.dark`, or the rail's own `dark` class would
  switch them.
- `.dark` is an unlayered rule and beats Tailwind utilities. To override a
  token inside a `dark` subtree, use the important modifier:
  `[--accent:var(--sidebar-accent)]!`.
- In daylight, `.detail-band` remaps `--background`, `--muted-foreground`,
  `--ring`, `--accent`, `--input` and `--star-off` to violet-band values.
  Coloured text is avoided inside it, because a light cover behind the blur
  can lift the background.
