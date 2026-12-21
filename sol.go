package main

import (
	"crypto/sha256"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Sol-hosted mode. RayCut runs as an installed Sol app on the machine that holds the projects
// (say Homelab). The Sol daemon starts it with SOL_APP_LISTEN, usually a unix socket only the
// daemon can reach, and forwards browser requests to it from:
//
//   - Homelab itself, at http://raycut.localhost:<port>/
//   - my other devices, through their own Sol daemon and an authenticated device session, at
//     http://raycut.<label>.paired-app.localhost:<port>/ or an explicitly assigned
//     https://raycut.apps.<device>.sol/ (the app declares paired_ui).
//
// Sol sets Sol-Self, Sol-Person and Sol-Device from the verified session and drops whatever a
// browser sent. RayCut accepts only requests Sol marks as one of my own devices, only from the
// origins assigned in the configuration, optionally only from listed device IDs, and keeps its
// Host, Origin and Fetch Metadata checks. It never listens on a network address.

type SolConfig struct {
	Origins []string // assigned app origins, such as http://raycut.localhost:7777
	Devices []string `json:",omitempty"` // if set, only these Sol device IDs
	Place   string   `json:",omitempty"` // what to call the host in the editor, such as Homelab
}

const solApp = "raycut"

// pairedOrigin is the origin a sibling device opens for an app hosted on device id. It follows
// Sol's websiteDevice label (sha256 of "solnet-device/v1/<id>", first 8 bytes in hex).
func pairedOrigin(id string, port int) string {
	sum := sha256.Sum256([]byte("solnet-device/v1/" + id))
	return fmt.Sprintf("http://%s.%x.paired-app.localhost:%d", solApp, sum[:8], port)
}

// Validate only the format of an operator-supplied entry. Requests always
// require an exact match in g.origins, never a pattern or suffix match.
var namedSolOrigin = regexp.MustCompile(`^https://raycut\.apps\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.sol$`)

func checkOrigin(o string) string {
	if namedSolOrigin.MatchString(o) {
		return o
	}
	u, e := url.Parse(o)
	check(e == nil && u.Scheme == "http" && u.Port() != "" && u.Path == "" && u.RawQuery == "" && u.User == nil && strings.HasSuffix(u.Hostname(), ".localhost") && strings.HasPrefix(u.Hostname(), solApp+"."),
		"origins look like http://raycut.localhost:7777, http://raycut.<label>.paired-app.localhost:7777 or https://raycut.apps.<device>.sol, not "+o)
	return u.Scheme + "://" + u.Host
}

// serveSol serves the editor to Sol. flags are serve's arguments after --sol.
func serveSol(flags []string) {
	sc := SolConfig{}
	if cfg.Sol != nil {
		sc = *cfg.Sol
	}
	listen := os.Getenv("SOL_APP_LISTEN")
	for len(flags) > 1 {
		switch flags[0] {
		case "--origin":
			sc.Origins = append(sc.Origins, flags[1])
		case "--device":
			sc.Devices = append(sc.Devices, flags[1])
		case "--place":
			sc.Place = flags[1]
		case "--listen":
			listen = flags[1]
		default:
			panic("serve --sol [--origin URL]... [--device ID]... [--place NAME] [--listen unix://PATH]")
		}
		flags = flags[2:]
	}
	check(len(flags) == 0, "serve --sol [--origin URL]... [--device ID]... [--place NAME]")
	check(listen != "", "Sol starts RayCut with SOL_APP_LISTEN; to run by hand pass --listen unix:///path/to.sock")
	check(len(sc.Origins) > 0, "assign the app origins first: raycut sol-origin DEVICE_ID prints them, then add them under Sol.Origins in "+configPath()+" or pass --origin")
	g := gate{sol: true, hosts: map[string]bool{"peer": true}, origins: map[string]bool{}, devices: map[string]bool{}}
	for _, o := range sc.Origins {
		o = checkOrigin(o)
		g.origins[o] = true
		// Sol forwards named HTTPS sites with Host peer. Never add the
		// external name to the accepted back-end hosts.
		if host, ok := strings.CutPrefix(o, "http://"); ok {
			g.hosts[host] = true
		}
	}
	for _, d := range sc.Devices {
		check(d != "", "empty device ID")
		g.devices[d] = true
	}
	hosted, place = true, sc.Place
	if place == "" {
		place, _ = os.Hostname()
	}
	var l net.Listener
	var e error
	if path, ok := strings.CutPrefix(listen, "unix://"); ok {
		check(filepath.IsAbs(path), "unix socket path must be absolute")
		if s, err := os.Lstat(path); err == nil && s.Mode()&os.ModeSocket != 0 {
			must(os.Remove(path))
		}
		l, e = net.Listen("unix", path)
		must(e)
		must(os.Chmod(path, 0600))
	} else {
		host, port, err := net.SplitHostPort(listen)
		must(err)
		ip := net.ParseIP(host)
		check(ip != nil && ip.IsLoopback(), "Sol-hosted RayCut listens only on a unix socket or loopback")
		_, err = strconv.Atoi(port)
		must(err)
		l, e = net.Listen("tcp", listen)
		must(e)
	}
	fmt.Fprintf(os.Stderr, "raycut: serving Sol on %s for %s\n", listen, strings.Join(sc.Origins, ", "))
	must(httpServer(g).Serve(l))
}

// solApp writes a Sol app directory that runs this binary in Sol-hosted mode.
func writeSolApp(dir string) {
	exe, e := os.Executable()
	must(e)
	exe, e = filepath.EvalSymlinks(exe)
	must(e)
	must(os.MkdirAll(dir, 0700))
	version := "0.4.0"
	if len(sourceCommit) == 40 {
		version += "+" + sourceCommit[:12]
	}
	manifest := fmt.Sprintf(`{
  "id": %q,
  "name": "RayCut",
  "version": %q,
  "description": "Video editor for the projects on this machine, opened from my other devices",
  "exec": "run",
  "ui": "/",
  "paired_ui": true,
  "runs_on": ["any"],
  "scopes": []
}
`, solApp, version)
	must(os.WriteFile(filepath.Join(dir, "app.json"), []byte(manifest), 0600))
	script := fmt.Sprintf("#!/bin/sh\n# Started by Sol with SOL_APP_LISTEN. Settings come from %s.\nexec %s serve --sol\n", configPath(), shellQuote(exe))
	must(os.WriteFile(filepath.Join(dir, "run"), []byte(script), 0700))
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
