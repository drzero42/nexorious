// Package ratelimit is the token-bucket Limiter outbound API clients wait on.
// RATE_LIMITER_BACKEND picks the implementation: LocalLimiter
// (golang.org/x/time/rate, one process; the default) or PostgresLimiter, which
// keeps the bucket in a rate_limiter_tokens row taken with SELECT FOR UPDATE,
// so several server instances share one limit.
package ratelimit
