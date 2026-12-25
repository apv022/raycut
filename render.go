package main

import (
	"bufio"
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

// Only dedicated worker processes replace this context.
var renderContext = context.Background()
var renderProgress func(int)

func tool(bin string, args ...string) []byte {
	ctx, cancel := context.WithTimeout(renderContext, 15*time.Minute)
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
func sec(n int) string { return fmt.Sprintf("%.2f", float64(n)/fps) }

// render composites the tracks bottom to top (the first track covers the rest), mixes the
// audio of every unmuted clip and draws the titles over the picture.
func renderVariant(p Project, id, op string, v Variant, proxyAssets *[]int) string {
	total := p.Length()
	check(total > 0, "add a clip or title first")
	if miss := p.missing(); len(miss) > 0 {
		a := p.Assets[miss[0]]
		panic(fmt.Sprintf("missing media: %s (media/%s). Relink it, or wait for the folder to finish syncing", a.Name, a.File))
	}
	w, h := 1280, 720
	if op == "preview" {
		w, h = 640, 360
	}
	if p.Aspect == "9:16" {
		w, h = h, w
	}
	if wh, ok := sizes[v.Platform]; ok {
		w, h = wh[0], wh[1]
	}
	args := []string{"-v", "error", "-nostdin", "-filter_complex_threads", "2"}
	sources := map[string]string{}
	var graph []string
	add := func(s string, a ...any) { graph = append(graph, fmt.Sprintf(s, a...)) }
	add("color=c=black:s=%dx%d:r=25:d=%s,format=yuv420p[pic]", w, h, sec(total))
	add("anullsrc=r=48000:cl=stereo,atrim=end_sample=%d[quiet]", total*1920)
	last, mix, n, seen := "[pic]", "[quiet]", 0, map[string]bool{}
	for ti := len(p.Tracks) - 1; ti >= 0; ti-- {
		t := p.Tracks[ti]
		for _, c := range t.Clips {
			a := p.Assets[c.Asset]
			if t.Mute { // a muted video track is hidden and silent
				continue
			}
			file := "media/" + a.File
			if !seen[file] {
				verify(file)
				seen[file] = true
				if op == "preview" && a.Kind == "video" {
					if path := cachedProxy(a); path != "" {
						sources[file] = path
						*proxyAssets = append(*proxyAssets, c.Asset)
					}
				}
			}
			if path := sources[file]; path != "" {
				file = path
			}
			if a.Kind == "photo" {
				args = append(args, "-loop", "1", "-framerate", "25")
			} else {
				args = append(args, "-ss", sec(c.In))
			}
			args = append(args, "-t", sec(c.Frames))
			args = append(args, input(file, filepath.Ext(file))...)
			if t.Kind == "video" {
				fit := fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=decrease:force_divisible_by=2,pad=%d:%d:(ow-iw)/2:(oh-ih)/2", w, h, w, h)
				position := ""
				pixel := "yuv420p"
				if v.Fill && (c.Transform == nil || !c.Transform.Fill && c.Transform.Size == 0) {
					f := Transform{Color: 1}
					if c.Transform != nil {
						f = *c.Transform
					}
					f.Fill = true
					f.X = v.X
					f.Y = v.Y
					c.Transform = &f
				}
				if f := c.Transform; f != nil {
					if f.Fill {
						fit = fmt.Sprintf("crop='min(iw,ih*%d/%d)':'min(ih,iw*%d/%d)':(iw-ow)*%f:(ih-oh)*%f,scale=%d:%d", w, h, h, w, f.X, f.Y, w, h)
					}
					if f.Size > 0 {
						width, height := int(float64(w)*f.Size)/2*2, int(float64(h)*f.Size)/2*2
						fit = fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=decrease:force_divisible_by=2", width, height)
						pixel = "yuva420p"
						position = fmt.Sprintf(":x=(W-w)*%f:y=(H-h)*%f", f.Left, f.Top)
					}
					if f.Mirror {
						fit += ",hflip"
					}
					fit += fmt.Sprintf(",eq=brightness=%f:saturation=%f", f.Light, f.Color)
				}
				add("[%d:v]fps=25,%s,setsar=1,format=%s,tpad=stop_mode=clone:stop_duration=%s,trim=end_frame=%d,setpts=PTS-STARTPTS+%d/(25*TB)[v%d]", n, fit, pixel, sec(c.Frames), c.Frames, c.Start, n)
				add("%s[v%d]overlay=eof_action=pass:repeatlast=0%s[o%d]", last, n, position, n)
				last = fmt.Sprintf("[o%d]", n)
			}
			if a.Audio && c.Gain > 0 {
				fx := ""
				if c.Fade > 0 {
					fx = fmt.Sprintf(",afade=t=in:d=%s,afade=t=out:st=%s:d=%s", sec(c.Fade), sec(c.Frames-c.Fade), sec(c.Fade))
				}
				add("[%d:a]aresample=48000,aformat=channel_layouts=stereo,apad,atrim=end_sample=%d,asetpts=N/SR/TB,volume=%f%s,adelay=%d:all=1[a%d]", n, c.Frames*1920, c.Gain, fx, c.Start*40, n)
				mix += fmt.Sprintf("[a%d]", n)
			}
			n++
		}
	}
	normal := ""
	if v.Normalize {
		normal = ",loudnorm=I=-16:TP=-1.5:LRA=11,aresample=48000"
	}
	add("%samix=inputs=%d:duration=first:normalize=0%s[sound]", mix, strings.Count(mix, "["), normal)
	if v.Burn {
		cues := p.captions()
		check(len(cues) <= 256, "burn up to 256 captions per cut")
		pose := Pose{X: .5, Y: .8, Scale: .68, Opacity: 1}
		for _, q := range cues {
			p.Titles = append(p.Titles, Title{Text: q.Text, Start: q.In, Frames: q.Out - q.In, From: pose, To: pose})
		}
	}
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
	script, e := os.CreateTemp("scratch", "graph")
	must(e)
	defer os.Remove(script.Name())
	_, e = script.WriteString(strings.Join(graph, ";"))
	must(e)
	must(script.Close())
	args = append(args, "-filter_complex_script", script.Name(), "-map", last, "-map", "[sound]", "-r", "25", "-c:v", "libx264", "-threads", "3", "-preset", "veryfast", "-crf", "19", "-pix_fmt", "yuv420p", "-c:a", "aac", "-movflags", "+faststart", "-t", sec(total), "-y", tmp.Name())
	encodeMovie(args)
	a := probe(tmp.Name(), ".mp4")
	check(a.Audio && a.Kind == "video" && a.Frames >= total-1 && a.Frames <= total+1, "render failed duration/audio verification")
	out := "exports/" + op + "-" + id[:12] + "-" + filepath.Base(tmp.Name())
	must(os.Link(tmp.Name(), out))
	return out
}

func encodeMovie(args []string) {
	if renderProgress == nil {
		tool("ffmpeg", args...)
	} else {
		ctx, cancel := context.WithTimeout(renderContext, 15*time.Minute)
		defer cancel()
		cmd := exec.CommandContext(ctx, "ffmpeg", append([]string{"-progress", "pipe:1", "-nostats"}, args...)...)
		var errors bytes.Buffer
		cmd.Stderr = &errors
		pipe, e := cmd.StdoutPipe()
		must(e)
		must(cmd.Start())
		scan := bufio.NewScanner(pipe)
		for scan.Scan() {
			if s, ok := strings.CutPrefix(scan.Text(), "frame="); ok {
				n, _ := strconv.Atoi(strings.TrimSpace(s))
				renderProgress(n)
			}
		}
		if e = cmd.Wait(); e != nil {
			panic(fmt.Sprintf("render: %v %.800s", e, errors.String()))
		}
		must(scan.Err())
	}
}
