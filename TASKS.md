# Multitrack editor (December 2026)

Verified on the cloud test machine with Go 1.27.5, FFmpeg 6.1 and headless Chromium from the @sparticuz/chromium npm package, driven by puppeteer-core. Inputs are synthetic test patterns, tones, a WAV and a PNG.

- [x] go vet and go test: timeline operations (ripple insert, place between tracks, overlap and wrong-kind refusal, track add/order/mute/remove), version 1 conversion, undo/redo with redo cleared by a new edit, a separate revision leaving the main cut alone, plus the earlier origin, scope and history tests.
- [x] CLI render with two overlapping video tracks, a gap and an audio track: the top track covers the lower one, the lower one shows once the top clip ends, the gap is black. 1280×720, 175 frames, audio 7.000 s.
- [x] node tests/editor.mjs (set CHROMIUM and PUPPETEER): new project → synthetic desktop drop of an MP4 onto Video 1 (landing marker shown first, imported and placed in one step), WAV refused on a video track (red marker, nothing imported), WAV dropped onto Audio 1, two files dropped into the media list, Add track, photo dragged from the media list onto Video 2, real mouse drag of a clip from Video 1 to Video 2, refused drag of a silent photo onto an audio track (no save), right-edge trim, track reorder by grip, Ctrl+Z and Ctrl+Shift+Z, split and mute from the keyboard, lower third, restart and reopen with an identical revision, export checked with ffprobe (1280×720, frame count equal to the cut, 48 kHz AAC). Then at 390×844 with real touch input: a swipe scrolls and moves nothing, press-hold-drag moves a clip, Undo, no sideways overflow.
- [ ] Simulated, not physical: desktop file drops are DragEvents carrying File objects made from the test media, because a headless browser has no file manager. Check a real drag from Dolphin or Files, a real phone and Firefox.
- [ ] The app mark was drawn without the reference image (the cloud machine couldn't reach esotericarchives.com). Compare web/seal.svg with Agrippa's seal and correct it.

# Sol-hosted mode (December 2026)

Lab, not physical devices: tests/sol/raycut_lab_test.go runs inside a Sol checkout (apv022/sol at f7fced5, internal/e2e) with real Sol daemons in one process over Sol's fake Tor transport: Homelab (host), Laptop and Phone (same person) and Outsider (another person).

- [x] raycut sol-app + Sol's own Host.Install put RayCut on Homelab; Sol started it on a unix socket. Sol's paired URL for Laptop matched raycut sol-origin exactly.
- [x] Through Laptop's daemon: the editor page, list (Hosted, Place Homelab), an edit saved to Homelab's project.json, a 100-byte range of an export (206), a thumbnail. Homelab's own browser origin works.
- [x] Refused: a wrong Origin from Laptop; Phone (a real paired device of the same person, left out of RayCut's device list) gets 403 for the page and the API; Outsider can't open it; a request on the socket without Sol's headers gets 403.
- [x] Headless Chromium on Laptop's paired-app origin under Sol's stricter Content-Security-Policy: the project page says the folders are on Homelab, the project opens, a synthetic file drop imports and places a clip through Sol, Undo works, no CSP violations. The editor no longer uses inline style attributes; RayCut's own CSP now matches Sol's (style-src 'self').
- [x] go test TestSolGate: Sol-Self, person, device, agent, origin, host and device-list rules.
- [ ] Not tested: real devices on separate networks, a phone browser (Sol runs paired UIs only on a non-Android host; an Android client's browser path is Sol's to verify on hardware), Sol's sign-in gate on a real install, and UI ports other than the ones the lab chose.

# Agents on the same cut (December 2026)

- [x] node tests/agents.mjs: in a workspace with two videos, an agent follows the skill with the real CLI: list picks "Morning walk", reads VIDEO.md, inspect and ffprobe the media, revise "agent tighter intro" (a second revise with the same name is refused), trim and title with Revision checks (an edit with a stale Revision is refused), validate, preview (640 px MP4), update VIDEO.md. project.json is byte-identical afterwards. validate names a missing media file. raycut skill matches the repository file. In headless Chromium the cut menu offers the revision, the editor shows its title, 3 s clip and the same revision hash, the main cut is still unchanged, Use as main cut copies it in and Undo restores the old main cut byte for byte.
- [ ] Not tested with a live Duet, Codex or Raygent session; the test plays the agent with the same commands.

# Projects and folders (December 2026)

- [x] go test TestLibrary: new-project layout, default folder change keeps the earlier folder listed, Done/Active touch only scratch/state.json, a moved project is refused until opened in place, browsing outside home is refused, hosted browsing outside the workspace is refused.
- [x] node tests/projects.mjs in headless Chromium with a fresh home folder whose path has a space: create a project and check every folder of the layout; Settings → Choose folder → Up twice (stops at home) → New folder SolDrive → New folder RayCut → Use this folder; config.json holds the new default and the old one; restart with no RAYCUT_ROOT and the default stuck; the earlier project is still listed and unmoved; a second project ("Evening, with spaces") lands in the new folder; search; Mark done hides it and writes scratch/state.json; Done tab; Restore to Active; move a project folder on disk, see it leave the list, reopen it with Open folder… with its cut and media intact; delete its media copy, see the missing-file banner and the export refusal name it, Relink… with the file chooser; restart, both projects listed; phone width fits.
- [ ] Not tested: a real SolDrive folder that is still syncing, network filesystems, two RayCut processes on one library.

# First Linux pass

Verified on Debian 13 amd64 with Go 1.27.5, FFmpeg/ffprobe 7.1.5 and headless Chromium 156.0.8078.79 in a fresh temporary HOME. All inputs are synthetic. No user footage, credentials or live user machines were used in tests.

- [x] go vet ./... and go test ./... passed. Three tests cover host/origin rejection, path and symlink denial, stale edits, deterministic undo/replay and timeline operations.
- [x] CGO_ENABLED=0 go build -trimpath . produced a static Linux executable. Ran the AGENTS.md edit sequence against a synthetic four-second MP4.
- [x] Chromium created Morning in the default root, imported three MP4s and WAV, reordered video to 0/2/1, added music at 35% with 0.4 s fades, animated FIRST LIGHT, renamed to First light, built and played preview, restarted the server, reopened from recent and exported. The reported MP4 existed in that project's exports directory. Removing the recent marker preserved the project and it reopened.
- [x] Saved example revision 1ef0466517041a638362eddacf208fab6044dfa9f0d9d4ae66c92854cfc845b5. ffprobe reported 1280×720 H.264, 25 fps, 150 frames, 6.000 s, AAC 48000 Hz 6.000 s. Decoded 220 Hz and 880 Hz sine amplitudes were 2902 and 1012. Bright title pixels at 0.80 s spanned x=167–412 (1438 pixels), at 2.64 s x=630–981 (4588 pixels).
- [x] CLI inspected the browser project and trimmed the second clip to 30 frames from source frame 5. Browser reload showed 1.2 s and the new revision. Preview measured 640×360, 130 frames, 5.200 s with matching AAC.
- [x] Created an external project with a PNG, opened it through the scoped server and exported 720×1280, 25 frames, 1.000 s with silent AAC. The JSON remained byte-identical and no default-root copy appeared.

Run python tests/verify.py to check the included MP4. The Python Playwright browser tests of this pass were replaced by the Node tests described under "Multitrack editor".

## Unverified / future work

- [ ] Exercise real cameras, variable frame rates, rotation metadata, non-Latin fonts, every accepted container, other Linux distributions and large projects.
- [ ] Test hostile local concurrent filesystem changes before considering shared workspaces. No independent security audit.
- [ ] Consider background previews, clip thumbnails and additional motion poses after review.

## Editor design and operating model

The person editing and the agent use the same versioned project, validated commands, undo history and FFmpeg render path. Keep the static Go binary and embedded vanilla UI. No chat pane, agent harness, extra skills or service integrations in RayCut.

The reference points are T3 Code's persistent project navigation and Raygent's quiet surfaces and readable type. Start with APV UI Kit's shell, toolbar, menus and reflow rules. Keep the transport and inspector next to the image, with a shared time ruler, zoom and three color-coded lanes underneath. Placement and width encode start and duration. Overlapping items stack. Right-click or choose Clip tools for the selected item. On narrow screens the library moves into a drawer, the ribbon wraps, the tracks scroll together and the inspector follows them. The question mark lists shortcuts. Never substitute the source still for a rendered preview without labeling it.

Use ~/Projects/RayCut by default, or deliberately choose a library with RAYCUT_ROOT or --root. An explicit project path stays where it is. Keep originals untouched and project-owned media, snippet ranges, history and exports together. References in project.json remain relative. Cache derived artwork in process memory. Never migrate or auto-sync projects on launch.

### Planned use, no deployment in this change

- Anchor and the laptop may run the same RayCut build against local, fully synchronized copies of a library, including a user-selected SolDrive folder. Finish syncing before opening on the other machine. Use one writer per cut. Save agent revisions in separate project folders before editing. Local revision checks and directory locks cannot reconcile edits across machines.
- Export renders on the device where the command runs. No worker queue or remote rendering protocol. Anchor listens on loopback only. Sol would share that port privately to APV's devices, without LAN/public binding or a second login. The sharing layer must preserve the local Host and same-origin protections. No Sol route, proxy or host change has been made or tested.
- One persistent Raygent Coder container on Anchor would mount the entire approved RayCut library. Reuse the cached Debian Workbox image and pull only when missing or explicitly updated. Coder works with FFmpeg, the RayCut CLI, JSON and AGENTS.md. Phone and laptop are Raygent clients. No silent fallback to a laptop worker. Regular chat with the existing Coder is a possible Raygent feature outside this editor.

### Redesign verification

- The comparison uses the previous master c03b2f0 and the new editor on the same flower footage. See evidence/before-desktop.png, after-desktop.png, before-phone.png, after-phone.png and tools-{desktop,phone}.png. The source is MDN's CC0 flower.mp4, cut into three four-second variations with an added synthetic tone.
- At the time, python tests/layout.py (since replaced) checked desktop right-click and phone Clip tools, split, undo, trim, export and reopening a CLI edit; both exports measured 1280×720, 275 frames, 11.000 seconds at 25 fps with 48 kHz AAC.
- Chromium at 1440×940 and touch emulation at 390×844. Additional ribbon and page overflow checks at 320×620, 360×740, 768×1024 and 844×390. No physical phone, other browser, SolDrive sync, Anchor, Raygent or remote sharing verified. The configured root was a local test directory only.

## Manual source updates

The canonical GitHub default branch is the trust boundary. The self-contained install.sh is embedded in managed builds and shared by first install and manual update. No release channel, automatic checks, Sol integration or elevation. See README for prerequisites and inspection instructions.

Run sh tests/update.sh from a clean committed checkout as a non-root Linux user. The test pipes the installer from a local file into sh, substitutes a fixture only at the Git transport boundary, compiles real binaries and checks current, different, offline, interrupted and broken-build paths. It also checks unsupported installs and compares project, media, history and settings bytes.
