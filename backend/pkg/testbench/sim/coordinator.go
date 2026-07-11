package sim

import (
	"context"
	"fmt"
	"log"
	"sync"

	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/testbench/localrelay"
)

var userNames = []string{
	"alice", "bob", "carol", "dave", "eve",
	"frank", "grace", "heidi", "ivan", "judy",
	"karl", "laura", "mike", "nancy", "oscar",
}

type Coordinator struct {
	relays  []*localrelay.LocalRelay
	users   []*SimUser
	hyfaeDB *store.DB
	mu      sync.RWMutex
}

func NewCoordinator(baseAddr string, basePort, relayCount, userCount int) (*Coordinator, error) {
	return NewCoordinatorWithDB(baseAddr, basePort, relayCount, userCount, "")
}

func NewCoordinatorWithDB(baseAddr string, basePort, relayCount, userCount int, hyfaeDBPath string) (*Coordinator, error) {
	relays := make([]*localrelay.LocalRelay, 0, relayCount)
	relayURLs := make([]string, 0, relayCount)

	for i := 0; i < relayCount; i++ {
		addr := fmt.Sprintf("%s:%d", baseAddr, basePort+i)
		lr, err := localrelay.Start(addr)
		if err != nil {
			for _, prev := range relays {
				prev.Stop()
			}
			return nil, fmt.Errorf("sim: start relay %s: %w", addr, err)
		}
		relays = append(relays, lr)
		relayURLs = append(relayURLs, lr.URL)
	}

	var hyfaeDB *store.DB
	if hyfaeDBPath != "" {
		var err error
		hyfaeDB, err = store.Open(hyfaeDBPath)
		if err != nil {
			log.Printf("[sim] WARNING: could not open Hyfae DB at %s: %v (sim users won't appear in Hyfae graph)", hyfaeDBPath, err)
		} else {
			log.Printf("[sim] Opened Hyfae DB at %s — sim users will be seeded into the graph", hyfaeDBPath)
		}
	}

	users := make([]*SimUser, 0, userCount)
	for i := 0; i < userCount; i++ {
		name := fmt.Sprintf("user-%d", i+1)
		if i < len(userNames) {
			name = userNames[i]
		}

		u, err := NewSimUser(name, relayURLs)
		if err != nil {
			for _, prev := range relays {
				prev.Stop()
			}
			for _, prev := range users {
				prev.Stop()
			}
			if hyfaeDB != nil {
				hyfaeDB.Close()
			}
			return nil, fmt.Errorf("sim: create user %s: %w", name, err)
		}
		users = append(users, u)

		if hyfaeDB != nil {
			_ = hyfaeDB.Q.InsertNode(context.Background(), u.PubKeyHex)
		}
	}

	return &Coordinator{
		relays:  relays,
		users:   users,
		hyfaeDB: hyfaeDB,
	}, nil
}

func (c *Coordinator) Start() {
	for _, u := range c.users {
		u.Start()
	}
	log.Printf("[sim] Started %d users on %d relay(s)", len(c.users), len(c.relays))
}

func (c *Coordinator) Stop() {
	for _, u := range c.users {
		u.Stop()
	}
	for _, lr := range c.relays {
		lr.Stop()
	}
	if c.hyfaeDB != nil {
		c.hyfaeDB.Close()
	}
}

func (c *Coordinator) Users() []*SimUser {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.users
}

func (c *Coordinator) GetUser(nickname string) *SimUser {
	c.mu.RLock()
	defer c.mu.RUnlock()
	for _, u := range c.users {
		if u.Nickname == nickname {
			return u
		}
	}
	return nil
}

func (c *Coordinator) GetUserByIndex(idx int) *SimUser {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if idx >= 0 && idx < len(c.users) {
		return c.users[idx]
	}
	return nil
}

func (c *Coordinator) RelayURLs() []string {
	urls := make([]string, len(c.relays))
	for i, lr := range c.relays {
		urls[i] = lr.URL
	}
	return urls
}
