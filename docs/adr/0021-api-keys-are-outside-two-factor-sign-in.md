# API keys are outside Two-factor sign-in

A user can turn on Two-factor sign-in, so that signing in needs a code from their authenticator app after the password. Nexorious also accepts API keys: nexctl stores one, scripts and MCP clients send one, and none of them can answer a prompt.

We decided that Two-factor sign-in protects getting a session, and nothing else. A session exists only after both factors. An API key never asks for a code, and creating one from a session does not either: that session already passed both.

A key is a random secret made for one client, not a password a person chose. It cannot be guessed or reused from another site, which is what the second factor is there for.

## Considered options

- **A code for each API key request.** Rejected: no script, scheduled job or MCP client could run unattended.
- **A code to create a key.** Rejected. Someone who holds a session can already read and change everything in the account, so the prompt would guard only the key, and get in the way of the user each time.
- **Revoking all keys when Two-factor sign-in is turned on.** Rejected as the rule, offered as a choice, as it is for a password change. A key made by someone who got in earlier would survive, so the user can revoke them all in the same step; a user who is only being careful keeps their scripts working.

## Consequences

- An API key made before Two-factor sign-in was turned on, or before an admin turned it off for a user, keeps working until it is revoked or expires.
- `nexctl account login` asks for a code, since it signs in to create its key. It has no flag for one: a script uses an API key.
- Someone who takes over a session can create a key that outlives it. Revoking the session is then not enough; the user revokes the keys too.
