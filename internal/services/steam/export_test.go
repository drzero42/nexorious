package steam

// RetryAfterDelay is how long GetAppDetailsPlatforms waits before retrying a
// 429 with the given Retry-After header.
var RetryAfterDelay = steamRetryAfterDelay
