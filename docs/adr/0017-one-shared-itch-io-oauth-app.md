# One shared itch.io OAuth app

To sync a user's itch.io library, Nexorious needs a credential that reads the games they own (`GET https://api.itch.io/profile/owned-keys`). itch.io offers two: an API key the user creates on their settings page, and an OAuth token for an app registered on itch.io. A Nexorious install is self-hosted: it has no fixed address, and its admin may never have heard of itch.io's app settings.

We decided that Nexorious ships one OAuth app, registered on the project's own itch.io account, and every install uses it. Its client id is a constant in the code, with no setting to override it. Connecting is the authorization code flow with PKCE and the out-of-band redirect `urn:ietf:wg:oauth:2.0:oob`: itch.io shows the user a code, and the user pastes it into Nexorious. The app asks for the scopes `profile:owned` and `profile:me` only.

itch.io's PKCE apps have no client secret, so a public client id is not a secret to protect. A stolen code is useless without the verifier, which never leaves the server unencrypted. The out-of-band redirect means the app needs no redirect address per install.

## Considered options

- **A pasted API key.** The user creates a key on itch.io's settings page and pastes it into Nexorious. Rejected. A settings key is unscoped: it reaches every endpoint, including editing collections, reading the buyers of the user's own games, and pushing builds to them. Nexorious would hold far more than it needs to list a library.
- **An app per admin.** Each admin registers their own OAuth app and sets its client id. Rejected. It adds a setup step on a third-party site to every install, for no gain in safety: the client id is public either way. Most admins would skip it, and their users could not connect itch.io.

## Consequences

- itch.io issues one token per account per app. Every Nexorious connected to the same itch.io account holds the same token, so **disconnecting does not revoke it**: revoking it from one install would disconnect all the others. Disconnecting deletes the stored token only, and the card points to itch.io's API keys page, where the user removes Nexorious's access for every install at once.
- The token does not expire and has no refresh token, so a Connection is never refreshed. A revoked token, or one missing a scope, answers 403, which the sync reports as a credentials error, so the user reconnects.
- The project's itch.io account owns the app. If the app is removed or the account lost, every install loses itch.io sync until a release ships a new client id.
- Asking for more scopes later (for example to read collections) means every user approves again; until then, a call that needs the new scope answers 403.
