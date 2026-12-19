# First Linux pass

Verified on Debian 13 amd64 with Go 1.27.5, FFmpeg/ffprobe 7.1.5 and headless Chromium 156.0.8078.79 in a fresh temporary HOME. All inputs are synthetic. No user footage, credentials or live user machines were used in tests.

- [x] go vet ./... and go test ./... passed. Three tests cover host/origin rejection, path and symlink denial, stale edits, deterministic undo/replay and timeline operations.
- [x] CGO_ENABLED=0 go build -trimpath . produced a static Linux executable. Ran the AGENTS.md edit sequence against a synthetic four-second MP4.
- [x] Chromium created Morning in the default root, imported three MP4s and WAV, reordered video to 0/2/1, added music at 35% with 0.4 s fades, animated FIRST LIGHT, renamed to First light, built and played preview, restarted the server, reopened from recent and exported. The reported MP4 existed in that project's exports directory. Removing the recent marker preserved the project and it reopened.
- [x] Saved example revision 1ef0466517041a638362eddacf208fab6044dfa9f0d9d4ae66c92854cfc845b5. ffprobe reported 1280×720 H.264, 25 fps, 150 frames, 6.000 s, AAC 48000 Hz 6.000 s. Decoded 220 Hz and 880 Hz sine amplitudes were 2902 and 1012. Bright title pixels at 0.80 s spanned x=167–412 (1438 pixels), at 2.64 s x=630–981 (4588 pixels).
- [x] CLI inspected the browser project and trimmed the second clip to 30 frames from source frame 5. Browser reload showed 1.2 s and the new revision. Preview measured 640×360, 130 frames, 5.200 s with matching AAC.
- [x] Created an external project with a PNG, opened it through the scoped server and exported 720×1280, 25 frames, 1.000 s with silent AAC. The JSON remained byte-identical and no default-root copy appeared.

Run python tests/verify.py to check the included MP4. Running python tests/browser.py requires Python Playwright and /usr/bin/chromium for QA only. It generates new inputs and refreshes the evidence files. Run it in a disposable checkout with the binary built. It leaves its test home under the system temporary directory for inspection.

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
- Run python tests/layout.py /path/to/flower.mp4 after building. It starts ./raycut with a fresh HOME and a test RAYCUT_ROOT, creates a project, imports the clips and WAV, adds a lower third, renders and plays the preview, then restarts the app for touch testing. It checks both desktop right-click and phone Clip tools, split, undo, trim, export and reopening a CLI edit. The phone pass also imports an additional audio file. Both exports measured 1280×720, 275 frames, 11.000 seconds at 25 fps with 48 kHz AAC. The desktop pass checks keyboard undo and reordering.
- Chromium at 1440×940 and touch emulation at 390×844. Additional ribbon and page overflow checks at 320×620, 360×740, 768×1024 and 844×390. No physical phone, other browser, SolDrive sync, Anchor, Raygent or remote sharing verified. The configured root was a local test directory only.

## Manual source updates

The canonical GitHub default branch is the trust boundary. The self-contained install.sh is embedded in managed builds and shared by first install and manual update. No release channel, automatic checks, Sol integration or elevation. See README for prerequisites and inspection instructions.

Run sh tests/update.sh from a clean committed checkout as a non-root Linux user. The test pipes the installer from a local file into sh, substitutes a fixture only at the Git transport boundary, compiles real binaries and checks current, different, offline, interrupted and broken-build paths. It also checks unsupported installs and compares project, media, history and settings bytes.
