---
sidebar:
  order: 10
---

# Setting up IGDB credentials

IGDB is the database behind Nexorious's game search, cover art, descriptions, release dates, time-to-beat estimates, and the rest of the metadata. The app talks to it through Twitch's developer platform, so you need a free Twitch account and a registered application. The whole thing takes a few minutes and you only do it once per instance.

1. **Have a Twitch account with two-factor enabled.** Sign up at [twitch.tv](https://twitch.tv) if you don't have one, then turn on two-factor authentication in [Twitch security settings](https://www.twitch.tv/settings/security) — Twitch won't let you into the developer console without it.

2. **Register an application.** Go to the [Twitch Developer Console](https://dev.twitch.tv/console), sign in, and register a new application. Give it any name (for example "Nexorious"), set the OAuth redirect URL to `http://localhost` (it isn't actually used), and pick the "Application Integration" category.

3. **Collect the credentials.** Open the application you just made. Copy its **Client ID**, then generate a **Client Secret** — copy that immediately, because Twitch only shows it once.

4. **Give them to Nexorious.** Set `IGDB_CLIENT_ID` and `IGDB_CLIENT_SECRET` the same way you set the rest of your configuration — in a `.env` file, in your Docker Compose or Helm values, or as plain environment variables — alongside your other settings before you start the server. Treat the secret like any other credential: keep it out of version control, and rotate it in the developer console if it ever leaks.

5. **Check it took.** Once the server is running with the credentials in place, the startup logs won't warn about missing IGDB credentials, the "IGDB not configured" banner is gone, and a search on the Add Game page returns results. If you added the credentials to a server that was already running, restart it first — they're only read at startup. If search still fails or the banner sticks around, re-check the Client ID and regenerate the secret; a rotated or mistyped secret is the usual cause.
