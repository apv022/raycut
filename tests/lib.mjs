// Shared helpers for the browser tests. They drive a real headless Chromium through
// puppeteer-core. Desktop file drops are synthetic: the page receives DragEvents whose
// DataTransfer holds File objects built from the test media, because a headless browser has
// no desktop to drag from. Mouse and touch drags inside the page are real input events.
import { spawn, execFileSync } from 'node:child_process'
import { mkdtempSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join, basename } from 'node:path'
import { createRequire } from 'node:module'

const require = createRequire(import.meta.url)
const puppeteer = require(process.env.PUPPETEER || 'puppeteer-core')
export const BIN = process.env.RAYCUT || new URL('../raycut', import.meta.url).pathname
export const CHROMIUM = process.env.CHROMIUM || '/usr/bin/chromium'
export const sleep = ms => new Promise(r => setTimeout(r, ms))
export const log = (...a) => console.log('·', ...a)
export function ok(cond, msg) {
    if (!cond) throw new Error('FAILED: ' + msg)
    console.log('✓', msg)
}

// media makes synthetic footage: two test-pattern videos with tones, a WAV and a PNG.
export function media(dir) {
    mkdirSync(dir, { recursive: true })
    const ff = (...a) => execFileSync('ffmpeg', ['-v', 'error', '-y', ...a])
    ff('-f', 'lavfi', '-i', 'testsrc=size=640x360:rate=25:duration=4', '-f', 'lavfi', '-i', 'sine=frequency=440:duration=4', '-shortest', '-c:v', 'libx264', '-pix_fmt', 'yuv420p', '-c:a', 'aac', join(dir, 'pattern one.mp4'))
    ff('-f', 'lavfi', '-i', 'testsrc2=size=640x360:rate=25:duration=3', '-f', 'lavfi', '-i', 'sine=frequency=660:duration=3', '-shortest', '-c:v', 'libx264', '-pix_fmt', 'yuv420p', '-c:a', 'aac', join(dir, 'pattern two.mp4'))
    ff('-f', 'lavfi', '-i', 'sine=frequency=220:duration=6', join(dir, 'tone.wav'))
    ff('-f', 'lavfi', '-i', 'color=c=orange:s=640x360', '-frames:v', '1', join(dir, 'still.png'))
    return dir
}

export function home(name) {
    const h = mkdtempSync(join(tmpdir(), 'raycut-' + name + '-'))
    return h
}

export async function serve(env, args = ['serve']) {
    const child = spawn(BIN, args, { env: { PATH: process.env.PATH, ...env }, stdio: ['ignore', 'pipe', 'pipe'] })
    const url = await new Promise((resolve, reject) => {
        let out = ''
        child.stdout.on('data', d => {
            out += d
            const m = out.match(/https?:\/\/\S+/)
            if (m) resolve(m[0])
        })
        child.stderr.on('data', d => process.stderr.write(d))
        child.on('exit', c => reject(new Error('raycut exited ' + c + ' ' + out)))
        setTimeout(() => reject(new Error('no URL from raycut: ' + out)), 10000)
    })
    return { child, url, stop: () => child.kill() }
}

export async function browser() {
    return puppeteer.launch({ executablePath: CHROMIUM, args: ['--no-sandbox', '--headless=new', '--autoplay-policy=no-user-gesture-required'] })
}

export async function page(b, url, { width = 1440, height = 900, touch = false } = {}) {
    const pg = await b.newPage()
    await pg.setViewport({ width, height, hasTouch: touch, isMobile: touch, deviceScaleFactor: 1 })
    pg.csp = []
    pg.on('pageerror', e => console.log('pageerror', e.message))
    pg.on('console', m => {
        if (/Content Security Policy|Refused to/.test(m.text())) pg.csp.push(m.text())
    })
    pg.on('dialog', d => d.accept(pg.promptAnswer ?? undefined))
    await pg.goto(url)
    await idle(pg)
    return pg
}

// idle waits until the editor is not busy.
export async function idle(pg, ms = 60000) {
    await pg.waitForFunction(() => document.querySelector('main') && !document.body.classList.contains('busy') && document.querySelector('#status')?.textContent !== 'Working…', { timeout: ms, polling: 50 })
    await sleep(60)
}
export const status = pg => pg.$eval('#status', e => e.textContent)
export async function state(pg, project) {
    // read the project through the same API the page uses
    return pg.evaluate(async (project, cut) => {
        const r = await fetch('/command?' + new URLSearchParams({ project, cut }), { method: 'POST', headers: { 'X-RayCut': '1' }, body: JSON.stringify({ Op: 'inspect' }) })
        return r.json()
    }, project, '')
}

// dropFiles dispatches a synthetic desktop drop of files at the centre of selector, or at
// (x, y) inside it.
export async function dropFiles(pg, files, selector, fx = .5, fy = .5) {
    const payload = files.map(f => ({ name: basename(f), type: f.endsWith('.wav') ? 'audio/wav' : f.endsWith('.png') ? 'image/png' : 'video/mp4', b64: readFileSync(f).toString('base64') }))
    return pg.evaluate(async (payload, selector, fx, fy) => {
        const el = document.querySelector(selector)
        const r = el.getBoundingClientRect()
        const x = r.left + r.width * fx, y = r.top + r.height * fy
        const dt = new DataTransfer()
        for (const f of payload) {
            const bin = Uint8Array.from(atob(f.b64), c => c.charCodeAt(0))
            dt.items.add(new File([bin], f.name, { type: f.type }))
        }
        const target = document.elementFromPoint(x, y)
        const fire = type => target.dispatchEvent(new DragEvent(type, { bubbles: true, cancelable: true, clientX: x, clientY: y, dataTransfer: dt }))
        fire('dragenter')
        fire('dragover')
        const ghost = document.querySelector('#ghost')
        const seen = ghost && !ghost.hidden ? { label: ghost.textContent, bad: ghost.classList.contains('bad') } : null
        fire('drop')
        return seen
    }, payload, selector, fx, fy)
}

export async function box(pg, selector) {
    const el = await pg.$(selector)
    if (!el) throw new Error('missing ' + selector)
    await el.evaluate(e => e.scrollIntoView({ block: 'nearest', inline: 'nearest' }))
    await sleep(50)
    return el.boundingBox()
}

export async function mouseDrag(pg, from, to, steps = 12) {
    await pg.mouse.move(from.x, from.y)
    await pg.mouse.down()
    for (let i = 1; i <= steps; i++) {
        await pg.mouse.move(from.x + (to.x - from.x) * i / steps, from.y + (to.y - from.y) * i / steps)
        await sleep(16)
    }
    await pg.mouse.up()
}

// touchDrag sends real touch input through CDP. hold is how long the finger rests first.
export async function touchDrag(pg, from, to, hold = 0, steps = 10) {
    const cdp = await pg.target().createCDPSession()
    const pt = p => [{ x: p.x, y: p.y, id: 1 }]
    await cdp.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: pt(from) })
    if (hold) await sleep(hold)
    for (let i = 1; i <= steps; i++) {
        await cdp.send('Input.dispatchTouchEvent', { type: 'touchMove', touchPoints: pt({ x: from.x + (to.x - from.x) * i / steps, y: from.y + (to.y - from.y) * i / steps }) })
        await sleep(20)
    }
    await cdp.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] })
    await cdp.detach()
}

export function probe(file) {
    return JSON.parse(execFileSync('ffprobe', ['-v', 'error', '-show_entries', 'stream=codec_type,codec_name,width,height,nb_frames,duration,sample_rate', '-of', 'json', file]))
}

export function save(file, text) { writeFileSync(file, text) }
