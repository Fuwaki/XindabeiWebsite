package race

import (
	"net/http"
	"time"

	"smartcar/internal/web"
)

// Read-only JSON views for the scene frontend. Every handler reuses the same
// permission wrapper and queries as its HTML twin, and each DTO lists the
// fields explicitly so a struct field can never leak by accident.

type apiTrack struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Unit  string `json:"unit"`
	Asc   bool   `json:"asc"`
	Count int    `json:"count"`
}

type apiRace struct {
	ID           int64      `json:"id"`
	Title        string     `json:"title"`
	Details      string     `json:"details"`
	Start        time.Time  `json:"start"`
	End          time.Time  `json:"end"`
	Min          int        `json:"min"`
	Max          int        `json:"max"`
	Fields       []string   `json:"fields"`
	Board        bool       `json:"board"`
	Xinda        bool       `json:"xinda"`
	Pending      bool       `json:"pending"`
	SelfSubmit   bool       `json:"selfSubmit"`
	PublicVideos bool       `json:"publicVideos"`
	SubmitStart  time.Time  `json:"submitStart"`
	SubmitEnd    time.Time  `json:"submitEnd"`
	SubmitLimit  int        `json:"submitLimit"`
	Open         bool       `json:"open"`
	Status       string     `json:"status"`
	Tracks       []apiTrack `json:"tracks"`
}

type apiNotice struct {
	ID      int64     `json:"id"`
	Title   string    `json:"title"`
	Created time.Time `json:"created"`
}

type apiMine struct {
	TrackID    int64  `json:"trackId"`
	Title      string `json:"title"`
	Track      string `json:"track"`
	Team       string `json:"team"`
	Captain    bool   `json:"captain"`
	Board      bool   `json:"board"`
	SelfSubmit bool   `json:"selfSubmit"`
}

type apiRaces struct {
	Notices      []apiNotice `json:"notices"`
	Mine         []apiMine   `json:"mine"`
	Races        []apiRace   `json:"races"`
	Prev         int         `json:"prev"`
	Next         int         `json:"next"`
	ForumEnabled bool        `json:"forumEnabled"`
}

type apiRow struct {
	ID      int64   `json:"id"`
	Rank    int     `json:"rank"`
	Team    string  `json:"team"`
	Members string  `json:"members"`
	Score   string  `json:"score"`
	Value   float64 `json:"value"`
	Video   string  `json:"video"`
}

type apiBoard struct {
	Race    apiRace  `json:"race"`
	Track   apiTrack `json:"track"`
	Version int64    `json:"version"`
	Rows    []apiRow `json:"rows"`
}

type apiBoardLink struct {
	ID     int64  `json:"id"`
	Race   string `json:"race"`
	Track  string `json:"track"`
	Unit   string `json:"unit"`
	Asc    bool   `json:"asc"`
	Teams  int    `json:"teams"`
	Scored int    `json:"scored"`
}

type apiBoards struct {
	List []apiBoardLink `json:"list"`
	Prev int            `json:"prev"`
	Next int            `json:"next"`
}

// cst keeps every timestamp in the same Beijing offset the templates render.
func cst(t time.Time) time.Time { return t.In(web.China) }

func apiTrackOf(t raceTrack) apiTrack {
	return apiTrack{ID: t.ID, Name: t.Name, Unit: t.Unit, Asc: t.Asc, Count: t.Count}
}

func apiRaceOf(e race) apiRace {
	d := apiRace{
		ID: e.ID, Title: e.Title, Details: e.Details,
		Start: cst(e.Start), End: cst(e.End),
		Min: e.Min, Max: e.Max, Fields: e.Fields,
		Board: e.Board, Xinda: e.Xinda, Pending: e.Pending,
		SelfSubmit: e.SelfSubmit, PublicVideos: e.PublicVideos,
		SubmitStart: cst(e.SubmitStart), SubmitEnd: cst(e.SubmitEnd),
		SubmitLimit: e.SubmitLimit,
		Open:        e.Open(), Status: e.Status(),
		Tracks: make([]apiTrack, 0, len(e.Tracks)),
	}
	for _, t := range e.Tracks {
		d.Tracks = append(d.Tracks, apiTrackOf(t))
	}
	return d
}

func (s *raceApp) apiRaces(w http.ResponseWriter, r *http.Request) {
	d, err := s.raceListData(r.Context(), web.Current(r), pageParam(r))
	if err != nil {
		raceError(w, r, err)
		return
	}
	out := apiRaces{Prev: d.Prev, Next: d.Next, ForumEnabled: s.ForumEnabled, Races: make([]apiRace, 0, len(d.Races))}
	for _, e := range d.Races {
		out.Races = append(out.Races, apiRaceOf(*e))
	}
	for _, n := range d.Notices {
		out.Notices = append(out.Notices, apiNotice{ID: n.ID, Title: n.Title, Created: cst(n.Created)})
	}
	for _, m := range d.Mine {
		out.Mine = append(out.Mine, apiMine{TrackID: m.TrackID, Title: m.Title, Track: m.Track, Team: m.Team, Captain: m.Captain, Board: m.Board, SelfSubmit: m.SelfSubmit})
	}
	s.API(w, r, 200, out)
}

func (s *raceApp) apiBoards(w http.ResponseWriter, r *http.Request) {
	list, prev, next, err := s.boardLinks(r.Context(), pageParam(r))
	if err != nil {
		raceError(w, r, err)
		return
	}
	out := apiBoards{Prev: prev, Next: next, List: make([]apiBoardLink, 0, len(list))}
	for _, b := range list {
		out.List = append(out.List, apiBoardLink{ID: b.ID, Race: b.Race, Track: b.Track, Unit: b.Unit, Asc: b.Asc, Teams: b.Teams, Scored: b.Scored})
	}
	s.API(w, r, 200, out)
}

func (s *raceApp) apiBoard(w http.ResponseWriter, r *http.Request) {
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
	list, err := s.boardRows(ctx, t)
	if err != nil {
		raceError(w, r, err)
		return
	}
	out := apiBoard{Race: apiRaceOf(e), Track: apiTrackOf(t), Version: t.Version, Rows: make([]apiRow, 0, len(list))}
	for _, row := range list {
		out.Rows = append(out.Rows, apiRow{ID: row.ID, Rank: row.Rank, Team: row.Team, Members: row.Members, Score: row.Score, Value: row.Value, Video: row.Video})
	}
	s.API(w, r, 200, out)
}
