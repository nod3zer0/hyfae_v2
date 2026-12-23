package main

import (
	"context"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network/resourcepolicy"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
)

// resetResource restores the global to its pre-test shape; the ops are
// the composition root's only writable surface, and a test that leaves
// the global armed would leak a store into the next test.
func resetResource(t *testing.T) {
	t.Cleanup(func() {
		resourceMu <- struct{}{}
		resourceState = nil
		<-resourceMu
	})
}

// TestDataSaverGet_ArmedOnColdBoot pins the owner's toast (2026-12-05:
// "Data-saver settings are not available on this tier" on every fresh
// launch): initResourcePolicy's final swap ran through withResource,
// which guards on resourceState != nil — on a cold process the guard
// never admitted the callback, the global stayed nil, and
// net.dataSaver.get answered "net: data saver not initialized" forever.
// The init path is the one writer that must land even when the global
// is nil; this test boots exactly that shape and reads the op.
func TestDataSaverGet_ArmedOnColdBoot(t *testing.T) {
	resetResource(t)

	store, err := sql.NewStore(":memory:")
	if err != nil {
		t.Fatalf("sqlstore.NewStore: %v", err)
	}
	t.Cleanup(func() { store.Close() })

	initResourcePolicy(store.Settings())

	reading, err := dataSaverGet(context.Background(), struct{}{})
	if err != nil {
		t.Fatalf("dataSaverGet after cold init: %v (the global must be armed by init)", err)
	}
	if reading.Policy != resourcepolicy.DefaultPolicy() {
		t.Fatalf("policy = %+v, want the default policy on a fresh boot", reading.Policy)
	}
	if reading.Posture != resourcepolicy.Full {
		t.Fatalf("posture = %v, want Full (the default)", reading.Posture)
	}
}

// TestDataSaverSet_RoundTripsThroughTheArmedGlobal covers the write half
// on the same cold shape: a set persists, updates the source, and the
// next get answers the new policy.
func TestDataSaverSet_RoundTripsThroughTheArmedGlobal(t *testing.T) {
	resetResource(t)

	store, err := sql.NewStore(":memory:")
	if err != nil {
		t.Fatalf("sqlstore.NewStore: %v", err)
	}
	t.Cleanup(func() { store.Close() })

	initResourcePolicy(store.Settings())

	p := resourcepolicy.DefaultPolicy()
	p.BatteryPosture = resourcepolicy.Quiet
	p.BatteryThresholdPct = 30
	p.RelayCapacity = 4
	if _, err := dataSaverSet(context.Background(), DataSaverSetRequest{Policy: p}); err != nil {
		t.Fatalf("dataSaverSet: %v", err)
	}

	var raw string
	settings := store.Settings()
	if v, err := settings.Get(context.Background(), dataSaverPolicySetting); err == nil {
		raw = v
	}
	if raw == "" {
		t.Fatal("dataSaverSet persisted nothing")
	}

	after, err := dataSaverGet(context.Background(), struct{}{})
	if err != nil {
		t.Fatalf("dataSaverGet after set: %v", err)
	}
	if after.Policy.BatteryPosture != resourcepolicy.Quiet || after.Policy.BatteryThresholdPct != 30 {
		t.Fatalf("policy after set = %+v, want the quiet battery rule armed", after.Policy)
	}
	if after.Policy.RelayCapacity != 4 {
		t.Fatalf("relay capacity after set = %d, want 4", after.Policy.RelayCapacity)
	}
}

func TestDataSaverGetIncludesHourlyUsage(t *testing.T) {
	resetResource(t)
	store, err := sql.NewStore(":memory:")
	if err != nil {
		t.Fatalf("sqlstore.NewStore: %v", err)
	}
	t.Cleanup(func() { store.Close() })
	initResourcePolicy(store.Settings())
	withResource(func(r *resourcePolicyHost) {
		r.meter.Add(1024, time.Now())
	})

	reading, err := dataSaverGet(context.Background(), struct{}{})
	if err != nil {
		t.Fatalf("dataSaverGet: %v", err)
	}
	if len(reading.Hourly) != 24 {
		t.Fatalf("hourly buckets = %d, want 24", len(reading.Hourly))
	}
	if reading.Hourly[23].Bytes != 1024 {
		t.Fatalf("current hourly usage = %d, want 1024", reading.Hourly[23].Bytes)
	}
}

func TestDataSaverSetRejectsInvalidRelayCapacity(t *testing.T) {
	resetResource(t)
	initResourcePolicy(nil)
	p := resourcepolicy.DefaultPolicy()
	p.RelayCapacity = 65
	if _, err := dataSaverSet(context.Background(), DataSaverSetRequest{Policy: p}); err == nil {
		t.Fatal("relay capacity above 64 must be rejected")
	}
}
