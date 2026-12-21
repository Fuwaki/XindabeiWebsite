package race

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"smartcar/internal/web"
)

type raceEvent struct {
	version int64
	data    []byte
}
type raceHub struct {
	mu        sync.Mutex
	listeners map[int64]map[chan raceEvent]struct{}
	viewers   map[int64]int
	total     int
}

// Bound simultaneous tabs per account separately from the global connection cap.
func (h *raceHub) reserve(uid int64) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.viewers == nil {
		h.viewers = make(map[int64]int)
	}
	if h.viewers[uid] >= 8 {
		return false
	}
	h.viewers[uid]++
	return true
}

func (h *raceHub) release(uid int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.viewers[uid]--
	if h.viewers[uid] <= 0 {
		delete(h.viewers, uid)
	}
}

func (h *raceHub) add(id int64) chan raceEvent {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.total >= 1600 {
		return nil
	}
	if h.listeners == nil {
		h.listeners = map[int64]map[chan raceEvent]struct{}{}
	}
	if h.listeners[id] == nil {
		h.listeners[id] = map[chan raceEvent]struct{}{}
	}
	ch := make(chan raceEvent, 8)
	h.listeners[id][ch] = struct{}{}
	h.total++
	return ch
}
func (h *raceHub) remove(id int64, ch chan raceEvent) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.listeners[id][ch]; ok {
		delete(h.listeners[id], ch)
		h.total--
	}
	if len(h.listeners[id]) == 0 {
		delete(h.listeners, id)
	}
}
func (h *raceHub) publish(id int64, event raceEvent) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.listeners[id] {
		select {
		case ch <- event:
		default:
			// Disconnect slow subscribers; EventSource retries with Last-Event-ID.
			delete(h.listeners[id], ch)
			h.total--
			close(ch)
		}
	}
}

type raceRow struct {
	ID                          int64
	Team, Members, Score, Video string
	Rank                        int
	Value                       float64
}

const raceRowsSQL = `SELECT g.id,g.name,CASE WHEN bool_or(r.xinda) THEN count(*)::text||' 人' ELSE string_agg(u.name,'、' ORDER BY m.position) END,coalesce(trim_scale(g.score)::text,''),coalesce(g.score,0)::float8,
 coalesce(max(x.video_id) FILTER (WHERE x.valid AND (NOT r.xinda OR (x.consent AND x.published))),'')
 FROM race_teams g JOIN race_tracks rt ON rt.id=g.track_id JOIN races r ON r.id=rt.race_id LEFT JOIN race_submissions x ON x.id=g.current_submission JOIN race_members m ON m.team_id=g.id JOIN users u ON u.id=m.user_id
 WHERE g.track_id=$1 `

func raceDelta(ctx context.Context, tx pgx.Tx, t raceTrack, id int64, scoreOnly bool) (raceEvent, error) {
	var v raceRow
	err := tx.QueryRow(ctx, raceRowsSQL+" AND g.id=$2 GROUP BY g.id", t.ID, id).Scan(&v.ID, &v.Team, &v.Members, &v.Score, &v.Value, &v.Video)
	payload := []any{id}
	if err == nil {
		payload = append(payload, v.Score)
		if v.Video != "" || !scoreOnly {
			payload = append(payload, v.Video)
		}
		if !scoreOnly {
			payload = append(payload, v.Team, v.Members)
		}
	} else if err != pgx.ErrNoRows {
		return raceEvent{}, err
	}
	raw, err := json.Marshal(payload)
	return raceEvent{t.Version + 1, []byte(fmt.Sprintf("id:%d\ndata:%s\n\n", t.Version+1, raw))}, err
}
func raceSort(rows []raceRow, asc bool) {
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a.Score == b.Score {
			return a.ID < b.ID
		}
		if a.Score == "" || b.Score == "" {
			return b.Score == ""
		}
		if asc {
			return a.Value < b.Value
		}
		return a.Value > b.Value
	})
	rank := 0
	for i, row := range rows {
		if row.Score == "" {
			break
		}
		if i == 0 || rows[i-1].Score != row.Score {
			rank = i + 1
		}
		rows[i].Rank = rank
	}
}
func (s *raceApp) board(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	e, t, err := raceTrackInfo(ctx, s.DB, raceID(r.PathValue("id")), false)
	if err != nil {
		raceError(w, r, err)
		return
	}
	if !e.Board {
		web.Fail(w, r, 404, "排行榜未开放")
		return
	}
	d := racePage{Race: e, Track: t}
	rows, err := s.DB.Query(ctx, raceRowsSQL+"GROUP BY g.id", t.ID)
	if err != nil {
		raceError(w, r, err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var row raceRow
		if err = rows.Scan(&row.ID, &row.Team, &row.Members, &row.Score, &row.Value, &row.Video); err != nil {
			raceError(w, r, err)
			return
		}
		d.Rows = append(d.Rows, row)
	}
	if rows.Err() != nil {
		raceError(w, r, rows.Err())
		return
	}
	raceSort(d.Rows, t.Asc)
	s.Render(w, r, "race_board", t.Name+" · 排行榜", "boards", d)
}

func (s *raceApp) events(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(405)
		return
	}
	id := raceID(r.PathValue("id"))
	uid := web.Current(r).ID
	if !s.hub.reserve(uid) {
		w.WriteHeader(http.StatusTooManyRequests)
		return
	}
	defer s.hub.release(uid)
	ch := s.hub.add(id)
	if ch == nil {
		w.WriteHeader(503)
		return
	}
	defer s.hub.remove(id, ch)
	ctx := r.Context()
	version := raceID(r.Header.Get("Last-Event-ID"))
	if version == 0 {
		version = raceID(r.URL.Query().Get("v"))
	}
	matches := func() bool {
		var now int64
		err := s.DB.QueryRow(ctx, `SELECT revision FROM race_tracks t JOIN races r ON r.id=t.race_id WHERE t.id=$1 AND r.board`, id).Scan(&now)
		return err == nil && now == version
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "private, no-store, no-transform")
	w.Header().Set("X-Accel-Buffering", "no")
	c := http.NewResponseController(w)
	write := func(b []byte) bool {
		c.SetWriteDeadline(time.Now().Add(8 * time.Second))
		defer c.SetWriteDeadline(time.Time{})
		_, err := w.Write(b)
		return err == nil && c.Flush() == nil
	}
	reset := []byte("event:reset\ndata:1\n\n")
	if !matches() {
		write(reset)
		return
	}
	if !write([]byte("retry:3000\n\n")) {
		return
	}
	ticker := time.NewTicker(25 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case event, ok := <-ch:
			if !ok {
				return
			}
			if event.version > 0 && event.version <= version {
				continue
			}
			if event.version != version+1 {
				write(reset)
				return
			}
			if !write(event.data) {
				return
			}
			version = event.version
		case <-ticker.C:
			u, err := s.User(r)
			if err != nil {
				return
			}
			if !u.Can("race.board") || !matches() {
				write(reset)
				return
			}
			if !write([]byte(":\n\n")) {
				return
			}
		}
	}
}
