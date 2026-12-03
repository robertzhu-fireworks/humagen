package drive

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"github.com/urmzd/humagen/pkg/state"
)

func (a WorkingActivity) checkpointKey() string {
	return Files(a.Thread).Key() + "#checkpoint/" + hashOf([]byte(a.Run)) + "/" + hashOf([]byte(a.Key)) + "/" + strconv.Itoa(a.Attempt)
}

// CheckpointWorkingActivity replaces the saved checkpoint in this attempt.
// The tree head does not move. A later attempt starts from its pinned base.
func (s *Store) CheckpointWorkingActivity(ctx context.Context, a WorkingActivity, target Target) error {
	return s.saveWorkingSnapshot(ctx, a, a.checkpointKey(), target, false)
}

// RestoreWorkingCheckpoint installs this attempt's last complete checkpoint
// in a replacement instance. If the attempt has no checkpoint, it installs
// the pinned base. A new attempt should call InstallWorkingActivity instead.
func (s *Store) RestoreWorkingCheckpoint(ctx context.Context, a WorkingActivity, target Target) error {
	if err := a.valid(); err != nil {
		return err
	}
	pin, _, _ := a.keys()
	var installed Installed
	if err := s.workingRecord(ctx, a.Tenant, pin, &installed); err != nil {
		return err
	}
	var changes []Change
	if err := s.workingRecord(ctx, a.Tenant, a.checkpointKey(), &changes); err != nil && !errors.Is(err, state.ErrNotFound) {
		return err
	}
	installed.Entries = applyChanges(installed.Entries, changes)
	return s.install(ctx, installed, target, nil)
}

// StageWorkingCheckpoint stages a stopped instance's last checkpoint.
// Publication still requires a durable outcome naming this attempt. When
// the instance died before its first checkpoint, report the missing work
// instead of silently treating the attempt as an unchanged success.
func (s *Store) StageWorkingCheckpoint(ctx context.Context, a WorkingActivity) error {
	if err := a.valid(); err != nil {
		return err
	}
	pin, stage, _ := a.keys()
	return state.Retry(func() error {
		held, err := s.st.Lookup(ctx, nsTrees, a.Tenant, pin)
		if err != nil {
			return err
		}
		checkpoint, err := s.st.Get(ctx, nsTrees, a.Tenant, a.checkpointKey())
		if err != nil {
			return fmt.Errorf("drive: no checkpoint available for the lost instance: %w", err)
		}
		raw, err := json.Marshal(stagedCheckpoint{Changes: checkpoint})
		if err != nil {
			return err
		}
		return s.st.Write(ctx, nsTrees, state.PutAt(a.Tenant, pin, held.Value, held.Version), state.Put(a.Tenant, stage, raw))
	})
}

type stagedCheckpoint struct {
	Changes json.RawMessage `json:"checkpoint"`
}

func decodeStagedChanges(data []byte) ([]Change, bool, error) {
	fromCheckpoint := len(data) > 0 && data[0] == '{'
	if fromCheckpoint {
		var checkpoint stagedCheckpoint
		if err := json.Unmarshal(data, &checkpoint); err != nil {
			return nil, false, err
		}
		data = checkpoint.Changes
	}
	var changes []Change
	err := json.Unmarshal(data, &changes)
	return changes, fromCheckpoint, err
}
