package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
)

// secrets are the values of the mounted secrets file that the server uses.
// Each one is a credential, so no error or log names it.
type secrets struct {
	// DatabaseURL is the transaction pooler URL. Empty turns the rulings
	// review off.
	DatabaseURL string `json:"DATABASE_URL_TRANSACTION"`
	// BotSecret is the bearer secret of the Discord bot. Empty turns the
	// bot API off.
	BotSecret string `json:"LEARN_BOT_SECRET"`
	// LoginSecret is the bearer secret of the login service API. Empty
	// turns the verdicts from Discord reactions off.
	LoginSecret string `json:"LOGIN_SERVICE_SECRET"`
	// AAUser and AAPassword are the bot password of Archon Arcana. Empty
	// turns the save of an export off.
	AAUser     string `json:"AA_BOT_USERNAME"`
	AAPassword string `json:"AA_BOT_PASSWORD"`
}

// readSecrets reads the mounted secrets file. LEARN_DATABASE_URL,
// LEARN_BOT_SECRET, LOGIN_SERVICE_SECRET and AA_BOT_USERNAME with
// AA_BOT_PASSWORD win, for local work. No file means no secrets.
func readSecrets(path string) (secrets, error) {
	var s secrets

	raw, err := os.ReadFile(path)

	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return secrets{}, fmt.Errorf("read the secrets file: %w", err)
	default:
		if err := json.Unmarshal(raw, &s); err != nil {
			return secrets{}, errors.New("parse the secrets file")
		}
	}

	if u := os.Getenv("LEARN_DATABASE_URL"); u != "" {
		s.DatabaseURL = u
	}

	if b := os.Getenv("LEARN_BOT_SECRET"); b != "" {
		s.BotSecret = b
	}

	s.DatabaseURL = strings.TrimSpace(s.DatabaseURL)
	if l := os.Getenv("LOGIN_SERVICE_SECRET"); l != "" {
		s.LoginSecret = l
	}

	if u := os.Getenv("AA_BOT_USERNAME"); u != "" {
		s.AAUser, s.AAPassword = u, os.Getenv("AA_BOT_PASSWORD")
	}

	s.AAUser = strings.TrimSpace(s.AAUser)
	s.AAPassword = strings.TrimSpace(s.AAPassword)
	s.BotSecret = strings.TrimSpace(s.BotSecret)
	s.LoginSecret = strings.TrimSpace(s.LoginSecret)

	return s, nil
}
