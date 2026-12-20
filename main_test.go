package main

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestLocalOnly(t *testing.T) {
	for _, v := range []struct {
		host, origin string
		code         int
	}{
		{"evil", "http://evil", 403}, {"127.0.0.1:42", "https://evil", 403}, {"127.0.0.1:42", "", 403}, {"127.0.0.1:42", "http://127.0.0.1:42", 400},
	} {
		r := httptest.NewRequest("POST", "http://"+v.host+"/command", nil)
		r.Header.Set("Origin", v.origin)
		r.Header.Set("X-RayCut", "1")
		w := httptest.NewRecorder()
		handler("127.0.0.1:42")(w, r)
		if w.Code != v.code {
			t.Fatal(w.Code)
		}
	}
}
func TestScopeAndHistory(t *testing.T) {
	cwd, _ := os.Getwd()
	defer os.Chdir(cwd)
	root = t.TempDir()
	must(os.Chdir(root))
	call := func(s string, c Command) Result { return action(s, "", c, "", nil).(Result) }
	init := Command{Op: "init"}
	before := call("film", init)
	if before.Error != "" {
		t.Fatal(before.Error)
	}
	for _, s := range []string{"../escape", "a/b", "..", "."} {
		if call(s, init).Error == "" {
			t.Fatal(s)
		}
	}
	must(os.Symlink("film", "alias"))
	if call("alias", Command{Op: "inspect"}).Error == "" {
		t.Fatal("followed symlink")
	}
	rename := Command{Op: "rename", Name: "Summer", Revision: before.Revision}
	after := call("film", rename)
	if after.Error != "" || after.Project.Name != "Summer" {
		t.Fatal(after)
	}
	if call("film", rename).Error == "" {
		t.Fatal("accepted stale edit")
	}
	if call("film", Command{Op: "undo"}).Revision != before.Revision {
		t.Fatal("undo")
	}
	if call("film", rename).Revision != after.Revision {
		t.Fatal("nondeterministic")
	}
	must(os.Symlink("project.json", filepath.Join("film", "trap.mp4")))
	if action("film", "", Command{Op: "import"}, "trap.mp4", nil).(Result).Error == "" {
		t.Fatal("followed media link")
	}
	if action("film", "", Command{Op: "import"}, "../trap.mp4", nil).(Result).Error == "" {
		t.Fatal("escaped project")
	}
}
func TestTimeline(t *testing.T) {
	p := newProject("t")
	p.Assets = []Asset{{Name: "a.mp4", File: hash(nil) + ".mp4", Kind: "video", Frames: 100, Audio: true}, {Name: "m.wav", File: hash(nil) + ".wav", Kind: "audio", Frames: 200, Audio: true}}
	p.edit(Command{Op: "insert", Track: "v1", Clip: Clip{Asset: 0, Frames: 50, Gain: 1}})
	p.edit(Command{Op: "split", Track: "v1", At: 20})
	p.edit(Command{Op: "move", Track: "Video", Index: 1, To: 0}) // version 1 reorder closes gaps
	p.edit(Command{Op: "audio", Track: "Video", Clip: Clip{Gain: .5, Fade: 3}})
	p.edit(Command{Op: "remove", Track: "Video", Index: 1})
	v := p.Tracks[0].Clips
	if len(v) != 1 || v[0].Frames != 30 || v[0].In != 20 || v[0].Gain != .5 || v[0].Fade != 3 || v[0].Start != 0 {
		t.Fatal(v)
	}
	p.validate()
	// ripple insert in the middle of a clip lands after it and pushes the next clip
	p.edit(Command{Op: "insert", Track: "v1", Clip: Clip{Asset: 0, Frames: 10, Start: 60, Gain: 1}})
	p.edit(Command{Op: "insert", Track: "v1", Clip: Clip{Asset: 0, Frames: 20, Start: 10, Gain: 1}})
	v = p.Tracks[0].Clips
	if v[1].Start != 30 || v[2].Start != 60 {
		t.Fatal(v)
	}
	// place onto another track; overlap and wrong kind are refused
	p.edit(Command{Op: "addtrack", Kind: "video"})
	if p.Tracks[1].ID != "v2" || p.Tracks[2].ID != "a1" {
		t.Fatal(p.Tracks)
	}
	p.edit(Command{Op: "place", Track: "v1", Index: 1, Dest: "v2", Clip: Clip{Start: 5}})
	if len(p.Tracks[0].Clips) != 2 || p.Tracks[1].Clips[0].Start != 5 {
		t.Fatal(p.Tracks)
	}
	refused := func(c Command) {
		t.Helper()
		q := p
		q.Tracks = append([]Track{}, p.Tracks...)
		for i := range q.Tracks {
			q.Tracks[i].Clips = append([]Clip{}, p.Tracks[i].Clips...)
		}
		defer func() {
			if recover() == nil {
				t.Fatal("accepted", c)
			}
		}()
		q.edit(c)
	}
	refused(Command{Op: "place", Track: "v1", Index: 0, Clip: Clip{Start: 55}})
	refused(Command{Op: "removetrack", Track: "v2"})
	p.edit(Command{Op: "insert", Track: "a1", Clip: Clip{Asset: 1, Frames: 100, Start: 0, Gain: .3}})
	refused(Command{Op: "place", Track: "a1", Index: 0, Dest: "v2", Clip: Clip{Start: 300}})
	p.edit(Command{Op: "order", Track: "a1", To: 0})
	p.edit(Command{Op: "trackset", Track: "a1", Mute: true, Name: "Score"})
	if p.Tracks[0].ID != "a1" || !p.Tracks[0].Mute || p.Tracks[0].Name != "Score" {
		t.Fatal(p.Tracks)
	}
	p.validate()
	if p.Length() != 100 {
		t.Fatal(p.Length())
	}
}
func TestVersion1(t *testing.T) {
	b := []byte(`{"Name":"Old","Version":1,"Aspect":"16:9","Assets":[{"Name":"a.mp4","File":"` + hash(nil) + `.mp4","Kind":"video","Frames":50,"Audio":true}],"Video":[{"Asset":0,"In":0,"Frames":20,"Start":0,"Fade":0,"Gain":1},{"Asset":0,"In":10,"Frames":30,"Start":0,"Fade":0,"Gain":1}],"Music":[],"Titles":[],"Parent":""}`)
	p, v1 := decodeProject(b)
	p.validate()
	if !v1 || len(p.Tracks) != 2 || p.Tracks[0].Clips[1].Start != 20 || p.Length() != 50 {
		t.Fatal(p)
	}
}
func TestUndoRedo(t *testing.T) {
	cwd, _ := os.Getwd()
	defer os.Chdir(cwd)
	root = t.TempDir()
	must(os.Chdir(root))
	call := func(c Command) Result { return action("film", "", c, "", nil).(Result) }
	a := call(Command{Op: "init"})
	b := call(Command{Op: "addtrack", Kind: "video"})
	c := call(Command{Op: "rename", Name: "Two"})
	if call(Command{Op: "undo"}).Revision != b.Revision || call(Command{Op: "undo"}).Revision != a.Revision {
		t.Fatal("undo")
	}
	r := call(Command{Op: "redo"})
	if r.Revision != b.Revision || !r.Redo || call(Command{Op: "redo"}).Revision != c.Revision {
		t.Fatal("redo", r.Error)
	}
	call(Command{Op: "undo"})
	call(Command{Op: "rename", Name: "Other"})
	if call(Command{Op: "redo"}).Error == "" {
		t.Fatal("redo after a new edit")
	}
	// a separate revision never changes the main cut
	rv := action("film", "", Command{Op: "revise", Name: "agent try"}, "", nil).(Result)
	if rv.Error != "" {
		t.Fatal(rv.Error)
	}
	ed := action("film", "agent try", Command{Op: "rename", Name: "Agent"}, "", nil).(Result)
	main := call(Command{Op: "inspect"})
	if ed.Error != "" || main.Project.Name != "Other" || ed.Project.Name != "Agent" {
		t.Fatal(ed.Error, main.Project.Name)
	}
}
