package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/nbd-wtf/go-nostr/nip19"

	"nod3zer0/hyfae-v2/backend/pkg/blobfile"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

type exportManifest struct {
	V          int              `json:"v"`
	Family     string           `json:"family"`
	ExportedAt int64            `json:"exportedAt"`
	Events     []exportEventRow `json:"events"`
	Media      []exportMediaRow `json:"media"`
}
type exportEventRow struct {
	ID        string `json:"id"`
	Kind      int    `json:"kind"`
	CreatedAt int64  `json:"createdAt"`
	Path      string `json:"path"`
}
type exportMediaRow struct {
	SHA256 string `json:"sha256"`
	CID    string `json:"cid"`
	Path   string `json:"path"`
	Size   int64  `json:"size"`
}

func exportAvailability(spec *availabilitySpec) error {
	ctx := context.Background()
	notes, err := store.Notes().ListByAuthor(ctx, spec.Family)
	if err != nil {
		return fmt.Errorf("hyfaed: list authored events: %w", err)
	}
	manifest := exportManifest{V: 1, Family: spec.Family, ExportedAt: time.Now().Unix()}
	mimes := map[string]string{}
	for _, note := range notes {
		for _, attachment := range note.Media {
			if attachment.SHA256 != "" {
				mimes[attachment.SHA256] = attachment.MIMEType
			}
		}
		if len(note.Raw) == 0 {
			continue // only independently verifiable signed events are exported
		}
		path := filepath.Join("events", note.ID+".json")
		if err := writeExportFile(spec.ExportDir, path, note.Raw); err != nil {
			return err
		}
		manifest.Events = append(manifest.Events, exportEventRow{ID: note.ID, Kind: note.Kind, CreatedAt: note.Timestamp.Unix(), Path: path})
	}
	blobs, err := allMediaBlobs(ctx)
	if err != nil {
		return err
	}
	for _, blob := range blobs {
		if blob.SHA256 == "" {
			continue
		}
		name := blob.SHA256 + exportExtension(mimes[blob.SHA256])
		path := filepath.Join("media", name)
		if err := copyVerifiedBlob(spec.ExportDir, path, blob); err != nil {
			return err
		}
		manifest.Media = append(manifest.Media, exportMediaRow{SHA256: blob.SHA256, CID: blob.CID, Path: path, Size: blob.Size})
	}
	sort.Slice(manifest.Events, func(i, j int) bool { return manifest.Events[i].ID < manifest.Events[j].ID })
	sort.Slice(manifest.Media, func(i, j int) bool { return manifest.Media[i].SHA256 < manifest.Media[j].SHA256 })
	if spec.WebBundleDir != "" {
		if err := copyTree(spec.WebBundleDir, spec.ExportDir); err != nil {
			return fmt.Errorf("hyfaed: copy web bundle: %w", err)
		}
		for _, note := range notes {
			if note.Kind == 1 && len(note.Raw) > 0 {
				if err := exportPostShell(spec, note); err != nil {
					return err
				}
			}
		}
	}
	manifestJSON, _ := json.MarshalIndent(manifest, "", "  ")
	return writeExportFile(spec.ExportDir, "manifest.json", manifestJSON)
}

func allMediaBlobs(ctx context.Context) ([]repository.MediaBlob, error) {
	pinned, err := store.Media().ListPinned(ctx)
	if err != nil {
		return nil, err
	}
	evictable, err := store.Media().ListEvictable(ctx)
	if err != nil {
		return nil, err
	}
	return append(pinned, evictable...), nil
}

func writeExportFile(root, name string, data []byte) error {
	path := filepath.Join(root, name)
	if err := blobfile.MkdirAll(filepath.Dir(path)); err != nil {
		return err
	}
	return blobfile.WriteFile(path, data)
}

func copyVerifiedBlob(root, name string, blob repository.MediaBlob) error {
	source, err := blobfile.Open(blob.DataPath)
	if err != nil {
		return fmt.Errorf("hyfaed: open media %s: %w", blob.SHA256, err)
	}
	defer source.Close()
	path := filepath.Join(root, name)
	if err := blobfile.MkdirAll(filepath.Dir(path)); err != nil {
		return err
	}
	target, err := blobfile.Create(path)
	if err != nil {
		return err
	}
	hash := sha256.New()
	_, copyErr := io.Copy(io.MultiWriter(target, hash), source)
	closeErr := target.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	if hex.EncodeToString(hash.Sum(nil)) != blob.SHA256 {
		return fmt.Errorf("hyfaed: stored media %s failed its sha256 gate", blob.SHA256)
	}
	return nil
}

func exportPostShell(spec *availabilitySpec, note network.Note) error {
	index, err := os.ReadFile(filepath.Join(spec.WebBundleDir, "index.html"))
	if err != nil {
		return err
	}
	eventLink, err := nip19.EncodeEvent(note.ID, nil, note.Author.Node.Pubkey)
	if err != nil {
		return err
	}
	description := exportDescription(note.Content)
	meta := "\n    <meta property=\"og:type\" content=\"article\">" +
		"\n    <meta property=\"og:title\" content=\"Shared Hyfae post\">" +
		"\n    <meta property=\"og:description\" content=\"" + html.EscapeString(description) + "\">"
	if len(note.Media) > 0 && note.Media[0].SHA256 != "" {
		name := note.Media[0].SHA256 + exportExtension(note.Media[0].MIMEType)
		meta += "\n    <meta property=\"og:image\" content=\"" + html.EscapeString(exportRelativeOrAbsolute(spec.PublicBaseURL, "media/"+name)) + "\">"
	}
	if spec.PublicBaseURL != "" {
		meta += "\n    <meta property=\"og:url\" content=\"" + html.EscapeString(exportRelativeOrAbsolute(spec.PublicBaseURL, "p/"+eventLink+"/")) + "\">"
	}
	meta += "\n"
	page := strings.Replace(string(index), "</head>", meta+"  </head>", 1)
	fallback := "<noscript><p>" + html.EscapeString(description) + "</p><p>Open this page in a JavaScript-capable browser to read it in Hyfae.</p></noscript>"
	page = strings.Replace(page, "</body>", fallback+"</body>", 1)
	return writeExportFile(spec.ExportDir, filepath.Join("p", eventLink, "index.html"), []byte(page))
}

func exportDescription(content string) string {
	runes := []rune(strings.TrimSpace(content))
	if len(runes) > 280 {
		return string(runes[:279]) + "…"
	}
	return string(runes)
}

func exportRelativeOrAbsolute(base, path string) string {
	if base == "" {
		return "../../" + path
	}
	return strings.TrimRight(base, "/") + "/" + path
}

func copyTree(source, target string) error {
	return filepath.WalkDir(source, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(source, path)
		if err != nil || rel == "." {
			return err
		}
		// Export-owned names must not be replaced by bundle files.
		if rel == "manifest.json" || strings.HasPrefix(rel, "p"+string(filepath.Separator)) ||
			strings.HasPrefix(rel, "events"+string(filepath.Separator)) || strings.HasPrefix(rel, "media"+string(filepath.Separator)) {
			return nil
		}
		if entry.IsDir() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return writeExportFile(target, rel, data)
	})
}

func exportExtension(mime string) string {
	switch mime {
	case "image/jpeg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/gif":
		return ".gif"
	case "image/webp":
		return ".webp"
	case "image/svg+xml":
		return ".svg"
	case "video/mp4":
		return ".mp4"
	case "video/webm":
		return ".webm"
	case "application/pdf":
		return ".pdf"
	default:
		return ".bin"
	}
}
