package loop

import (
	"fmt"
	"os"
	"time"
)

// UpdateAwayAddress marks an existing registration or retires a marked one.
// Both changes serialize with registration, lease acquisition and delivery.
func UpdateAwayAddress(cfg *Config, id string, retire bool) error {
	return withAgentLock(cfg, id, func() error {
		path := cfg.AgentRegistrationPath(id)
		reg, err := ReadRegistration(path)
		if err != nil {
			return err
		}
		if reg.AgentID != id {
			return fmt.Errorf("registration for %q names %q", id, reg.AgentID)
		}
		if !retire {
			reg.AcceptAway = true
			return WriteRegistration(path, reg)
		}
		if !reg.AcceptAway {
			return fmt.Errorf("address %q is not marked for away delivery", id)
		}
		if err := retireAwayClaim(cfg, id); err != nil {
			return err
		}
		if err := syncDir(cfg.AgentStateDir(id)); err != nil {
			return err
		}
		if err := os.Remove(path); err != nil {
			return err
		}
		return syncDir(cfg.AgentsDir())
	})
}

// Fence an abandoned runner durably before forgetting its registration.
// A remote or unidentified process cannot be proved dead from this host.
func retireAwayClaim(cfg *Config, id string) error {
	path := claimPath(cfg, id)
	claim, err := readClaim(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	host, err := leaseHostname()
	if err != nil || host == "" || claim.Host != host || claim.ID != id ||
		claim.PID <= 0 || claim.StartedAt.IsZero() || claim.LastSeen.IsZero() || claim.ServeToken == "" ||
		!ClaimIsStale(claim, time.Now()) {
		return fmt.Errorf("retire %q: ownership is live or uncertain", id)
	}
	boot := readBootRef()
	priorBoot := boot != "" && claim.BootRef != "" && claim.BootRef != boot
	if !priorBoot && !pidProvenGone(claim.PID) {
		return fmt.Errorf("retire %q: ownership is live or uncertain", id)
	}
	return os.Remove(path)
}
