# nix/guides.nix
#
# The help the binary serves at /help/ (docs/embed.go): the site (site/) built
# with NEXORIOUS_SITE=help. Its build reads outside site/ (the guides in docs/,
# the logo and favicons in ui/frontend/public/, the release manifest) and
# writes docs/dist/, so it unpacks the whole repository and builds in site/.
# npm dependencies come from importNpmLock, as in nix/frontend.nix.
{ buildNpmPackage, importNpmLock, lib, src, version }:

buildNpmPackage {
  pname = "nexorious-guides";
  inherit version src;

  sourceRoot = "source/site";
  # unpackPhase makes only sourceRoot writable; the build writes ../docs/dist.
  postUnpack = "chmod -R u+w source";

  npmDeps = importNpmLock { npmRoot = "${src}/site"; };
  npmConfigHook = importNpmLock.npmConfigHook;
  npmBuildScript = "build:help";

  env.ASTRO_TELEMETRY_DISABLED = "1";

  installPhase = ''
    runHook preInstall
    cp -r ../docs/dist $out
    runHook postInstall
  '';

  meta = {
    description = "Nexorious help (the guides served at /help/)";
    license = lib.licenses.mit;
  };
}
