// UI entry point for a local proxy job and rendered preview.
import * as t from './lib.mjs'
import { execFileSync } from 'node:child_process'
import { join } from 'node:path'
const HOME = t.home('proxy'),
    P = join(HOME, 'Library', 'Movie')
const env = { HOME, RAYCUT_ROOT: join(HOME, 'Library'), PATH: process.env.PATH }
const run = (...args) => JSON.parse(execFileSync(t.BIN, args, { env }))
run('create', 'Movie')
run(P, 'import', join(t.media(join(HOME, 'source')), 'pattern one.mp4'))
const base = run(P, 'edit', JSON.stringify({ Op: 'insert', Track: 'v1', Clip: { Frames: 100, Gain: 1 } }))
const srv = await t.serve(env)
const browser = await t.browser()
try {
    const pg = await t.page(browser, srv.url)
    await pg.click('[data-open]')
    await t.idle(pg)
    async function openSource() {
        await pg.click('#produce')
        await pg.click('.prodTabs button:nth-child(2)')
        await pg.waitForSelector('#proxy')
    }
    await openSource()
    await pg.click('#proxy')
    await pg.waitForFunction(() => document.querySelector('#proxyStatus')?.textContent.includes('Ready'))
    await pg.screenshot({ path: join(process.env.SHOTS || HOME, 'proxy.png') })
    await pg.click('#close')
    await pg.click('#preview')
    await pg.waitForFunction(() => document.querySelector('video')?.readyState >= 3)
    t.ok((await t.status(pg)).includes('1 proxy'), 'browser preview used cached video')
    await openSource()
    await pg.click('#purge')
    await pg.waitForFunction(() => document.querySelector('#proxyStatus')?.textContent.includes('Cleared'))
    t.ok(
        run(P, 'inspect').Revision === base.Revision && !run(P, 'preview').ProxyAssets,
        'purge preserves project and restores original input',
    )
    t.ok(!pg.csp.length, 'no CSP violations')
} finally {
    await browser.close()
    srv.stop()
}
