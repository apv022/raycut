//go:build raycut_lab

package e2e

// RayCut Sol-hosted lab test. Copy this file into a Sol checkout's internal/e2e and run:
//
//	RAYCUT_BIN=/abs/raycut RAYCUT_MEDIA=/abs/clip.mp4 [RAYCUT_BROWSER="node /abs/tests/sol-browser.mjs"] \
//	  go test -tags raycut_lab ./internal/e2e -run TestRayCutHosted -count=1 -v
//
// It starts real Sol daemons in one process over Sol's fake Tor: Homelab (the host), Laptop and
// Phone (the same person's devices) and Outsider (another person). RayCut is installed on Homelab
// as a Sol app with paired_ui and configured to accept Homelab and Laptop only. Laptop opens and
// edits a project on Homelab through its own daemon; Phone, Outsider, a wrong origin and a direct
// connection that skips Sol are refused.

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	sold "github.com/apv022/sol/internal/daemon"
	"github.com/apv022/sol/internal/faultnet"
	"github.com/apv022/sol/internal/identity"
)

func TestRayCutHosted(t *testing.T) {
	bin, clip := os.Getenv("RAYCUT_BIN"), os.Getenv("RAYCUT_MEDIA")
	if bin == "" || clip == "" {
		t.Skip("set RAYCUT_BIN and RAYCUT_MEDIA")
	}
	p := faultnet.NewFakeTor(t.TempDir()).Provider()
	host := startChanNode(t, p, http.DefaultClient, sold.InitOptions{Name: "Owner", Device: "Homelab"}, nil)
	laptop := startChanNode(t, p, http.DefaultClient, sold.InitOptions{Join: true, Device: "Laptop"}, host)
	phone := startChanNode(t, p, http.DefaultClient, sold.InitOptions{Join: true, Device: "Phone"}, host)
	outsider := startChanNode(t, p, http.DefaultClient, sold.InitOptions{Name: "Other", Device: "Outsider"}, nil)
	for _, d := range []*sold.Daemon{laptop, phone} {
		waitSession(t, d, host)
		waitSession(t, host, d)
	}

	// The RayCut library on Homelab, with a project and an export.
	home := t.TempDir()
	lib := filepath.Join(home, "SolDrive", "RayCut")
	raycut := func(args ...string) map[string]any {
		t.Helper()
		cmd := exec.Command(bin, args...)
		cmd.Env = []string{"HOME=" + home, "PATH=" + os.Getenv("PATH"), "RAYCUT_ROOT=" + lib}
		out, err := cmd.Output()
		var m map[string]any
		if json.Unmarshal(out, &m) != nil || err != nil {
			t.Fatalf("raycut %v: %v %s", args, err, out)
		}
		return m
	}
	raycut("create", "Beach day")
	project := filepath.Join(lib, "Beach day")
	raycut(project, "import", clip)
	raycut(project, "edit", `{"Op":"insert","Track":"v1","Clip":{"Asset":0,"Frames":50,"Gain":1}}`)
	export := filepath.Base(raycut(project, "export")["Output"].(string))

	hostOrigin := fmt.Sprintf("http://raycut.localhost:%d", host.UIPort())
	originFor := func(d *sold.Daemon) string {
		out, err := exec.Command(bin, "sol-origin", host.DeviceID(), fmt.Sprint(d.UIPort())).Output()
		var m map[string]string
		if err != nil || json.Unmarshal(out, &m) != nil {
			t.Fatal(err, string(out))
		}
		return m["OnMyOtherDevices"]
	}
	laptopOrigin, phoneOrigin := originFor(laptop), originFor(phone)
	const named = "https://raycut.apps.homelab.sol"
	conf, _ := json.Marshal(map[string]any{"Root": lib, "Sol": map[string]any{
		"Origins": []string{hostOrigin, laptopOrigin, phoneOrigin, named},
		"Devices": []string{host.DeviceID(), laptop.DeviceID()},
		"Place":   "Homelab"}})
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.MkdirAll(filepath.Join(home, ".config", "raycut"), 0700))
	must(os.WriteFile(filepath.Join(home, ".config", "raycut", "config.json"), conf, 0600))

	// Install RayCut on Homelab the way the README says: raycut sol-app, then install the folder.
	appDir := filepath.Join(t.TempDir(), "raycut-app")
	cmd := exec.Command(bin, "sol-app", appDir)
	cmd.Env = []string{"HOME=" + home, "PATH=" + os.Getenv("PATH")}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	run, _ := os.ReadFile(filepath.Join(appDir, "run"))
	// Sol passes its own environment; pin HOME and the config folder so the test library is used.
	must(os.WriteFile(filepath.Join(appDir, "run"), []byte(strings.Replace(string(run), "exec ", "HOME='"+home+"' XDG_CONFIG_HOME='"+home+"/.config' exec ", 1)), 0700))
	if _, err := host.Host.Install(appDir); err != nil {
		t.Fatal(err)
	}

	// A hosted launcher delegates to the user's source build. Paired UI
	// permission must never make it eligible for managed binary updates.
	if cli := os.Getenv("SOL_CLI"); cli != "" {
		for _, args := range [][]string{{"--check"}, {}} {
			cmd := exec.Command(cli, append([]string{"update", "--dir", host.Dir(), "--apps"}, args...)...)
			out, err := cmd.CombinedOutput()
			if err == nil || !strings.Contains(string(out), "raycut 0.4.0") || !strings.Contains(string(out), "skipped: no trusted offer") {
				t.Fatalf("expected unmanaged launcher to be skipped: %v %s", err, out)
			}
		}
	}

	type row struct {
		ID, URL string
		Running bool
	}
	var url string
	eventually(t, "RayCut offered to Laptop", func() bool {
		raw, err := act(laptop, "sol.apps.hosted", map[string]string{"device": host.DeviceID()})
		var rows []row
		if err != nil || json.Unmarshal(raw, &rows) != nil {
			return false
		}
		for _, r := range rows {
			if r.ID == "raycut" && r.Running {
				url = r.URL
			}
		}
		return url != ""
	})
	if !strings.HasPrefix(url, laptopOrigin+"/") {
		t.Fatalf("Sol's URL %s does not match raycut sol-origin %s", url, laptopOrigin)
	}
	t.Logf("Laptop opens RayCut at %s", url)
	app := strings.TrimSuffix(strings.TrimPrefix(laptopOrigin, "http://"), fmt.Sprintf(".localhost:%d", laptop.UIPort()))
	same := map[string]string{"X-RayCut": "1", "Sec-Fetch-Site": "same-origin"}

	eventually(t, "the editor page through Laptop", func() bool {
		code, body := ui(t, laptop, app, "GET", "/", "", "", nil)
		return code == 200 && strings.Contains(body, "RayCut")
	})
	code, body := ui(t, laptop, app, "POST", "/command", laptopOrigin, `{"Op":"list"}`, same)
	if code != 200 || !strings.Contains(body, `"Beach day"`) || !strings.Contains(body, `"Hosted": true`) || !strings.Contains(body, `"Place": "Homelab"`) {
		t.Fatalf("list from Laptop: %d %s", code, body)
	}
	// Start at the authenticated transport used by pairedUIFor, without a
	// system TUN or DNS configuration. Sol supplies all identity headers.
	ref, err := identity.ParseID(host.DeviceID())
	must(err)
	peerRequest := func(d *sold.Daemon, method, path, origin string) (int, string) {
		t.Helper()
		ss, ok := d.Sessions.Session(ref)
		if !ok {
			t.Fatal("missing paired session")
		}
		var payload io.Reader
		if method == http.MethodPost {
			payload = strings.NewReader(`{"Op":"list"}`)
		}
		req, err := http.NewRequest(method, "http://peer/p/paired-app-ui/raycut"+path, payload)
		must(err)
		if origin != "" {
			req.Header.Set("Origin", origin)
			req.Header.Set("Sec-Fetch-Site", "same-origin")
		}
		if method == http.MethodPost {
			req.Header.Set("X-RayCut", "1")
		}
		resp, err := ss.HTTPClient().Do(req)
		must(err)
		defer resp.Body.Close()
		data, err := io.ReadAll(resp.Body)
		must(err)
		return resp.StatusCode, string(data)
	}
	if code, body := peerRequest(laptop, "GET", "/", ""); code != 200 || !strings.Contains(body, "RayCut") {
		t.Fatalf("peer index: %d", code)
	}
	// Chromium sends Origin on module loads before it can request the list.
	if code, body := peerRequest(laptop, "GET", "/web/editor.js", named); code != 200 || len(body) == 0 {
		t.Fatalf("named module: %d", code)
	}
	if code, body := peerRequest(laptop, "GET", "/web/editor.js", "https://raycut.apps.other.sol"); code != 403 {
		t.Fatalf("unassigned module origin: %d %s", code, body)
	}
	if code, body := peerRequest(laptop, "POST", "/command", named); code != 200 || !strings.Contains(body, `"Beach day"`) || !strings.Contains(body, `"Hosted": true`) {
		t.Fatalf("named list: %d %s", code, body)
	}
	if code, body := peerRequest(laptop, "POST", "/command", "https://raycut.apps.other.sol"); code != 403 || !strings.Contains(body, "wrong origin") {
		t.Fatalf("unassigned alias: %d %s", code, body)
	}
	if code, body := peerRequest(phone, "POST", "/command", named); code != 403 || !strings.Contains(body, "not allowed") {
		t.Fatalf("unlisted device at named origin: %d %s", code, body)
	}
	q := "?project=" + strings.ReplaceAll(project, " ", "%20")
	code, body = ui(t, laptop, app, "POST", "/command"+q, laptopOrigin, `{"Op":"rename","Name":"Beach day, edited on Laptop"}`, same)
	saved, _ := os.ReadFile(filepath.Join(project, "project.json"))
	if code != 200 || !strings.Contains(string(saved), "edited on Laptop") {
		t.Fatalf("edit from Laptop: %d %s", code, body)
	}
	code, body = ui(t, laptop, app, "GET", "/movie"+q+"&path=exports/"+export, "", "", map[string]string{"Range": "bytes=0-99"})
	if code != 206 || len(body) != 100 {
		t.Fatalf("movie range from Laptop: %d %d bytes", code, len(body))
	}
	if code, body = ui(t, laptop, app, "GET", "/art"+q+"&track=v1&i=0", "", "", nil); code != 200 || !strings.HasPrefix(body, "\x89PNG") {
		t.Fatalf("thumbnail from Laptop: %d", code)
	}
	if code, _ = ui(t, host, "raycut", "GET", "/", "", "", nil); code != 200 {
		t.Fatalf("Homelab's own browser: %d", code)
	}

	// Refusals.
	if code, body = ui(t, laptop, app, "POST", "/command", "http://evil.localhost:1", `{"Op":"list"}`, same); code == 200 {
		t.Fatalf("wrong origin accepted: %s", body)
	}
	phoneApp := strings.TrimSuffix(strings.TrimPrefix(phoneOrigin, "http://"), fmt.Sprintf(".localhost:%d", phone.UIPort()))
	if code, body = ui(t, phone, phoneApp, "GET", "/", "", "", nil); code != 403 || !strings.Contains(body, "not allowed") {
		t.Fatalf("Phone is not in RayCut's device list but got %d %s", code, body)
	}
	if code, _ = ui(t, phone, phoneApp, "POST", "/command", phoneOrigin, `{"Op":"list"}`, same); code != 403 {
		t.Fatalf("Phone listed projects: %d", code)
	}
	if code, _ = ui(t, outsider, app, "GET", "/", "", "", nil); code == 200 {
		t.Fatal("Outsider opened RayCut")
	}
	a, ok := host.Host.App("raycut")
	if !ok || !strings.HasPrefix(a.Addr, "unix://") {
		t.Fatalf("RayCut should listen on a unix socket, got %q", a.Addr)
	}
	conn, err := net.Dial("unix", strings.TrimPrefix(a.Addr, "unix://"))
	must(err)
	fmt.Fprintf(conn, "GET / HTTP/1.1\r\nHost: raycut.localhost:%d\r\nConnection: close\r\n\r\n", host.UIPort())
	status, _ := bufio.NewReader(conn).ReadString('\n')
	conn.Close()
	if !strings.Contains(status, "403") {
		t.Fatalf("a request that skipped Sol got %q", status)
	}

	if driver := os.Getenv("RAYCUT_BROWSER"); driver != "" {
		f := strings.Fields(driver)
		cmd := exec.Command(f[0], append(f[1:], url, project, clip)...)
		out, err := cmd.CombinedOutput()
		t.Logf("browser on Laptop:\n%s", out)
		if err != nil {
			t.Fatal("browser check failed: ", err)
		}
	}
}
