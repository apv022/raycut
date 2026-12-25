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
	"strings"
	"sync"
)

type Command struct {
	Source                                        *Source   `json:",omitempty"`
	Brief                                         *Brief    `json:",omitempty"`
	Variants                                      []Variant `json:",omitempty"`
	Cues                                          []Cue     `json:",omitempty"`
	Subtitles                                     string    `json:",omitempty"`
	API                                           int       `json:",omitempty"`
	SHA256                                        string    `json:",omitempty"`
	Steps                                         []Command `json:",omitempty"`
	Name, Op, Track, Dest, Kind, Aspect, Revision string
	Index, To, At                                 int
	Mute                                          bool
	Clip                                          Clip
	Title                                         Title
}
type Result struct {
	ProxyAssets []int     `json:",omitempty"`
	Analysis    *Analysis `json:",omitempty"`
	Job         *Job      `json:",omitempty"`
	API         int
	Compared    *Project `json:",omitempty"`
	Project     Project
	Revision    string
	Output      string
	Error       string
	Missing     []int
	Redo        bool
	Path        string
	Cut         string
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
	check(len(b) <= 2<<20, "document exceeds 2 MiB")
	f, e := os.CreateTemp("scratch", ".edit")
	must(e)
	defer os.Remove(f.Name())
	_, e = f.Write(b)
	must(e)
	must(f.Sync())
	must(f.Close())
	must(os.Rename(f.Name(), name))
}

// Keep a receipt only for files linked by this transaction. A failed operation
// can never delete a preexisting, deduplicated asset or export.
type additions []string

func (files *additions) abort() {
	for _, path := range *files {
		os.Remove(path)
	}
}
func (files *additions) ingest(name string, r io.Reader) Asset {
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
		*files = append(*files, dest)
	}
	return a
}
func digest(file string) string {
	f, e := os.Open(file)
	must(e)
	defer f.Close()
	h := sha256.New()
	_, e = io.Copy(h, f)
	must(e)
	return fmt.Sprintf("%x", h.Sum(nil))
}
func verify(file string) {
	check(digest(file) == filepath.Base(file)[:64], "source changed: "+file)
}
