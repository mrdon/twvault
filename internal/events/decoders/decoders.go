// Package decoders registers every version's event decoder; import it
// for its side effects wherever an event log is made.
package decoders

import (
	_ "github.com/mrdon/twvault/internal/events/tw103d" // TW2002 1.03d
	_ "github.com/mrdon/twvault/internal/events/twtext" // text only, the default
)
