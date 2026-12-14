package feed

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"time"
)

// cacheControl lets browsers and the bucket cache keep the file for five
// minutes, so a published ruling shows soon.
const cacheControl = "public, max-age=300"

// tokenURL is the token endpoint of the Cloud Run metadata server.
const tokenURL = "http://metadata.google.internal/computeMetadata/v1/instance/service-accounts/default/token"

// GCS writes the file to a bucket with the JSON API and the token of the
// service account of the Cloud Run service.
type GCS struct {
	Bucket string
	Client *http.Client
	// UploadURL and TokenURL are the endpoints. Empty is Google; tests set
	// them.
	UploadURL, TokenURL string
}

// Put uploads the file to Path with its content type and cache control.
func (g GCS) Put(ctx context.Context, data []byte) error {
	token, err := g.token(ctx)
	if err != nil {
		return err
	}

	meta, err := json.Marshal(map[string]string{
		"name": Path, "contentType": "application/json", "cacheControl": cacheControl,
	})
	if err != nil {
		return fmt.Errorf("encode the object metadata: %w", err)
	}

	var body bytes.Buffer

	mw := multipart.NewWriter(&body)

	for _, part := range []struct {
		kind string
		data []byte
	}{{"application/json; charset=UTF-8", meta}, {"application/json", data}} {
		w, err := mw.CreatePart(textproto.MIMEHeader{"Content-Type": {part.kind}})
		if err != nil {
			return fmt.Errorf("write the upload: %w", err)
		}

		if _, err := w.Write(part.data); err != nil {
			return fmt.Errorf("write the upload: %w", err)
		}
	}

	if err := mw.Close(); err != nil {
		return fmt.Errorf("write the upload: %w", err)
	}

	base := g.UploadURL
	if base == "" {
		base = "https://storage.googleapis.com/upload/storage/v1/b/" + url.PathEscape(
			g.Bucket,
		) + "/o"
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		base+"?uploadType=multipart",
		&body,
	)
	if err != nil {
		return fmt.Errorf("make the upload: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "multipart/related; boundary="+mw.Boundary())

	resp, err := g.client().Do(req)
	if err != nil {
		return fmt.Errorf("upload the feed: %w", err)
	}

	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("upload the feed: %s: %s", resp.Status, msg)
	}

	return nil
}

func (g GCS) token(ctx context.Context) (string, error) {
	u := g.TokenURL
	if u == "" {
		u = tokenURL
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, http.NoBody)
	if err != nil {
		return "", fmt.Errorf("make the token request: %w", err)
	}

	req.Header.Set("Metadata-Flavor", "Google")

	resp, err := g.client().Do(req)
	if err != nil {
		return "", fmt.Errorf("get a token: %w", err)
	}

	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("get a token: %s", resp.Status)
	}

	var t struct {
		AccessToken string `json:"access_token"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&t); err != nil {
		return "", fmt.Errorf("read the token: %w", err)
	}

	if t.AccessToken == "" {
		return "", errors.New("the metadata server gave no token")
	}

	return t.AccessToken, nil
}

func (g GCS) client() *http.Client {
	if g.Client != nil {
		return g.Client
	}

	return &http.Client{Timeout: 30 * time.Second}
}
