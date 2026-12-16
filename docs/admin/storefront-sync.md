---
sidebar:
  order: 11
---

# Storefront sync

## Epic Games Store sync

Most storefront syncs need nothing from you as the operator — each user supplies their own credentials from their profile, and Nexorious talks to the store's API directly. **Epic is the exception:** it works through the `legendary` command-line tool (from the legendary-gl project), so `legendary` has to be available to the server, and you point Nexorious at a writable directory for its temporary files with `LEGENDARY_WORK_DIR`. While `LEGENDARY_WORK_DIR` is unset, Epic sync is disabled and users can't connect an Epic account: the sync pages show Epic as unavailable on this server, and users' scheduled Epic syncs pause until it is set again.

Getting `legendary` in place depends on how you deploy:

- **Official container image** — `legendary` is already bundled in the image, so there's nothing to install. Just set `LEGENDARY_WORK_DIR` to a writable path. The provided `deploy/docker/docker-compose.yml` already does this (it sets `LEGENDARY_WORK_DIR` and mounts a volume for it), so Epic sync works out of the box there.
- **Single binary / from source** — install `legendary` (the legendary-gl package) on the host yourself, so the `legendary` command is on the server's `PATH`, then set `LEGENDARY_WORK_DIR`.
- **Native package (`.deb`/`.rpm`)** — `legendary` is **not** bundled in the packages (it is a pip tool with no distro package). Install it yourself (`pipx install legendary-gl` or `pip install --user legendary-gl`) so `legendary` is on the service's `PATH`, then set `LEGENDARY_WORK_DIR`. Epic sync degrades gracefully — everything else works — while it is absent.

Either way, point `LEGENDARY_WORK_DIR` at a writable directory and restart the server. It doesn't need to persist: the Epic sign-in is stored (encrypted) in the database, and the directory only holds files while a sign-in or sync runs. Steam, PlayStation, GOG, and Humble Bundle sync have no such requirement.

## Amazon Games sync

Amazon Games sync works through the `nile` command-line tool ([imLinguin/nile](https://github.com/imLinguin/nile), the Amazon Games client Heroic uses), version 1.2.0 or newer. It needs no directory or setting: each run uses a temporary directory that is deleted afterwards, and the sign-in is kept encrypted in the database. While `nile` is not on the server's `PATH`, Amazon sync is disabled and users can't connect an Amazon account: the sync pages show Amazon Games as unavailable on this server, and users' scheduled Amazon syncs pause until nile is back. A sign-in in progress is carried by the browser, encrypted with `DB_ENCRYPTION_KEY`, so it finishes on any replica and survives a restart; changing that key during a sign-in means starting it again. Disconnecting Amazon also deregisters that device from the Amazon account when it can.

- **Official container image**: `nile` is bundled, so Amazon sync works out of the box. It carries one fix to nile (`deploy/docker/nile/`): unpatched, nile accepts a failed last page of the library as if it were complete, and a sync would then mark the games on that page as removed.
- **Single binary / from source, or native package (`.deb`/`.rpm`)**: install nile yourself, from its tagged source with the same patch (the command below installs the version the image ships), so `nile` is on the service's `PATH`. nile has no PyPI release, and its prebuilt binaries cannot take the patch. It goes in its own virtual environment (Debian and Ubuntu need the `python3-venv`, `patch` and `curl` packages), linked onto `PATH`. From a checkout of this repository, as root; the chain stops at the first step that fails:

  ```sh
  curl -fsSL -o nile.tar.gz https://github.com/imLinguin/nile/archive/refs/tags/v1.2.0.tar.gz \
    && echo "a06dd595248f0b4bf8fccf2b14a534391c94b810f725b6bbeaca92bc3ac2673d  nile.tar.gz" | sha256sum -c - \
    && tar -xzf nile.tar.gz && rm -rf nile-1.2.0/assets \
    && patch -d nile-1.2.0 -p1 < deploy/docker/nile/library-status.patch \
    && python3 -m venv /opt/nile \
    && /opt/nile/bin/pip install ./nile-1.2.0 \
    && ln -sf /opt/nile/bin/nile /usr/local/bin/nile
  ```
- **Nix**: the package puts nixpkgs' nile on the server's `PATH`, with the same patch, so Amazon sync works out of the box.

## Why sync and import take a while

Syncs and imports are paced deliberately, so a first run over a large library isn't instant. Every game brought in is looked up in IGDB for its metadata, and both IGDB and the storefront APIs cap how many requests they accept per second. Nexorious throttles its outbound calls to stay within those published limits — exceeding them risks HTTP 429s and temporary blocks that would only slow things down further. This is expected behaviour, not a misconfiguration, and it's the answer when a user asks why a large sync is taking a while.

The defaults already match the providers' limits, so there's normally nothing to change. The rates and burst allowances are tunable if you have a reason — see `IGDB_REQUESTS_PER_SECOND`, `IGDB_BURST_CAPACITY`, `STEAM_REQUESTS_PER_SECOND`, and `STEAM_BURST_CAPACITY` in the [configuration reference](configuration.md#full-reference). Lower them only if asked to; raising them past what a provider allows is counterproductive.
