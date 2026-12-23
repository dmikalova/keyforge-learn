package rulings

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// Server is a Discord server that the bot is in.
type Server struct {
	ID          string
	Name        string
	Assessments bool
	SeenAt      time.Time
}

// seenEvery is how often a report renews the seen time of a server. The bot
// reports each minute, and a write each minute is wasted work.
const seenEvery = "1 hour"

// ReportServers saves the servers that the bot is in, and returns the IDs
// of the servers with the assessments on.
func (s *Store) ReportServers(ctx context.Context, servers []Server) ([]string, error) {
	for _, sv := range servers {
		_, err := s.db.Exec(
			ctx,
			`INSERT INTO keyforge_learn.discord_servers (guild_id, name, seen_at) VALUES ($1, $2, now())
			 ON CONFLICT (guild_id) DO UPDATE SET name = EXCLUDED.name, seen_at = now()
			 WHERE discord_servers.name IS DISTINCT FROM EXCLUDED.name
			    OR discord_servers.seen_at < now() - $3::interval`,
			sv.ID,
			sv.Name,
			seenEvery,
		)
		if err != nil {
			return nil, fmt.Errorf("save a server: %w", err)
		}
	}

	rows, err := s.db.Query(ctx,
		`SELECT guild_id FROM keyforge_learn.discord_servers WHERE assessments ORDER BY guild_id`)
	if err != nil {
		return nil, fmt.Errorf("read the assessment servers: %w", err)
	}

	out, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("read the assessment servers: %w", err)
	}

	return out, nil
}

// Servers returns the servers that the bot reported, by name.
func (s *Store) Servers(ctx context.Context) ([]Server, error) {
	rows, err := s.db.Query(ctx,
		`SELECT guild_id, name, assessments, seen_at FROM keyforge_learn.discord_servers
		 ORDER BY lower(name), guild_id`)
	if err != nil {
		return nil, fmt.Errorf("read the servers: %w", err)
	}

	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Server])
	if err != nil {
		return nil, fmt.Errorf("read the servers: %w", err)
	}

	return out, nil
}

// SetAssessments turns the assessments posts of a server on or off.
func (s *Store) SetAssessments(ctx context.Context, guildID string, on bool, by string) error {
	tag, err := s.db.Exec(
		ctx,
		`UPDATE keyforge_learn.discord_servers SET assessments = $2, changed_by = $3 WHERE guild_id = $1`,
		guildID,
		on,
		by,
	)
	if err != nil {
		return fmt.Errorf("switch the assessments: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}

	return nil
}
