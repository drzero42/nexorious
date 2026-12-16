#!/usr/bin/env bash
# Pin the nile source tarball that NILE_VERSION in the Dockerfile names.
#
# Renovate bumps NILE_VERSION and runs this as a postUpgradeTask, so a nile PR
# arrives with NILE_SHA256 and the install block in
# docs/admin/storefront-sync.md (the tarball URL, its sha256 and the
# nile-<version> directory) in Renovate's own commit. It also works by hand
# from the repo root.
#
# Whether the new release still takes library-status.patch is not checked
# here: the image build applies it and fails the PR when it no longer does.
set -euo pipefail

cd "$(dirname "$0")/../../.."

version="$(sed -nE 's/^ARG NILE_VERSION=([0-9][0-9A-Za-z.+-]*)$/\1/p' Dockerfile)"
if [ -z "$version" ]; then
  echo "ARG NILE_VERSION line not found in Dockerfile" >&2
  exit 1
fi
if ! grep -qE '^ARG NILE_SHA256=[0-9a-f]{64}$' Dockerfile; then
  echo "ARG NILE_SHA256 line not found in Dockerfile" >&2
  exit 1
fi

url="https://github.com/imLinguin/nile/archive/refs/tags/v${version}.tar.gz"
tarball="$(mktemp)"
trap 'rm -f "$tarball"' EXIT
curl -fsSL -o "$tarball" "$url"
sha="$(sha256sum "$tarball" | awk '{print $1}')"

sed -i -E "s|^ARG NILE_SHA256=[0-9a-f]{64}$|ARG NILE_SHA256=${sha}|" Dockerfile

guide=docs/admin/storefront-sync.md
sed -i -E \
  -e "s|github\.com/imLinguin/nile/archive/refs/tags/v[^/]+\.tar\.gz|github.com/imLinguin/nile/archive/refs/tags/v${version}.tar.gz|" \
  -e "s|echo \"[0-9a-f]{64}  nile\.tar\.gz\"|echo \"${sha}  nile.tar.gz\"|" \
  -e "s|nile-[0-9][0-9.]*[0-9]|nile-${version}|g" \
  "$guide"

if ! grep -qF "refs/tags/v${version}.tar.gz" "$guide" || ! grep -qF "${sha}  nile.tar.gz" "$guide"; then
  echo "The nile install block in $guide was not updated; check its format" >&2
  exit 1
fi

echo "nile ${version}: sha256 ${sha}"
