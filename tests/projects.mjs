// Project workflow test: two projects, default folder change that survives a restart, a
// project moved on disk and reopened where it is, paths with spaces, missing media and relink,
// Done and restore, search.
import { join } from 'node:path'
import { existsSync, readFileSync, renameSync, mkdirSync, unlinkSync, readdirSync } from 'node:fs'
import * as t from './lib.mjs'

const work = t.home('projects')
const src = t.media(join(work, 'source media'))
const HOME = join(work, 'home dir')
mkdirSync(HOME, { recursive: true })
const env = { HOME, XDG_CONFIG_HOME: join(HOME, '.config') } // no RAYCUT_ROOT: the saved setting decides
let srv = await t.serve(env)
const b = await t.browser()
const shots = process.env.SHOTS || join(work, 'shots')
mkdirSync(shots, { recursive: true })
const create = async (pg, name) => {
    await pg.$eval('form input', (e, v) => e.value = v, name)
    await pg.click('#new')
    await t.idle(pg)
}
const names = pg => pg.$$eval('#plist article b', l => l.map(x => x.textContent))
try {
    let pg = await t.page(b, srv.url)
    const firstRoot = join(HOME, 'Projects', 'RayCut')
    t.ok((await pg.$eval('.where code', e => e.textContent)) === firstRoot, 'the default project folder starts at ~/Projects/RayCut')
    await create(pg, 'Morning walk')
    const morning = join(firstRoot, 'Morning walk')
    for (const f of ['project.json', 'VIDEO.md', '.gitignore', 'script', 'research', 'assets', 'media', 'exports', 'scratch']) t.ok(existsSync(join(morning, f)), `new project has ${f}`)
    await t.dropFiles(pg, [join(src, 'pattern one.mp4')], '.lane[data-track=v1] .body', .002)
    await t.idle(pg)
    await pg.click('#back')
    await t.idle(pg)

    // Settings → Default project folder → make ~/SolDrive/RayCut with the picker
    await pg.click('#settings')
    await pg.click('#chooseRoot')
    await t.sleep(200)
    t.ok((await pg.$eval('.crumb', e => e.textContent)) === firstRoot, 'the picker opens at the current default')
    await pg.click('#up') // ~/Projects
    await t.sleep(150)
    await pg.click('#up') // home
    await t.sleep(150)
    t.ok((await pg.$eval('.crumb', e => e.textContent)) === HOME, 'Up stops at the home folder')
    t.ok(await pg.$eval('#up', e => e.disabled), 'the picker cannot go above home')
    pg.promptAnswer = 'SolDrive'
    await pg.click('#mkdir')
    await t.sleep(250)
    pg.promptAnswer = 'RayCut'
    await pg.click('#mkdir')
    await t.sleep(250)
    const sol = join(HOME, 'SolDrive', 'RayCut')
    t.ok((await pg.$eval('.crumb', e => e.textContent)) === sol, 'New folder made ~/SolDrive/RayCut')
    await pg.click('#useHere')
    await t.idle(pg)
    t.ok((await pg.$eval('.where code', e => e.textContent)) === sol, 'Use this folder set the default')
    const config = JSON.parse(readFileSync(join(HOME, '.config', 'raycut', 'config.json')))
    t.ok(config.Root === sol && config.Roots.includes(firstRoot), 'config.json keeps the new default and lists the old one')

    // restart: the choice sticks, the earlier project is still listed where it is
    await pg.close()
    srv.stop()
    srv = await t.serve(env)
    pg = await t.page(b, srv.url)
    t.ok((await pg.$eval('.where code', e => e.textContent)) === sol, 'the default folder survives a restart')
    t.ok((await names(pg)).includes('Morning walk'), 'the earlier project is still listed')
    t.ok(existsSync(join(morning, 'project.json')) && !existsSync(join(sol, 'Morning walk')), 'changing the default moved nothing')
    await create(pg, 'Evening, with spaces')
    t.ok(existsSync(join(sol, 'Evening, with spaces', 'project.json')), 'a new project lands in the new default folder')
    await t.dropFiles(pg, [join(src, 'tone.wav')], '.lane[data-track=a1] .body', .002)
    await t.idle(pg)
    await pg.click('#back')
    await t.idle(pg)
    t.ok((await names(pg)).length === 2, 'both projects are listed')

    // search
    await pg.type('#find', 'even')
    t.ok((await names(pg)).join() === 'Evening, with spaces', 'search filters the list')
    await pg.$eval('#find', e => { e.value = ''; e.dispatchEvent(new Event('input')) })

    // Done and restore
    await pg.click(`[data-status=done][data-path="${morning}"]`)
    await t.idle(pg)
    t.ok(!(await names(pg)).includes('Morning walk'), 'Mark done removes it from the active list')
    t.ok(existsSync(join(morning, 'project.json')) && JSON.parse(readFileSync(join(morning, 'scratch', 'state.json'))).Status === 'done', 'Done is stored in the project folder, which stays put')
    await pg.click('#tab-done')
    t.ok((await names(pg)).join() === 'Morning walk', 'the Done tab lists it')
    await pg.screenshot({ path: join(shots, 'done.png') })
    await pg.click(`[data-status=active][data-path="${morning}"]`)
    await t.idle(pg)
    await pg.click('#tab-active')
    t.ok((await names(pg)).includes('Morning walk') && !existsSync(join(morning, 'scratch', 'state.json')), 'Restore to Active brings it back in one step')

    // move a project on disk: it drops out, then opens in place from Open folder…
    const elsewhere = join(HOME, 'Video archive', 'Morning walk moved')
    mkdirSync(join(HOME, 'Video archive'))
    renameSync(morning, elsewhere)
    await pg.reload()
    await t.idle(pg)
    t.ok(!(await names(pg)).includes('Morning walk'), 'a moved project leaves the list')
    await pg.click('#openFolder')
    await t.sleep(200)
    await pg.click('#up')
    await t.sleep(150)
    await pg.click('#up')
    await t.sleep(150)
    await pg.click(`[data-dir="${join(HOME, 'Video archive')}"]`)
    await t.sleep(200)
    await pg.click(`[data-pick="${elsewhere}"]`)
    await t.idle(pg)
    t.ok((await pg.$eval('#project', e => e.textContent)) === 'Morning walk', 'Open folder… opened the moved project where it is')
    let r = await t.state(pg, elsewhere)
    t.ok(r.Error === '' && r.Project.Tracks[0].Clips.length === 1 && r.Missing.length === 0, 'its cut and media came along with the folder')

    // missing media: remove the copy, see the banner, relink
    const mediaFile = readdirSync(join(elsewhere, 'media'))[0]
    unlinkSync(join(elsewhere, 'media', mediaFile))
    await pg.reload()
    await t.idle(pg)
    await pg.click(`[data-open="${elsewhere}"]`)
    await t.idle(pg)
    const banner = await pg.$eval('.missing[role=alert]', e => e.textContent)
    t.ok(banner.includes('pattern one.mp4') && banner.includes('media/' + mediaFile), 'the editor names the missing clip and where it belongs')
    await pg.click('#export')
    await t.idle(pg)
    t.ok((await t.status(pg)).startsWith('missing media: pattern one.mp4'), 'export refuses and names the missing file')
    await pg.screenshot({ path: join(shots, 'missing.png') })
    const [chooser] = await Promise.all([pg.waitForFileChooser(), pg.click('[data-relink="0"]')])
    await chooser.accept([join(src, 'pattern one.mp4')])
    await t.idle(pg)
    r = await t.state(pg, elsewhere)
    t.ok(r.Missing.length === 0 && !(await pg.$('.missing[role=alert]')), 'Relink… restored the clip')
    await pg.click('#back')
    await t.idle(pg)

    // after another restart both projects are still there
    await pg.close()
    srv.stop()
    srv = await t.serve(env)
    pg = await t.page(b, srv.url)
    t.ok((await names(pg)).sort().join() === 'Evening, with spaces,Morning walk', 'after a restart both projects are listed, one from its new place')
    await pg.screenshot({ path: join(shots, 'projects.png') })
    await pg.setViewport({ width: 390, height: 844, isMobile: true, hasTouch: true })
    await pg.reload()
    await t.idle(pg)
    t.ok(await pg.evaluate(() => document.documentElement.scrollWidth - innerWidth) <= 1, 'the project browser fits a 390 px phone')
    await pg.screenshot({ path: join(shots, 'projects-phone.png') })
    console.log('projects test passed; screenshots in', shots)
} finally {
    await b.close()
    srv.stop()
}
