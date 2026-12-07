// Package timezone pins the process to one display zone.
//
// PostgreSQL's TIMESTAMPTZ stores an absolute instant, so there is no per-row
// timezone to set. What we can control is how that instant is rendered: pgx
// decodes timestamptz into time.Local (see pgtype.TimestamptzCodec) and
// encoding/json serialises a time.Time using its location. Pointing time.Local
// at Zone is therefore what makes API responses carry a +07:00 offset.
package timezone

import (
	"time"

	// Embed the IANA database so Zone resolves in the Alpine runtime image,
	// which ships without /usr/share/zoneinfo.
	_ "time/tzdata"
)

// Zone is the IANA zone used for the database session and every timestamp the
// API renders. Asia/Jakarta is UTC+7 all year; it has no daylight saving.
const Zone = "Asia/Jakarta"

// Configure points time.Local at Zone. Call it once at startup, before any
// database connection is opened, so decoded timestamptz values and time.Now()
// share the same location.
func Configure() error {
	loc, err := time.LoadLocation(Zone)
	if err != nil {
		return err
	}

	time.Local = loc
	return nil
}
