package main

import (
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"time"
)

type Job struct {
	Proxy                               *ProxyInfo `json:",omitempty"`
	Kind                                string
	Asset                               int
	Draft                               *Analysis `json:",omitempty"`
	Frame, Frames                       int
	ID, Revision, State, Current, Error string
	Total                               int
	Completed                           []Delivery
}

func jobPath(id string) string {
	check(hashRE.MatchString(id), "invalid job ID")
	return "scratch/job-" + id + ".json"
}
func getJob(id string) Job {
	var j Job
	decode(read(jobPath(id)), &j)
	check(id == j.ID && hashRE.MatchString(j.Revision), "invalid job record")
	return j
}

// The parent passes the locked descriptor to the worker before returning.
// A reboot or hard stop releases it, so a stale job becomes retryable.
func statusJob(id string) Job {
	j := getJob(id)
	if j.State != "running" && j.State != "queued" {
		return j
	}
	path := jobPath(id) + ".lock"
	if _, e := os.Lstat(path); os.IsNotExist(e) {
		return j
	}
	regular(path)
	lock, e := os.Open(path)
	must(e)
	defer lock.Close()
	if syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil {
		j = getJob(id)
		if j.State == "running" || j.State == "queued" {
			j.State = "failed"
			j.Error = "render worker stopped before completion"
			j.save()
		}
	}
	return j
}
func (j Job) save() { save(jobPath(j.ID), encode(j)) }
func enqueue(p Project, id, kind string, asset int) (j Job) {
	total := 1
	switch kind {
	case "queue", "":
		p.ready()
		total = len(p.Variants)
	case "proxy":
		check(asset >= 0 && asset < len(p.Assets) && p.Assets[asset].Kind == "video" && p.Assets[asset].Frames <= maxFrames, "choose a video source up to one hour")
	case "speech":
		check(asset >= 0 && asset < len(p.Assets) && p.Assets[asset].Audio, "choose a source with audio")
	default:
		panic("unknown job type")
	}
	keep(encode(p))
	var nonce [32]byte
	_, e := rand.Read(nonce[:])
	must(e)
	j = Job{ID: hash(nonce[:]), Revision: id, State: "queued", Kind: kind, Asset: asset, Total: total}
	lock, e := os.OpenFile(jobPath(j.ID)+".lock", os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	must(e)
	defer lock.Close()
	must(syscall.Flock(int(lock.Fd()), syscall.LOCK_EX))
	j.save()
	cmd := exec.Command("/proc/self/exe", "--render-job", j.ID)
	cmd.ExtraFiles = []*os.File{lock}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if e = cmd.Start(); e != nil {
		j.State = "failed"
		j.Error = e.Error()
		j.save()
		panic(e)
	}
	go cmd.Wait()
	if kind == "queue" || kind == "" {
		save("scratch/latest-job", []byte(j.ID))
	}
	return
}

// Each worker stays in a single project. Serialize costly encodes without
// holding the edit lock or sharing the HTTP process's working directory.
func worker(id string) {
	for _, path := range []string{"scratch", "media", "exports"} {
		dir(path)
	}
	lease := os.NewFile(3, "worker lease")
	check(lease != nil, "missing worker lease")
	defer lease.Close()
	info, e := lease.Stat()
	must(e)
	expected, e := os.Lstat(jobPath(id) + ".lock")
	must(e)
	check(os.SameFile(info, expected) && syscall.Flock(3, syscall.LOCK_EX|syscall.LOCK_NB) == nil, "invalid worker lease")
	j := getJob(id)
	check(j.State == "queued", "job already started")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	renderContext = ctx
	defer func() {
		if v := recover(); v != nil {
			j.State = "failed"
			j.Error = fmt.Sprint(v)
			if ctx.Err() != nil {
				j.State = "cancelled"
				j.Error = ""
			}
		}
		j.save()
	}()
	go func() {
		for {
			if _, e := os.Lstat(jobPath(id) + ".cancel"); e == nil {
				cancel()
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(150 * time.Millisecond):
			}
		}
	}()
	lock, e := os.Open("scratch")
	must(e)
	defer lock.Close()
	for {
		must(ctx.Err())
		e = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if e == nil {
			break
		}
		check(e == syscall.EWOULDBLOCK, "cannot lock queue")
		time.Sleep(200 * time.Millisecond)
	}
	p, _ := loadHistory(j.Revision)
	j.State = "running"
	renderProgress = func(n int) { j.Frame = n; j.save() }
	if j.Kind == "proxy" {
		buildProxy(p.Assets[j.Asset], &j)
		j.State = "complete"
		j.Current = ""
		return
	}
	if j.Kind == "speech" {
		j.Current = "transcribing"
		j.save()
		draft := analyze(p, j.Asset, true)
		must(ctx.Err())
		check(len(encode(draft)) < 1<<20, "draft too large")
		j.Draft = &draft
		j.State = "complete"
		j.Current = ""
		return
	}
	p.ready()
	j.Frames = p.Length()

	for _, v := range p.Variants {
		must(ctx.Err())
		j.Frame = 0
		j.Current = v.Platform
		j.save()
		j.Completed = append(j.Completed, deliver(p, j.Revision, v))
	}
	j.State = "complete"
	j.Current = ""
}
