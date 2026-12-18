# Third-party material

Nexorious is MIT-licensed (see [LICENSE](LICENSE)). It builds on the work below, which keeps its own license.

## Bundled software

The official container image ships two storefront command-line tools. Nexorious runs each as a separate program; neither is linked into Nexorious.

| Tool | Used for | License | Version | Source |
|------|----------|---------|---------|--------|
| [legendary](https://github.com/derrod/legendary) | Epic Games Store sync | GPL-3.0-or-later | 0.21.1 | [derrod/legendary](https://github.com/derrod/legendary) |
| [nile](https://github.com/imLinguin/nile) | Amazon Games sync | GPL-3.0-only | 1.2.0, modified | [imLinguin/nile](https://github.com/imLinguin/nile) and [our patch](deploy/docker/nile/library-status.patch) |

The image carries one change to nile: `deploy/docker/nile/library-status.patch`, which makes nile stop on a library page that failed to load instead of accepting the library read so far as complete. The patch is licensed under GPL-3.0, like nile, not under Nexorious's MIT license. The complete source of the nile in the image is the upstream release tag named above with that patch applied, as the [Dockerfile](Dockerfile) does. The versions above are the ones the image pins in the Dockerfile. In the image, this file, Nexorious's license and the nile patch are in `/usr/share/doc/nexorious/`, and each tool's license text is in its package's `dist-info/licenses/` directory under `/usr/lib/python3*/site-packages/`.

## Game data

Game metadata (titles, covers, release dates, genres and more) comes from [IGDB](https://www.igdb.com/).

## Logos and icons

The platform, storefront and deal-site logos in [`ui/frontend/public/logos/`](ui/frontend/public/logos/) come from [SVG Repo](https://www.svgrepo.com/), [Simple Icons](https://simpleicons.org/), the owners' press kits and sites, and recreations made for this project. Each logo's directory has a `SOURCE.txt` naming its source and license. The logos are trademarks of their owners and are used only to identify their platforms and stores.

## Fonts

| Font | License |
|------|---------|
| [Archivo](https://github.com/Omnibus-Type/Archivo) | SIL Open Font License 1.1 |
| [Geist Sans and Geist Mono](https://github.com/vercel/geist-font) | SIL Open Font License 1.1 |

They are bundled through [Fontsource](https://fontsource.org/); each package's `LICENSE` holds the full license text.

## Libraries

The Go modules in [`go.mod`](go.mod) and the npm packages in [`ui/frontend/package.json`](ui/frontend/package.json) are used under their own licenses, which ship with their sources.
