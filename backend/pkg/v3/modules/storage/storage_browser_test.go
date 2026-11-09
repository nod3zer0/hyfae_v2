//go:build js

package storage_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	storagepublic "nod3zer0/hyfae-v2/backend/pkg/v3/modules/storage"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
)

func TestStoragePublicSummary_BrowserFilesystemMeasurementsAreUnavailableNotZero(t *testing.T) {
	id, err := identity.Generate()
	if err != nil {
		t.Fatal(err)
	}
	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	e, err := engine.New(map[string]module.ModuleInfo{"storage": (&storagepublic.Storage{}).HyfaeModule()},
		engine.WithSigner(id.Signer), engine.WithStore(store), engine.WithDataDir("/opfs"), engine.WithNow(time.Now))
	if err != nil {
		t.Fatal(err)
	}
	defer e.Shutdown(context.Background())
	responseBytes, err := e.Handle(context.Background(), "storage", "summary", []byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	var response storagepublic.SummaryResponse
	if err := json.Unmarshal(responseBytes, &response); err != nil {
		t.Fatal(err)
	}
	for name, measurement := range map[string]repository.ByteMeasurement{
		"database": response.Physical.Database.FileBytes,
		"WAL":      response.Physical.Database.WALBytes,
		"SHM":      response.Physical.Database.SHMBytes,
		"temp":     response.Physical.Database.TempBytes,
		"media":    response.Physical.Media.PayloadBytes,
	} {
		if measurement.State == repository.MeasurementAvailable || measurement.Bytes != nil || measurement.Reason == "" {
			t.Errorf("%s measurement = %+v, must explicitly report unavailable/unknown rather than byte zero", name, measurement)
		}
	}
	compactBytes, err := e.Handle(context.Background(), "storage", "compact", []byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	var compact storagepublic.CompactResponse
	if err := json.Unmarshal(compactBytes, &compact); err != nil {
		t.Fatal(err)
	}
	if compact.Supported || compact.State != "unsupported" || compact.PhysicalBytesReclaimed.Bytes != nil || compact.WorkingSpaceEstimate.State != repository.MeasurementUnavailable {
		t.Fatalf("browser compact fabricated support, working space or savings: %+v", compact)
	}
}
