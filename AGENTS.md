# RayCut for agents

RayCut is a Linux video editor that a person and agents share. One Go binary embeds a vanilla
HTML/CSS/JS editor (web/, with APV UI Kit pieces in web/kit) and renders with FFmpeg. Keep it
that way: no Electron, no front-end framework or build step, no chat pane or agent harness
inside RayCut. A small, well-established library is fine when it prevents a fragile rewrite:
explain the tradeoff, pin it and vendor it.

## Editing videos

To cut a video in a RayCut library, follow [skills/raycut-video/SKILL.md](skills/raycut-video/SKILL.md)
(`raycut skill` prints the copy that matches the installed binary; Claude Code also finds it
through .claude/skills). In short: pick the project with `raycut list`, read its VIDEO.md,
`revise` a separate revision, edit it with `raycut --cut NAME PROJECT edit`, `validate`,
`preview`, then record the revision and preview in VIDEO.md. Never overwrite the person's main
cut, their media, or another revision.

## Working on RayCut itself

- model.go: project format (version 2 tracks; version 1 read and converted on save) and edit ops.
- project.go: one locked transaction per command, history, undo/redo, revisions.
- render.go: FFmpeg graph. art.go: thumbnails and waveforms. library.go: project list, config,
  Active/Done, folder picker. app.go: HTTP server, access checks, CLI. sol.go: Sol-hosted mode.
- Project folders are the user's. Never migrate them on launch or add folders to existing ones.
  Keep project.json backward compatible: new fields optional, old versions still open.
- Standalone mode listens on 127.0.0.1 only and checks Host, Origin and Fetch Metadata. Don't
  loosen that; remote access goes through the authenticated Sol-hosted mode. The editor uses no
  inline styles or scripts (Sol's CSP forbids them): put computed styles in data-style.

Tests, all with synthetic media:

```sh
go vet ./... && go test ./...
CGO_ENABLED=0 go build -trimpath -o raycut .
export CHROMIUM=/path/to/chromium PUPPETEER=/path/to/node_modules/puppeteer-core
node tests/editor.mjs     # drag-and-drop editing, export, phone touch
node tests/projects.mjs   # Active/Done, default folder, moved projects, missing media
node tests/agents.mjs     # an agent revision opened in the editor
# Sol-hosted mode: copy tests/sol/raycut_lab_test.go into a Sol checkout's internal/e2e, then
RAYCUT_BIN=$PWD/raycut RAYCUT_MEDIA=/abs/clip.mp4 RAYCUT_BROWSER="node $PWD/tests/sol-browser.mjs" \
  go test -tags raycut_lab ./internal/e2e -run TestRayCutHosted -count=1 -v   # run in the Sol checkout
```

Desktop drops in these tests are synthetic DragEvents; say so when reporting results.
Commit as the repository owner and keep commits reviewable, one slice at a time.
