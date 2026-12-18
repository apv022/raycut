package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"syscall"
)

type Asset struct {
	Name, File, Kind string
	Frames           int
	Audio            bool
}
type Clip struct {
	Asset, In, Frames, Start, Fade int
	Gain                           float64
}
type Pose struct{ X, Y, Scale, Opacity float64 }
type Title struct {
	Text          string
	Start, Frames int
	From, To      Pose
	Ease          string
}
type Project struct {
	Name         string
	Version      int
	Aspect       string
	Assets       []Asset
	Video, Music []Clip
	Titles       []Title
	Parent       string
}
type Command struct {
	Name, Op, Track, Aspect, Revision string
	Index, To, At                     int
	Clip                              Clip
	Title                             Title
}
type Result struct {
	Project  Project
	Revision string
	Output   string
	Error    string
}

var mutex sync.Mutex
var hashRE = regexp.MustCompile("^[a-f0-9]{64}$")
var mediaRE = regexp.MustCompile(`^[a-f0-9]{64}\.(mp4|mov|png|jpg|jpeg|wav|mp3|m4a|webm)$`)

func check(ok bool, msg string) {
	if !ok {
		panic(msg)
	}
}
func must(e error) {
	if e != nil {
		panic(e)
	}
}
func decode(b []byte, x any) {
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	must(d.Decode(x))
	check(d.Decode(new(any)) == io.EOF, "expected one JSON object")
}
func encode(x any) []byte  { b, e := json.MarshalIndent(x, "", "  "); must(e); return append(b, '\n') }
func hash(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
func regular(name string) {
	s, e := os.Lstat(name)
	must(e)
	check(s.Mode().IsRegular(), "expected regular file: "+name)
}
func read(name string) []byte {
	regular(name)
	f, e := os.Open(name)
	must(e)
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, 2<<20))
	must(e)
	return b
}
func save(name string, b []byte) {
	f, e := os.CreateTemp("scratch", ".edit")
	must(e)
	defer os.Remove(f.Name())
	_, e = f.Write(b)
	must(e)
	must(f.Sync())
	must(f.Close())
	must(os.Rename(f.Name(), name))
}
func (p Project) validate() {
	check(len(strings.TrimSpace(p.Name)) > 0 && len(p.Name) <= 100, "name required, max 100 bytes")
	check(p.Version == 1 && (p.Aspect == "16:9" || p.Aspect == "9:16"), "need version 1 and aspect 16:9 or 9:16")
	check(p.Parent == "" || hashRE.MatchString(p.Parent), "bad history ID")
	check(len(p.Assets) <= 128 && len(p.Video)+len(p.Music) <= 64 && len(p.Titles) <= 16, "limit 128 assets, 64 clips, 16 titles")
	for _, a := range p.Assets {
		check(a.Kind == "audio" || a.Kind == "video" || a.Kind == "photo", "unknown asset kind")
		check(mediaRE.MatchString(a.File) && a.Frames > 0 && a.Frames <= 2160000 && len(a.Name) <= 255, "invalid asset or over 24h")
		regular("media/" + a.File)
	}
	total := 0
	for i, track := range [][]Clip{p.Video, p.Music} {
		for _, c := range track {
			check(c.Asset >= 0 && c.Asset < len(p.Assets), "unknown asset index")
			a := p.Assets[c.Asset]
			check((i == 0 && a.Kind != "audio" && c.Start == 0) || (i == 1 && a.Audio), "choose a visual for Video or sound for Music")
			check(c.In >= 0 && c.Frames > 0 && c.Frames <= a.Frames && c.In <= a.Frames-c.Frames && c.Start >= 0 && c.Start < 90000, "trim outside source or invalid start (frames)")
			check(c.Gain >= 0 && c.Gain <= 3 && c.Fade >= 0 && c.Fade <= c.Frames/2, "gain 0–3, fade at most half a clip")
			if i == 0 {
				total += c.Frames
			}
		}
	}
	check(total <= 90000, "maximum duration one hour")
	for _, t := range p.Titles {
		check(strings.TrimSpace(t.Text) != "" && len(t.Text) <= 180 && !strings.ContainsAny(t.Text, "\x00\r\n") && t.Start >= 0 && t.Start < 90000 && t.Frames > 0 && t.Frames <= 90000 && (t.Ease == "smooth" || t.Ease == "linear"), "use one short line, positive duration and smooth or linear easing")
		for _, v := range []Pose{t.From, t.To} {
			check(v.X >= 0 && v.X <= 1 && v.Y >= 0 && v.Y <= 1 && v.Scale >= 0.25 && v.Scale <= 3 && v.Opacity >= 0 && v.Opacity <= 1, "position/opacity 0–1, scale 0.25–3")
		}
	}
}
func ingest(name string, r io.Reader) Asset {
	check(filepath.Base(name) == name, "use a filename inside the project")
	ext := strings.ToLower(filepath.Ext(name))
	check(mediaRE.MatchString(hash(nil)+ext), "choose MP4, MOV, WebM, PNG, JPG, WAV, MP3 or M4A")
	if r == nil {
		regular(name)
		s, e := os.Open(name)
		must(e)
		defer s.Close()
		r = s
	}
	f, e := os.CreateTemp("scratch", ".incoming")
	must(e)
	defer os.Remove(f.Name())
	defer f.Close()
	h := sha256.New()
	n, e := io.Copy(io.MultiWriter(f, h), io.LimitReader(r, 1<<30+1))
	must(e)
	check(n > 0 && n <= 1<<30, "empty or over 1 GiB")
	dest := "media/" + fmt.Sprintf("%x%s", h.Sum(nil), ext)
	a := probe(f.Name(), ext)
	a.File = filepath.Base(dest)
	a.Name = name
	if e = os.Link(f.Name(), dest); os.IsExist(e) {
		regular(dest)
		verify(dest)
	} else {
		must(e)
	}
	return a
}
func verify(file string) {
	f, e := os.Open(file)
	must(e)
	defer f.Close()
	h := sha256.New()
	_, e = io.Copy(h, f)
	must(e)
	check(fmt.Sprintf("%x", h.Sum(nil)) == filepath.Base(file)[:64], "source changed: "+file)
}
func (p *Project) edit(c Command) {
	i := c.Index
	if c.Op == "aspect" {
		p.Aspect = c.Aspect
		return
	}
	if c.Op == "title" {
		p.Titles = append(p.Titles, c.Title)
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
			panic("use motion or remove")
		}
		return
	}
	track := &p.Video
	if c.Track == "Music" {
		track = &p.Music
	} else {
		check(c.Track == "Video", "track must be Video, Music or Titles")
	}
	s := *track
	check(i >= 0 && (i < len(s) || i == len(s) && c.Op == "insert"), "index outside track")
	switch c.Op {
	case "insert":
		s = slices.Insert(s, i, c.Clip)
	case "remove":
		s = slices.Delete(s, i, i+1)
	case "trim":
		s[i].In = c.Clip.In
		s[i].Frames = c.Clip.Frames
	case "audio":
		s[i].Gain = c.Clip.Gain
		s[i].Fade = c.Clip.Fade
		s[i].Start = c.Clip.Start
	case "set":
		s[i] = c.Clip
	case "move":
		check(c.To >= 0 && c.To < len(s), "invalid destination")
		v := s[i]
		s = slices.Insert(slices.Delete(s, i, i+1), c.To, v)
	case "split":
		v := s[i]
		check(c.At > 0 && c.At < v.Frames, "split inside clip, in frames")
		v.In += c.At
		v.Frames -= c.At
		if c.Track == "Music" {
			v.Start += c.At
		}
		s[i].Frames = c.At
		s = slices.Insert(s, i+1, v)
	default:
		panic("unknown command")
	}
	*track = s
}

// run serializes CLI and browser edits across processes using the project directory lock.
func run(c Command, name string, r io.Reader) (res Result) {
	defer func() {
		if v := recover(); v != nil {
			res = Result{Error: fmt.Sprint(v)}
		}
	}()

	d, e := os.Open(".")
	must(e)
	defer d.Close()
	must(syscall.Flock(int(d.Fd()), syscall.LOCK_EX))
	const doc = "project.json"
	p := Project{Name: c.Name, Version: 1, Aspect: "16:9", Assets: []Asset{}, Video: []Clip{}, Music: []Clip{}, Titles: []Title{}}
	if c.Op == "init" {
		_, e = os.Lstat(doc)
		check(os.IsNotExist(e), "project already exists")
		save(doc, encode(p))
	} else {
		decode(read(doc), &p)
		p.validate()
		old := encode(p)
		id := hash(old)
		check(c.Revision == "" || c.Revision == id, "project changed, reload before editing")
		switch c.Op {
		case "inspect":
		case "export", "preview":
			res.Output = render(p, id, c.Op)
		case "undo":
			check(p.Parent != "", "no earlier edit")
			b := read("scratch/" + p.Parent + ".json")
			check(hash(b) == p.Parent, "history damaged")
			p = Project{}
			decode(b, &p)
			p.validate()
			save(doc, b)
		default:
			if c.Op == "rename" {
				p.Name = c.Name
			} else if c.Op == "import" {
				p.Assets = append(p.Assets, ingest(name, r))
			} else {
				p.edit(c)
			}
			p.Parent = id
			p.validate()
			history := "scratch/" + id + ".json"
			if _, e = os.Lstat(history); os.IsNotExist(e) {
				save(history, old)
			} else {
				check(bytes.Equal(read(history), old), "snapshot collision")
			}
			save(doc, encode(p))
		}
	}
	res.Project = p
	res.Revision = hash(encode(p))
	return
}
