---
sidebar:
  order: 1
---

# Deploying Nexorious

Nexorious is a single binary with the web interface built in, run alongside a PostgreSQL database. Whichever way you deploy it, the server needs a database it can reach and the [configuration](configuration.md), and it serves HTTP on port 8000 by default. The schema is brought up to date by a migration step that's separate from the running server — some deployments run it for you (the Helm chart does, by default), and otherwise you run it once yourself; see [First run](first-run.md).

Check [PostgreSQL versions](postgresql-versions.md) first, then pick the option that fits your environment.

- [Docker Compose](docker-compose.md)
- [Native packages (Debian/Ubuntu, RHEL/Fedora/Rocky)](native-packages.md)
- [Kubernetes / Helm](helm.md)
- [NixOS](nixos.md)
- [Single binary](single-binary.md)

## Behind a reverse proxy

Nexorious limits failed sign-ins: 20 per client address and 50 per username within 15 minutes. Once either is reached, every sign-in for that address or username is refused until the 15 minutes have passed, a correct password included. Nothing needs an admin to clear it, and a restart does not clear it either. Each new session records the same address.

Behind a reverse proxy, every connection comes from the proxy. Nexorious takes the real client address from the proxy's `X-Forwarded-For` header, but only when the proxy is listed in `TRUSTED_PROXIES`. Anyone can send that header, so it is ignored from everyone else. **If you run Nexorious behind a proxy, list it.** Otherwise all your users share the proxy's address, and 20 mistyped passwords between them lock everyone out for 15 minutes. The server logs a warning naming `TRUSTED_PROXIES` the first time a request forwards a client address from a proxy that is not listed.

What to list:

- **A proxy on the same machine** (nginx, Caddy, Traefik): `TRUSTED_PROXIES=127.0.0.1,::1`. On NixOS: `services.nexorious.trustedProxies = [ "127.0.0.1" "::1" ];`.
- **A proxy container on the same Docker network**: that network's subnet, e.g. `TRUSTED_PROXIES=172.18.0.0/16` (`docker network inspect` shows it).
- **Kubernetes**: your ingress controller's pod network, e.g. `TRUSTED_PROXIES=10.42.0.0/16`, under `controllers.nexorious.containers.main.env` in your Helm values.

The proxy must add the client to `X-Forwarded-For`. Caddy and Traefik do by default. In nginx, set `proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;`.

## Installing it as an app on phones

Users can install Nexorious on their phones from the browser, as an app that opens full screen. Browsers offer this only over HTTPS (or on `localhost`): a server reached over plain HTTP won't offer to install it. Nothing else needs setting up.
