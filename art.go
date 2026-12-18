package main

import (
	"net/http"
	"path/filepath"
	"strconv"
	"sync"
)

// Serialized, bounded, memory-only cache. Requests identify existing timeline
// items, never paths, timestamps or filter strings supplied by a browser.
var artLock sync.Mutex
var images = map[string][]byte{}

func source(s, track string, i int) (Asset, Clip) {
	res := action(s, Command{Op: "inspect"}, "", nil).(Result)
	check(res.Error == "", res.Error)
	p := res.Project
	if track == "Assets" {
		check(i >= 0 && i < len(p.Assets), "unknown asset")
		return p.Assets[i], Clip{}
	}
	clips := p.Video
	if track == "Music" {
		clips = p.Music
	} else {
		check(track == "Video", "invalid track")
	}
	check(i >= 0 && i < len(clips), "unknown clip")
	return p.Assets[clips[i].Asset], clips[i]
}
func art(w http.ResponseWriter, r *http.Request, s string) {
	q := r.URL.Query()
	track := q.Get("track")
	i, e := strconv.Atoi(q.Get("i"))
	must(e)
	artLock.Lock()
	defer artLock.Unlock()
	if r.Context().Err() != nil {
		return
	}
	a, c := source(s, track, i)
	wave := track == "Music"
	check(wave || a.Kind != "audio", "choose a visual")
	key := a.File + ":" + track + ":" + sec(c.In) + ":" + sec(c.Frames)
	if images[key] == nil {
		args := []string{"-nostdin", "-v", "error", "-threads", "1"}
		if c.In > 0 && a.Kind != "photo" {
			args = append(args, "-ss", sec(c.In))
		}
		if wave {
			check(c.Frames <= 7500, "waveform limited to five minutes")
			args = append(args, "-t", sec(c.Frames))
		}
		args = append(args, input(filepath.Join(root, s, "media", a.File), filepath.Ext(a.File))...)
		if wave {
			args = append(args, "-filter_complex", "[0:a]aresample=8000,aformat=channel_layouts=mono,showwavespic=s=1200x54:colors=0x87e5c0:scale=sqrt")
		}
		if !wave {
			args = append(args, "-vf", "scale=480:270:force_original_aspect_ratio=decrease,pad=480:270:(ow-iw)/2:(oh-ih)/2")
		}
		if len(images) >= 96 {
			images = map[string][]byte{}
		}
		images[key] = tool("ffmpeg", append(args, "-frames:v", "1", "-threads", "1", "-c:v", "png", "-f", "image2pipe", "pipe:1")...)
	}
	w.Header().Set("Content-Type", "image/png")
	w.Write(images[key])
}
