package hyfsim

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"gopkg.in/yaml.v3"
)

// ContentAnnotation is an independently assigned topic/stance/claim label.
// It is experiment metadata, never a persona self-report and never an
// application wire field. Empty fields mean "no label on that axis".
type ContentAnnotation struct {
	ContestedTopic string `yaml:"contestedTopic,omitempty" json:"contestedTopic,omitempty"`
	Stance         string `yaml:"stance,omitempty" json:"stance,omitempty"`
	ClaimID        string `yaml:"claimId,omitempty" json:"claimId,omitempty"`
	Annotator      string `yaml:"annotator" json:"annotator"`
	Note           string `yaml:"note,omitempty" json:"note,omitempty"`
}

// AnnotationBundle is the versioned, human-reviewable sidecar consumed by
// report generation. A separate file keeps historical run artifacts immutable.
type AnnotationBundle struct {
	Version     int                          `yaml:"version" json:"version"`
	Rubric      string                       `yaml:"rubric" json:"rubric"`
	Annotations map[string]ContentAnnotation `yaml:"annotations" json:"annotations"`
}

const annotationsFilename = "annotations.json"

// LoadContentAnnotations loads independently assigned organic-content
// annotations. A missing sidecar is the ordinary no-annotation case.
func LoadContentAnnotations(runDir string) (map[string]ContentAnnotation, error) {
	data, err := os.ReadFile(filepath.Join(runDir, annotationsFilename))
	if os.IsNotExist(err) {
		return map[string]ContentAnnotation{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("hyfsim: read content annotations: %w", err)
	}
	var b AnnotationBundle
	if err := json.Unmarshal(data, &b); err != nil {
		return nil, fmt.Errorf("hyfsim: parse content annotations: %w", err)
	}
	if b.Version != 1 {
		return nil, fmt.Errorf("hyfsim: content annotations version %d, want 1", b.Version)
	}
	for id, a := range b.Annotations {
		if id == "" {
			return nil, fmt.Errorf("hyfsim: content annotation has empty post id")
		}
		if a.Annotator == "" {
			return nil, fmt.Errorf("hyfsim: annotation for %.12s has no annotator", id)
		}
		if a.ContestedTopic == "" && a.ClaimID == "" {
			return nil, fmt.Errorf("hyfsim: annotation for %.12s labels neither topic nor claim", id)
		}
	}
	if b.Annotations == nil {
		b.Annotations = map[string]ContentAnnotation{}
	}
	return b.Annotations, nil
}

// AnnotationCatalogEntry is one organic create awaiting independent review.
type AnnotationCatalogEntry struct {
	PostID  string          `json:"postId"`
	Persona string          `json:"persona"`
	Turn    int64           `json:"turn"`
	Request json.RawMessage `json:"request"`
}

// ExportAnnotationCatalog writes the organic post.create calls whose labels
// cannot come from scenario-beat metadata. Annotators turn these into an
// annotations.json sidecar; the exporter deliberately assigns no labels.
func ExportAnnotationCatalog(runDir, output string) error {
	events, err := ReadEvents(runDir)
	if err != nil {
		return err
	}
	rows := []AnnotationCatalogEntry{}
	for _, e := range events {
		if e.Kind != EventAct || e.Err != "" || e.Module != "post" || e.Op != "create" || len(e.Response) == 0 {
			continue
		}
		var r struct {
			Note struct {
				ID string `json:"id"`
			} `json:"note"`
		}
		if json.Unmarshal(e.Response, &r) != nil || r.Note.ID == "" {
			continue
		}
		rows = append(rows, AnnotationCatalogEntry{PostID: r.Note.ID, Persona: e.Persona, Turn: e.Turn, Request: e.Request})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Turn == rows[j].Turn {
			return rows[i].PostID < rows[j].PostID
		}
		return rows[i].Turn < rows[j].Turn
	})
	data, err := json.MarshalIndent(struct {
		Version int                      `json:"version"`
		Posts   []AnnotationCatalogEntry `json:"posts"`
	}{Version: 1, Posts: rows}, "", "  ")
	if err != nil {
		return err
	}
	return writeSynced(output, data)
}

// SaveContentAnnotations validates and writes a sidecar without touching any
// original event, store or snapshot artifact. Mostly useful for scripted
// annotation fixtures and reproducible evaluation pipelines.
func SaveContentAnnotations(runDir string, b AnnotationBundle) error {
	b.Version = 1
	data, err := yaml.Marshal(b)
	if err != nil {
		return err
	}
	var decoded AnnotationBundle
	if err := yaml.Unmarshal(data, &decoded); err != nil {
		return err
	}
	data, err = json.MarshalIndent(decoded, "", "  ")
	if err != nil {
		return err
	}
	return writeSynced(filepath.Join(runDir, annotationsFilename), data)
}
