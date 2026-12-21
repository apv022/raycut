package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

func TestLocalOnly(t *testing.T) {
	for _, v := range []struct {
		host, origin string
		code         int
	}{
		{"127.0.0.1:42", "https://raycut.apps.homelab.sol", 403},
		{"evil", "http://evil", 403}, {"127.0.0.1:42", "https://evil", 403}, {"127.0.0.1:42", "", 403}, {"127.0.0.1:42", "http://127.0.0.1:42", 400},
	} {
		r := httptest.NewRequest("POST", "http://"+v.host+"/command", nil)
		r.Header.Set("Origin", v.origin)
		r.Header.Set("X-RayCut", "1")
		w := httptest.NewRecorder()
		handler(gate{hosts: map[string]bool{"127.0.0.1:42": true}, origins: map[string]bool{"http://127.0.0.1:42": true}})(w, r)
		if w.Code != v.code {
			t.Fatal(w.Code)
		}
	}
}
func TestSolGate(t *testing.T) {
	home := "http://raycut.localhost:7777"
	paired := pairedOrigin("DEVICE", 7777)
	named := checkOrigin("https://raycut.apps.homelab.sol")
	g := gate{sol: true, hosts: map[string]bool{"peer": true, "raycut.localhost:7777": true}, origins: map[string]bool{home: true, paired: true, named: true}, devices: map[string]bool{}}
	req := func(method, host, origin string, sol map[string]string) *http.Request {
		r := httptest.NewRequest(method, "http://x/command", nil)
		r.Host = host
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		r.Header.Set("X-RayCut", "1")
		r.Header.Set("Sec-Fetch-Site", "same-origin")
		for k, v := range sol {
			r.Header.Set(k, v)
		}
		return r
	}
	me := map[string]string{"Sol-Self": "1", "Sol-Person": "P", "Sol-Device": "LAPTOP"}
	for _, c := range []struct {
		r    *http.Request
		want bool
	}{
		{req("POST", "peer", paired, me), true},
		{req("POST", "peer", named, me), true},
		{req("POST", "peer", named, nil), false},
		{req("POST", "peer", "https://raycut.apps.other.sol", me), false},
		{req("POST", "peer", named+".example.com", me), false},
		{req("POST", "raycut.localhost:7777", named, me), false},
		{req("POST", "raycut.apps.homelab.sol", named, me), false},
		{req("POST", "raycut.localhost:7777", home, me), true},
		{req("GET", "peer", "", me), true},
		{req("POST", "peer", paired, nil), false},                                                     // no Sol caller: not through Sol
		{req("POST", "peer", paired, map[string]string{"Sol-Person": "P", "Sol-Device": "D"}), false}, // a contact, not one of mine
		{req("POST", "peer", paired, map[string]string{"Sol-Self": "1", "Sol-Person": "P", "Sol-Device": "D", "Sol-Agent": "A"}), false},
		{req("POST", "peer", "http://evil.localhost:7777", me), false},
		{req("POST", "peer", "", me), false},
		{req("POST", "127.0.0.1:7777", home, me), false},
	} {
		if got := g.check(c.r) == ""; got != c.want {
			t.Fatalf("%s %s %s %v: got %v (%s)", c.r.Method, c.r.Host, c.r.Header.Get("Origin"), c.r.Header, got, g.check(c.r))
		}
	}
	for _, field := range []string{"Origin", "Sec-Fetch-Site", "X-RayCut", "Sol-Person", "Sol-Device", "Sol-Self"} {
		r := req("POST", "peer", named, me)
		r.Header.Del(field)
		if g.check(r) == "" {
			t.Errorf("named POST accepted without %s", field)
		}
	}
	for _, site := range []string{"cross-site", "same-site", "none"} {
		r := req("POST", "peer", named, me)
		r.Header.Set("Sec-Fetch-Site", site)
		if g.check(r) == "" {
			t.Errorf("named POST accepted from %s", site)
		}
	}
	g.devices["LAPTOP"] = true
	if g.check(req("POST", "peer", paired, map[string]string{"Sol-Self": "1", "Sol-Person": "P", "Sol-Device": "TABLET"})) == "" {
		t.Fatal("accepted a device outside the list")
	}
	if g.check(req("POST", "peer", paired, me)) != "" {
		t.Fatal("refused a listed device")
	}
	if !regexp.MustCompile(`^http://raycut\.[0-9a-f]{16}\.paired-app\.localhost:7777$`).MatchString(pairedOrigin("x", 7777)) {
		t.Fatal(pairedOrigin("x", 7777))
	}
}
func TestSolOriginConfig(t *testing.T) {
	for _, v := range []string{"http://raycut.localhost:7777", pairedOrigin("DEVICE", 7777), "https://raycut.apps.lab-0123456789abcdef.sol"} {
		if checkOrigin(v) != v {
			t.Fatal(v)
		}
	}
	const alias = "https://raycut.apps.homelab.sol"
	for _, v := range []string{"https://*.apps.homelab.sol", "https://raycut.apps.*.sol", "https://gitbox.apps.homelab.sol", "https://raycut.apps.-lab.sol", "https://raycut.apps.lab.sub.sol", "https://raycut.apps..sol", "https://raycut.apps.lab-.sol", "http://raycut.apps.homelab.sol", "https://user@raycut.apps.homelab.sol", alias + ":443", alias + "/", alias + "?a", alias + "#fragment", alias + ".evil.example"} {
		t.Run(v, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Errorf("accepted %q", v)
				}
			}()
			checkOrigin(v)
		})
	}
}
func TestScopeAndHistory(t *testing.T) {
	cwd, _ := os.Getwd()
	defer os.Chdir(cwd)
	root = t.TempDir()
	must(os.Chdir(root))
	call := func(s string, c Command) Result {
		if c.Op != "init" {
			s = filepath.Join(root, s)
		}
		return action(s, "", c, "", nil).(Result)
	}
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
	must(os.Symlink(filepath.Join(root, "film"), filepath.Join(root, "alias")))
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
	must(os.Symlink(filepath.Join(root, "film", "project.json"), filepath.Join(root, "film", "trap.mp4")))
	film := filepath.Join(root, "film")
	if action(film, "", Command{Op: "import"}, "trap.mp4", nil).(Result).Error == "" {
		t.Fatal("followed media link")
	}
	if action(film, "", Command{Op: "import"}, "../trap.mp4", nil).(Result).Error == "" {
		t.Fatal("escaped project")
	}
	// a project outside the library is refused to the browser until opened in place
	other := t.TempDir()
	if call(other, Command{Op: "inspect"}).Error == "" {
		t.Fatal("opened a folder outside the library")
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
	film := filepath.Join(root, "film")
	call := func(c Command) Result { return action(film, "", c, "", nil).(Result) }
	a := action("film", "", Command{Op: "init"}, "", nil).(Result)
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
	rv := action(film, "", Command{Op: "revise", Name: "agent try"}, "", nil).(Result)
	if rv.Error != "" {
		t.Fatal(rv.Error)
	}
	ed := action(film, "agent try", Command{Op: "rename", Name: "Agent"}, "", nil).(Result)
	main := call(Command{Op: "inspect"})
	if ed.Error != "" || main.Project.Name != "Other" || ed.Project.Name != "Agent" {
		t.Fatal(ed.Error, main.Project.Name)
	}
}

func TestLibrary(t *testing.T) {
	cwd, _ := os.Getwd()
	defer os.Chdir(cwd)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	cfg, hosted, single = Config{}, false, ""
	root, rootSource = filepath.Join(home, "Projects", "RayCut"), "default"
	makeRoot(root)
	if r := action("Old one", "", Command{Op: "init"}, "", nil).(Result); r.Error != "" {
		t.Fatal(r.Error)
	}
	old := filepath.Join(root, "Old one")
	for _, f := range []string{"VIDEO.md", ".gitignore", "script", "research", "assets"} {
		if _, e := os.Stat(filepath.Join(old, f)); e != nil {
			t.Fatal("new project lacks", f)
		}
	}
	// a new default folder keeps the earlier projects listed where they are
	sol := filepath.Join(home, "SolDrive", "RayCut")
	makeRoot(sol)
	if l := action("", "", Command{Op: "setroot", Name: sol}, "", nil); l.(Listing).Root != sol {
		t.Fatal(l)
	}
	loadConfig()
	if cfg.Root != sol || len(cfg.Roots) != 1 {
		t.Fatal(cfg)
	}
	action("New one", "", Command{Op: "init"}, "", nil)
	l := action("", "", Command{Op: "list"}, "", nil).(Listing)
	if len(l.Items) != 2 {
		t.Fatal(l.Items)
	}
	// done and restore change only scratch/state.json
	before, _ := os.ReadFile(filepath.Join(old, "project.json"))
	if v := action(old, "", Command{Op: "done"}, "", nil).(Item); v.Status != "done" {
		t.Fatal(v)
	}
	after, _ := os.ReadFile(filepath.Join(old, "project.json"))
	if string(before) != string(after) {
		t.Fatal("done changed the cut")
	}
	if v := action(old, "", Command{Op: "active"}, "", nil).(Item); v.Status != "active" {
		t.Fatal(v)
	}
	// a project moved elsewhere opens in place once added
	moved := filepath.Join(home, "Elsewhere", "With spaces")
	makeRoot(filepath.Dir(moved))
	must(os.Rename(old, moved))
	if r := action(moved, "", Command{Op: "inspect"}, "", nil).(Result); r.Error == "" {
		t.Fatal("opened before it was added")
	}
	action("", "", Command{Op: "addproject", Name: moved}, "", nil)
	if r := action(moved, "", Command{Op: "inspect"}, "", nil).(Result); r.Error != "" {
		t.Fatal(r.Error)
	}
	// browsing stays inside the allowed folders
	if r := action("", "", Command{Op: "browse", Name: "/etc"}, "", nil); r.(Result).Error == "" {
		t.Fatal("browsed outside home")
	}
	hosted = true
	cfg.Workspaces = []string{sol}
	if r := action("", "", Command{Op: "browse", Name: home}, "", nil); r.(Result).Error == "" {
		t.Fatal("hosted browse left the workspace")
	}
	hosted = false
}
