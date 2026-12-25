package main

import (
	"os"
	"testing"
)

func TestProposal(t *testing.T) {
	old, _ := os.Getwd()
	defer os.Chdir(old)
	must(os.Chdir(t.TempDir()))
	layout("Demo")
	call := func(c Command) Result { return run(c, "", "", nil) }
	base := call(Command{Op: "init", Name: "Demo"})
	if base.Error != "" {
		t.Fatal(base.Error)
	}
	c := Command{API: 1, Op: "propose", Revision: base.Revision, Name: "draft", Steps: []Command{{Op: "rename", Name: "Cut"}}}
	q := call(c)
	if q.Error != "" || call(c).Revision != q.Revision {
		t.Fatal(q)
	}
	c.Steps[0].Name = "Conflict"
	if call(c).Error == "" {
		t.Fatal("overwritten")
	}
	c.Name = "bad"
	c.Steps = append(c.Steps, Command{Op: "split", Track: "v1"})
	if call(c).Error == "" || len(cuts()) != 1 || call(Command{Op: "inspect"}).Revision != base.Revision {
		t.Fatal("partial edit")
	}
	promote := Command{Op: "promote", Name: "draft"}
	if call(promote).Error == "" {
		t.Fatal("no exact review")
	}
	promote.SHA256 = q.Revision
	next := call(promote)
	if next.Project.Name != "Cut" {
		t.Fatal(next)
	}
	if call(promote).Error == "" {
		t.Fatal("stale")
	}
	if call(Command{Op: "compare", Name: base.Revision}).Compared.Name != "Demo" {
		t.Fatal("compare")
	}
	if call(Command{Op: "rollback", Revision: next.Revision, Name: base.Revision}).Project.Name != "Demo" {
		t.Fatal("rollback")
	}
}

func TestAbandonedJob(t *testing.T) {
	old, _ := os.Getwd()
	defer os.Chdir(old)
	must(os.Chdir(t.TempDir()))
	layout("Demo")
	j := Job{ID: hash([]byte("test")), Revision: hash(nil), State: "running"}
	j.save()
	must(os.WriteFile(jobPath(j.ID)+".lock", nil, 0600))
	if statusJob(j.ID).State != "failed" {
		t.Fatal("stale job still running")
	}
}
