package main

import (
	"errors"
	"log/slog"
	"os"
	"runtime/debug"

	"github.com/KimMachineGun/automemlimit/memlimit"

	"github.com/drzero42/nexorious/internal/logging"
)

// nonGoMemoryGap is the memory serve leaves outside the Go memory limit under a
// cgroup limit. The server starts no other program, so it covers what the
// container is charged for beside Go's own memory: the binary's pages, kernel
// memory and socket buffers. It is a fixed amount, not a ratio, because none of
// these grow with the container limit.
//
// 64 MiB was measured in the container image at a 384 MiB limit (#2083), with
// a library of 5,000 games listed, exported and given covers at the same time:
// those three came to at most 37 MiB, and the container's peak was 6 MiB over
// the Go limit, which is a soft one.
const nonGoMemoryGap = 64 << 20

// memLimitSource is where the Go memory limit serve runs with came from.
type memLimitSource string

const (
	memLimitFromEnv    memLimitSource = "GOMEMLIMIT"
	memLimitFromCgroup memLimitSource = "cgroup"
	memLimitFromNone   memLimitSource = "none"
)

// memLimitDecision is the Go memory limit serve sets, if any, and why.
type memLimitDecision struct {
	limit  int64 // bytes to pass to debug.SetMemoryLimit; 0 sets nothing
	source memLimitSource
	reason string
	err    error // an unexpected failure to read the cgroup limit
}

// decideMemLimit decides the Go memory limit serve sets from the GOMEMLIMIT
// environment variable, the result of reading the cgroup memory limit, and the
// gap to leave for memory outside Go's. A non-empty GOMEMLIMIT, "off"
// included, always wins: the runtime has already applied it. Under a cgroup
// limit the Go limit is that limit minus gap, unless that is below half the
// cgroup limit, where the gap would leave the Go heap too little to be worth
// limiting.
func decideMemLimit(gomemlimit string, cgroupLimit uint64, cgroupErr error, gap uint64) memLimitDecision {
	if gomemlimit != "" {
		return memLimitDecision{source: memLimitFromEnv, reason: "GOMEMLIMIT is set"}
	}
	if cgroupErr != nil {
		if errors.Is(cgroupErr, memlimit.ErrNoLimit) || errors.Is(cgroupErr, memlimit.ErrNoCgroup) ||
			errors.Is(cgroupErr, memlimit.ErrCgroupsNotSupported) {
			return memLimitDecision{source: memLimitFromNone, reason: "no cgroup memory limit"}
		}
		return memLimitDecision{source: memLimitFromNone, reason: "cannot read the cgroup memory limit", err: cgroupErr}
	}
	if cgroupLimit <= gap || cgroupLimit-gap < cgroupLimit/2 {
		return memLimitDecision{
			source: memLimitFromNone,
			reason: "the gap for memory outside Go leaves the server less than half the cgroup memory limit",
		}
	}
	return memLimitDecision{
		limit:  int64(min(cgroupLimit-gap, uint64(1<<63-1))), //nolint:gosec // clamped to MaxInt64 first
		source: memLimitFromCgroup,
		reason: "the cgroup memory limit minus the gap for memory outside Go",
	}
}

// setMemLimit sets serve's Go memory limit from the container's cgroup memory
// limit (see decideMemLimit) and logs the limit it runs with and where it came
// from. Only serve calls it: the other commands keep Go's default.
func setMemLimit() {
	gomemlimit := os.Getenv("GOMEMLIMIT")
	cgroupLimit, cgroupErr := memlimit.FromCgroup()
	d := decideMemLimit(gomemlimit, cgroupLimit, cgroupErr, nonGoMemoryGap)
	if d.limit > 0 {
		debug.SetMemoryLimit(d.limit)
	}
	attrs := []any{"limit_source", d.source, "reason", d.reason}
	switch d.source {
	case memLimitFromEnv:
		attrs = append(attrs, "gomemlimit", gomemlimit)
	case memLimitFromCgroup:
		attrs = append(attrs, "limit_bytes", d.limit)
	}
	if cgroupErr == nil {
		attrs = append(attrs, "cgroup_limit_bytes", cgroupLimit, "gap_bytes", nonGoMemoryGap)
	}
	if d.err != nil {
		slog.Warn("go memory limit not set", append(attrs, logging.KeyErr, d.err, logging.Cat(logging.CategoryConfig))...)
		return
	}
	slog.Info("go memory limit", attrs...)
}
