package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
)

// The source name is already content-addressed. Version this prefix whenever
// the encoding or the interpretation of timestamps changes.
const proxyLimit int64 = 512 << 20
const proxyMax int64 = 128 << 20
const proxyPrefix = "proxy-v1-"

var partialProxy = regexp.MustCompile(`^\.proxy-[0-9]+\.mp4$`)
var proxyName = regexp.MustCompile(`^proxy-v1-[a-f0-9]{64}-[a-f0-9]{64}\.mp4$`)

type ProxyInfo struct {
	Bytes  int64
	Cached bool
}

func proxyKey(a Asset) string { return proxyPrefix + hash([]byte(a.File)) + "-" }

// Scratch is privately owned. Never consume a symlink, a damaged proxy or
// the proxy of a different original. The renderer also verifies the original.
func cachedProxy(a Asset) string {
	matches, _ := filepath.Glob("scratch/" + proxyKey(a) + "*.mp4")
	for _, file := range matches {
		name := filepath.Base(file)
		info, e := os.Lstat(file)
		if !proxyName.MatchString(name) || e != nil || !info.Mode().IsRegular() || info.Size() > proxyMax {
			continue
		}
		if digest(file) == strings.TrimSuffix(strings.TrimPrefix(name, proxyKey(a)), ".mp4") {
			return file
		}
	}
	return ""
}

func proxySpace(clear bool) int64 {
	entries, e := os.ReadDir("scratch")
	must(e)
	var total int64
	for _, entry := range entries {
		// Caller owns the exclusive scratch lock. Any abandoned partial
		// belongs to a worker which has already stopped.
		partial := partialProxy.MatchString(entry.Name())
		if (!partial && !proxyName.MatchString(entry.Name())) || !entry.Type().IsRegular() {
			continue
		}
		file := "scratch/" + entry.Name()
		info, e := entry.Info()
		must(e)
		if clear || partial {
			must(os.Remove(file))
		} else {
			total += info.Size()
		}
	}
	return total
}

func clearProxies() {
	lock, e := os.Open("scratch")
	must(e)
	defer lock.Close()
	check(syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil, "wait for background work to finish")
	proxySpace(true)
}

func buildProxy(a Asset, j *Job) {
	file := "media/" + a.File
	regular(file)
	verify(file)
	if path := cachedProxy(a); path != "" {
		info, e := os.Stat(path)
		must(e)
		j.Proxy = &ProxyInfo{Bytes: info.Size(), Cached: true}
		return
	}
	var fs syscall.Statfs_t
	must(syscall.Statfs("scratch", &fs))
	available := min(proxyMax, proxyLimit-proxySpace(false), int64(fs.Bavail)*fs.Bsize-(256<<20))
	check(available >= 4<<20, "insufficient cache space, clear proxies or free disk space")
	f, e := os.CreateTemp("scratch", ".proxy-*.mp4")
	must(e)
	tmp := f.Name()
	must(f.Close())
	defer os.Remove(tmp)
	args := append([]string{"-nostdin", "-v", "error", "-threads", "3"}, input(file, filepath.Ext(file))...)
	args = append(args, "-map", "0:v:0", "-map", "0:a:0?", "-map_metadata", "-1", "-t", sec(a.Frames),
		"-vf", "fps=25,scale='min(640,iw)':'min(640,ih)':force_original_aspect_ratio=decrease:force_divisible_by=2,setsar=1",
		"-c:v", "libx264", "-threads", "3", "-preset", "veryfast", "-crf", "24", "-g", "12", "-pix_fmt", "yuv420p",
		"-c:a", "aac", "-ar", "48000", "-ac", "2", "-b:a", "96k", "-fs", fmt.Sprint(available-(1<<20)), "-y", tmp)
	j.Frames = a.Frames
	j.Current = "encoding"
	j.save()
	// Worker only. Enforce a hard write ceiling even if the muxer
	// needs to flush more data after reaching its requested size.
	var limit syscall.Rlimit
	must(syscall.Getrlimit(syscall.RLIMIT_FSIZE, &limit))
	limit.Cur = min(limit.Cur, uint64(available))
	must(syscall.Setrlimit(syscall.RLIMIT_FSIZE, &limit))
	encodeMovie(args)
	info, e := os.Stat(tmp)
	must(e)
	check(info.Size() <= available, "proxy exceeds cache allowance")
	video := probe(tmp, ".mp4")
	check(video.Kind == "video" && video.Audio == a.Audio && video.Frames >= a.Frames-1 && video.Frames <= a.Frames+1, "proxy incomplete or above disk limit")
	name := "scratch/" + proxyKey(a) + digest(tmp) + ".mp4"
	must(renderContext.Err())
	// A corrupted or symlinked entry cannot redirect this atomic replacement.
	must(os.Rename(tmp, name))
	j.Proxy = &ProxyInfo{Bytes: info.Size()}
}
