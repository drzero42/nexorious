package notify

import (
	"context"
	"log/slog"
	"net/url"
	"strings"
)

// isMQTT reports whether channelURL names the MQTT service, reading the scheme
// as shoutrrr does: case-insensitive, and only the part before a "+".
func isMQTT(channelURL string) bool {
	u, err := url.Parse(channelURL)
	if err != nil {
		return false
	}
	service, _, _ := strings.Cut(strings.ToLower(u.Scheme), "+")
	return service == "mqtt" || service == "mqtts"
}

// endOnFailure is the log handler of an MQTT send. It calls end with the first
// error the service logs, which ends the send.
//
// The MQTT client takes an error of the network for a passing one and connects
// again until the send's time is up. One unreachable broker would then hold up
// the channels sent to after it, and the send would fail with "timed out" in
// place of the reason. Neither the client's retries nor its callbacks can be
// set through shoutrrr, but shoutrrr logs each failure the client is about to
// try again after, under "error". Connections the client needs for other
// reasons, to fall back to MQTT 3.1.1 or to discard an old session, are not
// failures and log none, so counting connections would not do.
type endOnFailure struct{ end context.CancelCauseFunc }

func (h endOnFailure) Enabled(context.Context, slog.Level) bool { return true }

func (h endOnFailure) Handle(_ context.Context, r slog.Record) error {
	r.Attrs(func(a slog.Attr) bool {
		if a.Key != "error" {
			return true
		}
		h.end(mqttFailure{a.Value.String()})
		return false
	})
	return nil
}

func (h endOnFailure) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h endOnFailure) WithGroup(string) slog.Handler      { return h }

// mqttFailure is the reason [endOnFailure] ended a send.
type mqttFailure struct{ reason string }

func (e mqttFailure) Error() string { return "mqtt: " + e.reason }
