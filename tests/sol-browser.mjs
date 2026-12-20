// Browser check for the Sol lab test (tests/sol/raycut_lab_test.go): opens RayCut on the
// laptop's paired-app URL in headless Chromium, as the person would from another device, and
// makes an edit through Sol. Arguments: URL PROJECT_PATH CLIP.
import * as t from './lib.mjs'

const [url, project, clip] = process.argv.slice(2)
const b = await t.browser()
try {
    const pg = await t.page(b, url, { width: 1280, height: 860 })
    const csp = []
    pg.on('console', m => { if (/Content Security Policy|Refused to/.test(m.text())) csp.push(m.text()) })
    const where = await pg.$eval('.where', e => e.textContent)
    t.ok(where.includes('folders on Homelab, not this device'), 'the project page says the folders are on Homelab: ' + where)
    await pg.click(`[data-open="${project}"]`)
    await t.idle(pg)
    t.ok((await pg.$eval('#project', e => e.textContent)) === 'Beach day, edited on Laptop', 'the project opened from Homelab with the earlier edit')
    await t.dropFiles(pg, [clip], '.lane[data-track=v1] .body', .9)
    await t.idle(pg, 120000)
    const st = await t.status(pg)
    t.ok(st.startsWith('Placed 1'), 'a synthetic drop imported and placed a clip through Sol: ' + st)
    const r = await t.state(pg, project)
    t.ok(r.Project.Tracks[0].Clips.length === 2, 'Homelab now has two clips on Video 1')
    await pg.click('#undo')
    await t.idle(pg)
    t.ok((await t.state(pg, project)).Project.Tracks[0].Clips.length === 1, 'Undo works through Sol')
    t.ok(csp.length === 0, 'no Content-Security-Policy violations under Sol: ' + csp.join(' | '))
    await pg.screenshot({ path: process.env.SHOT || '/tmp/raycut-sol-laptop.png' })
} finally {
    await b.close()
}
