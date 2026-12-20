# RayCut

A small Linux video editor for a person and a terminal agent working on the same cut. The Go binary embeds the browser editor. Rendering runs locally with FFmpeg and ffprobe. No application server outside your machine, JavaScript toolchain, sign-in, analytics or AI service.

![RayCut with two video tracks, an audio track and a lower third](evidence/editor-desktop.png)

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

Open the printed 127.0.0.1 URL and create a project. Drop footage from your file manager straight onto a track: RayCut imports it and places it where the drop marker shows, in one undoable step. Drop it on the media list instead to import without placing, or use **Import**. Drag items from the media list onto a track, or choose **＋ Add** to place one at the playhead. Add a **Title** or **Lower third**, choose **Preview** to render and scrub, and **Export MP4** for the finished file. **File → Folder & exports** shows where it went.

## Timeline

The timeline has a Titles row and any number of video and audio tracks (**＋ Track**). The top video track covers the ones below it, gaps render black, and the sound of every unmuted clip is mixed. Each track header has a grip to drag it up or down, a mute button (on a video track it also hides the picture) and a menu to move, rename or remove an empty track.

- **Move:** drag a clip along its track or onto another compatible track. Pictures go on video tracks, sound on audio tracks; a video with sound may also sit on an audio track for its sound alone. The dashed marker shows where it will land and snaps to the playhead, the start and other cuts. A red marker means the drop is refused and nothing changes.
- **Trim:** drag either edge of a clip or title.
- **Split, volume and the rest:** select a clip, then use **Clip tools**, right-click it, or the keys below. The inspector edits exact start, source in, duration, volume, fade and track, and the text and motion of titles.
- **Undo and redo:** each drag, drop or button press is one step. **Undo**, **Redo**, Ctrl+Z and Ctrl+Shift+Z (or Ctrl+Y).
- **Touch:** a swipe scrolls the timeline and never moves a clip. Press and hold a clip, then drag it.

Press **?** for every shortcut. Space plays or pauses, arrows step frames, S splits, [ and ] trim the selected clip's start or end to the playhead, Alt+←/→ nudge it a second, Alt+↑/↓ move it to the next compatible track, Alt+Shift+↑/↓ move its track, Shift+D duplicates, M toggles mute, Delete removes. The source still under the player shows the top visible clip at the playhead and is labelled as not a render. All times snap to 25 fps.

If a project's media file is missing, for example because a synced folder hasn't finished downloading, the editor names the file, shows where RayCut expects it (media/…), and offers **Relink…** to choose a copy. Rendering refuses until every clip it uses is present.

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

Each folder holds project.json, media/ (hash-named copies), exports/ (previews and final movies) and scratch/ (history and temporary files). Keep scratch/ for undo. No automatic cleanup. Edit and render commands return JSON with Revision and absolute Output for movies. The revision hashes the canonical document including its parent snapshot, independent of clock and location. Movie filenames include the revision prefix and a unique suffix. Binary output may differ across fonts and encoder builds. [Agent commands](AGENTS.md) cover the edit schema.

## Project format

project.json is version 2: tracks in order (the first is drawn on top), clips with absolute start times in frames, titles and assets. Projects saved by earlier RayCut builds (version 1, one video sequence and one music list) open unchanged. They are converted in memory, and the file is rewritten as version 2 only when you save an edit; the original bytes stay in scratch/ beside the undo history.

## Scope and trust

Use a private, locally owned folder and trusted media. The server binds to IPv4 loopback, checks Host and browser origin and accepts file bytes only via explicit upload. It has no authentication against other local processes. Do not proxy it or allow other users to change files while it runs. Regular-file and symlink checks assume no concurrent malicious filesystem swaps. FFmpeg is a native decoder without a separate sandbox. Update it regularly. Inputs use fixed demuxers and project-local hash filenames. Titles use literal text files with expansion disabled. Imported content cannot supply filter expressions.

MP4/MOV/WebM, PNG/JPEG and WAV/MP3/M4A are accepted subject to decoder support. Limit 1 GiB per file, 256 assets, 16 tracks, 256 clips, 32 titles, one hour output and 15 minutes per FFmpeg process. Export is H.264/AAC 1280×720 or 720×1280. Rendering blocks edits. Preview rebuilds on request. Refresh and reopen after a CLI edit. A stale browser save returns a conflict. Titles have two poses with linear or smoothstep easing. Video tracks composite full frame; there is no picture-in-picture, transitions, footage animation, screen recording or arbitrary HTML, CSS or JavaScript composition.

## Design references

[HyperFrames](https://github.com/heygen-com/hyperframes/blob/main/packages/core/src/runtime/previewSeek.ts) inspired seeking to an absolute composition time. [SceneFlow](https://github.com/pitso4u/SceneFlow/blob/main/index.html) informed the vanilla timeline inspector. [Inkstone](https://github.com/RasputinKaiser/inkstone) informed the shared edit document, history and revision receipts. [vflow](https://github.com/nerveband/vflow) informed post-render probing. [Vikado](https://github.com/koneb71/vikado) informed compiling bounded keyframes to FFmpeg expressions. [shotcut-mcp](https://github.com/NoBanks/shotcut-mcp) inspired handing an editable project back after agent edits. These six projects are design references only. RayCut's shell also draws on T3 Code and Raygent. The app mark is a line drawing after the Seal of Mercury in Agrippa's *Three Books of Occult Philosophy* (book II), web/seal.svg, with a reduced 16 px favicon in web/seal-small.svg. The local web/kit subset comes from [APV UI Kit v1](https://github.com/apv022/ui-kit/tree/4d00d0a2aae6a279055fbf35d90256897950159c/ui), © 2026 APV, [MIT](web/kit/LICENSE). It includes tokens, reset, base, layout, action and overlay styles, the toolbar rule, selected icons and the menu module. The redesign screenshots use [MDN's CC0 flower clip](https://interactive-examples.mdn.mozilla.net/media/cc0-videos/flower.mp4). The saved example remains synthetic.

See [test results and limits](TASKS.md), [Projects](evidence/projects.png), [the CLI edit](evidence/cli-edit.png) and [the exported sample](evidence/morning.mp4).
