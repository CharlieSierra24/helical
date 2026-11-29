package main

import "testing"

func TestNameMatches(t *testing.T) {
	for _, c := range []struct {
		name, f string
		want    bool
	}{
		{"Holiday.MP3", "holi", true},
		{"Holiday.MP3", "*.mp3", true},
		{"Holiday.mp3.bak", "*.mp3", false}, // a pattern is for the whole name
		{"IMG_2024.jpg", "img_20??.jpg", true},
		{"IMG_2024.jpg", "img_20?.jpg", false},
		{"report-a.txt", "report-[a-c].txt", true},
		{"report-d.txt", "report-[a-c].txt", false},
		{"report-d.txt", "report-[!a-c].txt", true},
		{"a.png", "*.jpg;*.png", true},
		{"a.gif", "*.jpg; *.png", false},
		{"notes", "", true},
		{"notes", " ; ", true},
		{"a[b", "a[b", true}, // not a valid pattern: plain text
		{"readme", "read*", true},
		{"my readme", "read*", false},
		{"my readme", "*read*", true},
	} {
		if got := nameMatches(c.name, c.f); got != c.want {
			t.Errorf("nameMatches(%q,%q)=%v want %v", c.name, c.f, got, c.want)
		}
	}
}
