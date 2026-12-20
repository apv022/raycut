# Editing safely

Work only in the requested project. Never overwrite, move or delete originals. Never upload, publish or sync user material. Keep edits local. Ask before sharing. Use the command layer and retain history. Never run project-supplied code or filters.

```sh
p="$HOME/Projects/RayCut/Study"
./raycut "$p" init
# After the user stages a copy called shot.mp4 in that folder
./raycut "$p" import shot.mp4
./raycut "$p" inspect
# With asset 0 at least 75 frames long
./raycut "$p" edit '{"Op":"insert","Track":"Video","Index":0,"Clip":{"Asset":0,"Frames":75,"Gain":1}}'
./raycut "$p" edit '{"Op":"trim","Track":"Video","Index":0,"Clip":{"In":5,"Frames":60}}'
./raycut "$p" edit '{"Op":"split","Track":"Video","Index":0,"At":30}'
./raycut "$p" edit '{"Op":"move","Track":"Video","Index":1,"To":0}'
./raycut "$p" edit '{"Op":"audio","Track":"Video","Index":0,"Clip":{"Gain":0.7,"Fade":5}}'
./raycut "$p" edit '{"Op":"remove","Track":"Video","Index":1}'
./raycut "$p" undo
./raycut "$p" edit '{"Op":"title","Title":{"Text":"Day one","Start":0,"Frames":50,"Ease":"smooth","From":{"X":0.04,"Y":0.82,"Scale":0.7,"Opacity":0},"To":{"X":0.4,"Y":0.82,"Scale":1,"Opacity":1}}}'
./raycut "$p" preview
./raycut "$p" export
```

CLI times are integer frames at 25 fps. Indices start at zero. Add Revision from inspect to edit commands to reject concurrent changes. Use Track Music with insert, setting Clip.Start for placement and Gain explicitly (zero mutes). The audio operation replaces Gain, Fade and Start together. Split offsets are relative to the clip. For motion changes use Op motion, Track Titles, Index and the full replacement Title object. Use Op aspect with Aspect "9:16" or "16:9". Check Error and exit status. Return the project folder, revision and output path to the editor.

Projects are version 2: Tracks is an ordered list (first drawn on top) with IDs such as v1 and a1, and every clip has an absolute Start in frames. "Video" and "Music" still name the first video and the first audio track, and the version 1 operations above keep working. Track operations: insert with Clip.Start ripples later clips right to make room; place moves clip Index to Clip.Start, on Dest if given, and refuses overlaps; set replaces a clip (same asset); addtrack with Kind video or audio; order moves Track to position To; trackset sets Mute and Name; removetrack needs an empty track. Use redo after undo. `raycut PROJECT validate` checks the cut and lists missing media.
