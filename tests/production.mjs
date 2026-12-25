// Synthetic local CLI production workflow. No network or user library.
import { join } from 'node:path'
import { spawnSync, execFileSync } from 'node:child_process'
import { readdirSync, readFileSync, writeFileSync, copyFileSync, symlinkSync, renameSync } from 'node:fs'
import { createHash } from 'node:crypto'
import * as t from './lib.mjs'
const HOME = t.home('production'),
    root = join(HOME, 'Library')
const env = { HOME, PATH: process.env.PATH, RAYCUT_ROOT: root }
let project = join(root, 'Studio')
function cli(args, input, fail = false) {
    const r = spawnSync(t.BIN, args, { env, input: JSON.stringify(input), encoding: 'utf8' })
    const result = JSON.parse(r.stdout)
    if (!!r.status !== fail) throw Error(JSON.stringify(result))
    return result
}
const action = (data, fail) => cli([project, 'edit', JSON.stringify(data)], undefined, fail)
const base = cli(['create', 'Studio'])
const src = t.media(join(HOME, 'originals'))
const file = join(project, 'assets', 'screen.mp4')
copyFileSync(join(src, 'pattern two.mp4'), file)
symlinkSync(file, join(project, 'assets', 'link.mp4'))
writeFileSync(join(project, 'assets', 'bad.mp4'), 'not media')
const Source = { Origin: 'synthetic', Rights: 'original', Disclosure: 'none', Consent: 'no subjects', Approved: true }
const graphic = join(project, 'assets', 'still.png')
copyFileSync(join(src, 'still.png'), graphic)
const pose = { X: 0.5, Y: 0.12, Opacity: 1, Scale: 0.8 }
const request = {
    API: 1,
    Revision: base.Revision,
    Name: 'First',
    Op: 'propose',
    Steps: [
        { Op: 'import', Name: 'screen.mp4', SHA256: createHash('sha256').update(readFileSync(file)).digest('hex'), Source },
        {
            Op: 'brief',
            Brief: {
                Claims: [{ Statement: 'Synthetic demonstration', Reference: 'tests/lib.mjs', Approved: true }],
                Script: 'Two moments',
                Shots: ['Pattern'],
            },
        },
        {
            Op: 'transcript',
            Subtitles: '1\n00:00:00,000 --> 00:00:01,000\nFirst\n\n2\n00:00:01,500 --> 00:00:02,500\nSecond',
        },
        { Op: 'select', Index: 1, Track: 'v1' },
        { Op: 'select', Index: 0, Track: 'v1', At: 25 },
        { Op: 'transform', Track: 'v1', Clip: { Transform: { Mirror: true, Color: 0.9, Light: 0.05 } } },
        {
            Op: 'import',
            Name: 'still.png',
            SHA256: createHash('sha256').update(readFileSync(graphic)).digest('hex'),
            Source,
        },
        { Op: 'addtrack', Kind: 'video', Name: 'Inset' },
        { Op: 'order', Track: 'v2', To: 0 },
        { Op: 'insert', Track: 'v2', Clip: { Asset: 1, Frames: 1, Transform: { Size: 0.25, Left: 0, Top: 0, Color: 1 } } },
        { Op: 'title', Title: { Text: 'STUDIO', Start: 0, Frames: 25, From: pose, To: pose, Ease: 'linear' } },
        {
            Op: 'variants',
            Variants: ['youtube', 'shorts', 'square'].map((Platform) => ({
                Platform,
                X: 0.5,
                Y: 0.5,
                Fill: true,
                Burn: true,
                Normalize: true,
                Poster: 10,
            })),
        },
    ],
}
for (const Name of ['../screen.mp4', 'link.mp4', 'bad.mp4']) {
    cli([project, 'propose'], { ...request, Steps: [{ ...request.Steps[0], Name }] }, true)
}
cli([project, 'propose'], { ...request, Steps: [request.Steps[0], { Op: 'split', Track: 'v1' }] }, true)
t.ok(!readdirSync(join(project, 'media')).length, 'invalid step rolled back imported files')
const draft = cli([project, 'propose'], request)
t.ok(cli([project, 'inspect']).Revision === base.Revision, 'rejections and proposals leave main intact')
action({ Op: 'promote', Name: 'First', SHA256: base.Revision, Revision: base.Revision }, true)
t.ok(cli([project, 'inspect']).Revision === base.Revision, 'wrong draft hash cannot promote')
const main = action({ Op: 'promote', Name: 'First', SHA256: draft.Revision, Revision: base.Revision })
const Revision = main.Revision
const queue = { API: 1, Op: 'queue', Revision, Name: 'approved' }
action({ ...queue, Name: 'not reviewed' }, true)
action({ ...queue, Revision: base.Revision }, true)
for (const change of [
    { Op: 'source', Index: 0, Source: { ...Source, Approved: false } },
    { Op: 'brief', Brief: { Claims: [{ Statement: 'Draft only', Reference: 'pending', Approved: false }] } },
]) {
    const altered = action({ ...change, Revision })
    const refusal = action({ ...queue, Revision: altered.Revision }, true)
    t.ok(refusal.Error.includes('review'), 'reject unresolved ' + change.Op)
    t.ok(cli([project, 'undo']).Revision === Revision, 'restore exact approved cut')
}
const master = cli([project, 'export'])
t.ok(t.probe(master.Output).streams[0].width === 1280, 'master exported')
const job = action({ API: 1, Op: 'queue', Name: 'approved', Revision }).Job
cli([project, 'cancel', job.ID])
async function wait(id) {
    for (let i = 0; i < 600; i++) {
        await t.sleep(200)
        const j = cli([project, 'job', id]).Job
        if (j.Error) throw Error(j.Error)
        if (['complete', 'cancelled'].includes(j.State)) return j
    }
    throw Error('job timed out')
}
t.ok((await wait(job.ID)).State === 'cancelled', 'cancel')
t.ok(readdirSync(join(project, 'exports')).length === 1, 'cancel left only master')
const done = await wait(action({ Op: 'retry', Name: job.ID, Revision }).Job.ID)
t.ok(done.Completed.length === 3, 'retry rendered three destinations')
for (const d of done.Completed) {
    const path = join(project, d.Movie),
        info = t.probe(path)
    const video = info.streams.find((s) => s.codec_type === 'video')
    t.ok(
        video.width === d.Width &&
            video.height === d.Height &&
            +video.nb_frames === 50 &&
            info.streams.some((s) => s.codec_type === 'audio' && +s.sample_rate === 48000),
        'verified ' + d.Movie,
    )
    t.ok(d.Levels.some((x) => x.endsWith('LUFS')) && !d.PeakWarning, 'checked loudness and peak')
    const color = execFileSync('ffmpeg', [
        '-v',
        'error',
        '-i',
        path,
        '-frames:v',
        '2',
        '-vf',
        'crop=8:8:2:2,scale=1:1',
        '-pix_fmt',
        'rgb24',
        '-f',
        'rawvideo',
        '-',
    ])
    t.ok(
        color[0] > 220 && color[1] > 130 && color[2] < 50 && !color.slice(0, 3).equals(color.slice(3)),
        'decoded one-frame orange inset',
    )
    const frame = execFileSync('ffmpeg', [
        '-v',
        'error',
        '-i',
        path,
        '-frames:v',
        '1',
        '-vf',
        'scale=64:64',
        '-pix_fmt',
        'gray',
        '-f',
        'rawvideo',
        '-',
    ])
    t.ok(Math.max(...frame) > 180 && Math.min(...frame) < 70, 'decoded contrast')
    const stem = path.slice(0, -4)
    t.ok(
        readFileSync(stem + '.srt', 'utf8').indexOf('Second') < readFileSync(stem + '.srt', 'utf8').indexOf('First') &&
            readFileSync(stem + '.vtt', 'utf8').startsWith('WEBVTT') &&
            readFileSync(stem + '.jpg').length > 1000 &&
            JSON.parse(readFileSync(stem + '.json')).Revision === Revision,
        'caption order, poster and manifest',
    )
}
renameSync(project, join(root, 'Moved'))
project = join(root, 'Moved')
t.ok(cli([project, 'validate']).Revision === Revision, 'portable cut unchanged')
console.log(project)
