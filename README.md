# RayCut

A small Linux video editor for a person and a terminal agent working on the same cut. The Go binary embeds the browser editor. Rendering runs locally with FFmpeg and ffprobe. No application server outside your machine, JavaScript toolchain, sign-in, analytics or AI service.

![RayCut editing an animated lower third](evidence/after-desktop.png)

## Install from source on Linux

RayCut is standalone. The installer and manual updater trust the current default branch of [apv022/raycut](https://github.com/apv022/raycut) over HTTPS. This is a moving source branch without signed release verification. A change to that branch can change the code you run. There are no prebuilt downloads or automatic update checks.

Use a regular user account with a physical, writable home directory and a trusted PATH of absolute directories. Install Git with HTTPS support, curl, Go 1.23 or newer, /bin/sh, GNU coreutils, flock (util-linux), FFmpeg and ffprobe. Linux procfs must be mounted. For rendering, FFmpeg needs libx264, AAC, drawtext, fontconfig and a Sans font. For the editor use a modern browser with H.264/AAC playback. The CLI works without a browser.

First install, from Bash with pipeline failure reporting enabled:

```bash
set -o pipefail
curl -fsSL https://raw.githubusercontent.com/apv022/raycut/refs/heads/master/install.sh | sh
export PATH="$HOME/.local/bin:$PATH"
raycut --version
raycut
```

To review the installer first, run these from an empty directory instead of piping to sh. Review the fetched script before running the last command. The script fetches the current default branch independently, so the source can advance after review.

```sh
curl -fsSL https://raw.githubusercontent.com/apv022/raycut/refs/heads/master/install.sh -o install.sh
less install.sh
sh install.sh
```

The installer creates ~/.local/bin/raycut and leaves shell profiles alone. It refuses to replace any existing entry. If another raycut is on PATH, use the absolute path below. Continue to update distro packages with their package manager and custom builds with their original build process.

```sh
"$HOME/.local/bin/raycut" update --check
"$HOME/.local/bin/raycut" update
```

Both commands print the full installed and fetched commit IDs. The check fetches Git metadata and source objects without building or replacing the binary. Update reuses the embedded installer, fetches the canonical HEAD again, and skips an identical commit. A different HEAD is trusted even after a branch rewind. Git URL rewrites, local checkout state, custom refs, hooks and Go toolchain downloads are disabled for this path. Build and version checks happen in a temporary directory beside the executable. The final rename is atomic. A failure before that point leaves the old executable in place. Restart a running editor to use the new binary. Updates never open your project library, change configuration or require sudo.

## First cut

Run the installed raycut command. For a separate unmanaged development build from an existing checkout, use the following commands.

```sh
CGO_ENABLED=0 go build -trimpath -o raycut .
./raycut
```

Open the printed 127.0.0.1 URL. Create a project, import files, then choose **+ Video** on each video or photo in order. **+ Music** adds sound from an audio file or a video's audio track. Select timeline items to edit them. **Apply** saves inspector values. Split and move operate on the last saved values. Add a lower third, set the text and adjust the two poses. Choose **Preview** and scrub the rendered movie. A source still shows only the start frame of the current clip until you render. **Export MP4** writes a fresh file. Choose **File → Folder & exports** to download or see its location. Stop the server with Ctrl+C.

Video clips play consecutively, fitted with black padding. Still images initially last three seconds. Music and titles use absolute start times and may overlap. The video sequence determines output duration. Trim longer music to the sequence length before applying an end fade. Audio gain is additive and can clip. Fades apply at both ends of each source clip. All times snap to 25 fps. X and Y interpolate across the available space after subtracting the text size. Keep titles short to avoid clipping. Preview uses the same composition at half resolution, with small font rounding differences.

## Timeline and clip tools

Click or tap the ruler to seek. Drag on the ruler to scrub a rendered preview. Select a clip, then use **Clip tools**, or right-click directly at the desired cut. Split needs a point inside the selected clip. Zoom with **+** and **−**, scroll the tracks horizontally and choose **Fit** to reset. The time display reads minutes, seconds and frames. Each video strip repeats its first trimmed frame. Waveforms show source audio for music clips up to five minutes. Artwork stays in memory. Previews are saved movies, available again when reopening the same revision.

Press **?** for shortcuts. Space plays or pauses, arrows step frames, S splits, Alt+arrows reorder, Shift+D duplicates, M toggles between mute and full volume, Delete removes, Ctrl+Z undoes. Use the inspector to position music by start time. Reordering Music changes list order only. On narrow screens open the top-left menu for projects and media, tap a clip and choose **Clip tools → Edit properties** to jump to the inspector.

[Desktop before](evidence/before-desktop.png) · [Desktop after](evidence/after-desktop.png) · [Phone before](evidence/before-phone.png) · [Phone after](evidence/after-phone.png) · [Touch tools](evidence/tools-phone.png)

## Folders and commands

```sh
./raycut create Sunrise
./raycut list
./raycut "$HOME/Projects/RayCut/Sunrise" open
./raycut "$HOME/Projects/RayCut/Sunrise" rename "First light"
./raycut --root "$HOME/Films" create Draft
./raycut --root "$HOME/Films" Draft inspect
./raycut --root "$HOME/Films" serve
./raycut ./example serve
./raycut ./example inspect
./raycut ./example preview
./raycut ./example export
```

With no selection the root is ~/Projects/RayCut. Set RAYCUT_ROOT for a different local library, including a locally available SolDrive folder. The --root flag overrides that setting. Explicit project paths still work independently. To open an existing project anywhere in place, pass its explicit folder and serve. This limits the browser to that one project. The open command returns JSON and marks the project recent. Inspect reads without marking. Recent is a set of shortcuts, not a chronological log. Remove from recent clears only scratch/recent. Rename changes the display name only. Invalid project folders are omitted from the list. Inspect the explicit path to diagnose problems.

Each folder holds project.json (v1), media/ (hash-named copies), exports/ (previews and final movies) and scratch/ (history and temporary files). Keep scratch/ for undo. No automatic cleanup. Edit and render commands return JSON with Revision and absolute Output for movies. The revision hashes the canonical document including its parent snapshot, independent of clock and location. Movie filenames include the revision prefix and a unique suffix. Binary output may differ across fonts and encoder builds. [Agent commands](AGENTS.md) cover the edit schema.

## Scope and trust

Use a private, locally owned folder and trusted media. The server binds to IPv4 loopback, checks Host and browser origin and accepts file bytes only via explicit upload. It has no authentication against other local processes. Do not proxy it or allow other users to change files while it runs. Regular-file and symlink checks assume no concurrent malicious filesystem swaps. FFmpeg is a native decoder without a separate sandbox. Update it regularly. Inputs use fixed demuxers and project-local hash filenames. Titles use literal text files with expansion disabled. Imported content cannot supply filter expressions.

MP4/MOV/WebM, PNG/JPEG and WAV/MP3/M4A are accepted subject to decoder support. Limit 1 GiB per file, 128 assets, 64 combined clips, 16 titles, one hour output and 15 minutes per FFmpeg process. Export is H.264/AAC 1280×720 or 720×1280. Rendering blocks edits. Preview rebuilds on request. Refresh and reopen after a CLI edit. A stale browser save returns a conflict. This first version supports two-pose linear or smoothstep titles. It does not execute arbitrary HTML, CSS or JavaScript compositions, animate footage, record the screen or support multicamera editing.

## Design references

[HyperFrames](https://github.com/heygen-com/hyperframes/blob/main/packages/core/src/runtime/previewSeek.ts) inspired seeking to an absolute composition time. [SceneFlow](https://github.com/pitso4u/SceneFlow/blob/main/index.html) informed the vanilla timeline inspector. [Inkstone](https://github.com/RasputinKaiser/inkstone) informed the shared edit document, history and revision receipts. [vflow](https://github.com/nerveband/vflow) informed post-render probing. [Vikado](https://github.com/koneb71/vikado) informed compiling bounded keyframes to FFmpeg expressions. [shotcut-mcp](https://github.com/NoBanks/shotcut-mcp) inspired handing an editable project back after agent edits. These six projects are design references only. RayCut's shell also draws on T3 Code and Raygent. The local web/kit subset comes from [APV UI Kit v1](https://github.com/apv022/ui-kit/tree/4d00d0a2aae6a279055fbf35d90256897950159c/ui), © 2026 APV, [MIT](web/kit/LICENSE). It includes tokens, reset, base, layout, action and overlay styles, the toolbar rule, selected icons and the menu module. The redesign screenshots use [MDN's CC0 flower clip](https://interactive-examples.mdn.mozilla.net/media/cc0-videos/flower.mp4). The saved example remains synthetic.

See [test results and limits](TASKS.md), [Projects](evidence/projects.png), [the CLI edit](evidence/cli-edit.png) and [the exported sample](evidence/morning.mp4).
