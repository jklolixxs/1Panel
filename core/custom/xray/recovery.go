package xray

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"time"
)

const recoveryFile = "web-transition.json"

// The old certificate pairs remain in place until the configuration and the
// binding commit. The journal contains no certificate keys or client data.
type transition struct {
	Old      *Active
	Next     *Active
	Previous []byte
}

func pendingWeb(state *os.Root) bool {
	_, err := state.Lstat(recoveryFile)
	return !errors.Is(err, fs.ErrNotExist)
}

func journal(state *os.Root, old *Active, next *plan, previous []byte) error {
	j := transition{Old: old, Previous: previous}
	if next != nil {
		j.Next = &next.Active
	}
	raw, err := json.Marshal(j)
	if err != nil || len(raw) > maxConfig {
		return errFile
	}
	return write(state, recoveryFile, raw, private, true)
}

func sameRevision(a, b *Active) bool {
	if a == nil || b == nil {
		return a == b
	}
	return len(a.Revision) == 64 && a.Revision == b.Revision && a.ConfigHash == b.ConfigHash
}

func (s Service) recoverWeb(ctx context.Context, state *os.Root, cfg settings) error {
	raw, _, err := read(state, recoveryFile)
	var j transition
	if err != nil || json.Unmarshal(raw, &j) != nil || j.Old == nil && j.Next == nil || sameRevision(j.Old, j.Next) {
		return errChanged
	}
	target := j.Next
	if target == nil {
		target = j.Old
	}
	if j.Old != nil && (len(j.Old.Revision) != 64 || hash(j.Previous) != j.Old.ConfigHash) || j.Next != nil && len(j.Next.Revision) != 64 {
		return errOwner
	}
	web, err := s.container(ctx, target.WebID, "openresty")
	if err != nil {
		return err
	}
	dir, host, err := webDirectory(web, target.ConfDir)
	if err != nil {
		return err
	}
	defer dir.Close()
	if host != target.HostDir {
		return errChanged
	}
	// After a successful binding write only cleanup may be missing. Before
	// that point roll back to the previous generation, without overwriting a
	// third-party modification in either case.
	obsolete := j.Old
	if sameRevision(cfg.Active, j.Old) {
		obsolete = j.Next
		if _, err = owned(dir, j.Old); err != nil {
			if _, err = owned(dir, j.Next); err != nil {
				return errOwner
			}
			if j.Old == nil {
				err = dir.Remove(gatewayFile)
			} else {
				err = write(dir, gatewayFile, j.Previous, private, j.Next == nil)
			}
			if err != nil {
				return errFile
			}
		}
	} else if !sameRevision(cfg.Active, j.Next) {
		return errChanged
	}
	if _, err = owned(dir, cfg.Active); err != nil {
		return err
	}
	work, done := context.WithTimeout(context.WithoutCancel(ctx), 55*time.Second)
	defer done()
	if _, err = s.reload(work, web, cfg.Active); err != nil {
		return err
	}
	if cfg.Active != nil {
		if err = verifyLive(work, *cfg.Active); err != nil {
			return err
		}
	}
	if obsolete != nil {
		discardPair(dir, *obsolete)
	}
	return state.Remove(recoveryFile)
}
