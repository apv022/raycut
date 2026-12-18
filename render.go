package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func tool(bin string, args ...string) []byte {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	var err bytes.Buffer
	cmd.Stderr = &err
	b, e := cmd.Output()
	if e != nil {
		panic(fmt.Sprintf("%s: %v %.800s", bin, e, err.String()))
	}
	return b
}
func format(ext string) string {
	return map[string]string{".mp4": "mov", ".mov": "mov", ".m4a": "mov", ".webm": "matroska", ".png": "png_pipe", ".jpg": "jpeg_pipe", ".jpeg": "jpeg_pipe", ".wav": "wav", ".mp3": "mp3"}[ext]
}
func input(file, ext string) []string {
	return []string{"-protocol_whitelist", "file", "-f", format(ext), "-i", file}
}
func probe(file, ext string) Asset {
	args := []string{"-v", "error", "-show_entries", "stream=codec_type,width,height:format=duration", "-of", "json"}
	var info struct {
		Streams []struct {
			Codec_type    string
			Width, Height int
		}
		Format struct{ Duration string }
	}
	must(json.Unmarshal(tool("ffprobe", append(args, input(file, ext)...)...), &info))
	a := Asset{Kind: "audio"}
	for _, s := range info.Streams {
		if s.Codec_type == "video" {
			check(s.Width > 0 && s.Height > 0 && s.Width <= 8192 && s.Height <= 8192, "invalid dimensions")
			a.Kind = "video"
		}
		if s.Codec_type == "audio" {
			a.Audio = true
		}
	}
	check(a.Audio || a.Kind == "video", "no playable media")
	if strings.HasSuffix(format(ext), "_pipe") {
		a.Kind = "photo"
		a.Frames = 90000
	} else {
		d, e := strconv.ParseFloat(info.Format.Duration, 64)
		must(e)
		a.Frames = int(d*25 + .5)
	}
	return a
}
func sec(n int) string { return fmt.Sprintf("%.2f", float64(n)/25) }
func render(p Project, id, op string) string {
	check(len(p.Video) > 0, "add a video or photo first")
	w, h := 1280, 720
	if op == "preview" {
		w, h = 640, 360
	}
	if p.Aspect == "9:16" {
		w, h = h, w
	}
	args := []string{"-v", "error", "-nostdin", "-filter_complex_threads", "2"}
	var graph []string
	add := func(s string, a ...any) { graph = append(graph, fmt.Sprintf(s, a...)) }
	mix := "[base]"
	concat := ""
	total := 0
	seen := map[string]bool{}
	for j, c := range append(slicesCopy(p.Video), p.Music...) {
		a := p.Assets[c.Asset]
		file := "media/" + a.File
		if !seen[file] {
			verify(file)
			seen[file] = true
		}
		if a.Kind == "photo" {
			args = append(args, "-loop", "1", "-framerate", "25")
		} else {
			args = append(args, "-ss", sec(c.In))
		}
		args = append(args, "-t", sec(c.Frames))
		args = append(args, input(file, filepath.Ext(file))...)
		if j < len(p.Video) {
			total += c.Frames
			concat += fmt.Sprintf("[v%d][a%d]", j, j)
			add("[%d:v]fps=25,scale=%d:%d:force_original_aspect_ratio=decrease:force_divisible_by=2,pad=%d:%d:(ow-iw)/2:(oh-ih)/2,setsar=1,format=yuv420p,tpad=stop_mode=clone:stop_duration=%s,trim=end_frame=%d,setpts=N/(25*TB)[v%d]", j, w, h, w, h, sec(c.Frames), c.Frames, j)
		} else {
			mix += fmt.Sprintf("[a%d]", j)
		}
		src := "anullsrc=r=48000:cl=stereo,"
		if a.Audio {
			src = fmt.Sprintf("[%d:a]aresample=48000,aformat=channel_layouts=stereo,", j)
		}
		fx := ""
		if c.Fade > 0 {
			fx = fmt.Sprintf(",afade=t=in:d=%s,afade=t=out:st=%s:d=%s", sec(c.Fade), sec(c.Frames-c.Fade), sec(c.Fade))
		}
		add("%sapad,atrim=end_sample=%d,asetpts=N/SR/TB,volume=%f%s,adelay=%d:all=1[a%d]", src, c.Frames*1920, c.Gain, fx, c.Start*40, j)
	}
	add("%sconcat=n=%d:v=1:a=1[cut][base]", concat, len(p.Video))
	add("%samix=inputs=%d:duration=first:normalize=0[sound]", mix, len(p.Music)+1)
	last := "[cut]"
	for i, t := range p.Titles {
		f, e := os.CreateTemp("scratch", "text")
		must(e)
		defer os.Remove(f.Name())
		_, e = f.WriteString(t.Text)
		must(e)
		must(f.Close())
		u := fmt.Sprintf("clip((t-%s)/%s,0,1)", sec(t.Start), sec(max(1, t.Frames-1)))
		if t.Ease == "smooth" {
			u = fmt.Sprintf("(%s*%s*(3-2*%s))", u, u, u)
		}
		tween := func(a, b float64) string { return fmt.Sprintf("(%f+(%f)*%s)", a, b-a, u) }
		a, b := t.From, t.To
		next := fmt.Sprintf("[txt%d]", i)
		add("%sdrawtext=textfile=%s:expansion=none:font=Sans:fontcolor=white:box=1:boxcolor=0x101828@0.78:boxborderw=%d:fontsize='%d*%s':x='(w-text_w)*%s':y='(h-text_h)*%s':alpha='%s':enable='gte(t,%s)*lt(t,%s)'%s", last, f.Name(), w/100, min(w, h)/14, tween(a.Scale, b.Scale), tween(a.X, b.X), tween(a.Y, b.Y), tween(a.Opacity, b.Opacity), sec(t.Start), sec(t.Start+t.Frames), next)
		last = next
	}
	tmp, e := os.CreateTemp("scratch", "render*.mp4")
	must(e)
	tmp.Close()
	defer os.Remove(tmp.Name())
	args = append(args, "-filter_complex", strings.Join(graph, ";"), "-map", last, "-map", "[sound]", "-r", "25", "-c:v", "libx264", "-threads", "3", "-preset", "veryfast", "-crf", "19", "-c:a", "aac", "-movflags", "+faststart", "-t", sec(total), "-y", tmp.Name())
	tool("ffmpeg", args...)
	a := probe(tmp.Name(), ".mp4")
	check(a.Audio && a.Kind == "video" && a.Frames >= total-1 && a.Frames <= total+1, "render failed duration/audio verification")
	out := "exports/" + op + "-" + id[:12] + "-" + filepath.Base(tmp.Name())
	must(os.Link(tmp.Name(), out))
	return out
}
func slicesCopy(s []Clip) []Clip { return append([]Clip(nil), s...) }
