// Agent workflow test: an agent follows skills/raycut-video/SKILL.md with the CLI in a
// workspace holding two videos, makes a separate revision, previews it and updates VIDEO.md;
// the person then opens that revision in the editor. The main cut must not change until the
// person chooses Use as main cut, and that choice is undoable.
import { join } from 'node:path'
import { execFileSync } from 'node:child_process'
import { readFileSync, writeFileSync, existsSync, copyFileSync } from 'node:fs'
import { createHash } from 'node:crypto'
import * as t from './lib.mjs'

const work = t.home('agents')
const src = t.media(join(work, 'source media'))
const HOME = join(work, 'home')
const lib = join(HOME, 'SolDrive', 'RayCut')
const env = { HOME, PATH: process.env.PATH, RAYCUT_ROOT: lib }
const raycut = (...args) => {
    let out
    try {
        out = execFileSync(t.BIN, args, { env, encoding: 'utf8' })
    } catch (e) {
        out = e.stdout
    }
    return JSON.parse(out)
}
const sha = f => createHash('sha256').update(readFileSync(f)).digest('hex')

// the person's two videos
raycut('create', 'Beach day')
raycut('create', 'Morning walk')
const P = join(lib, 'Morning walk')
raycut(P, 'import', join(src, 'pattern one.mp4'))
raycut(P, 'import', join(src, 'tone.wav'))
raycut(P, 'edit', '{"Op":"insert","Track":"v1","Clip":{"Asset":0,"Frames":100,"Gain":1}}')
const mainCut = raycut(P, 'edit', '{"Op":"insert","Track":"a1","Clip":{"Asset":1,"Frames":100,"Gain":0.5}}')
t.ok(mainCut.Error === '', 'the person has a main cut')
const mainHash = sha(join(P, 'project.json'))

// --- the agent, by the skill ---
const list = raycut('list')
const chosen = list.Items.find(v => v.Name === 'Morning walk')
t.ok(list.Items.length === 2 && chosen.Path === P, 'raycut list finds the right video among two in the workspace')
const brief = readFileSync(join(P, 'VIDEO.md'), 'utf8')
t.ok(brief.includes('## Next step'), 'VIDEO.md is there to read')
let r = raycut(P, 'inspect')
t.ok(r.Missing.length === 0 && r.Project.Assets.every(a => existsSync(join(P, 'media', a.File))), 'inspect shows the assets and nothing missing')
const probe = t.probe(join(P, 'media', r.Project.Assets[0].File))
t.ok(probe.streams.some(s => s.codec_type === 'video'), 'ffprobe can inspect the media in place')
const cut = 'agent tighter intro'
r = raycut(P, 'revise', cut)
t.ok(r.Error === '' && r.Cut === cut && existsSync(join(P, 'revisions', cut + '.json')), 'revise saved a separate revision')
t.ok(raycut(P, 'revise', cut).Error.includes('already exists'), 'revise refuses to overwrite an existing revision')
let rev = r.Revision
r = raycut('--cut', cut, P, 'edit', JSON.stringify({ Op: 'trim', Track: 'v1', Index: 0, Clip: { In: 25, Frames: 75 }, Revision: rev }))
t.ok(r.Error === '' && r.Project.Tracks[0].Clips[0].Frames === 75, 'the agent trimmed the clip in its revision')
const stale = raycut('--cut', cut, P, 'edit', JSON.stringify({ Op: 'remove', Track: 'v1', Index: 0, Revision: rev }))
t.ok(stale.Error.includes('project changed'), 'an edit with an old Revision is refused, not applied')
rev = r.Revision
r = raycut('--cut', cut, P, 'edit', JSON.stringify({ Op: 'title', Title: { Text: 'Morning walk', Start: 0, Frames: 50, Ease: 'smooth', From: { X: .05, Y: .82, Scale: .8, Opacity: 0 }, To: { X: .08, Y: .82, Scale: 1, Opacity: 1 } }, Revision: rev }))
t.ok(r.Error === '', 'the agent added a title')
const agentRev = r.Revision
t.ok(raycut('--cut', cut, P, 'validate').Error === '', 'validate passes')
r = raycut('--cut', cut, P, 'preview')
const previewInfo = t.probe(r.Output)
t.ok(r.Error === '' && existsSync(r.Output) && previewInfo.streams.find(s => s.codec_type === 'video').width === 640, 'preview rendered ' + r.Output)
writeFileSync(join(P, 'VIDEO.md'), brief.replace('- Revision: main cut', `- Revision: ${cut} (${agentRev})`).replace('- Preview: none yet', `- Preview: ${r.Output}`).replace('## Next step\n', '## Next step\n\nReview the tighter intro and title.\n'))
t.ok(sha(join(P, 'project.json')) === mainHash, 'the main cut is byte-identical after the agent finished')
// missing media makes validate fail loudly
const tmpMedia = join(P, 'media', r.Project.Assets[1].File)
copyFileSync(tmpMedia, tmpMedia + '.bak')
execFileSync('mv', [tmpMedia, join(work, 'away.wav')])
t.ok(raycut('--cut', cut, P, 'validate').Error.startsWith('missing media: tone.wav'), 'validate names missing media')
execFileSync('mv', [join(work, 'away.wav'), tmpMedia])
execFileSync('rm', [tmpMedia + '.bak'])
// the skill matches the binary
t.ok(execFileSync(t.BIN, ['skill'], { encoding: 'utf8' }) === readFileSync(new URL('../skills/raycut-video/SKILL.md', import.meta.url), 'utf8'), 'raycut skill prints the repository skill')

// --- the person opens the revision in the editor ---
const srv = await t.serve(env)
const b = await t.browser()
try {
    const pg = await t.page(b, srv.url)
    await pg.click(`[data-open="${P}"]`)
    await t.idle(pg)
    t.ok(await pg.$eval('#cut', e => [...e.options].map(o => o.textContent).join('|')) === 'Main cut|Revision: ' + cut, 'the editor offers the agent revision in the cut menu')
    await pg.select('#cut', cut)
    await t.idle(pg)
    const shown = await pg.evaluate(() => [...document.querySelectorAll('[data-clip]')].map(b => b.title))
    t.ok(shown.some(x => x.startsWith('Morning walk')) && shown.some(x => x.startsWith('pattern one.mp4 · 3 s')), 'the editor shows the revision: title and 3 s clip')
    t.ok((await pg.$eval('footer small', e => e.textContent)).startsWith(cut + ' · ' + agentRev.slice(0, 12)), 'the editor shows the same revision hash the CLI reported')
    t.ok(sha(join(P, 'project.json')) === mainHash, 'opening the revision left the main cut alone')
    await pg.screenshot({ path: join(work, 'revision.png') })
    await pg.click('#promote')
    await t.idle(pg)
    r = raycut(P, 'inspect')
    t.ok(r.Project.Titles.length === 1 && r.Project.Tracks[0].Clips[0].Frames === 75, 'Use as main cut copied the revision into the main cut')
    await pg.click('#undo')
    await t.idle(pg)
    t.ok(sha(join(P, 'project.json')) === mainHash, 'Undo brought back the previous main cut, byte for byte')
    console.log('agents test passed')
} finally {
    await b.close()
    srv.stop()
}
