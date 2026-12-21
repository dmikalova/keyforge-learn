package rulings

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
)

// MaxPageBody bounds a page source: the largest page has about 120 kB.
const MaxPageBody = 4 << 20

// ErrNoAAPage is a page that does not exist on Archon Arcana.
var ErrNoAAPage = errors.New("the page does not exist on Archon Arcana")

// FetchPage reads the live wikitext of an Archon Arcana page. The raw action
// is outside the bot challenge of the wiki host.
func FetchPage(ctx context.Context, c *http.Client, p AAPage) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.RawURL(), nil)
	if err != nil {
		return "", fmt.Errorf("make the request: %w", err)
	}

	req.Header.Set("User-Agent", "keyforge-learn (+https://learn.keyforge.cards)")

	resp, err := c.Do(req)
	if err != nil {
		return "", fmt.Errorf("read the page: %w", err)
	}

	b, err := io.ReadAll(io.LimitReader(resp.Body, MaxPageBody))
	if cerr := resp.Body.Close(); err == nil {
		err = cerr
	}

	if err != nil {
		return "", fmt.Errorf("read the page: %w", err)
	}

	if resp.StatusCode == http.StatusNotFound {
		return "", ErrNoAAPage
	}

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("read the page: status %d", resp.StatusCode)
	}

	return string(b), nil
}
