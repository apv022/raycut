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
	call := func(s string, c Command) Result { return action(s, c, "", nil).(Result) }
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
	if action("film", Command{Op: "import"}, "trap.mp4", nil).(Result).Error == "" {
		t.Fatal("followed media link")
	}
	if action("film", Command{Op: "import"}, "../trap.mp4", nil).(Result).Error == "" {
		t.Fatal("escaped project")
	}
}
func TestTimeline(t *testing.T) {
	p := Project{Video: []Clip{{Frames: 50, Gain: 1}}}
	p.edit(Command{Op: "split", Track: "Video", At: 20})
	p.edit(Command{Op: "move", Track: "Video", To: 1})
	p.edit(Command{Op: "audio", Track: "Video", Clip: Clip{Gain: .5, Fade: 3}})
	p.edit(Command{Op: "remove", Track: "Video", Index: 1})
	if len(p.Video) != 1 || p.Video[0].Frames != 30 || p.Video[0].In != 20 || p.Video[0].Gain != .5 || p.Video[0].Fade != 3 {
		t.Fatal(p)
	}
}
