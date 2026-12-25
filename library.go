package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
)

// The library is every project RayCut lists: the child folders of the default project folder,
// of earlier default folders, and projects opened in place from elsewhere. Changing the
// default never moves a project. Paths in the browser are absolute and checked here.

type Config struct {
	Root       string     // default project folder for new projects
	Roots      []string   // earlier default folders, still listed
	Projects   []string   // projects opened in place from elsewhere
	Workspaces []string   `json:",omitempty"` // hosted mode: the only folders the browser may browse
	Sol        *SolConfig `json:",omitempty"` // Sol-hosted mode
}

type Item struct {
	LatestJob                  string `json:",omitempty"`
	Folder, Name, Path, Status string
	Recent                     bool
	Opened                     int64
	Exports                    []string
}
type Listing struct {
	Root, RootSource string
	Roots            []string
	Items            []Item
	Single           string
	Hosted           bool
	Place            string // where the folders are, for the hosted label
}

var (
	cfg        Config
	rootSource = "default"
	cli        bool // the CLI is trusted with any path it is given
)

func configPath() string {
	base := os.Getenv("XDG_CONFIG_HOME")
	if !filepath.IsAbs(base) {
		home, e := os.UserHomeDir()
		must(e)
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, "raycut", "config.json")
}

func loadConfig() {
	cfg = Config{}
	b, e := os.ReadFile(configPath())
	if os.IsNotExist(e) {
		return
	}
	must(e)
	decode(b, &cfg)
	for _, s := range append(append([]string{cfg.Root}, cfg.Roots...), append(cfg.Projects, cfg.Workspaces...)...) {
		check(s == "" || filepath.IsAbs(s), "config paths must be absolute: "+configPath())
	}
}

func saveConfig() {
	path := configPath()
	must(os.MkdirAll(filepath.Dir(path), 0700))
	f, e := os.CreateTemp(filepath.Dir(path), ".config")
	must(e)
	defer os.Remove(f.Name())
	_, e = f.Write(encode(cfg))
	must(e)
	must(f.Close())
	must(os.Rename(f.Name(), path))
}

func clean(path string) string {
	check(filepath.IsAbs(path) && len(path) < 4096 && !strings.ContainsRune(path, 0), "use an absolute folder path")
	return filepath.Clean(path)
}

// physical refuses a path that passes through a symlink.
func physical(path string) {
	real, e := filepath.EvalSymlinks(path)
	must(e)
	check(real == path, "use the folder's real path, not a link: "+real)
}

func libraryRoots() []string {
	out := []string{}
	for _, r := range append([]string{root}, cfg.Roots...) {
		if r != "" && !slices.Contains(out, r) {
			out = append(out, r)
		}
	}
	return out
}

func within(path, base string) bool {
	return path == base || strings.HasPrefix(path, strings.TrimSuffix(base, "/")+"/")
}

// browseRoots are the folders the folder picker may show. On a local editor that is the home
// folder and the library; a hosted editor offers only its configured workspaces.
func browseRoots() []string {
	if hosted {
		if len(cfg.Workspaces) > 0 {
			return cfg.Workspaces
		}
		return []string{root}
	}
	home, _ := os.UserHomeDir()
	out := append([]string{home}, libraryRoots()...)
	return slices.Compact(out)
}

func browsable(path string) {
	if cli {
		return
	}
	for _, b := range browseRoots() {
		if within(path, b) {
			return
		}
	}
	if hosted {
		panic("that folder is outside this host's RayCut workspaces")
	}
	panic("that folder is outside your home folder and project folders")
}

// allowed reports whether the browser may open the project at path.
func allowed(path string) {
	if cli {
		return
	}
	if single != "" {
		check(path == single, "this editor serves one project")
		return
	}
	check(slices.Contains(libraryRoots(), filepath.Dir(path)) || slices.Contains(cfg.Projects, path), "that project is not in your project folders")
}

func projectStatus() string {
	b, e := os.ReadFile("scratch/state.json")
	if e != nil {
		return "active"
	}
	var st struct{ Status, Changed string }
	decode(b, &st)
	if st.Status == "done" {
		return "done"
	}
	return "active"
}

func item(path string) (v Item) {
	defer func() {
		if e := recover(); e != nil {
			v = Item{Path: path, Status: fmt.Sprint(e)}
		}
	}()
	enter(path)
	p, _ := decodeProject(read("project.json"))
	p.validate()
	v = Item{Folder: filepath.Base(path), Name: p.Name, Path: path, Status: projectStatus(), Exports: []string{}}
	if info, e := os.Lstat("scratch/latest-job"); e == nil && info.Mode().IsRegular() && info.Size() == 64 {
		if b, e := os.ReadFile("scratch/latest-job"); e == nil && hashRE.Match(b) {
			v.LatestJob = string(b)
		}
	}
	if s, e := os.Lstat("scratch/recent"); e == nil {
		v.Recent, v.Opened = true, s.ModTime().Unix()
	}
	entries, _ := os.ReadDir("exports")
	for _, x := range entries {
		if x.Type().IsRegular() && movie.MatchString("exports/"+x.Name()) {
			v.Exports = append(v.Exports, x.Name())
		}
	}
	return
}

func listing() Listing {
	l := Listing{Root: root, RootSource: rootSource, Roots: libraryRoots(), Items: []Item{}, Single: single, Hosted: hosted, Place: place}
	seen := map[string]bool{}
	add := func(path string) {
		if seen[path] {
			return
		}
		seen[path] = true
		if v := item(path); v.Name != "" {
			l.Items = append(l.Items, v)
		}
	}
	if single != "" {
		add(single)
		return l
	}
	for _, r := range libraryRoots() {
		dirs, _ := os.ReadDir(r)
		for _, x := range dirs {
			if x.IsDir() && !strings.HasPrefix(x.Name(), ".") {
				add(filepath.Join(r, x.Name()))
			}
		}
	}
	for _, p := range cfg.Projects {
		add(p)
	}
	sort.SliceStable(l.Items, func(i, j int) bool {
		a, b := l.Items[i], l.Items[j]
		if a.Opened != b.Opened {
			return a.Opened > b.Opened
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
	return l
}

type Folder struct {
	Name, Path string
	Project    bool
}
type Browse struct {
	Path, Parent string
	Folders      []Folder
	Roots        []string
	Hosted       bool
	Place        string
}

func browse(path string) Browse {
	if path == "" {
		path = root
		if _, e := os.Lstat(path); e != nil {
			path = browseRoots()[0]
		}
	}
	path = clean(path)
	browsable(path)
	physical(path)
	dir(path)
	b := Browse{Path: path, Folders: []Folder{}, Roots: browseRoots(), Hosted: hosted, Place: place}
	for _, r := range b.Roots {
		if within(filepath.Dir(path), r) && path != r {
			b.Parent = filepath.Dir(path)
		}
	}
	entries, e := os.ReadDir(path)
	must(e)
	for _, x := range entries {
		if !x.IsDir() || strings.HasPrefix(x.Name(), ".") {
			continue
		}
		f := Folder{Name: x.Name(), Path: filepath.Join(path, x.Name())}
		if s, e := os.Lstat(filepath.Join(f.Path, "project.json")); e == nil && s.Mode().IsRegular() {
			f.Project = true
		}
		b.Folders = append(b.Folders, f)
	}
	return b
}

// setRoot makes path the default project folder. Earlier defaults stay listed.
func setRoot(path string) {
	path = clean(path)
	browsable(path)
	physical(path)
	dir(path)
	check(path != "/", "choose a dedicated folder")
	loadConfig()
	if root != path && !slices.Contains(cfg.Roots, root) {
		cfg.Roots = append(cfg.Roots, root)
	}
	cfg.Roots = slices.DeleteFunc(cfg.Roots, func(s string) bool { return s == path })
	cfg.Root = path
	saveConfig()
	if rootSource == "default" || rootSource == "settings" {
		root, rootSource = path, "settings"
	}
}

func makeFolder(parent, name string) string {
	parent = clean(parent)
	browsable(parent)
	physical(parent)
	check(folder(name) && !strings.HasPrefix(name, "."), "choose a folder name without slashes")
	path := filepath.Join(parent, name)
	must(os.Mkdir(path, 0700))
	return path
}

func addProject(path string) {
	path = clean(path)
	browsable(path)
	physical(path)
	regular(filepath.Join(path, "project.json"))
	loadConfig()
	if !slices.Contains(libraryRoots(), filepath.Dir(path)) && !slices.Contains(cfg.Projects, path) {
		cfg.Projects = append(cfg.Projects, path)
		saveConfig()
	}
}

// layout creates a new project's folders. Existing projects are never given new folders.
func layout(name string) {
	for _, x := range []string{"media", "exports", "scratch", "script", "research", "assets"} {
		must(os.Mkdir(x, 0700))
	}
	save("VIDEO.md", []byte(fmt.Sprintf(videoTemplate, strings.ReplaceAll(name, "\n", " "))))
	save(".gitignore", []byte("# Large media and renders stay out of Git. project.json, revisions/, VIDEO.md,\n# script/, research/ are the part worth versioning.\nassets/\nmedia/\nexports/\nscratch/\n"))
}

const videoTemplate = `# %s

The human and agent brief for this video. RayCut's own state lives in project.json and
scratch/; keep this file for intent, decisions and what happens next.

## Brief

What the video is, who it is for, target length and where it will be posted.

## Decisions

## Latest

- Revision: main cut
- Preview: none yet

## Next step
`

func setStatus(status string) {
	check(status == "done" || status == "active", "status is done or active")
	regular("project.json")
	if status == "active" {
		if _, e := os.Lstat("scratch/state.json"); e == nil {
			must(os.Remove("scratch/state.json"))
		}
		return
	}
	save("scratch/state.json", encode(map[string]any{"Status": "done", "Changed": time.Now().UTC().Format(time.RFC3339)}))
}
