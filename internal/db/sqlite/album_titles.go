package sqlite

import (
	"context"
	"fmt"
	"strings"
)

// GetAlbumTitles returns the main titles of the albums with the given IDs, by ID. Unknown IDs are
// left out.
func (s *Sqlite) GetAlbumTitles(ctx context.Context, ids []int32) (map[int32]string, error) {
	titles := make(map[int32]string, len(ids))
	if len(ids) == 0 {
		return titles, nil
	}
	args := make([]any, 0, len(ids))
	for _, id := range ids {
		args = append(args, id)
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	rows, err := s.db.QueryContext(ctx,
		fmt.Sprintf(`SELECT id, title FROM releases_with_title WHERE id IN (%s)`, placeholders), args...)
	if err != nil {
		return nil, fmt.Errorf("GetAlbumTitles: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int32
		var title string
		if err := rows.Scan(&id, &title); err != nil {
			return nil, fmt.Errorf("GetAlbumTitles: scan: %w", err)
		}
		titles[id] = title
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("GetAlbumTitles: %w", err)
	}
	return titles, nil
}
