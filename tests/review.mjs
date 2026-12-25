// Use only the synthetic moved fixture created by production.mjs.
import { join, dirname } from 'node:path'
import { execFileSync } from 'node:child_process'
import * as t from './lib.mjs'
const project = process.argv[2]
if (!/^\/tmp\/raycut-production-\w+\/Library\/Moved$/.test(project)) throw Error('run tests/production.mjs first')
const env = { HOME: dirname(dirname(project)), RAYCUT_ROOT: dirname(project), PATH: process.env.PATH }
const inspect = () => JSON.parse(execFileSync(t.BIN, [project, 'inspect'], { env }))
const start = inspect()
const srv = await t.serve(env)
const b = await t.browser()
try {
    const pg = await t.page(b, srv.url, { width: 1440, height: 940 })
    const shot = (name) => pg.screenshot({ path: join(process.env.SHOTS || '/tmp', name + '.png') })
    await pg.click('[data-open]')
    await t.idle(pg)
    await pg.waitForSelector('#produce')
    await pg.click('#safe')
    await pg.waitForFunction(() => !document.querySelector('video') || document.querySelector('video').readyState >= 3)
    await t.sleep(1200)
    await shot('studio')
    await pg.click('[data-caption]')
    await t.sleep(350)
    await shot('captions')
    await pg.type('.cue input[name=Text]', '!')
    await pg.click('#production .primary')
    await t.idle(pg)
    const now = inspect()
    t.ok(
        start.Revision !== now.Revision && now.Project.Assets[0].Cues[0].Text.includes('!'),
        'agent sees human caption edit',
    )
    await pg.click('#close')
    await pg.click('#produce')
    await t.sleep(350)
    await shot('delivery')
    await pg.click('#queue')
    await pg.waitForSelector('#cancelJob:not([hidden])')
    await pg.click('#cancelJob')
    await pg.waitForSelector('#retryJob:not([hidden])')
    t.ok(true, 'browser queued and cancelled the reviewed revision')
    await pg.click('#close')
    await pg.setViewport({ width: 390, height: 844, isMobile: true, hasTouch: true })
    await pg.waitForSelector('[data-open]')
    await pg.tap('[data-open]')
    await t.idle(pg)
    await t.sleep(400)
    await shot('studio-phone')
    await pg.tap('#produce')
    await t.sleep(350)
    await shot('delivery-phone')
    t.ok(
        await pg.evaluate(
            () => document.documentElement.scrollWidth <= 390 && document.querySelector('#sheet').scrollWidth <= 390,
        ),
        'phone layout fits',
    )
    t.ok(!pg.csp.length, 'no CSP violations')
} finally {
    await b.close()
    srv.stop()
}
