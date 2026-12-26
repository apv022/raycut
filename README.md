# RayCut

A small Linux video editor for a person and a terminal agent working on the same cut. The Go binary embeds the browser editor. Rendering runs locally with FFmpeg and ffprobe. No application server outside your machine, JavaScript toolchain, sign-in, analytics or AI service.

**Start here:** [Install from source](#install-from-source-on-linux), [make a first cut](#first-cut), or [open your editor from another paired Sol device](#open-it-from-your-other-devices-over-sol). RayCut keeps the project JSON and media in a folder you own; it doesn't include a model provider or upload your cut on your behalf.

![RayCut with two video tracks, an audio track and a lower third](evidence/studio.png)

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

## Produce a local batch

Choose **Produce** beside the monitor. Record the script, shots and cited claims in
**Brief**. In **Sources**, review the origin, rights, consent and AI disclosure of each
used asset. Save each record separately. **Captions** accepts a local SRT or WebVTT,
with one line per cue after import. Check the words, source frame ranges and highlights.
Click a caption on the timeline to edit it. Insert a source cue at the playhead or
split a selected clip at the cue start. Cuts and trims remap the caption intervals.

**Reframe & color** in the inspector adjusts individual clips. For a graphic or
picture-in-picture, place it on a higher track, set inset size to a fraction of the
frame and position it with X/Y. **Safe** shows a 10% margin on the master canvas.
Check the rendered variants separately for platform controls and text fit.

In **Delivery**, select destinations, open each row to set the focal point, caption
burn, poster frame and optional normalization, then save. Review the saved cut and
destinations before starting the batch. YouTube uses 1280×720, square uses 1080×1080
and Shorts, TikTok, Reels and Spotlight use 720×1280. A clip-specific fill overrides
destination focus. Existing master exports are never replaced. Jobs encode sequentially
within the project while editing continues. Reopen Produce for progress or cancellation.
Retry repeats the whole batch from the same revision, keeping completed files.

**Files & exports** includes each destination MP4, a JPEG, JSON QA report and, when
cues are present, SRT and VTT. QA decodes the movie, verifies dimensions, checks
duration and audio, and measures EBU loudness and peaks. Batch output requires FFmpeg
with ebur128, volumedetect, MJPEG and optionally loudnorm. Normalization targets −16 LUFS
and −1.5 dBTP. Peak warnings flag a possible overload. Review the result by ear and eye.
Burning supports 256 cue intersections. Long lines and simultaneous captions may overlap.
All unmuted tracks contribute captions. Keep duplicate speech off secondary tracks.

### Optional local speech and preview acceleration

Open **Produce → Captions** and select a source with sound. **Transcribe locally** runs
a cancellable job. Leave the sheet open for the result. Review the machine draft,
correct names and frame ranges, and choose **Save captions** to replace existing cues.
Close the sheet to discard unsaved changes. Undo restores the previous captions.
Local job records can contain private transcript text and stay under scratch/.

For Whisper, set these variables on the computer running RayCut before starting the
editor or CLI. Supply trusted, regular local files that you already have permission to use.
RayCut never downloads a model or runs an executable named by a project.

```sh
export RAYCUT_STT=whisper
export RAYCUT_WHISPER_BIN=/absolute/path/to/whisper-cli
export RAYCUT_WHISPER_MODEL=/absolute/path/to/ggml-tiny.en.bin
# Optional vocabulary hint, up to 512 bytes
export RAYCUT_WHISPER_PROMPT='RayCut, APV, FFmpeg'
raycut
```

Tested with whisper.cpp v1.7.6 and Tiny English, CPU only, four threads.
English is the CLI default. FFmpeg extracts 16 kHz mono PCM to a temporary file.
Allow about 115 MB for an hour of speech. Each subprocess has a 15-minute timeout.
A vocabulary hint can bias recognition. Always check the words against the audio.
See the [draft editor](evidence/speech.png) and [benchmark](tests/speech.py).

The optional CLI commands `raycut PROJECT silence INDEX` and `raycut PROJECT transcribe INDEX`
analyze a local audio-bearing source up to one hour. Silence uses −40 dB and 350 ms.
For the older PocketSphinx adapter leave RAYCUT_STT unset or choose sphinx. It requires
FFmpeg's asr filter and RAYCUT_SPHINX_MODEL set to a local absolute directory
containing en-us/, cmudict-en-us.dict and en-us.lm.bin, without spaces.
Other speech engines can supply SRT, WebVTT or timed JSON cues through the
[production API](skills/raycut-video/SKILL.md#production-proposals-api-1).

For slow video sources choose **Produce → Sources → Build proxy**.
Keep that sheet open for progress and cancellation. Rebuild Preview when ready.
The [proxy controls](evidence/proxy.png) also clear the project's cached proxies.
The editor uses a 25 fps H.264 copy up to 640 pixels on the longer edge with AAC
when the source has sound. Only preview renders use proxies. The source still,
transcription, master and deliveries use originals. Cached files live under scratch/.
The key includes a recipe version and the original's content-addressed filename.
Edits reuse unchanged source proxies. Relinking different contents changes the key.
RayCut checks source and proxy hashes and falls back to the original on cache damage.
Previously rendered preview movies are separate exports and remain on disk.

Limits are one hour per video, 128 MiB per proxy and 512 MiB of proxy files per
project. A build reserves 256 MiB free at its initial space check. Clear proxies
before retrying a full cache. Very long or detailed clips may exceed the per-file
limit. The [benchmark](tests/proxy.py) compares three previews each way, tests
corruption and cancellation, and checks original export fidelity.

Run `raycut capabilities` for wire types, presets and limits. In the local CLI the user
and agent share OS privileges. Approval records are attestations, not identity checks.
Give an agent filesystem access only to the intended workspace. Keep private notes
and media out of public repositories. New projects ignore assets/, media/, scratch/
and exports/. Check existing ignore files before staging anything. Project JSON includes
source and review notes.

## Timeline

The timeline has a Titles row and any number of video and audio tracks (**＋ Track**). The top video track covers the ones below it, gaps render black, and the sound of every unmuted clip is mixed. Each track header has a grip to drag it up or down, a mute button (on a video track it also hides the picture) and a menu to move, rename or remove an empty track.

- **Move:** drag a clip along its track or onto another compatible track. Pictures go on video tracks, sound on audio tracks; a video with sound may also sit on an audio track for its sound alone. The dashed marker shows where it will land and snaps to the playhead, the start and other cuts. A red marker means the drop is refused and nothing changes.
- **Trim:** drag either edge of a clip or title.
- **Split, volume and the rest:** select a clip, then use **Clip tools**, right-click it, or the keys below. The inspector edits exact start, source in, duration, volume, fade and track, and the text and motion of titles.
- **Undo and redo:** each drag, drop or button press is one step. **Undo**, **Redo**, Ctrl+Z and Ctrl+Shift+Z (or Ctrl+Y).
- **Touch:** a swipe scrolls the timeline and never moves a clip. Press and hold a clip, then drag it.

Press **?** for every shortcut. Space plays or pauses, arrows step frames, S splits, [ and ] trim the selected clip's start or end to the playhead, Alt+←/→ nudge it a second, Alt+↑/↓ move it to the next compatible track, Alt+Shift+↑/↓ move its track, Shift+D duplicates, M toggles mute, Delete removes. The source still under the player shows the top visible clip at the playhead and is labelled as not a render. All times snap to 25 fps.

If a project's media file is missing, for example because a synced folder hasn't finished downloading, the editor names the file, shows where RayCut expects it (media/…), and offers **Relink…** to choose a copy. Rendering refuses until every clip it uses is present.

## Projects and folders

The Projects page lists **Active** and **Done** videos, recent ones first, with search. **Mark done** takes a finished video off the active list without moving or deleting anything; **Restore to Active** brings it back. The state lives in the project folder (scratch/state.json), so it travels with the folder. Projects from earlier builds have no such file and count as Active.

**Settings → Default project folder** picks where new projects are created, with a folder picker that can also make folders. The choice is saved in ~/.config/raycut/config.json and survives restarts. Changing it moves nothing: projects in earlier default folders stay where they are and stay listed. **Open folder…** opens a project that lives anywhere else in place, for example one you moved by hand, and remembers it. The picker stays inside your home folder and your project folders.

Each video is one self-contained folder:

```
My Video/
  project.json    the editable cut (RayCut keeps it valid)
  VIDEO.md        brief, decisions, latest revision and preview, next step
  script/         drafts
  research/       sources and claim checks
  assets/         graphics and references
  media/          hash-named copies of imported clips and audio; originals stay untouched
  exports/        previews and final renders
  revisions/      separate cuts, made by agents or by hand
  scratch/        undo history, Done state, temporary files
  .gitignore      keeps media/, exports/ and scratch/ out of Git
```

New projects get all of it. Existing projects are never given new folders or migrated; RayCut uses what is there. Paths inside project.json are relative, so a project keeps working after a move.

```sh
raycut config                                 # where projects go and why
raycut --root "$HOME/Films" create Sunrise     # one-off folder, leaves settings alone
raycut "$HOME/Films/Sunrise" open
raycut "$HOME/Films/Sunrise" done              # or active
raycut --root "$HOME/Films" list
raycut "$HOME/Films/Sunrise" serve             # serve only this project
```

To change the default for future projects, use **Settings → Default project folder** or run `raycut config root "$HOME/SolDrive/RayCut"`. Existing projects stay where you created them.

The default folder is chosen in this order: --root, then RAYCUT_ROOT, then the saved setting, then ~/Projects/RayCut. Commands return JSON. Edit and render commands return the Revision and the absolute Output of movies. The revision hashes the canonical document including its parent snapshot, independent of clock and location. [Agent commands](skills/raycut-video/SKILL.md) cover the edit schema.

## Open it from your other devices over Sol

Standalone, RayCut serves only 127.0.0.1 on the machine it runs on (`raycut serve --port 8484` gives a stable local address). To edit projects on one machine, for example a HomeServer, from a paired Laptop or phone, run it as a Sol app on the host. Sol carries the editor to your own devices over their authenticated device sessions, so there is no SSH tunnel, no public router port and nothing listening on the LAN. RayCut accepts only requests Sol vouches for as one of your own devices (Sol-Self), only from the app origins you assign, and, if you list them, only from chosen device IDs. Viewing, editing, uploads, thumbnails and renders all go through that check. Requests that skip Sol, come from a contact or an agent key, or carry another origin are refused.

On HomeServer (use your actual device ID):

```sh
raycut sol-app ~/raycut-sol-app          # app.json (paired_ui) and a run script for this binary
sol app install ~/raycut-sol-app
sol do sol.devices.list                  # device IDs
raycut sol-origin HOST_DEVICE_ID         # origins on the host and paired devices
```

Then add a Sol section to `~/.config/raycut/config.json` on the host and restart the app (`sol app install` again does it). Replace the example absolute paths, origins, device IDs and label below with your own; retain other settings:

```json
{
  "Root": "/home/example/SolDrive/RayCut",
  "Workspaces": ["/home/example/SolDrive/RayCut"],
  "Sol": {
    "Origins": ["http://raycut.localhost:7777", "http://raycut.<label>.paired-app.localhost:7777"],
    "Devices": ["HOST_DEVICE_ID", "LAPTOP_DEVICE_ID", "PHONE_DEVICE_ID"],
    "Place": "HomeServer"
  }
}
```

sol-origin assumes Sol's usual UI port 7777; pass the port as a second argument if a device uses another. Each device opens RayCut from its Sol Apps list (for example RayCut · HomeServer), at the assigned paired origin. In the editor the project folders are labelled as folders on that host, and the folder picker only browses the Workspaces. Renders run on the host. Without a Sol section RayCut refuses to start in this mode rather than guess.

### Named HTTPS app links

If Sol assigns a link such as `https://raycut.apps.homelab.sol`, **append that exact origin** to the existing `Sol.Origins` array on the host. Keep the localhost entries, device IDs and other settings. Use the lowercase origin only, without a slash, port or path. A different device label, including a long fallback name, needs its own entry. Only add addresses that Sol assigned to this app.

Sol 0.3.27 passes the browser origin over the authenticated peer route. It does not supply a separate trusted alias to RayCut. The host cannot infer it from the display name or device ID. A missing entry can leave the header visible while the editor module and project list are refused. The standalone server remains loopback-only.

For an existing source installation, run `"$HOME/.local/bin/raycut" update` on the host first. Edit `${XDG_CONFIG_HOME:-$HOME/.config}/raycut/config.json` as above, then regenerate and reinstall the launcher to restart the hosted process:

```sh
"$HOME/.local/bin/raycut" sol-app "$HOME/raycut-sol-app" &&
sol app install "$HOME/raycut-sol-app"
```

Reload the assigned link on the other device. No changes to Sol, device permissions or the project folder are required.

## Agents on the same cut

Agents (Duet, Codex, Raygent or any terminal agent) work on the same project folders through the CLI. The project JSON is the source of truth; FFmpeg only inspects and renders. The [raycut-video skill](skills/raycut-video/SKILL.md) is the workflow: pick the project with `raycut list`, read VIDEO.md, `raycut PROJECT revise NAME` for a separate revision, edit it with `raycut --cut NAME PROJECT edit JSON`, `validate`, `preview`, and note the revision and preview in VIDEO.md. Edits carry the revision they were based on, so a change made meanwhile is refused instead of overwritten. In the editor the cut menu lists revisions; open one to review it and choose **Use as main cut** if you want it (the old main cut stays in undo). `raycut skill` prints the skill that matches the installed binary.

## Project format

project.json is version 2: tracks in order (the first is drawn on top), clips with absolute start times in frames, titles and assets. Projects saved by earlier RayCut builds (version 1, one video sequence and one music list) open unchanged. They are converted in memory, and the file is rewritten as version 2 only when you save an edit; the original bytes stay in scratch/ beside the undo history.

## Scope and trust

Use a private, locally owned folder and trusted media. The server binds to IPv4 loopback, checks Host and browser origin and accepts file bytes only via explicit upload. It has no authentication against other local processes. Do not proxy it or allow other users to change files while it runs. Regular-file and symlink checks assume no concurrent malicious filesystem swaps. FFmpeg is a native decoder without a separate sandbox. Update it regularly. Inputs use fixed demuxers and project-local hash filenames. Titles use literal text files with expansion disabled. Imported content cannot supply filter expressions.

MP4/MOV/WebM, PNG/JPEG and WAV/MP3/M4A are accepted subject to decoder support. Limit 1 GiB per file, 256 assets, 16 tracks, 256 clips, 32 titles, one hour output and 15 minutes per FFmpeg process. Export is H.264/AAC 1280×720 or 720×1280. Direct preview and master export block edits. Delivery jobs run separately. Preview rebuilds on request. Refresh and reopen after a CLI edit. A stale browser save returns a conflict. Titles have two poses with linear or smoothstep easing. Video tracks support full frame and static insets. There are no transitions, footage animation, screen recording or arbitrary HTML, CSS or JavaScript composition.

## Design references

[HyperFrames](https://github.com/heygen-com/hyperframes/blob/main/packages/core/src/runtime/previewSeek.ts) inspired seeking to an absolute composition time. [SceneFlow](https://github.com/pitso4u/SceneFlow/blob/main/index.html) informed the vanilla timeline inspector. [Inkstone](https://github.com/RasputinKaiser/inkstone) informed the shared edit document, history and revision receipts. [vflow](https://github.com/nerveband/vflow) informed post-render probing. [Vikado](https://github.com/koneb71/vikado) informed compiling bounded keyframes to FFmpeg expressions. [shotcut-mcp](https://github.com/NoBanks/shotcut-mcp) inspired handing an editable project back after agent edits. These six projects are design references only. RayCut's shell also draws on T3 Code and Raygent. The app mark is a line drawing after the Seal of Mercury in Agrippa's *Three Books of Occult Philosophy* (book II), web/seal.svg, with a reduced 16 px favicon in web/seal-small.svg. The local web/kit subset comes from [APV UI Kit v1.1](https://github.com/apv022/ui-kit/tree/2571d567287c17d2cf32a00c1a52cc98c1f07747/ui), © 2026 APV, [MIT](web/kit/LICENSE). It includes the bundled stylesheet, selected icons and the menu module. The redesign screenshots use [MDN's CC0 flower clip](https://interactive-examples.mdn.mozilla.net/media/cc0-videos/flower.mp4). The saved example remains synthetic.

See [test results and limits](TASKS.md), [Projects](evidence/projects.png), [the CLI edit](evidence/cli-edit.png) and [the exported sample](evidence/morning.mp4).

## License

RayCut is licensed under the [GNU Affero General Public License v3.0](LICENSE)
(AGPL-3.0). The UI kit files in `web/kit/` keep their [MIT license](web/kit/LICENSE), and the flower clip in
the redesign screenshots stays CC0.

### Verify the Sol launcher after a source upgrade

The launcher points to the host's RayCut executable. Keep updating that
executable with its original source installer as described above. Sol
0.3.39 skips this launcher in `sol update --apps` even when paired access
is enabled. No Android package or publisher binding is required.

To test with a clean Sol v0.3.39 checkout, set CHROMIUM and PUPPETEER as
in AGENTS.md and run `bash tests/sol/check.sh /path/to/sol` from this
repository. It builds both programs, creates synthetic media and tests
bulk check and apply, paired editing, undo and access denials in isolation.
