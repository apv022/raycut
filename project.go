package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"syscall"
)

var cutRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._-]{0,59}$`)

// cutFile is the JSON document of a cut: project.json for the main cut, or
// revisions/<name>.json for a separate revision that shares the project's media.
func cutFile(cut string) string {
	if cut == "" {
		return "project.json"
	}
	check(cutRE.MatchString(cut) && cut != "." && cut != "..", "revision names use letters, digits, spaces, dots, dashes and underscores")
	return "revisions/" + cut + ".json"
}
func redoFile(cut string) string {
	if cut == "" {
		return "scratch/redo.json"
	}
	return "scratch/redo-" + cut + ".json"
}
func readRedo(cut string) []string {
	var stack []string
	if _, e := os.Lstat(redoFile(cut)); e == nil {
		decode(read(redoFile(cut)), &stack)
	}
	return stack
}
func writeRedo(cut string, stack []string) {
	if len(stack) == 0 {
		if _, e := os.Lstat(redoFile(cut)); e == nil {
			must(os.Remove(redoFile(cut)))
		}
		return
	}
	save(redoFile(cut), encode(stack))
}

// keep stores b in history under its hash.
func keep(b []byte) string {
	id := hash(b)
	name := "scratch/" + id + ".json"
	if _, e := os.Lstat(name); os.IsNotExist(e) {
		save(name, b)
	} else {
		check(bytes.Equal(read(name), b), "snapshot collision")
	}
	return id
}

func loadHistory(id string) (Project, []byte) {
	check(hashRE.MatchString(id), "bad history ID")
	b := read("scratch/" + id + ".json")
	check(hash(b) == id, "history damaged")
	p, _ := decodeProject(b)
	p.validate()
	return p, b
}

// clipFor makes a whole-source clip of asset a for a track kind.
func clipFor(p Project, asset, start int) Clip {
	a := p.Assets[asset]
	n := a.Frames
	if a.Kind == "photo" {
		n = 5 * fps
	}
	return Clip{Asset: asset, Frames: min(n, maxFrames-start), Start: start, Gain: 1}
}

// run is one transaction on one cut of the project in the working directory. It serializes
// CLI and browser edits across processes with the project directory lock.
func run(c Command, cut, name string, r io.Reader) (res Result) {
	defer func() {
		if v := recover(); v != nil {
			res = Result{Error: fmt.Sprint(v)}
		}
	}()
	d, e := os.Open(".")
	must(e)
	defer d.Close()
	must(syscall.Flock(int(d.Fd()), syscall.LOCK_EX))
	check(c.API == 0 || c.API == 1, "unsupported API")
	if cut != "" {
		dir("revisions")
	}
	var files additions
	defer files.abort()
	doc := cutFile(cut)
	var p Project
	if c.Op == "init" {
		check(cut == "", "init creates the main cut")
		_, e = os.Lstat(doc)
		check(os.IsNotExist(e), "project already exists")
		p = newProject(c.Name)
		p.validate()
		save(doc, encode(p))
	} else {
		raw := read(doc)
		var v1 bool
		p, v1 = decodeProject(raw)
		p.validate()
		old := encode(p)
		id := hash(old)
		if c.API == 1 && c.Op != "inspect" && c.Op != "validate" && c.Op != "job" && c.Op != "cancel" && c.Op != "compare" {
			check(c.Revision != "", "API 1 edits require Revision")
		}
		check(c.Revision == "" || c.Revision == id, "project changed, reload before editing")
		switch c.Op {
		case "clearproxies":
			check(c.Revision == id, "provide the current revision")
			clearProxies()
		case "speech", "proxy":
			check(c.Revision == id, "provide the current revision")
			j := enqueue(p, id, c.Op, c.Index)
			res.Job = &j
		case "queue":
			check(c.Revision == id && c.API == 1 && c.Name == "approved", "approve the exact API 1 revision and destinations")
			j := enqueue(p, id, c.Op, 0)
			res.Job = &j
		case "job", "cancel", "retry":
			j := statusJob(c.Name)
			if c.Op == "cancel" {
				check(j.State == "queued" || j.State == "running", "job already finished")
				save(jobPath(c.Name)+".cancel", []byte("cancel"))
			} else if c.Op == "retry" {
				check(j.State == "failed" || j.State == "cancelled", "retry a failed or cancelled job")
				check(j.Revision == id && c.Revision == id, "review the changed cut first")
				j = enqueue(p, id, j.Kind, j.Asset)
			}
			res.Job = &j
		case "inspect":
		case "retakes":
			check(c.Index >= 0 && c.Index < len(p.Assets), "unknown asset")
			res.Analysis = &Analysis{Asset: c.Index, Provider: "repeated phrases", Retakes: retakes(p.Assets[c.Index])}
		case "propose":
			check(cut == "", "propose against main")
			p.propose(c, id, &files)
			files = nil
			cut = c.Name
		case "compare":
			q, _ := loadHistory(c.Name)
			res.Compared = &q
		case "validate":
			for _, i := range p.missing() {
				panic(fmt.Sprintf("missing media: %s (media/%s)", p.Assets[i].Name, p.Assets[i].File))
			}
		case "export", "preview":
			res.Output = renderVariant(p, id, c.Op, Variant{}, &res.ProxyAssets)
		case "revise":
			check(cut == "" || c.Name != cut, "choose a new revision name")
			check(os.MkdirAll("revisions", 0700) == nil, "cannot create revisions folder")
			dir("revisions")
			next := cutFile(c.Name)
			_, e = os.Lstat(next)
			check(os.IsNotExist(e), "revision "+c.Name+" already exists")
			p.Parent = ""
			save(next, encode(p))
			doc, cut = next, c.Name
		case "promote":
			check(cut == "", "promote from the main cut")
			dir("revisions")
			src, _ := decodeProject(read(cutFile(c.Name)))
			src.validate()
			if src.Proposal != nil {
				check(src.Proposal.Base == id, "proposal based on a different main cut")
				check(c.SHA256 == hash(encode(src)), "review this exact proposal before promotion")
				src.Proposal = nil
			}
			if v1 {
				keep(raw)
			}
			src.Parent = keep(old)
			src.validate()
			save(doc, encode(src))
			writeRedo(cut, nil)
			p = src
		case "undo":
			check(p.Parent != "", "no earlier edit")
			prev, b := loadHistory(p.Parent)
			keep(old)
			writeRedo(cut, append(readRedo(cut), id))
			save(doc, b)
			p = prev
		case "redo":
			stack := readRedo(cut)
			check(len(stack) > 0, "nothing to redo")
			next, b := loadHistory(stack[len(stack)-1])
			if next.Parent != id {
				writeRedo(cut, nil)
				panic("the cut changed since that undo, so there is nothing to redo")
			}
			writeRedo(cut, stack[:len(stack)-1])
			save(doc, b)
			p = next
		default:
			switch c.Op {
			case "rollback":
				check(c.Revision == id, "supply current revision")
				p, _ = loadHistory(c.Name)
			case "rename":
				p.Name = c.Name
			case "import":
				p.Assets = append(p.Assets, files.ingest(name, r))
				if c.Track != "" {
					t := p.track(c.Track)
					check(c.Clip.Start >= 0 && c.Clip.Start < maxFrames, "drop inside the first hour")
					a := p.Assets[len(p.Assets)-1]
					check(t.Kind == "video" && a.Kind != "audio" || t.Kind == "audio" && a.Audio, "put pictures on video tracks and sound on audio tracks")
					rippleInsert(t, clipFor(p, len(p.Assets)-1, c.Clip.Start))
				}
			case "relink":
				check(c.Index >= 0 && c.Index < len(p.Assets), "unknown asset")
				a := files.ingest(name, r)
				for _, t := range p.Tracks {
					for _, v := range t.Clips {
						if v.Asset == c.Index {
							check(t.Kind == "video" && a.Kind != "audio" || t.Kind == "audio" && a.Audio, "the replacement lacks the picture or sound this clip uses")
							check(v.In+v.Frames <= a.Frames, "the replacement is shorter than the part of the clip in use")
						}
					}
				}
				a.Name = p.Assets[c.Index].Name
				p.Assets[c.Index] = a
			default:
				p.edit(c)
			}
			if v1 {
				keep(raw)
			}
			p.Parent = keep(old)
			p.validate()
			save(doc, encode(p))
			files = nil
			writeRedo(cut, nil)
		}
	}
	res.API = 1
	res.Project = p
	res.Revision = hash(encode(p))
	res.Missing = p.missing()
	res.Redo = len(readRedo(cut)) > 0
	res.Cut = cut
	return
}

func cuts() []string {
	out := []string{}
	entries, _ := os.ReadDir("revisions")
	for _, x := range entries {
		n := x.Name()
		if x.Type().IsRegular() && len(n) > 5 && n[len(n)-5:] == ".json" && cutRE.MatchString(n[:len(n)-5]) {
			out = append(out, n[:len(n)-5])
		}
	}
	slices.Sort(out)
	return out
}
