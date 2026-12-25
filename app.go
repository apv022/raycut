package main

import (
	"embed"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

//go:embed web
var resources embed.FS

//go:embed index.html
var page []byte

//go:embed skills/raycut-video/SKILL.md
var skill []byte
var root, single, place string
var hosted bool

func folder(s string) bool {
	return s != "" && s != "." && s != ".." && filepath.Base(s) == s && len(s) <= 200
}
func dir(s string) {
	fi, e := os.Lstat(s)
	must(e)
	check(fi.IsDir(), "need a real directory, no symlinks: "+s)
}

// enter makes the project at the absolute path the working directory.
func enter(path string) {
	path = clean(path)
	physical(path)
	allowed(path)
	dir(path)
	must(os.Chdir(path))
	for _, x := range []string{"media", "exports", "scratch"} {
		dir(x)
	}
}

var movie = regexp.MustCompile(`^exports/(preview|export|youtube|square|shorts|tiktok|reels|spotlight)-[0-9a-f]{12}-render[0-9]+\.(mp4|srt|vtt|jpg|json)$`)

// All changes to the process working directory, including movie reads, hold mutex.
// Child processes inherit only the chosen project as their working directory.
func action(s, cut string, c Command, name string, r io.Reader) (out any) {
	mutex.Lock()
	defer mutex.Unlock()
	defer os.Chdir("/")
	defer func() {
		if v := recover(); v != nil {
			out = Result{Error: fmt.Sprint(v)}
		}
	}()
	switch c.Op {
	case "list":
		return listing()
	case "browse":
		return browse(c.Name)
	case "setroot":
		setRoot(c.Name)
		return listing()
	case "mkdir":
		return browse(makeFolder(s, c.Name))
	case "addproject":
		addProject(c.Name)
		return listing()
	case "init":
		check(single == "" && folder(s) && len(strings.TrimSpace(s)) > 0 && len(s) <= 100, "choose a new folder name, 1–100 bytes")
		makeRoot(root)
		path := filepath.Join(root, s)
		must(os.Mkdir(path, 0700))
		must(os.Chdir(path))
		layout(s)
		c.Name = s
		s = path
	}
	enter(s)
	switch c.Op {
	case "forget":
		regular("project.json")
		if _, e := os.Lstat("scratch/recent"); e == nil {
			regular("scratch/recent")
			b := read("scratch/recent")
			check(string(b) == "raycut recent\n", "unexpected marker")
			must(os.Remove("scratch/recent"))
		}
		return struct{}{}
	case "done", "active":
		setStatus(c.Op)
		return item(s)
	case "revisions":
		return cuts()
	case "open":
		c.Op = "inspect"
		c.Name = "open"
	}
	if c.Op == "silence" || c.Op == "transcribe" {
		check(cli, "local analysis is CLI only")
		res := run(Command{Op: "inspect", Revision: c.Revision}, cut, "", nil)
		if res.Error == "" {
			a := analyze(res.Project, c.Index, c.Op == "transcribe")
			res.Analysis = &a
			res.Path = s
		}
		return res
	}
	res := run(c, cut, name, r)
	if res.Error == "" && (c.Op == "init" || c.Op == "inspect" && c.Name == "open") {
		save("scratch/recent", []byte("raycut recent\n")) // its time orders the recent list
	}
	if res.Output != "" {
		res.Output = filepath.Join(s, res.Output)
	}
	if res.Error == "" {
		res.Path = s
	}
	return res
}
func sendMovie(w http.ResponseWriter, r *http.Request, s, path string) {
	mutex.Lock()
	defer mutex.Unlock()
	defer os.Chdir("/")
	enter(s)
	check(movie.MatchString(path), "invalid output")
	regular(path)
	f, e := os.Open(path)
	must(e)
	defer f.Close()
	info, e := f.Stat()
	must(e)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if filepath.Ext(path) == ".mp4" {
		w.Header().Set("Content-Type", "video/mp4")
	} else {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", "attachment")
	}
	http.ServeContent(w, r, path, info.ModTime(), f)
}

// gate decides who may use the editor. Standalone, that is a page on the one loopback origin
// RayCut printed. Sol-hosted, it is a request the Sol daemon forwarded for one of my own
// devices (Sol-Self), from an assigned app origin, optionally limited to listed devices.
type gate struct {
	sol     bool
	hosts   map[string]bool
	origins map[string]bool
	devices map[string]bool
}

func (g gate) check(r *http.Request) string {
	if !g.hosts[r.Host] {
		return "wrong host"
	}
	if g.sol {
		h := r.Header
		if h.Get("Sol-Self") != "1" || h.Get("Sol-Person") == "" || h.Get("Sol-Device") == "" {
			return "Sol did not vouch for this device as one of yours"
		}
		if h.Get("Sol-Agent") != "" {
			return "agents use the raycut CLI, not the editor"
		}
		if len(g.devices) > 0 && !g.devices[h.Get("Sol-Device")] {
			return "this device is not allowed to use RayCut here"
		}
	}
	origin := r.Header.Get("Origin")
	if g.sol && strings.HasPrefix(origin, "https://") {
		if r.Host != "peer" || len(r.Header.Values("Origin")) != 1 {
			return "wrong origin"
		}
		if r.Method != "GET" && r.Method != "HEAD" && (r.Header.Get("Sec-Fetch-Site") != "same-origin" || len(r.Header.Values("Sec-Fetch-Site")) != 1) {
			return "same-origin fetch required"
		}
	}
	if origin != "" && !g.origins[origin] {
		return "wrong origin"
	}
	switch r.Header.Get("Sec-Fetch-Site") {
	case "", "same-origin", "none":
	default:
		if !(r.Method == "GET" && r.URL.Path == "/" && r.Header.Get("Sec-Fetch-Mode") == "navigate") {
			return "cross-site request"
		}
	}
	if r.Method != "GET" && r.Method != "HEAD" && (origin == "" || r.Header.Get("X-RayCut") != "1") {
		return "same-origin POST required"
	}
	return ""
}

func handler(g gate) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				http.Error(w, fmt.Sprint(v), 400)
			}
		}()
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: blob:; media-src 'self' blob:; script-src 'self'; style-src 'self'; frame-ancestors 'none'; object-src 'none'; base-uri 'none'; form-action 'self'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Cache-Control", "no-store")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		if why := g.check(r); why != "" {
			if g.sol {
				fmt.Fprintf(os.Stderr, "raycut: refused %s %s from device %q origin %q: %s\n", r.Method, r.URL.Path, r.Header.Get("Sol-Device"), r.Header.Get("Origin"), why)
			}
			http.Error(w, "forbidden: "+why, 403)
			return
		}
		q := r.URL.Query()
		s := q.Get("project")
		if r.Method == "GET" && r.URL.Path == "/" {
			h.Set("Content-Type", "text/html; charset=utf-8")
			w.Write(page)
			return
		}
		if r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/web/") {
			b, e := resources.ReadFile(r.URL.Path[1:])
			if e != nil {
				http.NotFound(w, r)
				return
			}
			h.Set("Content-Type", map[string]string{".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml"}[filepath.Ext(r.URL.Path)])
			w.Write(b)
			return
		}
		if r.Method == "GET" && r.URL.Path == "/art" {
			art(w, r, s)
			return
		}
		if r.Method == "GET" && r.URL.Path == "/movie" {
			sendMovie(w, r, s, q.Get("path"))
			return
		}
		check(r.Method == "POST", "unknown endpoint")
		var c Command
		var src io.Reader
		if r.URL.Path == "/upload" {
			c.Op = "import"
			if q.Get("op") == "relink" {
				c.Op = "relink"
				c.Index, _ = strconv.Atoi(q.Get("index"))
			}
			c.Revision = q.Get("rev")
			c.Track = q.Get("track")
			c.Clip.Start, _ = strconv.Atoi(q.Get("start"))
			src = http.MaxBytesReader(w, r.Body, 1<<30)
		} else {
			check(r.URL.Path == "/command", "unknown endpoint")
			b, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 2<<20))
			must(e)
			decode(b, &c)
			check(c.Op != "import" && c.Op != "relink", "use upload")
		}
		h.Set("Content-Type", "application/json")
		w.Write(encode(action(s, q.Get("cut"), c, q.Get("name"), src)))
	}
}

func httpServer(g gate) *http.Server {
	return &http.Server{Handler: handler(g), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second, ReadTimeout: 10 * time.Minute}
}

// serve runs the standalone editor on IPv4 loopback, on port (0 picks a free one).
func serve(port int) {
	l, e := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", port))
	must(e)
	host := l.Addr().String()
	fmt.Println("http://" + host)
	must(httpServer(gate{hosts: map[string]bool{host: true}, origins: map[string]bool{"http://" + host: true}}).Serve(l))
}

func makeRoot(path string) {
	if path == "/" {
		return
	}
	makeRoot(filepath.Dir(path))
	if _, e := os.Lstat(path); os.IsNotExist(e) {
		if e = os.Mkdir(path, 0700); !os.IsExist(e) {
			must(e)
		}
	}
	dir(path)
}

const usage = `raycut [--root DIR] [--cut REVISION] COMMAND
  create NAME | list | config [root FOLDER] | skill | capabilities
  serve [--port N] | serve --sol [--origin URL]... [--device ID]... [--place NAME]
  sol-origin HOST_DEVICE_ID [UI_PORT] | sol-app DIR
  PROJECT init | open | inspect | validate | rename NAME | import FILE | relink ASSET FILE
          edit JSON | undo | redo | preview | export | revisions | revise NAME | promote NAME
          transcribe INDEX | silence INDEX | retakes INDEX | propose < request.json | job ID | cancel ID | done | active | serve`

func main() {
	defer func() {
		if v := recover(); v != nil {
			os.Stdout.Write(encode(Result{Error: fmt.Sprint(v)}))
			os.Exit(1)
		}
	}()
	a := os.Args[1:]
	if len(a) == 2 && a[0] == "--render-job" {
		worker(a[1])
		return
	}
	if len(a) == 1 && a[0] == "capabilities" {
		os.Stdout.Write(encode(capabilities()))
		return
	}
	if len(a) == 1 && a[0] == "--version" {
		fmt.Println("raycut", sourceCommit)
		return
	}
	if len(a) > 0 && a[0] == "update" && (len(a) == 1 || strings.HasPrefix(a[1], "-")) {
		if err := update(a[1:]); err != nil {
			fmt.Fprintln(os.Stderr, "raycut:", err)
			os.Exit(1)
		}
		return
	}
	if len(a) == 1 && a[0] == "skill" {
		os.Stdout.Write(skill) // the agent skill matching this build
		return
	}
	if len(a) > 0 && (a[0] == "help" || a[0] == "--help" || a[0] == "-h") {
		fmt.Println(usage)
		return
	}
	home, e := os.UserHomeDir()
	must(e)
	loadConfig()
	root, rootSource = filepath.Join(home, "Projects", "RayCut"), "default"
	if cfg.Root != "" {
		root, rootSource = cfg.Root, "settings"
	}
	if v := os.Getenv("RAYCUT_ROOT"); v != "" {
		root, rootSource = v, "RAYCUT_ROOT"
	}
	explicit, cut := false, ""
	for len(a) > 1 && (a[0] == "--root" || a[0] == "--cut") {
		if a[0] == "--root" {
			explicit, root, rootSource = true, a[1], "--root"
		} else {
			cut = a[1]
			cutFile(cut)
		}
		a = a[2:]
	}
	root, e = filepath.Abs(root)
	must(e)
	check(root != "/", "choose a dedicated workspace folder")
	if len(a) == 0 {
		a = []string{"serve"}
	}
	cli = a[0] != "serve" && (len(a) < 2 || a[1] != "serve")
	if len(a) > 1 && a[1] == "serve" && len(a) > 2 {
		panic("PROJECT serve takes no options")
	}
	if a[0] == "sol-origin" {
		check(len(a) == 2 || len(a) == 3, "sol-origin HOST_DEVICE_ID [UI_PORT]")
		port := 7777
		if len(a) == 3 {
			port, e = strconv.Atoi(a[2])
			must(e)
		}
		os.Stdout.Write(encode(map[string]string{"OnTheHost": fmt.Sprintf("http://%s.localhost:%d", solApp, port), "OnMyOtherDevices": pairedOrigin(a[1], port)}))
		return
	}
	if a[0] == "sol-app" {
		check(len(a) == 2, "sol-app DIR")
		path, e := filepath.Abs(a[1])
		must(e)
		writeSolApp(path)
		fmt.Println("Wrote", path, "- install it on this machine with: sol app install", path)
		return
	}
	if a[0] == "config" {
		if len(a) == 3 && a[1] == "root" {
			path, e := filepath.Abs(a[2])
			must(e)
			makeRoot(path)
			setRoot(path)
		} else {
			check(len(a) == 1, "raycut config [root FOLDER]")
		}
		os.Stdout.Write(encode(map[string]any{"File": configPath(), "Config": cfg, "Root": root, "RootSource": rootSource}))
		return
	}
	s := ""
	if a[0] == "create" {
		check(len(a) == 2, "create NAME")
		s = a[1]
		a = []string{"init"}
	} else if a[0] != "serve" && a[0] != "list" {
		check(len(a) >= 2, usage)
		path := a[0]
		if explicit && folder(path) {
			path = filepath.Join(root, path)
		}
		path, e = filepath.Abs(path)
		must(e)
		s = path
		a = a[1:]
		if a[0] == "serve" {
			single = s
			enter(single)
			regular("project.json")
		} else if a[0] == "init" {
			check(cli, "init is a CLI command")
			root, s = filepath.Dir(path), filepath.Base(path)
		}
	}
	if a[0] == "serve" {
		if single == "" {
			makeRoot(root)
			dir(root)
			physical(root)
		}
		if len(a) > 1 && a[1] == "--sol" {
			serveSol(a[2:])
			return
		}
		port := 0
		if len(a) == 3 && a[1] == "--port" {
			port, e = strconv.Atoi(a[2])
			check(e == nil && port > 0 && port < 65536, "--port takes a port number")
		} else {
			check(len(a) == 1, "serve [--port N] | serve --sol [--origin URL]... [--device ID]... [--place NAME]")
		}
		serve(port)
		return
	}
	c := Command{Op: a[0]}
	name := ""
	var src io.Reader
	switch c.Op {
	case "transcribe", "silence", "retakes":
		check(len(a) == 2, "provide asset index")
		c.Index, e = strconv.Atoi(a[1])
		must(e)
	case "job", "cancel":
		check(len(a) == 2, "provide job ID")
		c.Name = a[1]
	case "propose":
		check(len(a) == 1, "pipe a proposal on stdin")
		b, e := io.ReadAll(io.LimitReader(os.Stdin, 2<<20+1))
		must(e)
		check(len(b) <= 2<<20, "proposal too large")
		decode(b, &c)
		check(c.Op == "propose", "expected propose")
	case "edit":
		check(len(a) == 2, "edit needs JSON")
		decode([]byte(a[1]), &c)
		check(!slices.Contains([]string{"list", "init", "import", "relink", "undo", "redo", "revise", "done", "active"}, c.Op), "use the standalone command")
	case "rename", "revise", "promote":
		check(len(a) == 2, "provide a name")
		c.Name = a[1]
	case "import", "relink":
		if c.Op == "relink" {
			check(len(a) == 3, "relink ASSET FILE")
			c.Index, e = strconv.Atoi(a[1])
			must(e)
			a = a[1:]
		}
		check(len(a) == 2, "provide a file")
		// The CLI reads the named file wherever it is; RayCut copies it into media/.
		f, e := os.Open(a[1])
		must(e)
		defer f.Close()
		info, e := f.Stat()
		must(e)
		check(info.Mode().IsRegular(), "expected a regular file: "+a[1])
		name, src = filepath.Base(a[1]), f
	default:
		check(len(a) == 1, usage)
	}
	if c.Op == "init" || c.Op == "list" {
		makeRoot(root)
		physical(root)
	}
	out := action(s, cut, c, name, src)
	os.Stdout.Write(encode(out))
	if v, ok := out.(Result); ok && v.Error != "" {
		os.Exit(1)
	}
}
