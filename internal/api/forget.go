package api

import (
	"context"
	"log/slog"
	"time"
)

// Kept is how long the manager keeps what its flags say: the APs' state
// reports, the clients' attempts to come online (0118), and the trends
// (0140). Everything else is kept as long as its own part says.
type Kept struct {
	States, Connections, Trends time.Duration
}

// Forget drops what is older than it is kept for, now and every interval
// until ctx ends. It is the one place the manager forgets by age, but for
// what the DHCP watch heard, which its own book forgets.
func (s *Server) Forget(ctx context.Context, every time.Duration, kept Kept) {
	nowAndEvery(ctx, every, func() { s.forget(time.Now(), kept) })
}

// forget drops what is older at now than it is kept for, and says in one
// line how many of each went. A kind that cannot be dropped is said, and
// the rest are dropped all the same: the next look tries it again.
func (s *Server) forget(now time.Time, kept Kept) {
	c := s.conds
	var gone []any
	drop := func(what string) func(int64, error) {
		return func(n int64, err error) {
			if err != nil {
				slog.Warn("forgetting: not forgotten", "what", what, "err", err)
			} else if n > 0 {
				gone = append(gone, what, n)
			}
		}
	}
	// As long as the flags say.
	drop("state_reports")(c.TrimStates(kept.States))
	drop("connections")(c.TrimConnections(kept.Connections))
	drop("trends")(c.TrimTrends(kept.Trends))
	// As long as each one's own part says: the client tests and power
	// control's steps a month (0123, 0206); the radios' minutes a month and
	// the clients' a week (0207); the uplinks' as the radios' (0351); the
	// switches' ports' a week (0357); the flight recorder's recordings a
	// month (0207).
	drop("client_tests")(c.PruneClientTests(now.Add(-assureKeep)))
	drop("power_steps")(c.PruneAPCEvents(now.Add(-apcKeep)))
	radios, clients, err := c.PruneMinutes(now.Add(-radioMinutesKeep), now.Add(-clientMinutesKeep))
	drop("minutes")(radios+clients, err)
	drop("uplink_minutes")(c.PruneUplinkMinutes(now.Add(-radioMinutesKeep)))
	drop("switch_minutes")(c.PruneSwitchMinutes(now.Add(-switchMinutesKeep)))
	drop("recordings")(c.PruneRecordings(now.Add(-recordingsKeep)))
	// Who a portal let on, a week past their time (0371).
	drop("portal_sessions")(c.PrunePortalSessions(now.Add(-portalKeep)))
	// And its vouchers that let no one on since as long (0372).
	drop("portal_vouchers")(c.PrunePortalVouchers(now.Add(-portalKeep)))
	if len(gone) > 0 {
		slog.Info("forgot what is older than it is kept", gone...)
	}
}
