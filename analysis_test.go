package main

import "testing"

func TestRetakes(t *testing.T) {
	a := Asset{Cues: []Cue{{Text: "One two three."}, {Text: "other words"}, {Text: "One  TWO three!"}, {Text: "other words"}}}
	got := retakes(a)
	if len(got) != 1 || len(got[0].Indexes) != 2 || got[0].Indexes[1] != 2 {
		t.Fatal(got)
	}
}
