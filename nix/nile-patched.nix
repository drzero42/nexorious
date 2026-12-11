# nix/nile-patched.nix
#
# nile with the library-status patch the container image also applies
# (deploy/docker/nile/): unpatched, nile accepts a failed last library page as
# complete. Keep it until nile fixes that upstream. It applies to nile 1.2.0
# (nixos-26.11). Used by the package (nix/package.nix) and the devenv shell.
{ nile }:
nile.overridePythonAttrs (old: {
  patches = (old.patches or [ ]) ++ [ ../deploy/docker/nile/library-status.patch ];
})
