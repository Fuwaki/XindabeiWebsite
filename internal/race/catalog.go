package race

import (
	"context"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type notice struct {
	ID      int64
	Title   string
	Created time.Time
}

func notices(ctx context.Context, db *pgxpool.Pool) ([]notice, error) {
	rows, err := db.Query(ctx, `SELECT id,title,created_at FROM forum_posts
 WHERE board='docs' AND announcement AND parent_id IS NULL AND NOT pending
 ORDER BY pin NULLS LAST, created_at DESC,id DESC LIMIT 6`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[notice])
}

type boardLink struct {
	ID                int64
	Race, Track, Unit string
	Asc               bool
	Teams, Scored     int
}

// boardLinks loads one page of open leaderboards for both the HTML page and its JSON twin.
func (s *raceApp) boardLinks(ctx context.Context, p int) ([]boardLink, int, int, error) {
	if p < 1 || p > 100000 {
		p = 1
	}
	rows, err := s.DB.Query(ctx, `SELECT t.id,r.title,t.name,t.unit,t.ascending,
 (SELECT count(*) FROM race_teams WHERE track_id=t.id),
 (SELECT count(*) FROM race_teams WHERE track_id=t.id AND score IS NOT NULL)
 FROM races r JOIN race_tracks t ON t.race_id=r.id WHERE r.board
 ORDER BY r.reg_end DESC,r.id DESC,t.id LIMIT 31 OFFSET $1`, (p-1)*30)
	if err != nil {
		return nil, 0, 0, err
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[boardLink])
	if err != nil {
		return nil, 0, 0, err
	}
	next := 0
	if len(list) > 30 {
		list = list[:30]
		next = p + 1
	}
	return list, p - 1, next, nil
}

func (s *raceApp) boards(w http.ResponseWriter, r *http.Request) {
	list, prev, next, err := s.boardLinks(r.Context(), pageParam(r))
	if err != nil {
		raceError(w, r, err)
		return
	}
	s.Render(w, r, "boards", "排行榜", "boards", struct {
		List       []boardLink
		Prev, Next int
	}{list, prev, next})
}
