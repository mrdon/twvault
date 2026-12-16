package rivalplay

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/mrdon/twvault/internal/log"
)

// rivalFailed is rival name's day failing with err: isolate keeps it to
// that rival.
func rivalFailed(name string, err error) error { return fmt.Errorf("rival %s: %w", name, err) }

// isolate keeps one rival's failure from the others: its error is
// logged and kept in errs by slot (saved as the rival's last_error, so
// it sits out a while and then goes last), and the slice goes on with
// the next. A failed rival's game hung up as on a dropped carrier, as
// one out of time does, so the others' days and its own so far stand.
// Only the slice's own context ending (the server shutting down) stops
// everyone.
func isolate(parent context.Context, errs map[int]string,
	play func(ctx context.Context, slot int, wall time.Duration) error) func(context.Context, int, time.Duration) error {
	return func(ctx context.Context, slot int, wall time.Duration) error {
		err := play(ctx, slot, wall)
		if err == nil || errors.Is(err, errOutOfTime) || parent.Err() != nil {
			return err
		}
		log.Warn("twmp: rival failed; the others play on", "slot", slot, "err", err)
		errs[slot] = err.Error()
		return nil
	}
}
