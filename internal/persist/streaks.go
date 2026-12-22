package persist

import "database/sql"

// Streaks counts how many polls in a row each community failed to answer. It
// lives in the framework Store's DB file, so the GHA cache carries it over.
//
// Sites time out for GitHub's datacenter IPs on one poll in six or so and
// answer again fifteen minutes later (2026-12: 82cook and MLB Park, 10 to 25
// warnings a day each). One missed poll loses nothing, the next one picks the
// posts up. The count tells that apart from a site that stays dark.
type Streaks struct {
	db *sql.DB
}

func OpenStreaks(db *sql.DB) (*Streaks, error) {
	_, err := db.Exec(`
	CREATE TABLE IF NOT EXISTS archive_fetch_streak (
		community TEXT PRIMARY KEY,
		fails INTEGER NOT NULL DEFAULT 0
	)`)
	if err != nil {
		return nil, err
	}
	return &Streaks{db: db}, nil
}

// Note records one poll's outcome for a community and returns the failures in
// a row including this one (0 after a success). A DB error counts as a long
// streak so the caller never hides a failure because of it.
func (s *Streaks) Note(community string, failed bool) int {
	if !failed {
		if _, err := s.db.Exec(`DELETE FROM archive_fetch_streak WHERE community = ?`, community); err != nil {
			return 0
		}
		return 0
	}
	var n int
	err := s.db.QueryRow(`
	INSERT INTO archive_fetch_streak (community, fails) VALUES (?, 1)
	ON CONFLICT(community) DO UPDATE SET fails = fails + 1
	RETURNING fails`, community).Scan(&n)
	if err != nil {
		return 1 << 20
	}
	return n
}
