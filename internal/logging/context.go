package logging

import "context"

// ctxKey is an unexported type so keys never collide with other packages'.
type ctxKey int

const (
	requestIDKey ctxKey = iota
	jobIDKey
	riverJobIDKey
	userIDKey
)

// WithRequestID returns a ctx carrying the HTTP request id.
func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey, id)
}

// WithJobID returns a ctx carrying the application job id (the jobs.id UUID).
// Workers that know their job's id seed it so every in-job log line is
// correlated to the user-facing job.
func WithJobID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, jobIDKey, id)
}

// WithRiverJobID returns a ctx carrying River's internal job id (the river_job
// sequence id). It is seeded automatically by the worker middleware and is
// distinct from the application job id (jobs.id).
func WithRiverJobID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, riverJobIDKey, id)
}

// WithUserID returns a ctx carrying the id of the user the code acts for:
// the authenticated user of a request, or the user a job, loop iteration or
// setup request is about. Seed it here rather than logging KeyUserID by hand
// (guard_test.go).
func WithUserID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, userIDKey, id)
}

func requestID(ctx context.Context) string  { s, _ := ctx.Value(requestIDKey).(string); return s }
func jobID(ctx context.Context) string      { s, _ := ctx.Value(jobIDKey).(string); return s }
func riverJobID(ctx context.Context) string { s, _ := ctx.Value(riverJobIDKey).(string); return s }
func userID(ctx context.Context) string     { s, _ := ctx.Value(userIDKey).(string); return s }

// RequestID returns the ctx-carried HTTP request id, or "" if none. The
// in-process MCP transport uses it to forward the id to its sub-calls.
func RequestID(ctx context.Context) string { return requestID(ctx) }
