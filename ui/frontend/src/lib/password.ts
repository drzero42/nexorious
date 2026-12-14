/**
 * The shortest password the server accepts, mirroring `auth.MinPasswordLen`;
 * the server's checks stay the authority. The server counts characters, and a
 * string's `length` counts UTF-16 units, which is never lower, so checking
 * `length < MIN_PASSWORD_LENGTH` never refuses a password the server accepts.
 */
export const MIN_PASSWORD_LENGTH = 8;
