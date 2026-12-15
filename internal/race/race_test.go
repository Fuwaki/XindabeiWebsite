package race

import "testing"

func TestRaceSort(t *testing.T) {
	rows := []raceRow{{ID: 4}, {ID: 3, Score: "10", Value: 10}, {ID: 2, Score: "10", Value: 10}, {ID: 1, Score: "0"}}
	raceSort(rows, false)
	if rows[0].ID != 2 || rows[1].Rank != 1 || rows[2].Rank != 3 || rows[3].Rank != 0 {
		t.Fatal(rows)
	}
	raceSort(rows, true)
	if rows[0].ID != 1 || rows[2].Rank != 2 || rows[3].Rank != 0 {
		t.Fatal(rows)
	}
}
func TestRaceHub(t *testing.T) {
	var h raceHub
	slow := h.add(1)
	other := h.add(2)
	for range 9 {
		h.publish(1, raceEvent{version: 1})
	}
	if h.total != 1 || len(other) > 0 {
		t.Fatal("incorrect backpressure or track isolation")
	}
	h.remove(1, slow)
	h.remove(2, other)
	if len(h.listeners) != 0 || h.total != 0 {
		t.Fatal("leaked listeners")
	}
}
