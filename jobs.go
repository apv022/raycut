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
func (j Job) save() { save(jobPath(j.ID), encode(j)) }
func enqueue(p Project, id string) (j Job) {
	p.ready()
	keep(encode(p))
	var nonce [32]byte
	_, e := rand.Read(nonce[:])
	must(e)
	j = Job{ID: hash(nonce[:]), Revision: id, State: "queued", Total: len(p.Variants)}
	j.save()
	cmd := exec.Command("/proc/self/exe", "--render-job", j.ID)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if e = cmd.Start(); e != nil {
		j.State = "failed"
		j.Error = e.Error()
		j.save()
		panic(e)
	}
	go cmd.Wait()
	save("scratch/latest-job", []byte(j.ID))
	return
}

// Each worker stays in a single project. Serialize costly encodes without
// holding the edit lock or sharing the HTTP process's working directory.
func worker(id string) {
	for _, path := range []string{"scratch", "media", "exports"} {
		dir(path)
	}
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
	p.ready()
	j.State = "running"
	j.Frames = p.Length()
	renderProgress = func(n int) { j.Frame = n; j.save() }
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
