package op

import (
	"fmt"
	"time"

	"github.com/agentchute/agentchute/internal/loop"
)

// A guarded acknowledgment carries receive/output completion for its session.
type AckReq struct {
	ReceiveDigest *string `json:"receive_digest,omitempty"`
	ServeToken    string  `json:"serve_token,omitempty"`
	Unfenced      bool    `json:"-"`

	beforeMutation func() // test-only, invocation-scoped
}

// AckSummary is the post-commit report. BlockReasons is the one inline list
// kept on a summary — a fixed-small set of gate reason strings (§4.4.3).
type AckSummary struct {
	ReceiveMismatch bool     `json:"receive_mismatch,omitempty"`
	Acked           int      `json:"acked"`
	GateClear       bool     `json:"gate_clear"`
	BlockReasons    []string `json:"block_reasons,omitempty"`
}

// A stale local caller must still get the lease refusal when it lacks a record.
func CheckReceiveOwner(cfg *loop.Config, id, token string) error {
	return consumeFence(cfg, id, token, false, time.Now().UTC())
}

// Ack is phase 2 of the two-phase consume: the COMMIT. It archives every
// message `check` CLAIMED (moved into inbox/<id>/.claimed) but did not commit,
// emitting each as it commits, then evaluates the finish gate.
//
// Independent of the finish gate: archiving is the caller's OWN state (mail it already
// claimed and acted on), not pool hygiene, so it never waits on the gate. The
// gate is evaluated AFTER committing, purely to REPORT whether other
// obligations remain — post-commit, so the reasons never stale-cite the batch
// just archived.
//
// Idempotent: an already-archived message (a partial prior ack) is success, and
// an empty .claimed is a no-op. An emit error aborts after the current item;
// what committed stays committed and re-acking is a no-op.
func Ack(cfg *loop.Config, ctx Context, req AckReq, emit func(Event) error) (AckSummary, error) {
	var sum AckSummary
	now := time.Now().UTC()

	if err := consumeFence(cfg, ctx.ActorID, req.ServeToken, req.Unfenced, now); err != nil {
		return sum, err
	}
	if req.ReceiveDigest != nil && (!loop.ValidReceiveDigest(*req.ReceiveDigest) || req.ServeToken == "" || req.Unfenced) {
		return sum, fmt.Errorf("invalid receive/output completion condition or session")
	}

	residue, err := loop.ListClaimedMessages(cfg.AgentClaimedDir(ctx.ActorID))
	if err != nil {
		return sum, fmt.Errorf("list claimed residue: %w", err)
	}
	// Compare and archive the very same listing. A claim added during the
	// loop must remain held until a later completed receive includes it.
	if req.ReceiveDigest != nil && loop.HeldSet(residue).Digest != *req.ReceiveDigest {
		sum.ReceiveMismatch = true
		residue = nil
	}
	for _, msg := range residue {
		// The authoritative fence: re-checked under the agent lock for each
		// archive, so a reclaim mid-batch stops this ack (fencedMutation).
		var dest string
		if err := fencedMutation(cfg, ctx.ActorID, req.ServeToken, req.Unfenced, req.beforeMutation, func() error {
			d, aerr := loop.ArchiveMessage(msg, cfg.ArchiveDir(), ctx.ActorID, now)
			if aerr != nil {
				return fmt.Errorf("ack (archive) %s: %w", msg.Filename, aerr)
			}
			dest = d
			return nil
		}); err != nil {
			return sum, err
		}
		sum.Acked++
		if eerr := emit(NewAckItemEvent(AckItemEvent{Filename: msg.Filename, ArchivePath: dest})); eerr != nil {
			return sum, eerr
		}
	}

	clear, reasons, err := FinishGateClear(cfg, ctx, now)
	if err != nil {
		return sum, fmt.Errorf("evaluate finish gate: %w", err)
	}
	sum.GateClear = clear
	if !clear {
		sum.BlockReasons = reasons
	}
	return sum, nil
}
