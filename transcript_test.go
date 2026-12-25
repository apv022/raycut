package main

import (
	"strings"
	"testing"
)

func TestCueProjection(t *testing.T) {
	p := newProject("Test")
	p.Assets = []Asset{{File: strings.Repeat("a", 64) + ".mp4", Kind: "video", Frames: 100}}
	p.edit(Command{Op: "transcript", Subtitles: "WEBVTT\r\n\r\n00:00.000 --> 00:01.000\r\nOne\r\n\r\n00:01.000 --> 00:03.000\r\nTwo"})
	p.edit(Command{Op: "insert", Track: "v1", Clip: Clip{In: 20, Frames: 20}})
	p.edit(Command{Op: "splitcue", Index: 1, Track: "v1"})
	p.edit(Command{Op: "select", Index: 0, Track: "v1", At: 20})
	p.validate()
	q := p.captions()
	if len(q) != 3 || q[0].Out != 5 || q[1].In != 5 || q[2].Out != 45 {
		t.Fatal(q)
	}
	for _, v := range []bool{true, false} {
		if subtitles(string(subtitleFile(q, v)))[1] != q[1] {
			t.Fatal("timing changed")
		}
	}
}
