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

## Production proposals (API 1)

Run `raycut capabilities` for the installed command types, limits, destinations, states
and example. Times are integer frames at 25 fps, zero based, with exclusive ends.
Indexes are zero based. Use the JSON response's Revision for changes. Failures exit
nonzero with Error. A stale request must be reviewed against the latest inspect result.

For a batch use `raycut "$P" propose < request.json` instead of revise and multiple edits.
The entire request targets a new named cut based on the main Revision. An identical replay
returns the existing draft, including any later human edits to it. Changing the request
requires a new name. A failed step leaves the main cut and existing drafts untouched.
Review with `raycut --cut "Opening" "$P" inspect`, validate and preview as above. The owner
can use the editor to promote the exact reviewed draft if main still matches its base.

This sample starts with an empty project. Substitute the current hash and the SHA256 of an
approved file staged directly in assets/. For a Gemini image or short clip obtained by
the person, use the actual local basename, origin, usage terms, consent and disclosure.
No API key or remote fetch is involved. Never claim approval on someone's behalf.

```json
{
  "API": 1, "Op": "propose", "Name": "Opening", "Revision": "<main hash>",
  "Steps": [
    {"Op":"import","Name":"shot.mp4","SHA256":"<64 lowercase hex digits>",
     "Source":{"Origin":"original shoot","Rights":"owned","Consent":"no people","Disclosure":"none","Approved":false}},
    {"Op":"brief","Brief":{"Claims":[{"Statement":"Demo recorded locally","Reference":"production log, shot 1","Approved":false}],"Script":"The first cut","Shots":["Screen recording"]}},
    {"Op":"transcript","Clip":{"Asset":0},"Cues":[{"In":10,"Out":60,"Text":"The first cut","Highlight":true,"Constraint":"Check screen for private information"}]},
    {"Op":"select","Clip":{"Asset":0},"Index":0,"Track":"v1","At":0},
    {"Op":"transform","Track":"v1","Index":0,"Clip":{"Transform":{"Fill":true,"X":0.45,"Y":0.5,"Light":0,"Color":1}}},
    {"Op":"variants","Variants":[{"Platform":"youtube","Burn":true,"Normalize":true,"Poster":10},{"Platform":"shorts","Fill":true,"X":0.5,"Y":0.5,"Burn":true,"Poster":10}]}
  ]
}
```

- Import and relink steps use ordinary files directly under assets/. Relink also takes
  Index and replaces the asset record. Recheck rights and transcription after replacement.
  The regular CLI import and relink commands still accept explicit local paths.
- `brief`, `variants`, `source` (asset Index) and `transcript` (Clip.Asset) replace their
  respective records. For SRT or WebVTT supply Subtitles as a string instead of Cues.
  Use plain, ordered, nonoverlapping text segments or words. Highlight and Constraint are
  review notes. They never authorize a cut or enforce a usage restriction.
- `select` inserts the cue at At with ripple. `splitcue` splits at its source In within
  the matching clip whose timeline start is At. Both use Clip.Asset, cue Index and Track.
  `raycut "$P" silence 0` and `raycut "$P" transcribe 0` return candidates without
  saving. Check recognition against the source before making a transcript proposal.
- Transform focus X/Y runs from 0 to 1. Fill crops, Mirror flips, Light runs from −1 to 1,
  Color from 0 to 3 (1 normal). For an inset on an upper track use Size 0.05–1 and
  Left/Top 0–1. Insets override Fill. Omit Transform to reset it via the transform operation.
- For stored history use `edit` with Op compare and Name set to a snapshot hash. Read
  Compared and Project together. Op rollback takes the same Name plus current Revision
  and creates an undoable edit. Never roll back the owner's cut without instruction.
- After explicit owner approval of that exact edit and destination list, local rendering
  can be requested with `edit` and
  `{"API":1,"Op":"queue","Name":"approved","Revision":"<reviewed hash>"}`.
  Use `raycut "$P" job ID` or `raycut "$P" cancel ID`. To retry a failed or cancelled
  batch, use `edit` with Op retry, Name set to the job ID and the same Revision.
  Job.Completed contains paths relative to the project. Inspect levels, captions,
  framing and rights before handing off. No posting or upload is part of RayCut.

## Optional speech, retakes and proxies

- Run the global command `raycut capabilities`.
  See Analysis, Jobs, Cache and Types. Use the approved project path for all media operations.
- `raycut "$P" transcribe 0` runs the configured local adapter. The editor host or CLI
  environment selects PocketSphinx or whisper.cpp. Never install a model, enable a
  hosted speech service or set an executable from project data. Review Analysis.Candidates
  against source audio before proposing Cues. No recognition implies approval.
- `raycut "$P" retakes 0` groups repeated phrases in saved cues by zero-based index.
  Matching ignores case, surrounding punctuation and repeated spaces. At least three
  words must match. A repeated line may be intentional. Listen, review constraints
  and choose a specific Index using the select operation in a proposal.
- For background work send `edit` with
  `{"API":1,"Op":"proxy","Index":0,"Revision":"<current hash>"}`
  or use Op speech. On a named cut include the same --cut option on all calls.
  Poll Job.ID with job, cancel with cancel, and retry failed jobs at the same revision.
  Speech jobs return Job.Draft.Candidates. Proxy jobs return Job.Proxy.Bytes and Cached.
  Rebuild with preview and inspect ProxyAssets. Op clearproxies plus API and current
  Revision clears project proxy files only. Coordinate clearing with the owner.
