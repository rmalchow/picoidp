package auth

import (
	"net/netip"
	"time"
)

// The device flow's counts (device-code design.md Decision 3), kept apart from every sign-in count:
// user-code entries on /device per client address, forgotten a day after the last one, and device
// authorizations started per client address. Neither is a sign-in step: nothing is counted in the
// statistics or recorded in the audit trail.

func deviceKey(addr netip.Addr) string { return "device:" + AddrKey(addr) }

// DeviceCodeAttempt admits a user-code entry from addr or returns a *ThrottledError; an admitted
// entry is counted at once, as if it were wrong.
func (s *Service) DeviceCodeAttempt(addr netip.Addr) error {
	if wait, _, _ := s.throttle.Attempt(deviceKey(addr), "", s.now()); wait > 0 {
		return &ThrottledError{wait}
	}
	return nil
}

// DeviceCodeRight takes back the entry of a right user code, and only that entry.
func (s *Service) DeviceCodeRight(addr netip.Addr) { s.throttle.Undo(deviceKey(addr)) }

// DeviceAuthorizationRate is the limit on device authorizations started per client address.
const DeviceAuthorizationRate = NameRate

// DeviceAuthorizationAdmitted admits one more device authorization from addr in its minute; on a
// refusal it returns how long to wait, and first for the first refusal of the minute.
func (s *Service) DeviceAuthorizationAdmitted(addr netip.Addr) (retryAfter time.Duration, first bool) {
	return s.throttle.Rate("devauth:"+AddrKey(addr), DeviceAuthorizationRate, time.Minute, s.now())
}
