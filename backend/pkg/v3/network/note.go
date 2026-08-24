package network

import (
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
	"time"
)

type Note struct {
	ID string
	Content string
	Timestamp time.Time
	Author social.Contact
	Kind int	
}

