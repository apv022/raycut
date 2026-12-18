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
