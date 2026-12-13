package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
)

// databaseURL reads DATABASE_URL_TRANSACTION from the mounted secrets
// file. LEARN_DATABASE_URL wins, for local work. No file means no
// database: the rulings review is off. The URL is a credential, so no
// error names it.
func databaseURL(path string) (string, error) {
	if u := os.Getenv("LEARN_DATABASE_URL"); u != "" {
		return u, nil
	}

	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}

	if err != nil {
		return "", fmt.Errorf("read the secrets file: %w", err)
	}

	var s struct {
		URL string `json:"DATABASE_URL_TRANSACTION"`
	}

	if err := json.Unmarshal(raw, &s); err != nil {
		return "", errors.New("parse the secrets file")
	}

	return strings.TrimSpace(s.URL), nil
}
