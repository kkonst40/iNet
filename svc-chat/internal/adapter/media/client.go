package media

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"uuid"

	errs "github.com/kkonst40/svc-chat/internal/domain/errors"
	"github.com/kkonst40/svc-chat/internal/domain/model"
)

type Client struct {
	baseURL string
	token   string
	http    *http.Client
}

func NewClient(baseURL, token string, timeout time.Duration) *Client {
	if timeout <= 0 {
		timeout = 30 * time.Second
	}

	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		token:   token,
		http:    &http.Client{Timeout: timeout},
	}
}

type assetResponse struct {
	ID          uuid.UUID `json:"id"`
	Kind        string    `json:"kind"`
	FileName    string    `json:"file_name"`
	Width       int       `json:"width"`
	Height      int       `json:"height"`
	ContentType string    `json:"content_type"`
	Size        int64     `json:"size"`
}

type assetsResponse struct {
	Assets []assetResponse `json:"assets"`
}

type attachRequest struct {
	MediaIDs     []uuid.UUID `json:"media_ids"`
	OwnerID      uuid.UUID   `json:"owner_id"`
	ResourceType string      `json:"resource_type"`
	ResourceID   uuid.UUID   `json:"resource_id"`
}

type linkRequest struct {
	MediaIDs     []uuid.UUID `json:"media_ids"`
	ResourceType string      `json:"resource_type"`
	ResourceID   uuid.UUID   `json:"resource_id"`
}

type detachRequest struct {
	ResourceType string    `json:"resource_type"`
	ResourceID   uuid.UUID `json:"resource_id"`
}

func (c *Client) Attach(
	ctx context.Context,
	mediaIDs []uuid.UUID,
	ownerID uuid.UUID,
	messageID uuid.UUID,
) ([]model.MediaAsset, error) {
	body := attachRequest{
		MediaIDs:     mediaIDs,
		OwnerID:      ownerID,
		ResourceType: "chat_message",
		ResourceID:   messageID,
	}

	var response assetsResponse
	if err := c.doJSON(ctx, http.MethodPost, "/internal/media/attach", body, &response); err != nil {
		return nil, err
	}

	return toModelAssets(response.Assets), nil
}

func (c *Client) Link(
	ctx context.Context,
	mediaIDs []uuid.UUID,
	messageID uuid.UUID,
) ([]model.MediaAsset, error) {
	body := linkRequest{
		MediaIDs:     mediaIDs,
		ResourceType: "chat_message",
		ResourceID:   messageID,
	}

	var response assetsResponse
	if err := c.doJSON(ctx, http.MethodPost, "/internal/media/link", body, &response); err != nil {
		return nil, err
	}

	return toModelAssets(response.Assets), nil
}

func (c *Client) Detach(ctx context.Context, messageID uuid.UUID) error {
	body := detachRequest{
		ResourceType: "chat_message",
		ResourceID:   messageID,
	}

	return c.doJSON(ctx, http.MethodPost, "/internal/media/detach", body, nil)
}

func (c *Client) GetMany(
	ctx context.Context,
	mediaIDs []uuid.UUID,
) ([]model.MediaAsset, error) {
	if len(mediaIDs) == 0 {
		return []model.MediaAsset{}, nil
	}

	const batchSize = 200

	result := make([]model.MediaAsset, 0, len(mediaIDs))
	for start := 0; start < len(mediaIDs); start += batchSize {
		end := start + batchSize
		if end > len(mediaIDs) {
			end = len(mediaIDs)
		}

		values := make([]string, 0, end-start)
		for _, mediaID := range mediaIDs[start:end] {
			values = append(values, mediaID.String())
		}

		query := url.Values{}
		query.Set("ids", strings.Join(values, ","))

		var response assetsResponse
		if err := c.doJSON(ctx, http.MethodGet, "/internal/media/assets?"+query.Encode(), nil, &response); err != nil {
			return nil, err
		}
		result = append(result, toModelAssets(response.Assets)...)
	}

	return result, nil
}

func (c *Client) Open(
	ctx context.Context,
	mediaID uuid.UUID,
	variant string,
) (model.MediaContent, error) {
	query := url.Values{}
	if variant != "" {
		query.Set("variant", variant)
	}

	requestURL := c.baseURL + "/internal/media/assets/" + mediaID.String() + "/content"
	if encoded := query.Encode(); encoded != "" {
		requestURL += "?" + encoded
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL, nil)
	if err != nil {
		return model.MediaContent{}, fmt.Errorf("create media content request: %w", err)
	}
	request.Header.Set("X-Internal-Token", c.token)

	response, err := c.http.Do(request)
	if err != nil {
		return model.MediaContent{}, fmt.Errorf("%w: open media: %w", errs.ErrExternalService, err)
	}

	if response.StatusCode != http.StatusOK {
		message, _ := io.ReadAll(io.LimitReader(response.Body, 4<<10))
		_ = response.Body.Close()

		if response.StatusCode == http.StatusNotFound {
			return model.MediaContent{}, errs.ErrMsgNotFound
		}

		return model.MediaContent{}, fmt.Errorf(
			"%w: media service returned %d: %s",
			errs.ErrExternalService,
			response.StatusCode,
			strings.TrimSpace(string(message)),
		)
	}

	return model.MediaContent{
		Reader:             response.Body,
		ContentType:        response.Header.Get("Content-Type"),
		ContentDisposition: response.Header.Get("Content-Disposition"),
		SizeBytes:          response.ContentLength,
	}, nil
}

func (c *Client) doJSON(
	ctx context.Context,
	method string,
	path string,
	requestBody any,
	responseBody any,
) error {
	var body io.Reader
	if requestBody != nil {
		data, err := json.Marshal(requestBody)
		if err != nil {
			return fmt.Errorf("marshal media request: %w", err)
		}
		body = bytes.NewReader(data)
	}

	request, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, body)
	if err != nil {
		return fmt.Errorf("create media request: %w", err)
	}
	request.Header.Set("X-Internal-Token", c.token)
	if requestBody != nil {
		request.Header.Set("Content-Type", "application/json")
	}

	response, err := c.http.Do(request)
	if err != nil {
		return fmt.Errorf("%w: media request: %w", errs.ErrExternalService, err)
	}
	defer func() {
		_ = response.Body.Close()
	}()

	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		message, _ := io.ReadAll(io.LimitReader(response.Body, 4<<10))

		switch response.StatusCode {
		case http.StatusBadRequest, http.StatusRequestEntityTooLarge,
			http.StatusUnprocessableEntity:
			return fmt.Errorf("%w: media request rejected", errs.ErrInvalidRequest)
		case http.StatusNotFound:
			return errs.ErrMsgNotFound
		case http.StatusConflict:
			return fmt.Errorf("%w: media conflict", errs.ErrConflict)
		default:
			return fmt.Errorf(
				"%w: media service returned %d: %s",
				errs.ErrExternalService,
				response.StatusCode,
				strings.TrimSpace(string(message)),
			)
		}
	}

	if responseBody == nil {
		return nil
	}

	if err := json.NewDecoder(response.Body).Decode(responseBody); err != nil {
		return fmt.Errorf("%w: decode media response: %w", errs.ErrExternalService, err)
	}

	return nil
}

func toModelAssets(assets []assetResponse) []model.MediaAsset {
	result := make([]model.MediaAsset, 0, len(assets))
	for _, asset := range assets {
		result = append(result, model.MediaAsset{
			ID:          asset.ID,
			Kind:        asset.Kind,
			FileName:    asset.FileName,
			Width:       asset.Width,
			Height:      asset.Height,
			ContentType: asset.ContentType,
			Size:        asset.Size,
		})
	}

	return result
}
