package sql

import (
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql/db"
)

func nowForDebug() time.Time { return time.Now() }

func dbgParams(peer, day string) db.UpsertParticipationBucketParams {
	return db.UpsertParticipationBucketParams{
		Peer: peer, Direction: "out", Plane: "event", Day: day, Items: 1,
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	digits := ""
	for n > 0 {
		digits = string(rune('0'+n%10)) + digits
		n /= 10
	}
	return digits
}

var _ = repository.ParticipationDay
