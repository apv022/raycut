package main

import (
	"os"
	"reflect"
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
	return map[string]any{
		"API": 1, "ProjectVersion": 2, "FPS": fps,
		"Operations": strings.Fields(edits),
		"Limits":     map[string]int{"Frames": maxFrames, "Operations": 256, "DocumentBytes": 2 << 20, "BurnCues": 256},
		"Cache":      map[string]any{"PerSourceBytes": proxyMax, "ProjectBytes": proxyLimit, "Clear": "clearproxies", "MaxEdge": 640},
		"Analysis":   []string{"silence", "transcribe", "retakes"},
		"Platforms":  sizes,
		"Jobs":       []string{"proxy", "speech", "queue", "job", "cancel", "retry"},
		"JobStates":  []string{"queued", "running", "complete", "cancelled", "failed"},
		"History":    []string{"inspect", "revisions", "compare", "rollback", "undo", "redo"},
		"Proposal": map[string]any{"API": 1, "Op": "propose", "Name": "rough", "Revision": "<main hash>", "Steps": []any{
			map[string]any{"Op": "transcript", "Clip": map[string]int{"Asset": 0}, "Cues": []Cue{{In: 0, Out: 25, Text: "Opening"}}},
			map[string]any{"Op": "select", "Track": "v1", "Index": 0, "At": 0},
			map[string]any{"Op": "variants", "Variants": []Variant{{Platform: "shorts", Fill: true, X: .5, Y: .5, Burn: true}}},
		}},
		"Types": commandTypes(),
	}
}

// Derive wire types from the decoder's Go structures so new optional fields
// are discoverable in the matching installed binary.
func commandTypes() map[string]map[string]string {
	types := map[string]map[string]string{}
	var describe func(reflect.Type) string
	describe = func(t reflect.Type) string {
		switch t.Kind() {
		case reflect.Slice:
			return "[]" + describe(t.Elem())
		case reflect.Pointer:
			return describe(t.Elem()) + "?"
		case reflect.Struct:
			if _, ok := types[t.Name()]; !ok {
				fields := map[string]string{}
				types[t.Name()] = fields
				for i := 0; i < t.NumField(); i++ {
					f := t.Field(i)
					fields[f.Name] = describe(f.Type)
				}
			}
		}
		return t.Name()
	}
	describe(reflect.TypeOf(Command{}))
	describe(reflect.TypeOf(Result{}))
	return types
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
