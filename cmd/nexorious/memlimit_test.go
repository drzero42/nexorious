package main

import (
	"errors"
	"testing"

	"github.com/KimMachineGun/automemlimit/memlimit"
)

func TestDecideMemLimit(t *testing.T) {
	const mib = 1 << 20
	tests := []struct {
		name        string
		gomemlimit  string
		cgroupLimit uint64
		cgroupErr   error
		wantLimit   int64
		wantSource  memLimitSource
		wantErr     bool
	}{
		{name: "explicit GOMEMLIMIT wins over the cgroup", gomemlimit: "100MiB", cgroupLimit: 256 * mib, wantSource: memLimitFromEnv},
		{name: "GOMEMLIMIT=off wins over the cgroup", gomemlimit: "off", cgroupLimit: 256 * mib, wantSource: memLimitFromEnv},
		{name: "cgroup limit minus the gap", cgroupLimit: 256 * mib, wantLimit: 160 * mib, wantSource: memLimitFromCgroup},
		{name: "no cgroup limit", cgroupErr: memlimit.ErrNoLimit, wantSource: memLimitFromNone},
		{name: "not in a cgroup", cgroupErr: memlimit.ErrNoCgroup, wantSource: memLimitFromNone},
		{name: "exactly half the cgroup limit is still set", cgroupLimit: 192 * mib, wantLimit: 96 * mib, wantSource: memLimitFromCgroup},
		{name: "below half the cgroup limit sets nothing", cgroupLimit: 190 * mib, wantSource: memLimitFromNone},
		{name: "gap larger than the cgroup limit sets nothing", cgroupLimit: 64 * mib, wantSource: memLimitFromNone},
		{name: "cgroup limit unreadable", cgroupErr: errors.New("permission denied"), wantSource: memLimitFromNone, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := decideMemLimit(tt.gomemlimit, tt.cgroupLimit, tt.cgroupErr, 96*mib)
			if got.limit != tt.wantLimit || got.source != tt.wantSource {
				t.Errorf("decideMemLimit() = limit %d source %q, want limit %d source %q (reason %q)",
					got.limit, got.source, tt.wantLimit, tt.wantSource, got.reason)
			}
			if (got.err != nil) != tt.wantErr {
				t.Errorf("decideMemLimit() err = %v, want error %v", got.err, tt.wantErr)
			}
		})
	}
}
