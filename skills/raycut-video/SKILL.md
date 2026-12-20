---
name: raycut-video
description: Edit a video in a RayCut library as an agent. Use when asked to cut, trim, rearrange, title, preview or prepare a video in a RayCut project folder (one with project.json and VIDEO.md), or a workspace holding several of them. Works through the raycut CLI on a separate revision, never on the person's current cut.
---

# Editing a RayCut video

RayCut keeps each video in one folder. The cut is `project.json` (or a revision in
`revisions/NAME.json`); the person edits the same files in the RayCut editor. FFmpeg and
ffprobe are for looking at media and are what RayCut renders with; they never own the
timeline. Change cuts with `raycut` commands, which validate every edit and keep undo history.

Every command prints JSON. Check `Error` (empty on success) and the exit status. Keep the
`Revision` each command returns and pass it back on the next edit, so a change made meanwhile
by the person, or another agent, is refused instead of overwritten.

## The loop

1. **Pick the project.** `raycut list` lists every project with its `Path`, `Name` and
   `Status` (active or done). In a workspace with several videos, match the person's words to
   `Name` and the folder. Use the absolute `Path` from here on (`P` below). Ask if it is ambiguous.
2. **Read the brief.** Read `P/VIDEO.md`: what the video is for, decisions so far, the latest
   revision and preview, and the next step. Older projects may lack it; create it from the
   headings below if so.
3. **Look at what is there.** `raycut "$P" inspect` returns the cut and `Missing` (asset
   indexes whose media file is absent). Assets live in `P/media/<File>`; use ffprobe or ffmpeg
   on those paths to check durations, sound or content. Never modify files in `media/`.
   If media is missing, stop and tell the person which file (`Name` and `media/<File>`).
4. **Save a separate revision.** `raycut "$P" revise "NAME"` copies the main cut to
   `revisions/NAME.json`. Use a short descriptive name, for example `agent tighter intro`.
   It refuses an existing name. All further commands take `--cut "NAME"` before the project:
   `raycut --cut "NAME" "$P" ...`.
5. **Edit and validate.** Apply edits with `raycut --cut "NAME" "$P" edit 'JSON'` (reference
   below), passing `"Revision"`. Import a new file with `raycut --cut "NAME" "$P" import FILE`
   (it is copied into media/; the original is untouched). Run
   `raycut --cut "NAME" "$P" validate` when done.
6. **Render a preview.** `raycut --cut "NAME" "$P" preview` renders 640×360 and prints
   `Output`, the absolute path of the MP4 in `P/exports/`. Check it with ffprobe.
7. **Update VIDEO.md.** Under **Latest** record the revision name, the `Revision` hash and the
   preview path; add what you decided and why under **Decisions**; write the next step. Then
   tell the person the revision name and preview path. They open the project in RayCut, pick
   the revision from the cut menu, and choose **Use as main cut** if they want it.

## Rules

- Never edit the main cut (`project.json`) unless the person asked for that explicitly, and
  never run `promote`. Never delete or rewrite another revision.
- Never change, move or delete anything in `media/`, `exports/` or `scratch/` by hand.
- Prefer CLI edits to editing JSON. If you must edit a revision file directly, keep it valid
  and run `validate` straight after; a refused edit or validation error means fix, not force.
- One writer per cut. If an edit says `project changed, reload before editing`, run inspect
  again, look at what changed and redo your edit on top of it.
- Don't render a full export unless asked; previews are enough to review.

## Edit reference

Times are integer frames at 25 fps. Tracks are listed top first; the first video track covers
the ones below. Track IDs look like `v1`, `v2` (video) and `a1` (audio). `Index` counts clips
on a track from zero, sorted by `Start`.

| Op | Fields | Effect |
| --- | --- | --- |
| insert | Track, Clip{Asset, In, Frames, Start, Gain, Fade} | add a clip at Start; later clips on the track shift right to make room |
| place | Track, Index, Clip{Start}, Dest (optional track ID) | move a clip in time or to another compatible track; refuses overlaps |
| set | Track, Index, Clip (full, same Asset) | replace a clip's In, Frames, Start, Gain, Fade |
| trim | Track, Index, Clip{In, Frames} | change the source range |
| split | Track, Index, At | cut a clip At frames from its start |
| remove | Track, Index | delete a clip (leaves a gap) |
| audio | Track, Index, Clip{Gain, Fade} | volume 0–3 (0 mutes) and fade in/out length |
| addtrack | Kind (video or audio), Name (optional) | new track; video tracks go above audio |
| order | Track, To | move a track to position To |
| trackset | Track, Mute, Name | mute (video: hide too) or rename a track |
| removetrack | Track | delete an empty track |
| title | Title{Text, Start, Frames, Ease, From, To} | add a title; poses are {X, Y, Scale, Opacity}, X/Y/Opacity 0–1, Scale 0.25–3, Ease smooth or linear |
| motion | Track "Titles", Index, Title | replace a title |
| remove | Track "Titles", Index | delete a title |
| aspect | Aspect "16:9" or "9:16" | output shape |

Standalone commands: `inspect`, `validate`, `undo`, `redo`, `rename NAME`, `import FILE`,
`relink ASSET FILE`, `preview`, `export`, `revisions`, `revise NAME`, `done`, `active`.

Examples:

```sh
P="$HOME/SolDrive/RayCut/Morning walk"
raycut "$P" revise "agent tighter intro"
R=$(raycut --cut "agent tighter intro" "$P" inspect | jq -r .Revision)
raycut --cut "agent tighter intro" "$P" edit '{"Op":"trim","Track":"v1","Index":0,"Clip":{"In":25,"Frames":75},"Revision":"'"$R"'"}'
raycut --cut "agent tighter intro" "$P" edit '{"Op":"title","Title":{"Text":"Morning walk","Start":0,"Frames":50,"Ease":"smooth","From":{"X":0.05,"Y":0.82,"Scale":0.8,"Opacity":0},"To":{"X":0.08,"Y":0.82,"Scale":1,"Opacity":1}}}'
raycut --cut "agent tighter intro" "$P" validate
raycut --cut "agent tighter intro" "$P" preview | jq -r .Output
```

Schema: the types `Project`, `Track`, `Clip`, `Title`, `Pose` and `Asset` in RayCut's
model.go, and `Command` in main.go. Project files are version 2; version 1 files from older
builds are read and converted when saved.

## VIDEO.md headings

```
# <video name>
## Brief
## Decisions
## Latest
- Revision: <name> (<Revision hash>)
- Preview: <path>
## Next step
```
