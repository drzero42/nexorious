#!/usr/bin/env bash
# Pin the legendary wheel that LEGENDARY_VERSION in the Dockerfile names.
#
# Renovate bumps LEGENDARY_VERSION and runs this as a postUpgradeTask, so a
# legendary PR arrives with LEGENDARY_SHA256 in Renovate's own commit. It also
# works by hand from the repo root.
#
# The image installs legendary with pip's --require-hashes, so a build fails
# on a wheel other than the one hashed here.
set -euo pipefail

cd "$(dirname "$0")/../../.."

version="$(sed -nE 's/^ARG LEGENDARY_VERSION=([0-9][0-9A-Za-z.+-]*)$/\1/p' Dockerfile)"
if [ -z "$version" ]; then
  echo "ARG LEGENDARY_VERSION line not found in Dockerfile" >&2
  exit 1
fi
if ! grep -qE '^ARG LEGENDARY_SHA256=[0-9a-f]{64}$' Dockerfile; then
  echo "ARG LEGENDARY_SHA256 line not found in Dockerfile" >&2
  exit 1
fi

# legendary is pure Python and publishes one wheel for every platform. A
# release without it fails here.
url="https://files.pythonhosted.org/packages/py3/l/legendary-gl/legendary_gl-${version}-py3-none-any.whl"
wheel="$(mktemp)"
trap 'rm -f "$wheel"' EXIT
curl -fsSL -o "$wheel" "$url"
sha="$(sha256sum "$wheel" | awk '{print $1}')"

sed -i -E "s|^ARG LEGENDARY_SHA256=[0-9a-f]{64}$|ARG LEGENDARY_SHA256=${sha}|" Dockerfile

echo "legendary ${version}: sha256 ${sha}"
