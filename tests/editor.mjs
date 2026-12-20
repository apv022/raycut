// Editor test: drop, move between tracks, reorder, trim, undo/redo, title, reopen, export,
// then the core edit again at phone width with touch input.
// Run after building: CHROMIUM=/path/to/chromium PUPPETEER=/path/to/puppeteer-core node tests/editor.mjs
import { join } from 'node:path'
import { existsSync } from 'node:fs'
import * as t from './lib.mjs'

const work = t.home('editor')
const src = t.media(join(work, 'source media'))
const HOME = join(work, 'home')
const env = { HOME, RAYCUT_ROOT: join(HOME, 'Videos', 'RayCut') }
const PROJECT = join(env.RAYCUT_ROOT, 'Trip one')
let srv = await t.serve(env)
const b = await t.browser()
const shots = process.env.SHOTS || join(work, 'shots')
const { mkdirSync } = await import('node:fs')
mkdirSync(shots, { recursive: true })
try {
    let pg = await t.page(b, srv.url, { width: 1440, height: 1000 })
    await pg.type('form input', 'Trip one')
    await pg.click('#new')
    await t.idle(pg)
    t.ok(await pg.$eval('#project', e => e.textContent) === 'Trip one', 'new project opens in the editor')
    const lanes = await pg.$$eval('.lane[data-kind]', l => l.map(x => x.dataset.track))
    t.ok(lanes.join() === 'v1,a1', 'new project has Video 1 and Audio 1 tracks')

    // synthetic desktop drops straight onto the timeline
    const seenVideo = await t.dropFiles(pg, [join(src, 'pattern one.mp4')], '.lane[data-track=v1] .body', .004)
    t.ok(seenVideo && !seenVideo.bad && seenVideo.label.includes('Video 1'), 'drop target shows the landing track before the drop: ' + seenVideo?.label)
    await t.idle(pg)
    const rejected = await t.dropFiles(pg, [join(src, 'tone.wav')], '.lane[data-track=v1] .body', .8)
    await t.idle(pg)
    t.ok(rejected?.bad && (await t.status(pg)).startsWith('Drop refused'), 'audio dropped on a video track is visibly rejected')
    await t.dropFiles(pg, [join(src, 'tone.wav')], '.lane[data-track=a1] .body', .3)
    await t.idle(pg)
    let r = await t.state(pg, PROJECT)
    const v1 = r.Project.Tracks.find(x => x.ID === 'v1'),
        a1 = r.Project.Tracks.find(x => x.ID === 'a1')
    t.ok(v1.Clips.length === 1 && v1.Clips[0].Start === 0 && v1.Clips[0].Frames === 100, 'video drop imported and placed at 0 on Video 1 in one step')
    t.ok(a1.Clips.length === 1 && a1.Clips[0].Start > 0, `audio drop placed on Audio 1 at frame ${a1.Clips[0].Start}`)
    t.ok(r.Project.Assets.length === 2, 'the rejected drop imported nothing')
    // drop into the media bin
    await t.dropFiles(pg, [join(src, 'pattern two.mp4'), join(src, 'still.png')], '#media')
    await t.idle(pg)
    r = await t.state(pg, PROJECT)
    t.ok(r.Project.Assets.length === 4 && r.Project.Tracks.every(x => x.Clips.length === 1), 'bin drop imports without placing')

    // add a second video track and drag the bin asset onto it
    await pg.click('#addtrack')
    await pg.click('#trackAdd [data-value=video]')
    await t.idle(pg)
    t.ok((await pg.$$eval('.lane[data-kind]', l => l.map(x => x.dataset.track))).join() === 'v1,v2,a1', 'Add track puts the new video track above audio')
    await pg.evaluate(() => {
        // HTML5 drag from the media bin onto Video 2 at 1 s
        const src = document.querySelector('[data-asset="3"]'),
            lane = document.querySelector('.lane[data-track=v2] .body').getBoundingClientRect()
        const dt = new DataTransfer()
        src.dispatchEvent(new DragEvent('dragstart', { bubbles: true, dataTransfer: dt }))
        const y = lane.top + lane.height / 2
        const tgt = document.elementFromPoint(lane.left + 40, y)
        for (const type of ['dragenter', 'dragover', 'drop']) tgt.dispatchEvent(new DragEvent(type, { bubbles: true, cancelable: true, clientX: lane.left + 40, clientY: y, dataTransfer: dt }))
    })
    await t.idle(pg)
    r = await t.state(pg, PROJECT)
    t.ok(r.Project.Tracks[1].Clips.length === 1 && r.Project.Tracks[1].Clips[0].Asset === 3, 'photo dragged from the media bin onto Video 2')

    // real mouse drag: move the Video 1 clip onto Video 2, after the photo
    const lane2 = await t.box(pg, '.lane[data-track=v2] .body')
    const before = r.Project.Tracks[0].Clips[0]
    // drag to Video 2, past the end of its clip
    const v2clip = await t.box(pg, '[data-clip=v2][data-i="0"]')
    let clip = await t.box(pg, '[data-clip=v1][data-i="0"]')
    await t.mouseDrag(pg, { x: clip.x + clip.width / 2, y: clip.y + clip.height / 2 }, { x: v2clip.x + v2clip.width + clip.width / 2 + 20, y: lane2.y + lane2.height / 2 })
    await t.idle(pg)
    r = await t.state(pg, PROJECT)
    const moved = r.Project.Tracks[1].Clips.find(c => c.Asset === before.Asset)
    t.ok(moved && r.Project.Tracks[0].Clips.length === 0 && moved.Start >= r.Project.Tracks[1].Clips[0].Frames, `mouse drag moved the clip to Video 2 at frame ${moved?.Start}`)
    await pg.screenshot({ path: join(shots, 'moved.png') })
    // invalid drag: the silent photo onto the audio track
    clip = await t.box(pg, `[data-clip=v2][data-i="0"]`)
    const audioLane = await t.box(pg, '.lane[data-track=a1] .body')
    clip = await t.box(pg, `[data-clip=v2][data-i="0"]`)
    await t.mouseDrag(pg, { x: clip.x + 10, y: clip.y + clip.height / 2 }, { x: clip.x + 10, y: audioLane.y + audioLane.height / 2 })
    await t.idle(pg)
    const st = await t.status(pg)
    t.ok(st.startsWith('Drop refused'), 'dragging the silent photo onto an audio track is refused: ' + st)
    const unchanged = await t.state(pg, PROJECT)
    t.ok(unchanged.Revision === r.Revision, 'refused drag saved nothing')

    // trim the right edge of the photo shorter by dragging it
    clip = await t.box(pg, '[data-clip=v2][data-i="0"]')
    await t.mouseDrag(pg, { x: clip.x + clip.width - 3, y: clip.y + clip.height / 2 }, { x: clip.x + clip.width * .6, y: clip.y + clip.height / 2 })
    await t.idle(pg)
    r = await t.state(pg, PROJECT)
    const trimmed = r.Project.Tracks[1].Clips[0]
    t.ok(trimmed.Frames < 125 && trimmed.Frames > 50, `right-edge drag trimmed the photo to ${trimmed.Frames} frames`)
    const afterTrim = r.Revision

    // reorder tracks with the grip: move Audio 1 to the top
    const grip = await t.box(pg, '[data-grip=a1]')
    const top = await t.box(pg, '.lane[data-track=v1]')
    await t.mouseDrag(pg, { x: grip.x + grip.width / 2, y: grip.y + grip.height / 2 }, { x: grip.x + grip.width / 2, y: top.y + 4 })
    await t.idle(pg)
    r = await t.state(pg, PROJECT)
    t.ok(r.Project.Tracks.map(x => x.ID).join() === 'a1,v1,v2', 'dragging a track grip reorders tracks')

    // undo / redo from the keyboard, one drag = one step
    await pg.keyboard.down('Control')
    await pg.keyboard.press('z')
    await pg.keyboard.up('Control')
    await t.idle(pg)
    r = await t.state(pg, PROJECT)
    t.ok(r.Revision === afterTrim && r.Project.Tracks.map(x => x.ID).join() === 'v1,v2,a1', 'Ctrl Z undid the reorder in one step')
    await pg.keyboard.down('Control')
    await pg.keyboard.down('Shift')
    await pg.keyboard.press('Z')
    await pg.keyboard.up('Shift')
    await pg.keyboard.up('Control')
    await t.idle(pg)
    r = await t.state(pg, PROJECT)
    t.ok(r.Project.Tracks.map(x => x.ID).join() === 'a1,v1,v2', 'Ctrl Shift Z redid it')
    await pg.click('#undo')
    await t.idle(pg)

    // split at playhead, then title
    await pg.click('[data-clip=v2][data-i="1"]')
    await t.idle(pg)
    await pg.keyboard.press('s')
    await t.idle(pg)
    r = await t.state(pg, PROJECT)
    t.ok(r.Project.Tracks[1].Clips.length === 3, 'S split the selected clip at the playhead')
    // volume / mute
    await pg.keyboard.press('m')
    await t.idle(pg)
    r = await t.state(pg, PROJECT)
    t.ok(r.Project.Tracks[1].Clips.some(c => c.Gain === 0), 'M muted the selected clip')
    await pg.click('#lower')
    await t.idle(pg)
    await pg.$eval('#text', e => e.value = 'Day one')
    await pg.click('#apply')
    await t.idle(pg)
    r = await t.state(pg, PROJECT)
    t.ok(r.Project.Titles.length === 1 && r.Project.Titles[0].Text === 'Day one', 'lower third added and retitled')
    const saved = r.Revision

    // reopen after a restart
    await pg.close()
    srv.stop()
    srv = await t.serve(env)
    pg = await t.page(b, srv.url, { width: 1440, height: 1000 })
    await pg.click('[data-open]')
    await t.idle(pg)
    r = await t.state(pg, PROJECT)
    t.ok(r.Revision === saved, 'the cut is the same after a restart and reopen')
    await pg.waitForFunction(() => [...document.images].every(i => i.complete), { timeout: 30000 })
    await t.sleep(2500)
    await pg.screenshot({ path: join(shots, 'desktop.png') })

    // export and check the file
    await pg.click('#export')
    await t.idle(pg, 180000)
    const out = await t.status(pg)
    t.ok(out.endsWith('.mp4') && existsSync(out), 'export wrote ' + out)
    const info = t.probe(out)
    const v = info.streams.find(s => s.codec_type === 'video'),
        a = info.streams.find(s => s.codec_type === 'audio')
    const length = Math.max(...r.Project.Tracks.flatMap(x => x.Clips.map(c => c.Start + c.Frames)), ...r.Project.Titles.map(x => x.Start + x.Frames))
    t.ok(v.width === 1280 && v.height === 720 && Math.abs(+v.nb_frames - length) <= 1 && a && +a.sample_rate === 48000, `ffprobe: ${v.width}x${v.height}, ${v.nb_frames} frames (cut is ${length}), AAC ${a?.sample_rate} Hz`)
    t.ok(pg.csp.length === 0, 'no Content-Security-Policy violations on the desktop editor ' + pg.csp.join(' | '))
    await pg.close()

    // phone width with touch input
    pg = await t.page(b, srv.url, { width: 390, height: 844, touch: true })
    await pg.click('[data-open]')
    await t.idle(pg)
    r = await t.state(pg, PROJECT)
    const rev0 = r.Revision
    clip = await t.box(pg, '[data-clip=v1][data-i="0"]').catch(() => null) || await t.box(pg, '[data-clip=v2][data-i="0"]')
    const which = await pg.evaluate(() => document.querySelector('[data-clip=v1]') ? 'v1' : 'v2')
    const from = { x: clip.x + clip.width - 20, y: clip.y + clip.height / 2 }
    await t.touchDrag(pg, from, { x: from.x - 120, y: from.y })
    await t.idle(pg)
    r = await t.state(pg, PROJECT)
    t.ok(r.Revision === rev0, 'a quick swipe across a clip on touch scrolls and moves nothing')
    const startBefore = r.Project.Tracks.find(x => x.ID === which).Clips[0].Start
    await t.sleep(1200) // let the swipe's scroll settle
    await pg.$eval('#tracks', e => e.scrollLeft = 0) // bring the clip out from under the sticky track headers
    clip = await t.box(pg, `[data-clip=${which}][data-i="0"]`)
    const hold = { x: clip.x + clip.width - 20, y: clip.y + clip.height / 2 } // clear of the sticky track header
    await t.touchDrag(pg, hold, { x: hold.x + 25, y: hold.y }, 600)
    await t.idle(pg)
    t.log('touch drag status:', await t.status(pg))
    r = await t.state(pg, PROJECT)
    const startAfter = r.Project.Tracks.find(x => x.ID === which).Clips[0].Start
    t.ok(r.Revision !== rev0 && startAfter > startBefore, `press, hold and drag moved the clip on touch (${startBefore} → ${startAfter})`)
    await pg.click('#undo')
    await t.idle(pg)
    r = await t.state(pg, PROJECT)
    t.ok(r.Revision === rev0, 'Undo works at phone width')
    await t.sleep(2000)
    await pg.screenshot({ path: join(shots, 'phone.png') })
    const overflow = await pg.evaluate(() => document.documentElement.scrollWidth - innerWidth)
    t.ok(overflow <= 1, 'no sideways page overflow at 390 px')
    t.ok(pg.csp.length === 0, 'no Content-Security-Policy violations at phone width')
    console.log('editor test passed; screenshots in', shots)
} finally {
    await b.close()
    srv.stop()
}
