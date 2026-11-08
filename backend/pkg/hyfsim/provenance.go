package hyfsim

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"time"
)

const (
	RunProvenanceVersion = 1
	ReportSchemaVersion  = 2
	ReplayTraceVersion   = 1
)

// LLMProvenance records sampling and routing inputs without credentials.
type LLMProvenance struct {
	BaseURL       string  `json:"baseUrl"`
	Model         string  `json:"model"`
	Temperature   float64 `json:"temperature"`
	Seed          *int64  `json:"seed,omitempty"`
	MaxConcurrent int     `json:"maxConcurrent"`
}

// RunSegment identifies one uninterrupted harness leg. Resuming appends a
// segment instead of rewriting what produced earlier turns.
type RunSegment struct {
	Version        int            `json:"version"`
	RecordedAt     time.Time      `json:"recordedAt"`
	Mode           string         `json:"mode"`
	Clock          string         `json:"clock"`
	ReplayFrom     string         `json:"replayFrom,omitempty"`
	SourceRevision string         `json:"sourceRevision,omitempty"`
	SourceTime     string         `json:"sourceTime,omitempty"`
	SourceDirty    bool           `json:"sourceDirty"`
	ModuleVersion  string         `json:"moduleVersion,omitempty"`
	ConfigSHA256   string         `json:"configSha256"`
	LLM            *LLMProvenance `json:"llm,omitempty"`
}

// BuildProvenance reads Go's embedded VCS metadata. JJ's underlying Git
// commit is a content identifier here, not a Git workflow requirement.
func BuildProvenance() (revision, sourceTime string, dirty bool, moduleVersion string) {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "", "", false, ""
	}
	moduleVersion = info.Main.Version
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			revision = s.Value
		case "vcs.time":
			sourceTime = s.Value
		case "vcs.modified":
			dirty = s.Value == "true"
		}
	}
	return revision, sourceTime, dirty, moduleVersion
}

func configDigest(cfg *Config) (string, error) {
	data, err := json.Marshal(cfg)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

// RecordRunSegment appends immutable execution provenance to a run.
func RecordRunSegment(cfg *Config, runDir, mode string) error {
	digest, err := configDigest(cfg)
	if err != nil {
		return err
	}
	revision, sourceTime, dirty, moduleVersion := BuildProvenance()
	clock := cfg.Clock
	if clock == "" {
		clock = ClockRealTime
	}
	seg := RunSegment{Version: RunProvenanceVersion, RecordedAt: time.Now().UTC(), Mode: mode,
		Clock: clock, ReplayFrom: cfg.ReplayFrom, SourceRevision: revision,
		SourceTime: sourceTime, SourceDirty: dirty, ModuleVersion: moduleVersion, ConfigSHA256: digest}
	if cfg.LLM != nil {
		llm := *cfg.LLM
		llm.fill()
		seg.LLM = &LLMProvenance{BaseURL: llm.BaseURL, Model: llm.Model,
			Temperature: llm.Temperature, Seed: llm.Seed, MaxConcurrent: llm.MaxConcurrent}
	}
	data, err := json.Marshal(seg)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(runDir, "provenance.jsonl"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	_, writeErr := f.Write(append(data, '\n'))
	closeErr := f.Close()
	if writeErr != nil {
		return writeErr
	}
	return closeErr
}

// ReportGeneration identifies the generator and outputs of one report pass.
type ReportGeneration struct {
	Version        int       `json:"version"`
	SchemaVersion  int       `json:"schemaVersion"`
	RecordedAt     time.Time `json:"recordedAt"`
	SourceRevision string    `json:"sourceRevision,omitempty"`
	SourceDirty    bool      `json:"sourceDirty"`
	MetricsPath    string    `json:"metricsPath"`
	ReportPath     string    `json:"reportPath"`
}

// RecordReportGeneration preserves which code generated each immutable
// report/metrics pair. Paths are run-directory relative for portability.
func RecordReportGeneration(runDir, metricsPath, reportPath string) error {
	revision, _, dirty, _ := BuildProvenance()
	data, err := json.Marshal(ReportGeneration{Version: RunProvenanceVersion,
		SchemaVersion: ReportSchemaVersion, RecordedAt: time.Now().UTC(),
		SourceRevision: revision, SourceDirty: dirty, MetricsPath: metricsPath, ReportPath: reportPath})
	if err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(runDir, "reports.jsonl"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	_, writeErr := f.Write(append(data, '\n'))
	closeErr := f.Close()
	if writeErr != nil {
		return fmt.Errorf("hyfsim: write report provenance: %w", writeErr)
	}
	return closeErr
}
