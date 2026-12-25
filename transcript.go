package main

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type Cue struct {
	In, Out    int
	Text       string
	Highlight  bool
	Constraint string `json:",omitempty"`
}

var stampRE = regexp.MustCompile(`^(?:([0-9]{2}):)?([0-5][0-9]):([0-5][0-9])[.,]([0-9]{3})$`)

func stamp(s string) int {
	m := stampRE.FindStringSubmatch(s)
	check(m != nil, "expected [HH:]MM:SS.mmm")
	n := func(i int) int { v, _ := strconv.Atoi(m[i]); return v }
	return ((n(1)*3600+n(2)*60+n(3))*1000 + n(4) + 20) / 40
}

func subtitles(raw string) []Cue {
	s := strings.TrimSpace(strings.TrimPrefix(strings.ReplaceAll(raw, "\r\n", "\n"), "\ufeff"))
	var cues []Cue
	for _, block := range regexp.MustCompile(`\n[ \t]*\n+`).Split(s, -1) {
		lines := strings.Split(block, "\n")
		if strings.HasPrefix(lines[0], "WEBVTT") || strings.HasPrefix(lines[0], "NOTE") {
			continue
		}
		if !strings.Contains(lines[0], "-->") {
			lines = lines[1:]
		}
		check(len(lines) >= 2, "expected subtitle timing and text")
		times := strings.Fields(lines[0])
		check(len(times) >= 3 && times[1] == "-->", "invalid subtitle timing")
		cues = append(cues, Cue{In: stamp(times[0]), Out: stamp(times[2]), Text: strings.Join(lines[1:], " ")})
	}
	check(len(cues) > 0, "empty transcript")
	return cues
}

func (p *Project) transcript(c Command) {
	i := c.Clip.Asset
	check(i >= 0 && i < len(p.Assets), "choose a source")
	a := &p.Assets[i]
	switch c.Op {
	case "transcript":
		a.Cues = c.Cues
		if c.Subtitles != "" {
			a.Cues = subtitles(c.Subtitles)
		}
	case "select", "splitcue":
		check(c.Index >= 0 && c.Index < len(a.Cues), "select a cue")
		q := a.Cues[c.Index]
		t := p.track(c.Track)
		if c.Op == "select" {
			rippleInsert(t, Clip{Asset: i, Start: c.At, In: q.In, Frames: q.Out - q.In, Gain: 1})
			return
		}
		for k, v := range t.Clips {
			if v.Asset == i && q.In > v.In && q.In < v.In+v.Frames && v.Start == c.At {
				p.edit(Command{Op: "split", Track: t.ID, Index: k, At: q.In - v.In})
				return
			}
		}
		panic("cue start must be inside the specified clip")
	}
}

// Map source intervals to their visible timeline intersections without mutating the master.
func (p Project) captions() []Cue {
	var out []Cue
	for _, t := range p.Tracks {
		if t.Mute {
			continue
		}
		for _, c := range t.Clips {
			for _, q := range p.Assets[c.Asset].Cues {
				if q.In >= c.In+c.Frames {
					break
				}
				if q.Out <= c.In {
					continue
				}
				q.In = c.Start + max(q.In-c.In, 0)
				q.Out = c.Start + min(q.Out-c.In, c.Frames)
				out = append(out, q)
				check(len(out) <= 10000, "too many caption intersections")
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].In < out[j].In })
	return out
}
func subtitleFile(cues []Cue, vtt bool) []byte {
	var b strings.Builder
	sep := ","
	if vtt {
		b.WriteString("WEBVTT\n\n")
		sep = "."
	}
	timecode := func(frame int) string {
		return fmt.Sprintf("%02d:%02d:%02d%s%03d", frame/90000, frame/1500%60, frame/25%60, sep, frame%25*40)
	}
	for i, c := range cues {
		fmt.Fprintf(&b, "%d\n%s --> %s\n%s\n\n", i+1, timecode(c.In), timecode(c.Out), c.Text)
	}
	return []byte(b.String())
}
