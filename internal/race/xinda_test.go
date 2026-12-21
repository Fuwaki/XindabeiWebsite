package race

import (
	"net/url"
	"testing"
)

func TestXindaMilliseconds(t *testing.T) {
	for _, tc := range []struct{ group, fields, want string }{
		{"光电组", "raw_seconds=42.005&own_driver=on", "37.005"},
		{"光电组", "raw_seconds=15.123&own_driver=on&parking_fault=on&wrong=on&wrong_crossings=2&missed=on&missed_loops=3", "180.123"},
		{"电磁组", "raw_seconds=30.001&obstacle_removed=on&parking_fault=on", "90.001"},
		{"镜头组", "raw_seconds=28.8&wrong=on&wrong_crossings=2", "88.800"},
		{"镜头组", "raw_seconds=10", "10.000"},
		{"镜头组", "raw_seconds=1&own_driver=on", ""},
		{"光电组", "raw_seconds=2&obstacle_removed=on", ""},
		{"电磁组", "raw_seconds=2&own_driver=on", ""},
		{"电磁组", "raw_seconds=10&score=1", ""},
		{"电磁组", "raw_seconds=22&missed=on&missed_loops=-1", ""},
		{"电磁组", "raw_seconds=22&wrong=on&wrong_crossings=0", ""},
		{"镜头组", "raw_seconds=10&wrong=on", ""},
		{"光电组", "raw_seconds=3&own_driver=on", ""},
		{"光电组", "raw_seconds=0", ""},
		{"光电组", "raw_seconds=2.0001", ""},
		{"光电组", "raw_seconds=9&raw_seconds=1", ""},
		{"光电组", "raw_seconds=999999999.999&parking_fault=on", ""},
		{"光电组", "raw_seconds=10&missed_loops=1", ""},
	} {
		v, err := url.ParseQuery(tc.fields)
		if err != nil {
			t.Fatal(err)
		}
		_, got, err := xindaScore(tc.group, v)
		if got != tc.want || (err == nil) != (tc.want != "") {
			t.Errorf("%s %s: got %s %v", tc.group, tc.fields, got, err)
		}
	}
}
