#!/usr/bin/env bash
# Regenerate brand-icon binary assets from the master SVGs.
# Requires librsvg (rsvg-convert) and imagemagick (convert) — provided by devenv.
set -euo pipefail

cd "$(dirname "$0")/.."

LOGO=ui/frontend/public/logo.svg
FAVICON_SVG=ui/frontend/public/favicon.svg

rsvg-convert -w 180 -h 180 "$LOGO" -o ui/frontend/public/apple-touch-icon.png
rsvg-convert -w 192 -h 192 "$LOGO" -o ui/frontend/public/icon-192.png
rsvg-convert -w 512 -h 512 "$LOGO" -o ui/frontend/public/icon-512.png

# The maskable icon (web app manifest) fills the square with the logo's violet,
# and shrinks the logo to 400px so its artwork stays inside the central 80%
# circle a launcher may crop to (the farthest star is 48.5% of the logo's width
# from its centre: 194px of the 204.8px safe radius).
rsvg-convert -w 400 -h 400 "$LOGO" |
  convert -size 512x512 xc:'#6d28d9' - -gravity center -composite -depth 8 \
    ui/frontend/public/icon-maskable-512.png
rsvg-convert -w 256 -h 256 "$LOGO" -o deploy/helm/icon.png

# favicon.ico carries multiple sizes; ImageMagick handles the multi-size pack.
convert -background none "$FAVICON_SVG" \
  -define icon:auto-resize=16,32,48 \
  ui/frontend/public/favicon.ico

echo "Regenerated:"
echo "  ui/frontend/public/apple-touch-icon.png"
echo "  ui/frontend/public/icon-192.png"
echo "  ui/frontend/public/icon-512.png"
echo "  ui/frontend/public/icon-maskable-512.png"
echo "  ui/frontend/public/favicon.ico"
echo "  deploy/helm/icon.png"
