package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type Source struct {
	Origin, Rights, Consent, Disclosure string
	Approved                            bool
}
type Claim struct {
	Statement, Reference string
	Approved             bool
}
type Brief struct {
	Claims []Claim
	Script string
	Shots  []string
}
type Variant struct {
	Platform              string
	Fill, Burn, Normalize bool
	X, Y                  float64
	Poster                int
}

var sizes = map[string][2]int{
	"youtube": {1280, 720}, "square": {1080, 1080}, "shorts": {720, 1280}, "tiktok": {720, 1280}, "reels": {720, 1280}, "spotlight": {720, 1280},
}

func (p Project) review() {
	seen := map[string]bool{}
	for _, v := range p.Variants {
		_, ok := sizes[v.Platform]
		check(ok && !seen[v.Platform] && v.X >= 0 && v.X <= 1 && v.Y >= 0 && v.Y <= 1 && v.Poster >= 0 && v.Poster < maxFrames, "invalid or duplicate destination, focal point or poster")
		seen[v.Platform] = true
	}
}
func (p Project) ready() {
	check(p.Length() > 0 && len(p.missing()) == 0, "empty cut or missing media")
	check(len(p.Variants) > 0, "choose destinations")
	for _, v := range p.Variants {
		check(v.Poster < p.Length(), "poster frame outside cut")
	}
	if p.Brief != nil {
		for _, c := range p.Brief.Claims {
			check(c.Approved && strings.TrimSpace(c.Reference) != "" && strings.TrimSpace(c.Statement) != "", "review every claim and cite its source")
		}
	}
	for _, t := range p.Tracks {
		for _, c := range t.Clips {
			a := p.Assets[c.Asset]
			s := a.Source
			check(s != nil && s.Approved && strings.TrimSpace(s.Origin) != "" && strings.TrimSpace(s.Rights) != "" && strings.TrimSpace(s.Consent) != "" && strings.TrimSpace(s.Disclosure) != "", "review rights, origin, consent and AI disclosure for "+a.Name)
		}
	}
}

type Delivery struct {
	Variant                 Variant
	Revision, Movie, Poster string
	Width, Height, Frames   int
	Audio                   bool
	Levels                  []string
	PeakWarning             bool
}

func (files *additions) publish(file string, b []byte) {
	check(len(b) > 0, "empty export")
	f, e := os.CreateTemp("scratch", "sidecar")
	must(e)
	defer os.Remove(f.Name())
	_, e = f.Write(b)
	must(e)
	must(f.Close())
	must(os.Link(f.Name(), file))
	*files = append(*files, file)
}
func deliver(p Project, id string, v Variant) Delivery {
	out := renderVariant(p, id, v.Platform, v, nil)
	files := additions{out}
	defer files.abort()
	base := strings.TrimSuffix(out, ".mp4")
	wh := sizes[v.Platform]
	d := Delivery{Variant: v, Revision: id, Movie: out, Poster: base + ".jpg", Width: wh[0], Height: wh[1], Frames: p.Length(), Audio: true}
	dims := tool("ffprobe", "-v", "error", "-select_streams", "v:0", "-show_entries", "stream=width,height", "-of", "csv=p=0", out)
	check(strings.TrimSpace(string(dims)) == fmt.Sprintf("%d,%d", d.Width, d.Height), "output dimensions mismatch")
	ctx, cancel := context.WithTimeout(renderContext, 15*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ffmpeg", "-nostdin", "-hide_banner", "-xerror", "-i", out, "-af", "ebur128=peak=true:framelog=verbose,volumedetect", "-f", "null", "-")
	log, e := cmd.CombinedOutput()
	must(e)
	d.Levels = regexp.MustCompile(`(?:mean|max)_volume: [-.0-9]+ dB`).FindAllString(string(log), -1)
	check(len(d.Levels) == 2, "audio analysis failed")
	d.PeakWarning = strings.Contains(string(log), "max_volume: 0.0 dB")
	for _, pattern := range []string{`I:\s+([-.0-9inf]+) LUFS`, `Peak:\s+([-.0-9inf]+) dBFS`} {
		m := regexp.MustCompile(pattern).FindStringSubmatch(string(log))
		check(len(m) == 2, "loudness analysis failed")
		d.Levels = append(d.Levels, strings.Join(strings.Fields(m[0]), " "))
		if strings.HasPrefix(m[0], "Peak") {
			peak, _ := strconv.ParseFloat(m[1], 64)
			d.PeakWarning = d.PeakWarning || peak >= 0
		}
	}
	files.publish(d.Poster, tool("ffmpeg", "-v", "error", "-ss", sec(v.Poster), "-i", out, "-frames:v", "1", "-threads", "1", "-f", "image2pipe", "-vcodec", "mjpeg", "-"))
	if cues := p.captions(); len(cues) > 0 {
		files.publish(base+".srt", subtitleFile(cues, false))
		files.publish(base+".vtt", subtitleFile(cues, true))
	}
	files.publish(base+".json", encode(d))
	files = nil
	return d
}
