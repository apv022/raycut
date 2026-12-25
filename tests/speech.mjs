// Supply a synthetic speech WAV and explicitly configured local Whisper.
import * as t from './lib.mjs'
import { execFileSync } from 'node:child_process'
import { join } from 'node:path'
const HOME = t.home('speech'),
    P = join(HOME, 'Library', 'Voice')
const env = {
    HOME,
    RAYCUT_ROOT: join(HOME, 'Library'),
    PATH: process.env.PATH,
    RAYCUT_STT: 'whisper',
    RAYCUT_WHISPER_BIN: process.env.RAYCUT_WHISPER_BIN,
    RAYCUT_WHISPER_MODEL: process.env.RAYCUT_WHISPER_MODEL,
}
const run = (...args) => JSON.parse(execFileSync(t.BIN, args, { env }))
run('create', 'Voice')
const base = run(P, 'import', process.argv[2])
const server = await t.serve(env)
const browser = await t.browser()
try {
    const page = await t.page(browser, server.url)
    await page.click('[data-open]')
    await t.idle(page)
    await page.click('[data-caption]')
    await page.click('#speech')
    await page.waitForSelector('.cue input[name=Text]', { timeout: 60000 })
    t.ok(run(P, 'inspect').Revision === base.Revision, 'speech candidates leave cut intact')
    await page.screenshot({ path: join(process.env.SHOTS || HOME, 'speech.png') })
    await page.click('.cue input[name=Text]', { clickCount: 3 })
    await page.keyboard.down('Control')
    await page.keyboard.press('a')
    await page.keyboard.up('Control')
    await page.keyboard.type('APV opens RayCut.')
    await page.click('#production .primary')
    await t.idle(page)
    t.ok(run(P, 'inspect').Project.Assets[0].Cues[0].Text === 'APV opens RayCut.', 'corrected draft saved')
    run(P, 'undo')
    t.ok(run(P, 'inspect').Revision === base.Revision, 'undo restores pre-draft revision')
    t.ok(!page.csp.length, 'CSP intact')
} finally {
    await browser.close()
    server.stop()
}
