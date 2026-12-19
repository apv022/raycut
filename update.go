package main

import (
	"bytes"
	_ "embed"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"syscall"
)

// Set only by the source installer. Ordinary builds must not self-replace.
var sourceCommit = "unmanaged"

//go:embed install.sh
var installer []byte

func update(args []string) error {
	mode := "update"
	if len(args) == 1 && args[0] == "--check" {
		mode = "check"
	} else if len(args) != 0 {
		return fmt.Errorf("usage: raycut update [--check]")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	target := filepath.Join(home, ".local", "bin", "raycut")
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	info, err := os.Lstat(target)
	if !filepath.IsAbs(home) || exe != target || !regexp.MustCompile("^[0-9a-f]{40}$").MatchString(sourceCommit) || err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("update requires an install.sh build at %s. Use the original install method for other builds", target)
	}
	stat := info.Sys().(*syscall.Stat_t)
	if int(stat.Uid) != os.Getuid() || stat.Nlink != 1 {
		return fmt.Errorf("refusing to replace a linked or non-owned executable")
	}
	cmd := exec.Command("/bin/sh", "-s", "--", mode, sourceCommit)
	cmd.Stdin = bytes.NewReader(installer)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM}
	return cmd.Run()
}
