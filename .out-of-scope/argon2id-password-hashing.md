# Argon2id password hashing

Nexorious hashes passwords with bcrypt and does not switch to Argon2id.

## Why this is out of scope

bcrypt hashes at most 72 bytes, so the maximum password length is 72 bytes
(`auth.MaxPasswordLen`): 72 ASCII characters, but only about 24 in some
non-Latin scripts. A longer password is refused with a length error (#1804).
bcrypt at cost 12 remains an accepted choice for password storage.

Moving to Argon2id would cost more than it gains:

- **Memory per login.** Argon2id is memory-hard by design: 19–64 MiB per
  hash at the recommended parameters. The failed-login limit
  (`internal/loginlimit`) caps how many attempts a client gets, not how many
  hashes run at once. A burst of concurrent logins would exhaust a small
  self-hosted container (the Helm chart's default limit is 384Mi). That
  would need a limit on concurrent hashing, which bcrypt does not need.
- **Rollback.** An older Nexorious cannot verify an Argon2id hash, so
  upgraded hashes would lock users out after a rollback. A safe switch would
  span two releases: verify first, write later.
- **Every password writer changes**, and so does the hash compared for an
  unknown username, which must match the real hashes so login timing does
  not reveal which usernames exist.

The gains are longer passwords in non-Latin scripts and memory-hardness,
neither of which outweighs this for a self-hosted app with a login limit.

## Prior requests

- #1778: "Hash passwords with Argon2id instead of bcrypt"
