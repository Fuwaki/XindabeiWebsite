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

func (s *raceApp) boards(w http.ResponseWriter, r *http.Request) {
	p := int(raceID(r.URL.Query().Get("p")))
	if p < 1 || p > 100000 {
		p = 1
	}
	rows, err := s.DB.Query(r.Context(), `SELECT t.id,r.title,t.name,t.unit,t.ascending,
 (SELECT count(*) FROM race_teams WHERE track_id=t.id),
 (SELECT count(*) FROM race_teams WHERE track_id=t.id AND score IS NOT NULL)
 FROM races r JOIN race_tracks t ON t.race_id=r.id WHERE r.board
 ORDER BY r.reg_end DESC,r.id DESC,t.id LIMIT 31 OFFSET $1`, (p-1)*30)
	if err != nil {
		raceError(w, r, err)
		return
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[boardLink])
	if err != nil {
		raceError(w, r, err)
		return
	}
	next := 0
	if len(list) > 30 {
		list = list[:30]
		next = p + 1
	}
	s.Render(w, r, "boards", "排行榜", "boards", struct {
		List       []boardLink
		Prev, Next int
	}{list, p - 1, next})
}
