package circle

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"

	"nod3zer0/hyfae-v2/backend/pkg/blobfile"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

const postModuleID = "post"

func (c *Circle) resolvePostOps() (map[string]module.Operation, error) {
	c.postOnce.Do(func() {
		sibling, err := c.mediaHost.Module(postModuleID)
		if err != nil {
			c.postErr = fmt.Errorf("circle: post module is required for public sharing: %w", err)
			return
		}
		handler, ok := sibling.(module.Handler)
		if !ok {
			c.postErr = fmt.Errorf("circle: post module does not expose operations")
			return
		}
		ops := map[string]module.Operation{}
		for _, op := range handler.Operations() {
			ops[op.Name] = op
		}
		c.postOpsMap = ops
	})
	return c.postOpsMap, c.postErr
}

func (c *Circle) invokePostOp(name string, req any, out any) error {
	ops, err := c.resolvePostOps()
	if err != nil {
		return err
	}
	op, ok := ops[name]
	if !ok {
		return fmt.Errorf("circle: post module has no %s operation", name)
	}
	raw, err := json.Marshal(req)
	if err != nil {
		return err
	}
	resp, err := op.Invoke(context.Background(), raw)
	if err != nil {
		return fmt.Errorf("circle: post %s: %w", name, err)
	}
	if out != nil && len(resp) > 0 {
		if err := json.Unmarshal(resp, out); err != nil {
			return fmt.Errorf("circle: decode post %s: %w", name, err)
		}
	}
	return nil
}

type plaintextAttachment struct {
	bytes []byte
	desc  MediaDescriptor
}

func (c *Circle) decryptCircleMedia(ctx context.Context, circleID string, descriptors []MediaDescriptor) ([]plaintextAttachment, error) {
	out := make([]plaintextAttachment, 0, len(descriptors))
	for _, desc := range descriptors {
		got, err := c.handleMediaGet(ctx, MediaGetRequest{CircleID: circleID, CID: desc.CID, SHA256: desc.SHA256})
		if err != nil {
			return nil, err
		}
		raw, err := base64.StdEncoding.DecodeString(got.DataBase64)
		if err != nil {
			return nil, err
		}
		out = append(out, plaintextAttachment{bytes: raw, desc: desc})
	}
	return out, nil
}

func (c *Circle) readPublicMedia(ctx context.Context, attachments []network.MediaAttachment) ([]plaintextAttachment, error) {
	out := make([]plaintextAttachment, 0, len(attachments))
	for _, attachment := range attachments {
		var blob mediaGetResponse
		if err := c.invokeMediaOp("get", mediaGetRequest{CID: attachment.CID, SHA256: attachment.SHA256}, &blob); err != nil {
			return nil, err
		}
		file, err := blobfile.Open(blob.Path)
		if err != nil {
			return nil, err
		}
		raw, err := io.ReadAll(io.LimitReader(file, maxMediaPlaintext+1))
		file.Close()
		if err != nil {
			return nil, err
		}
		out = append(out, plaintextAttachment{
			bytes: raw,
			desc: MediaDescriptor{
				CID: attachment.CID, SHA256: attachment.SHA256, MIMEType: attachment.MIMEType,
				Width: attachment.Width, Height: attachment.Height,
			},
		})
	}
	return out, nil
}

func (c *Circle) putCircleMedia(ctx context.Context, circleID string, attachments []plaintextAttachment) ([]MediaDescriptor, error) {
	out := make([]MediaDescriptor, 0, len(attachments))
	for _, attachment := range attachments {
		desc, err := c.handlePutMedia(ctx, MediaPutRequest{
			CircleID: circleID, DataBase64: base64.StdEncoding.EncodeToString(attachment.bytes),
			MIMEType: attachment.desc.MIMEType, Name: attachment.desc.Name,
			Width: attachment.desc.Width, Height: attachment.desc.Height,
		})
		if err != nil {
			return nil, err
		}
		out = append(out, desc.Descriptor)
	}
	return out, nil
}

func (c *Circle) putPublicMedia(attachments []plaintextAttachment) ([]network.MediaAttachment, error) {
	out := make([]network.MediaAttachment, 0, len(attachments))
	for _, attachment := range attachments {
		var put mediaPutResponse
		if err := c.invokeMediaOp("put", mediaPutRequest{DataBase64: base64.StdEncoding.EncodeToString(attachment.bytes)}, &put); err != nil {
			return nil, err
		}
		out = append(out, network.MediaAttachment{
			CID: put.CID, SHA256: put.SHA256, MIMEType: attachment.desc.MIMEType,
			Width: attachment.desc.Width, Height: attachment.desc.Height,
		})
	}
	return out, nil
}

type publicPostCreateRequest struct {
	Content     string                    `json:"content"`
	Tags        []string                  `json:"tags"`
	Media       []network.MediaAttachment `json:"media"`
	Lang        string                    `json:"lang,omitempty"`
	TranslateOf string                    `json:"translateOf,omitempty"`
}

type publicPostCreateResponse struct {
	Note struct {
		ID string `json:"ID"`
	} `json:"note"`
	Published bool `json:"published"`
}

func (c *Circle) shareToPublic(source postEnvelope, attachments []plaintextAttachment) (ShareResponse, error) {
	media, err := c.putPublicMedia(attachments)
	if err != nil {
		return ShareResponse{}, err
	}
	tags := source.Tags
	if len(tags) == 0 {
		tags = []string{"share"}
	}
	versions := append([]PostTranslation{{Lang: source.Lang, Content: source.Body}}, source.Translations...)
	previousID := ""
	firstID := ""
	published := true
	for i, version := range versions {
		var created publicPostCreateResponse
		var mediaForVersion []network.MediaAttachment
		if i == 0 {
			mediaForVersion = media
		}
		if err := c.invokePostOp("create", publicPostCreateRequest{
			Content: version.Content, Tags: tags, Media: mediaForVersion,
			Lang: version.Lang, TranslateOf: previousID,
		}, &created); err != nil {
			return ShareResponse{}, err
		}
		previousID = created.Note.ID
		if i == 0 {
			firstID = previousID
		}
		published = published && created.Published
	}
	return ShareResponse{PublicPostID: firstID, Published: published}, nil
}

func (c *Circle) shareToCircle(ctx context.Context, destination string, source postEnvelope, attachments []plaintextAttachment) (ShareResponse, error) {
	media, err := c.putCircleMedia(ctx, destination, attachments)
	if err != nil {
		return ShareResponse{}, err
	}
	post, err := c.handlePost(ctx, PostRequest{
		CircleID: destination, Content: source.Body, Tags: source.Tags, Media: media,
		Lang: source.Lang, Translations: source.Translations,
		Geohash: source.Geohash, EventCoordinate: source.EventCoordinate,
	})
	if err != nil {
		return ShareResponse{}, err
	}
	return ShareResponse{Post: &post.Post, Published: true}, nil
}

func (c *Circle) handleShare(ctx context.Context, req ShareRequest) (ShareResponse, error) {
	if req.PostID == "" {
		return ShareResponse{}, fmt.Errorf("circle: postId is required")
	}
	if req.SourceCircleID == "" {
		if req.DestinationCircleID == "" {
			return ShareResponse{}, fmt.Errorf("circle: destination circle is required")
		}
		note, err := c.mediaHost.Store.Notes().Get(ctx, req.PostID)
		if err != nil {
			return ShareResponse{}, fmt.Errorf("circle: public post %s is not held", req.PostID)
		}
		attachments, err := c.readPublicMedia(ctx, note.Media)
		if err != nil {
			return ShareResponse{}, err
		}
		return c.shareToCircle(ctx, req.DestinationCircleID, postEnvelope{
			Body: note.Content, Tags: note.Tags, Lang: note.Lang,
		}, attachments)
	}
	if req.SourceCircleID == req.DestinationCircleID {
		return ShareResponse{}, fmt.Errorf("circle: destination is the source circle")
	}
	doc, _, err := c.loadRoster(ctx, req.SourceCircleID)
	if err != nil {
		return ShareResponse{}, err
	}
	if doc.Visibility == visibilityPrivate {
		if req.DestinationCircleID == "" && doc.OutboundSharing != OutboundPublic {
			return ShareResponse{}, fmt.Errorf("circle: public sharing is not allowed by this circle")
		}
		if req.DestinationCircleID != "" {
			destination, _, err := c.loadRoster(ctx, req.DestinationCircleID)
			if err != nil {
				return ShareResponse{}, err
			}
			if destination.Visibility == visibilityPublic && doc.OutboundSharing != OutboundPublic {
				return ShareResponse{}, fmt.Errorf("circle: sharing into a public circle requires public permission")
			}
			if destination.Visibility == visibilityPrivate && doc.OutboundSharing != OutboundCircles && doc.OutboundSharing != OutboundPublic {
				return ShareResponse{}, fmt.Errorf("circle: outbound sharing is not allowed by this circle")
			}
		}
	}
	source, err := c.findCirclePost(ctx, req.SourceCircleID, req.PostID)
	if err != nil {
		return ShareResponse{}, err
	}
	attachments, err := c.decryptCircleMedia(ctx, req.SourceCircleID, source.Media)
	if err != nil {
		return ShareResponse{}, err
	}
	if req.DestinationCircleID == "" {
		return c.shareToPublic(source, attachments)
	}
	return c.shareToCircle(ctx, req.DestinationCircleID, source, attachments)
}
