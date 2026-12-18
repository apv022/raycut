# RayCut

A small Linux video editor for a person and a terminal agent working on the same cut. The Go binary embeds the browser editor. Rendering runs locally with FFmpeg and ffprobe. No application server outside your machine, JavaScript toolchain, sign-in, analytics or AI service.

![RayCut editing an animated lower third](evidence/editor.png)

## First cut

Use Go 1.23+ to build. Install FFmpeg and ffprobe on PATH with libx264, AAC, drawtext, fontconfig and a working Sans font. Use a browser with H.264/AAC playback.

```sh
CGO_ENABLED=0 go build -trimpath -o raycut .
./raycut
```

Open the printed 127.0.0.1 URL. Create a project, import files, then choose **+ Video** on each video or photo in order. **+ Music** adds sound from an audio file or a video's audio track. Select timeline items to edit them. **Apply** saves inspector values. Split and move operate on the last saved values. Add a lower third, set the text and adjust the two poses. Choose **Build preview** and scrub the rendered movie. **Export MP4** writes a fresh file. Expand Files to download or see its location. Stop the server with Ctrl+C.

Video clips play consecutively, fitted with black padding. Still images initially last three seconds. Music and titles use absolute start times and may overlap. The video sequence determines output duration. Trim longer music to the sequence length before applying an end fade. Audio gain is additive and can clip. Fades apply at both ends of each source clip. All times snap to 25 fps. X and Y interpolate across the available space after subtracting the text size. Keep titles short to avoid clipping. Preview uses the same composition at half resolution, with small font rounding differences.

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

With no selection the root is ~/Projects/RayCut. Use --root for another physical directory at launch. To open an existing project anywhere in place, pass its explicit folder and serve. This limits the browser to that one project. The open command returns JSON and marks the project recent. Inspect reads without marking. Recent is a set of shortcuts, not a chronological log. Remove from recent clears only scratch/recent. Rename changes the display name only. Invalid project folders are omitted from the list. Inspect the explicit path to diagnose problems.

Each folder holds project.json (v1), media/ (hash-named copies), exports/ (previews and final movies) and scratch/ (history and temporary files). Keep scratch/ for undo. No automatic cleanup. Edit and render commands return JSON with Revision and absolute Output for movies. The revision hashes the canonical document including its parent snapshot, independent of clock and location. Movie filenames include the revision prefix and a unique suffix. Binary output may differ across fonts and encoder builds. [Agent commands](AGENTS.md) cover the edit schema.

## Scope and trust

Use a private, locally owned folder and trusted media. The server binds to IPv4 loopback, checks Host and browser origin and accepts file bytes only via explicit upload. It has no authentication against other local processes. Do not proxy it or allow other users to change files while it runs. Regular-file and symlink checks assume no concurrent malicious filesystem swaps. FFmpeg is a native decoder without a separate sandbox. Update it regularly. Inputs use fixed demuxers and project-local hash filenames. Titles use literal text files with expansion disabled. Imported content cannot supply filter expressions.

MP4/MOV/WebM, PNG/JPEG and WAV/MP3/M4A are accepted subject to decoder support. Limit 1 GiB per file, 128 assets, 64 combined clips, 16 titles, one hour output and 15 minutes per FFmpeg process. Export is H.264/AAC 1280×720 or 720×1280. Rendering blocks edits. Preview rebuilds on request. Refresh and reopen after a CLI edit. A stale browser save returns a conflict. This first version supports two-pose linear or smoothstep titles. It does not execute arbitrary HTML, CSS or JavaScript compositions, animate footage, record the screen or support multicamera editing.

## Design references

[HyperFrames](https://github.com/heygen-com/hyperframes/blob/main/packages/core/src/runtime/previewSeek.ts) inspired seeking to an absolute composition time. [SceneFlow](https://github.com/pitso4u/SceneFlow/blob/main/index.html) informed the vanilla timeline inspector. [Inkstone](https://github.com/RasputinKaiser/inkstone) informed the shared edit document, history and revision receipts. [vflow](https://github.com/nerveband/vflow) informed post-render probing. [Vikado](https://github.com/koneb71/vikado) informed compiling bounded keyframes to FFmpeg expressions. [shotcut-mcp](https://github.com/NoBanks/shotcut-mcp) inspired handing an editable project back after agent edits. These are design references only. RayCut uses original code and synthetic media.

See [test results and limits](TASKS.md), [Projects](evidence/projects.png), [the CLI edit](evidence/cli-edit.png) and [the exported sample](evidence/morning.mp4).
