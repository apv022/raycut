package main

import (
	"os"
	"slices"
	"strings"
)

const edits = "rename aspect title motion addtrack order trackset removetrack insert place remove trim audio set move split transform import relink transcript select splitcue source brief variants"

type Proposal struct{ Base, Request string }
type Transform struct {
	Size               float64 `json:",omitempty"`
	Left               float64 `json:",omitempty"`
	Top                float64 `json:",omitempty"`
	Fill, Mirror       bool
	X, Y, Light, Color float64
}

func capabilities() any {
	return map[string]any{"Analysis": []string{"silence", "transcribe"}, "Platforms": sizes, "Jobs": []string{"queue", "job", "cancel", "retry"}, "API": 1, "ProjectVersion": 2, "FPS": fps, "Operations": strings.Fields(edits), "Limits": map[string]int{"Frames": maxFrames, "Operations": 256}, "Proposal": Command{API: 1, Op: "propose", Name: "rough", Revision: "<main hash>", Steps: []Command{{Op: "split", Track: "v1", At: 25}}}}
}

// Staged file names resolve only below assets/. Only the local CLI may read them.
func (files *additions) staged(c Command) Asset {
	check(cli && folder(c.Name) && hashRE.MatchString(c.SHA256), "provide a staged basename and SHA256 via CLI")
	dir("assets")
	file := "assets/" + c.Name
	regular(file)
	f, e := os.Open(file)
	must(e)
	defer f.Close()
	a := files.ingest(c.Name, f)
	check(a.File[:64] == c.SHA256, "staged media digest mismatch")
	a.Source = c.Source
	return a
}

func (p *Project) propose(c Command, base string, files *additions) {
	check(c.API == 1 && c.Revision == base && len(c.Steps) > 0 && len(c.Steps) <= 256, "API 1 needs Revision and 1–256 steps")
	check(c.Name != "", "name the proposed cut")
	dest := cutFile(c.Name)
	must(os.MkdirAll("revisions", 0700))
	dir("revisions")
	key := Proposal{base, hash(encode(c))}
	if _, e := os.Lstat(dest); !os.IsNotExist(e) {
		q, _ := decodeProject(read(dest))
		q.validate()
		check(q.Proposal != nil && *q.Proposal == key, "proposal name already in use")
		*p = q
		return
	}
	p.Parent = ""
	p.Proposal = &key
	for _, step := range c.Steps {
		check(len(step.Steps) == 0 && slices.Contains(strings.Fields(edits), step.Op) && (step.API == 0 || step.API == 1), "unsupported proposal step")
		switch step.Op {
		case "rename":
			p.Name = step.Name
		case "import":
			p.Assets = append(p.Assets, files.staged(step))
		case "relink":
			check(step.Index >= 0 && step.Index < len(p.Assets), "unknown asset")
			p.Assets[step.Index] = files.staged(step)
		default:
			p.edit(step)
		}
		p.validate()
	}
	save(dest, encode(p))
}
