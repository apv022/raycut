package main

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// Project format.
//
// Version 2 (written by this build) keeps every lane in Tracks. The first track is drawn on
// top: its video covers the tracks below it. Every clip has an absolute Start in frames at
// 25 fps, clips on one track never overlap, and the audio of every unmuted clip is mixed.
//
// Version 1 (earlier builds) had one sequential Video list and one Music list. It still
// opens: decodeProject converts it in memory, and the file is written as version 2 only
// when an edit is saved. The first such save keeps the original bytes in scratch/.
type Asset struct {
	Source           *Source `json:",omitempty"`
	Cues             []Cue   `json:",omitempty"`
	Name, File, Kind string
	Frames           int
	Audio            bool
}
type Clip struct {
	Transform                      *Transform `json:",omitempty"`
	Asset, In, Frames, Start, Fade int
	Gain                           float64
}
type Track struct {
	ID, Name, Kind string
	Mute           bool
	Clips          []Clip
}
type Pose struct{ X, Y, Scale, Opacity float64 }
type Title struct {
	Text          string
	Start, Frames int
	From, To      Pose
	Ease          string
}
type Project struct {
	Brief    *Brief    `json:",omitempty"`
	Variants []Variant `json:",omitempty"`
	Proposal *Proposal `json:",omitempty"`
	Name     string
	Version  int
	Aspect   string
	Assets   []Asset
	Tracks   []Track `json:",omitempty"`
	Video    []Clip  `json:",omitempty"`
	Music    []Clip  `json:",omitempty"`
	Titles   []Title
	Parent   string
}

const fps = 25
const maxFrames = 90000 // one hour

var trackID = regexp.MustCompile(`^[va][1-9][0-9]{0,2}$`)

func newProject(name string) Project {
	return Project{Name: name, Version: 2, Aspect: "16:9", Assets: []Asset{}, Titles: []Title{}, Tracks: []Track{
		{ID: "v1", Name: "Video 1", Kind: "video", Clips: []Clip{}},
		{ID: "a1", Name: "Audio 1", Kind: "audio", Clips: []Clip{}},
	}}
}

// decodeProject reads either version and returns a version 2 project. v1 reports whether
// the bytes were version 1.
func decodeProject(b []byte) (p Project, v1 bool) {
	decode(b, &p)
	switch p.Version {
	case 1:
		check(p.Tracks == nil, "version 1 projects have no Tracks")
		v := Track{ID: "v1", Name: "Video 1", Kind: "video", Clips: []Clip{}}
		at := 0
		for _, c := range p.Video {
			check(c.Start == 0, "version 1 video clips have no Start")
			c.Start = at
			at += c.Frames
			v.Clips = append(v.Clips, c)
		}
		a := Track{ID: "a1", Name: "Music", Kind: "audio", Clips: append([]Clip{}, p.Music...)}
		sort.SliceStable(a.Clips, func(i, j int) bool { return a.Clips[i].Start < a.Clips[j].Start })
		p.Tracks = []Track{v, a}
		p.Video, p.Music = nil, nil
		p.Version = 2
		v1 = true
	case 2:
		check(p.Video == nil && p.Music == nil, "version 2 keeps clips in Tracks")
	default:
		panic("unsupported project version " + fmt.Sprint(p.Version))
	}
	if p.Assets == nil {
		p.Assets = []Asset{}
	}
	if p.Titles == nil {
		p.Titles = []Title{}
	}
	for i := range p.Tracks {
		if p.Tracks[i].Clips == nil {
			p.Tracks[i].Clips = []Clip{}
		}
	}
	return
}

func end(c Clip) int { return c.Start + c.Frames }

// Length is the frame after the last clip or title.
func (p Project) Length() int {
	n := 0
	for _, t := range p.Tracks {
		for _, c := range t.Clips {
			n = max(n, end(c))
		}
	}
	for _, t := range p.Titles {
		n = max(n, t.Start+t.Frames)
	}
	return n
}

func (p Project) validate() {
	p.review()
	check(len(strings.TrimSpace(p.Name)) > 0 && len(p.Name) <= 100, "name required, max 100 bytes")
	check(p.Version == 2 && (p.Aspect == "16:9" || p.Aspect == "9:16"), "need version 2 and aspect 16:9 or 9:16")
	check(p.Parent == "" || hashRE.MatchString(p.Parent), "bad history ID")
	clips := 0
	for _, t := range p.Tracks {
		clips += len(t.Clips)
	}
	check(len(p.Assets) <= 256 && len(p.Tracks) <= 16 && clips <= 256 && len(p.Titles) <= 32, "limit 256 assets, 16 tracks, 256 clips, 32 titles")
	for _, a := range p.Assets {
		last := 0
		for _, q := range a.Cues {
			check(q.In >= last && q.Out > q.In && q.Out <= a.Frames && len(q.Text) <= 500 && strings.TrimSpace(q.Text) != "" && !strings.ContainsAny(q.Text, "\x00\r\n") && !strings.Contains(q.Text, "-->") && len(q.Constraint) <= 500, "invalid or overlapping source cues")
			last = q.Out
		}
		check(a.Kind == "audio" || a.Kind == "video" || a.Kind == "photo", "unknown asset kind")
		check(mediaRE.MatchString(a.File) && a.Frames > 0 && a.Frames <= 2160000 && len(a.Name) <= 255, "invalid asset or over 24h")
	}
	ids := map[string]bool{}
	for _, t := range p.Tracks {
		check(trackID.MatchString(t.ID) && !ids[t.ID], "track IDs are unique, v1… for video and a1… for audio")
		ids[t.ID] = true
		check((t.Kind == "video") == (t.ID[0] == 'v') && (t.Kind == "video" || t.Kind == "audio"), "track kind must be video or audio and match its ID")
		check(strings.TrimSpace(t.Name) != "" && len(t.Name) <= 40 && !strings.ContainsAny(t.Name, "\x00\r\n"), "track name 1–40 bytes on one line")
		for i, c := range t.Clips {
			check(c.Asset >= 0 && c.Asset < len(p.Assets), "unknown asset index")
			a := p.Assets[c.Asset]
			check(t.Kind == "video" && a.Kind != "audio" || t.Kind == "audio" && a.Audio, "put pictures on video tracks and sound on audio tracks")
			if f := c.Transform; f != nil {
				check(t.Kind == "video" && f.X >= 0 && f.X <= 1 && f.Y >= 0 && f.Y <= 1 && f.Light >= -1 && f.Light <= 1 && f.Color >= 0 && f.Color <= 3 && (f.Size == 0 || f.Size >= .05 && f.Size <= 1) && f.Left >= 0 && f.Left <= 1 && f.Top >= 0 && f.Top <= 1, "invalid video transform")
			}
			check(c.Start <= maxFrames && c.In >= 0 && c.Frames > 0 && c.Frames <= a.Frames && c.In <= a.Frames-c.Frames && c.Start >= 0 && end(c) <= maxFrames, "trim outside source or past one hour (frames)")
			check(c.Gain >= 0 && c.Gain <= 3 && c.Fade >= 0 && c.Fade <= c.Frames/2, "gain 0–3, fade at most half a clip")
			check(i == 0 || t.Clips[i-1].Start+t.Clips[i-1].Frames <= c.Start, fmt.Sprintf("clips overlap on %s at %s s", t.Name, sec(c.Start)))
		}
	}
	for _, t := range p.Titles {
		check(strings.TrimSpace(t.Text) != "" && len(t.Text) <= 180 && !strings.ContainsAny(t.Text, "\x00\r\n") && t.Start >= 0 && t.Start <= maxFrames && t.Frames <= maxFrames && t.Frames > 0 && t.Start+t.Frames <= maxFrames && (t.Ease == "smooth" || t.Ease == "linear"), "use one short line, positive duration and smooth or linear easing")
		for _, v := range []Pose{t.From, t.To} {
			check(v.X >= 0 && v.X <= 1 && v.Y >= 0 && v.Y <= 1 && v.Scale >= 0.25 && v.Scale <= 3 && v.Opacity >= 0 && v.Opacity <= 1, "position/opacity 0–1, scale 0.25–3")
		}
	}
}

// missing lists assets whose media file is not a regular file in media/.
func (p Project) missing() []int {
	out := []int{}
	for i, a := range p.Assets {
		s, e := os.Lstat("media/" + a.File)
		if e != nil || !s.Mode().IsRegular() {
			out = append(out, i)
		}
	}
	return out
}

// track finds a track by ID. "Video" and "Music" (the version 1 names) mean the first
// video and the first audio track.
func (p *Project) track(id string) *Track {
	kind := map[string]string{"Video": "video", "Music": "audio", "Audio": "audio"}[id]
	for i := range p.Tracks {
		t := &p.Tracks[i]
		if t.ID == id || kind != "" && t.Kind == kind {
			return t
		}
	}
	if kind != "" {
		panic("no " + kind + " track")
	}
	panic("unknown track " + id + ": use a track ID such as v1 or a1, or Titles")
}

func (p *Project) nextTrack(kind string) Track {
	prefix, name := "v", "Video "
	if kind == "audio" {
		prefix, name = "a", "Audio "
	}
	for n := 1; ; n++ {
		id := fmt.Sprint(prefix, n)
		if !slices.ContainsFunc(p.Tracks, func(t Track) bool { return t.ID == id }) {
			return Track{ID: id, Name: fmt.Sprint(name, n), Kind: kind, Clips: []Clip{}}
		}
	}
}

func sortClips(t *Track) {
	sort.SliceStable(t.Clips, func(i, j int) bool { return t.Clips[i].Start < t.Clips[j].Start })
}

// rippleInsert places c at c.Start. A start inside a clip moves to that clip's end, and
// later clips shift right just enough to make room. It returns the new clip's index.
func rippleInsert(t *Track, c Clip) int {
	for _, o := range t.Clips {
		if o.Start < c.Start && c.Start < end(o) {
			c.Start = end(o)
		}
	}
	push := 0
	for _, o := range t.Clips {
		if o.Start >= c.Start {
			push = max(push, end(c)-o.Start)
			break
		}
	}
	for i := range t.Clips {
		if t.Clips[i].Start >= c.Start {
			t.Clips[i].Start += max(0, push)
		}
	}
	t.Clips = append(t.Clips, c)
	sortClips(t)
	return slices.IndexFunc(t.Clips, func(o Clip) bool { return o == c })
}

func overlapCheck(t *Track, c Clip, skip int) {
	for i, o := range t.Clips {
		if i != skip && o.Start < end(c) && c.Start < end(o) {
			panic(fmt.Sprintf("that spot on %s is taken from %s s to %s s", t.Name, sec(o.Start), sec(end(o))))
		}
	}
}

func (p *Project) edit(c Command) {
	i := c.Index
	switch c.Op {
	case "brief":
		p.Brief = c.Brief
		return
	case "variants":
		p.Variants = c.Variants
		return
	case "source":
		check(c.Index >= 0 && c.Index < len(p.Assets), "unknown asset")
		p.Assets[c.Index].Source = c.Source
		return
	case "transcript", "select", "splitcue":
		p.transcript(c)
		return
	case "aspect":
		p.Aspect = c.Aspect
		return
	case "title":
		p.Titles = append(p.Titles, c.Title)
		return
	case "addtrack":
		check(c.Kind == "video" || c.Kind == "audio", "Kind must be video or audio")
		t := p.nextTrack(c.Kind)
		if strings.TrimSpace(c.Name) != "" {
			t.Name = c.Name
		}
		to := len(p.Tracks)
		if c.Kind == "video" { // new video tracks go above the existing audio tracks
			to = slices.IndexFunc(p.Tracks, func(t Track) bool { return t.Kind == "audio" })
			if to < 0 {
				to = len(p.Tracks)
			}
		}
		p.Tracks = slices.Insert(p.Tracks, to, t)
		return
	}
	if c.Track == "Titles" {
		check(i >= 0 && i < len(p.Titles), "select a title")
		switch c.Op {
		case "motion":
			p.Titles[i] = c.Title
		case "remove":
			p.Titles = slices.Delete(p.Titles, i, i+1)
		default:
			panic("use motion or remove for titles")
		}
		return
	}
	t := p.track(c.Track)
	ti := slices.IndexFunc(p.Tracks, func(o Track) bool { return o.ID == t.ID })
	switch c.Op {
	case "order":
		check(c.To >= 0 && c.To < len(p.Tracks), "invalid track position")
		v := p.Tracks[ti]
		p.Tracks = slices.Insert(slices.Delete(p.Tracks, ti, ti+1), c.To, v)
		return
	case "trackset":
		t.Mute = c.Mute
		if strings.TrimSpace(c.Name) != "" {
			t.Name = c.Name
		}
		return
	case "removetrack":
		check(len(t.Clips) == 0, "move or remove the clips on "+t.Name+" first")
		check(len(p.Tracks) > 1, "keep at least one track")
		p.Tracks = slices.Delete(p.Tracks, ti, ti+1)
		return
	}
	s := t.Clips
	check(i >= 0 && (i < len(s) || i == len(s) && c.Op == "insert"), "index outside track")
	switch c.Op {
	case "insert":
		v := c.Clip
		if v.Start == 0 && i == len(s) && i > 0 && c.Track == "Video" {
			v.Start = end(s[len(s)-1]) // version 1 "append" on the video track
		}
		rippleInsert(t, v)
		return
	case "place":
		v := s[i]
		v.Start = c.Clip.Start
		check(v.Start >= 0, "start before zero")
		dest := t
		if c.Dest != "" {
			dest = p.track(c.Dest)
		}
		if dest == t {
			overlapCheck(t, v, i)
			t.Clips[i] = v
			sortClips(t)
			return
		}
		a := p.Assets[v.Asset]
		check(dest.Kind == "video" && a.Kind != "audio" || dest.Kind == "audio" && a.Audio, "put pictures on video tracks and sound on audio tracks")
		overlapCheck(dest, v, -1)
		t.Clips = slices.Delete(t.Clips, i, i+1)
		dest.Clips = append(dest.Clips, v)
		sortClips(dest)
		return
	case "remove":
		s = slices.Delete(s, i, i+1)
	case "transform":
		s[i].Transform = c.Clip.Transform
	case "trim":
		s[i].In = c.Clip.In
		s[i].Frames = c.Clip.Frames
		overlapCheck(t, s[i], i)
	case "audio":
		s[i].Gain = c.Clip.Gain
		s[i].Fade = c.Clip.Fade
		if t.Kind == "audio" {
			s[i].Start = c.Clip.Start
			overlapCheck(t, s[i], i)
		}
	case "set":
		check(c.Clip.Asset == s[i].Asset, "set keeps the clip's asset")
		s[i] = c.Clip
		overlapCheck(t, s[i], i)
	case "move": // version 1 reorder: swap order and close the gaps from the first clip on
		check(c.To >= 0 && c.To < len(s), "invalid destination")
		first := s[0].Start
		v := s[i]
		s = slices.Insert(slices.Delete(s, i, i+1), c.To, v)
		for j := range s {
			s[j].Start = first
			first = end(s[j])
		}
	case "split":
		v := s[i]
		check(c.At > 0 && c.At < v.Frames, "split inside the clip, in frames from its start")
		v.In += c.At
		v.Frames -= c.At
		v.Start += c.At
		s[i].Frames = c.At
		s[i].Fade = min(s[i].Fade, s[i].Frames/2)
		v.Fade = min(v.Fade, v.Frames/2)
		s = slices.Insert(s, i+1, v)
	default:
		panic("unknown command " + c.Op)
	}
	t.Clips = s
	sortClips(t)
}
