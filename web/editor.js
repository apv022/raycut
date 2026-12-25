import {
    init
} from './kit/menu.js'

// RayCut editor. The server owns the project: every change is one command that returns the
// new revision, so one drag, drop or button press is one undoable edit.

const $ = s => document.querySelector(s),
    all = s => [...document.querySelectorAll(s)],
    main = $('main'),
    nav = $('nav'),
    esc = s => String(s).replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;').replaceAll('"', '&quot;'),
    FPS = 25
let folder = '',
    cut = '',
    p, rev, redo = false,
    missing = [],
    list, sel = {
        track: '',
        index: 0
    },
    busy = false,
    preview = ''
const message = (s, tone = '') => {
    const status = $('#status')
    status.textContent = s
    status.title = s
    status.dataset.tone = tone
    status.classList.toggle('output', s.endsWith('.mp4'))
    status.dataset.label = s.includes('/exports/preview-') ? 'Preview ready' : 'Export saved · File → Folder & exports'
}
async function task(fn) {
    if (busy) return
    busy = true
    document.body.classList.add('busy')
    message('Working…')
    try {
        await fn()
        if ($('#status').textContent === 'Working…') message('')
    } catch (e) {
        message(e.message, 'error')
    } finally {
        busy = false
        document.body.classList.remove('busy')
    }
}
async function api(Op, data = {}, file, extra = {}) {
    const params = new URLSearchParams({
        project: folder,
        cut,
        name: file?.name || '',
        rev: rev || '',
        ...extra
    })
    const response = await fetch((file ? '/upload?' : '/command?') + params, {
        method: 'POST',
        headers: {
            'X-RayCut': '1'
        },
        body: file || JSON.stringify({
            Op,
            ...data
        })
    })
    if (!response.ok) throw Error(await response.text())
    const r = await response.json()
    if (r.Error) throw Error(r.Error)
    return r
}
const movie = path => '/movie?' + new URLSearchParams({
    project: folder,
    path: 'exports/' + path
})
const art = (track, i) => '/art?' + new URLSearchParams({
    project: folder,
    cut,
    track,
    i,
    rev
})
const svg = id => `<svg class="ui-icon" aria-hidden="true"><use href="/web/kit/icons.svg#${id}"/></svg>`
const btn = (id, label, icon, extra = '') => `<button class="ui-button" id="${id}" ${extra}>${icon?svg(icon):''}${label}</button>`
const primary = 'data-variant="primary"'
const mobile = () => matchMedia('(max-width: 900px)').matches
const sheet = $('#sheet')
$('#close').onclick = () => sheet.close()

function dialog(title, html) {
    sheet.querySelector('h2').textContent = title
    $('#content').innerHTML = html
    sheet.showModal()
}

function clock(frame) {
    const s = Math.floor(frame / FPS)
    return [Math.floor(s / 60), s % 60, frame % FPS].map(n => String(n).padStart(2, '0')).join(':')
}
const seconds = n => (n / FPS).toFixed(n % FPS ? 2 : 0).replace(/(\.\d*?)0+$/, '$1').replace(/\.$/, '') + ' s'

// ---------- project list ----------
let tab = 'active',
    search = ''
const byPath = path => list.Items.find(v => v.Path === path)
const placeNote = () => list.Hosted ? ` · folders on ${esc(list.Place || 'the host')}, not this device` : ''

function projects() {
    const active = list.Items.filter(v => v.Status !== 'done')
    return active.map(v => `<div class="project row ${v.Path===folder?'selected':''}"><button data-open="${esc(v.Path)}" title="${esc(v.Path)}">${svg('folder')}<span>${esc(v.Name)}</span></button>${v.Recent?`<button title="Remove from recent" aria-label="Remove ${esc(v.Name)} from recent" data-hide="${esc(v.Path)}">${svg('close')}</button>`:''}</div>`).join('') || '<p class=hint>No active projects</p>'
}

function connectProjects() {
    all('[data-open]').forEach(b => b.onclick = () => task(() => openProject(b.dataset.open)))
    all('[data-hide]').forEach(b => b.onclick = () => task(async () => {
        await withProject(b.dataset.hide, () => api('forget'))
        if (folder) await update(await api('inspect'))
        else await home()
    }))
    all('[data-status]').forEach(b => b.onclick = () => task(async () => {
        const v = await withProject(b.dataset.path, () => api(b.dataset.status))
        await home()
        message(v.Status === 'done' ? `${v.Name} moved to Done. Nothing was moved or deleted.` : `${v.Name} is active again`)
    }))
}
async function withProject(path, fn) {
    const old = folder
    folder = path
    try {
        return await fn()
    } finally {
        folder = old
    }
}

function row(v) {
    const done = v.Status === 'done'
    return `<article class=row><div>${svg('folder')} <b>${esc(v.Name)}</b><p>${esc(v.Path)} · ${v.Exports.length} ${v.Exports.length===1?'render':'renders'}</p></div><button class="ui-button" data-open="${esc(v.Path)}">Open</button><button class="ui-button" data-status="${done?'active':'done'}" data-path="${esc(v.Path)}">${done?'Restore to Active':'Mark done'}</button>${v.Recent&&!done?`<button title="Remove from recent" aria-label="Remove ${esc(v.Name)} from recent" data-hide="${esc(v.Path)}">${svg('close')}</button>`:''}</article>`
}

function drawList() {
    const q = search.toLowerCase()
    const match = v => !q || v.Name.toLowerCase().includes(q) || v.Path.toLowerCase().includes(q)
    const items = list.Items.filter(v => (v.Status === 'done') === (tab === 'done') && match(v))
    let html
    if (tab === 'done') html = items.map(row).join('') || `<p class=hint>${q?'No done projects match.':'Nothing here yet. Mark a finished video done to tidy the active list; its folder stays where it is.'}</p>`
    else {
        const recent = items.filter(v => v.Recent).slice(0, 8),
            rest = items.filter(v => !recent.includes(v))
        html = (recent.length ? '<h2>Recent</h2>' + recent.map(row).join('') : '') + (rest.length ? `<h2>${recent.length?'Other projects':'Projects'}</h2>` + rest.map(row).join('') : '') || `<p class=hint>${q?'No active projects match.':'No projects yet. Create one above.'}</p>`
    }
    $('#plist').innerHTML = html
    for (const t of ['active', 'done']) $('#tab-' + t).setAttribute('aria-selected', t === tab)
    connectProjects()
}
async function home() {
    list = await api('list')
    destroy()
    folder = ''
    cut = ''
    preview = ''
    p = null
    document.body.className = 'library'
    document.title = 'Projects · RayCut'
    nav.innerHTML = '<b>Projects</b><span class=ui-spacer></span>' + (list.Single ? '' : btn('openFolder', 'Open folder…', 'folder') + btn('settings', 'Settings', 'settings'))
    const count = st => list.Items.filter(v => (v.Status === 'done') === (st === 'done')).length
    main.innerHTML = `<div class="home ui-stack"><h1>Projects</h1><p class=where>New projects go in <code>${esc(list.Root)}</code>${placeNote()}</p>${list.Single?'':`<form class=row><input required aria-label="Project name" placeholder="New project name" maxlength=90>${btn('new','New project','plus',primary)}</form>`}
 <div class="row lists"><div role=tablist aria-label="Project lists"><button role=tab id=tab-active>Active <small>${count('active')}</small></button><button role=tab id=tab-done>Done <small>${count('done')}</small></button></div><input type=search id=find aria-label="Search projects" placeholder="Search projects" value="${esc(search)}"></div>
 <section id=plist role=tabpanel></section></div>`
    if ($('form')) $('form').onsubmit = e => {
        e.preventDefault()
        task(() => openProject($('form input').value, 'init'))
    }
    $('#tab-active').onclick = () => (tab = 'active', drawList())
    $('#tab-done').onclick = () => (tab = 'done', drawList())
    $('#find').oninput = e => (search = e.target.value, drawList())
    if ($('#settings')) $('#settings').onclick = settings
    if ($('#openFolder')) $('#openFolder').onclick = () => picker('open')
    drawList()
}

function settings() {
    const overridden = list.RootSource === 'RAYCUT_ROOT' || list.RootSource === '--root'
    dialog('Settings', `<h3>Default project folder</h3><p>New projects are created here. Changing it moves nothing: earlier projects stay where they are and stay listed.</p><p><code id=rootPath>${esc(list.Root)}</code></p>${list.Hosted?`<p class=hint>This is a folder on ${esc(list.Place||'the host')}, not on the device you are using.</p>`:''}${overridden?`<p class=hint>${esc(list.RootSource)} sets the folder for this run. A folder chosen here is saved and used when it isn't set.</p>`:''}<div class=row><button class=primary id=chooseRoot>Choose folder…</button></div>${list.Roots.length>1?`<p class=hint>Also listed: ${list.Roots.slice(1).map(esc).join(', ')}</p>`:''}`)
    $('#chooseRoot').onclick = () => picker('root')
}

// picker browses folders on the machine running RayCut, within the allowed roots.
async function picker(mode, path = '') {
    let b
    try {
        b = await api('browse', {
            Name: path
        })
    } catch (e) {
        return message(e.message, 'error')
    }
    const title = mode === 'root' ? 'Choose the default project folder' : 'Open a project folder'
    dialog(title, `<p class=hint>${b.Hosted?`Folders on ${esc(b.Place||'the host')}, not this device.`:'Folders on this computer.'}</p><div class=row><button id=up ${b.Parent?'':'disabled'}>↑ Up</button><code class=crumb>${esc(b.Path)}</code></div>
 <div class=folders>${b.Folders.map(f=>`<div class=row><button class=dir data-dir="${esc(f.Path)}">${svg('folder')} ${esc(f.Name)}</button>${f.Project?(mode==='open'?`<button class=primary data-pick="${esc(f.Path)}">Open project</button>`:'<small>project</small>'):''}</div>`).join('')||'<p class=hint>No folders here.</p>'}</div>
 <div class=row><button id=mkdir>New folder</button><span class=ui-spacer></span>${mode==='root'?`<button class=primary id=useHere>Use this folder</button>`:''}</div>`)
    $('#up').onclick = () => picker(mode, b.Parent)
    all('[data-dir]').forEach(x => x.onclick = () => picker(mode, x.dataset.dir))
    all('[data-pick]').forEach(x => x.onclick = () => task(async () => {
        await api('addproject', {
            Name: x.dataset.pick
        })
        sheet.close()
        await openProject(x.dataset.pick)
    }))
    $('#mkdir').onclick = async () => {
        const name = prompt('New folder name')
        if (!name) return
        try {
            const r = await withProject(b.Path, () => api('mkdir', {
                Name: name
            }))
            picker(mode, r.Path)
        } catch (e) {
            message(e.message, 'error')
        }
    }
    if ($('#useHere')) $('#useHere').onclick = () => task(async () => {
        list = await api('setroot', {
            Name: b.Path
        })
        sheet.close()
        await home()
        message('New projects now go in ' + list.Root)
    })
}
async function openProject(s, op = 'open', revision = '') {
    const old = [folder, cut]
    folder = s
    cut = revision
    let result
    try {
        result = await api(op)
    } catch (e) {
        [folder, cut] = old
        throw e
    }
    folder = result.Path
    sel = {
        track: '',
        index: 0
    }
    preview = ''
    current = 0
    zoom = 1
    scrollX = 0
    document.body.classList.remove('library', 'drawer')
    await update(result)
}

// ---------- model helpers ----------
const visual = a => a.Kind !== 'audio'
const fits = (t, a) => t.Kind === 'video' ? visual(a) : a.Audio
const fileKind = type => type.startsWith('audio/') ? 'audio' : type.startsWith('image/') ? 'photo' : type.startsWith('video/') ? 'video' : ''
const fileFits = (t, kind) => t.Kind === 'video' ? kind === 'video' || kind === 'photo' : kind === 'audio' || kind === 'video'
const trackOf = id => p.Tracks.find(t => t.ID === id)
const itemOf = s => s.track === 'Titles' ? p.Titles[s.index] : trackOf(s.track)?.Clips[s.index]
const nameOf = (s, c) => s.track === 'Titles' ? c.Text : p.Assets[c.Asset].Name
const sourceLength = c => p.Assets[c.Asset].Kind === 'photo' ? 90000 : p.Assets[c.Asset].Frames
// A start inside a clip moves to that clip's end, as the server's ripple insert does.
function landing(t, start) {
    for (const o of t.Clips)
        if (o.Start < start && start < o.Start + o.Frames) start = o.Start + o.Frames
    return Math.max(0, start)
}

function blocker(t, start, frames, skip = -1) {
    return t.Clips.find((o, i) => i !== skip && o.Start < start + frames && start < o.Start + o.Frames)
}

function topVisual(frame) {
    for (const t of p.Tracks) {
        if (t.Kind !== 'video' || t.Mute) continue
        const i = t.Clips.findIndex(c => c.Start <= frame && frame < c.Start + c.Frames)
        if (i >= 0) return missing.includes(t.Clips[i].Asset) ? null : [t.ID, i]
    }
    return null
}

// ---------- editor ----------
let destroy = () => {},
    current = 0,
    zoom = 1,
    span = 0,
    total = 0,
    px = 1,
    item, scrollX = 0
const actions = [
    ['inspect', 'Edit properties', 'Enter'],
    ['split', 'Split at playhead', 'S'],
    ['trimStart', 'Trim start to playhead', '['],
    ['trimEnd', 'Trim end to playhead', ']'],
    ['earlier', 'Nudge 1 s earlier', 'Alt ←'],
    ['later', 'Nudge 1 s later', 'Alt →'],
    ['up', 'Move to track above', 'Alt ↑'],
    ['down', 'Move to track below', 'Alt ↓'],
    ['duplicate', 'Duplicate', 'Shift D'],
    ['mute', 'Mute / set 100%', 'M'],
    ['remove', 'Remove', 'Del']
]
const keys = [
    ['Play or pause', 'Space'],
    ['Build preview', 'P'],
    ['Undo', 'Ctrl Z'],
    ['Redo', 'Ctrl Shift Z'],
    ['Step frame', '← →'],
    ['Clip tools', 'Shift F10'],
    ['Import', 'I'],
    ['Move track up or down', 'Alt Shift ↑ ↓'],
    ...actions.map(([, name, key]) => [name, key]),
    ['Drag a clip', 'Move in time or to another track'],
    ['Drag a clip edge', 'Trim'],
    ['Drag a track grip', 'Reorder tracks'],
    ['On touch', 'Press and hold, then drag']
]

function menu(id, label, entries) {
    return `<div class="ui-menu" role=menu id="${id}" aria-label="${esc(label)}" popover>${entries.map(([action,text,key])=>`<button role="menuitem" data-value="${action}">${text}<kbd>${key||''}</kbd></button>`).join('')}</div>`
}

function media() {
    return p.Assets.map((a, i) => `<div class="asset ${missing.includes(i)?'missing':''}" draggable=true data-asset=${i} title="Drag onto a track">${visual(a)&&!missing.includes(i)?`<img alt="" loading="lazy" draggable=false src="${esc(art('Assets',i))}">`:'<span class=note>♫</span>'}<div><b>${esc(a.Name)}</b><small>${missing.includes(i)?'Missing':a.Kind==='photo'?'Photo':seconds(a.Frames)}</small></div><div class=row><button data-caption=${i}>Captions ${a.Cues?.length||""}</button><button data-add=${i} aria-label="Add ${esc(a.Name)} at the playhead">＋ Add</button></div></div>`).join('') || '<p class=hint>Drop video, photos or audio here, or use Import.</p>'
}

async function update(r) {
    destroy()
    p = r.Project
    rev = r.Revision
    redo = r.Redo
    missing = r.Missing || []
    document.title = p.Name + ' · RayCut'
    list = await api('list')
    item = byPath(folder)
    if (!item) throw Error('Project unavailable. Reload.')
    const revisions = await api('revisions')
    if (!preview) {
        const match = item.Exports.find(x => /^(preview|export)-.*\.mp4$/.test(x) && x.includes('-' + rev.slice(0, 12) + '-'))
        if (match) preview = movie(match)
    }
    total = p.Tracks.reduce((n, t) => Math.max(n, ...t.Clips.map(c => c.Start + c.Frames)), 0)
    total = Math.max(total, ...p.Titles.map(t => t.Start + t.Frames))
    span = Math.max(250, total + 125)
    current = Math.min(current, Math.max(0, total - 1))
    if (!itemOf(sel)) sel = p.Tracks.flatMap(t => t.Clips.length ? [{
        track: t.ID,
        index: 0
    }] : [])[0] || {
        track: '',
        index: 0
    }
    nav.innerHTML = `
 ${btn('drawer','', 'menu','aria-label="Projects and media"')}
 ${btn('back','Projects','folder')}${btn('files','File','chevron-down','data-ui-menu="filemenu"')}
 ${menu('filemenu','File',[['library','Projects'],['rename','Rename project'],['downloads','Folder & exports'],['help','Keyboard shortcuts','?']])}
 <b id="project">${esc(p.Name)}</b>
 ${btn('rename','','edit','title="Rename project" aria-label="Rename project"')}
 ${revisions.length||cut?`<select id=cut aria-label="Cut"><option value="">Main cut</option>${revisions.map(n=>`<option value="${esc(n)}">Revision: ${esc(n)}</option>`).join('')}</select>`:''}
 ${cut?btn('promote','Use as main cut',null,'title="Replace the main cut with this revision (undoable)"'):''}
 <span class=ui-spacer></span>
 ${btn('import','Import','upload','title="Import (I)"')}<input type=file id=picker multiple hidden accept="video/*,audio/*,image/*">
 ${btn('undo','<span>Undo</span>','undo',p.Parent?'title="Undo (Ctrl Z)"':'disabled')}
 ${btn('redo','<span>Redo</span>','undo',redo?'title="Redo (Ctrl Shift Z)"':'disabled')}
 ${btn('title','Title','plus')}${btn('lower','Lower third')}
 <select id=aspect aria-label=Aspect><option>16:9</option><option>9:16</option></select>
 ${btn('export','Export MP4',null,primary)}`
    const gone = missing.map(i => p.Assets[i])
    main.innerHTML = `<aside id=rail>
 <div class=row><h2>Projects</h2><button id=all title="All projects" aria-label="All projects">${svg('folder')}</button><button id=hideRail aria-label="Close sidebar">${svg('close')}</button></div>
 <div class=projects>${projects()}</div>
 <div class=row><h2>Media <small>${p.Assets.length}</small></h2><button id=add title="Import files" aria-label="Import files">${svg('plus')}</button></div>
 <input type=search id=binsearch placeholder="Find media" aria-label="Find media"><div id=media>${media()}</div>
 <footer><button id=downloads>${svg('file')} Files & exports</button><button id=help title="Shortcuts (?)" aria-label="Keyboard shortcuts">?</button><small>${cut?esc(cut)+' · ':''}${rev.slice(0,12)}</small></footer></aside>
 <div class=work>
 ${gone.length?`<div class=missing role=alert><b>${gone.length} missing ${gone.length>1?'files':'file'}:</b> ${gone.map((a,k)=>`<span>${esc(a.Name)} <code>media/${esc(a.File)}</code> <button data-relink=${missing[k]}>Relink…</button></span>`).join(' ')}<small>If the project folder is still syncing, wait for these files and reload. Otherwise relink each one to a copy of the original.</small></div>`:''}
 <div class=upper><section class=stage><div id=monitor><div id=guides hidden></div>${preview?`<video playsinline controls preload="auto" src="${esc(preview)}"></video>`:total?'<img id=still alt="Source still"><small id=badge>Source still, not a render</small>':'<p class=hint>Drop footage here or on the timeline to start.</p>'}</div>
 <div class=transport>${btn('play','▷',null,'aria-label="Play or pause (Space)"')}<code id=time></code><small>/ ${clock(total)}</small><button id=safe aria-pressed=false title="Toggle safe area">Safe</button><button id=produce>Produce</button>${btn('preview',preview?'Rebuild':'Preview','refresh','title="Render preview (P)"')}</div></section>
 <aside id=inspector></aside></div>
 <section class=timeline><div class=bar><h2>Timeline</h2><small>25 fps</small>
 ${btn('tools','Clip tools','more','data-ui-menu="toolsMenu"')}${menu('toolsMenu','Clip tools',actions)}
 ${btn('quick','Split',null,'title="Split at playhead (S)"')}
 ${btn('addtrack','Track','plus','data-ui-menu="trackAdd" title="Add a track"')}${menu('trackAdd','Add track',[['video','Video track'],['audio','Audio track']])}
 <span class=ui-spacer></span>${btn('less','','minus','aria-label="Zoom out"')}${btn('fit','Fit')}${btn('more','','plus','aria-label="Zoom in"')}</div>
 <div id=tracks></div></section></div>`
    connectProjects()
    $('#drawer').onclick = () => document.body.classList.toggle('drawer')
    $('#hideRail').onclick = () => document.body.classList.remove('drawer')
    $('#back').onclick = $('#all').onclick = () => task(home)
    $('#import').onclick = $('#add').onclick = () => $('#picker').click()
    $('#help').onclick = () => dialog('Keyboard and mouse', keys.map(([name, key]) => `<div class=row>${name}<kbd>${key}</kbd></div>`).join(''))
    productionControls()
    $('#filemenu').addEventListener('ui:select', e => $(e.detail.value === 'library' ? '#back' : '#' + e.detail.value).click())
    $('#rename').onclick = () => {
        const Name = prompt('Display name', p.Name)
        if (Name) edit('rename', {
            Name
        })
    }
    $('#undo').onclick = () => edit('undo')
    $('#redo').onclick = () => edit('redo')
    $('#aspect').value = p.Aspect
    $('#aspect').onchange = e => edit('aspect', {
        Aspect: e.target.value
    })
    if ($('#cut')) {
        $('#cut').value = cut
        $('#cut').onchange = e => task(() => openProject(folder, 'open', e.target.value))
    }
    if ($('#promote')) $('#promote').onclick = () => {
        if (!confirm(`Replace the main cut with revision “${cut}”? The current main cut stays in its undo history.`)) return
        task(async () => {
            const name = cut
            const r = await api('promote', {
                Name: name, SHA256: rev, Revision: p.Proposal?.Base
            }, null, {cut: ''})
            cut = ''
            preview = ''
            await update(r)
            message('Main cut now matches ' + name)
        })
    }
    $('#export').onclick = () => build('export')
    $('#preview').onclick = () => build('preview')
    $('#picker').onchange = e => {
        const files = [...e.target.files]
        e.target.value = ''
        if (relinking >= 0) relink(relinking, files[0])
        else upload(files)
    }
    all('[data-relink]').forEach(b => b.onclick = () => {
        relinking = +b.dataset.relink
        $('#picker').click()
    })
    all('[data-add]').forEach(b => b.onclick = () => addAsset(+b.dataset.add))
    for (const lower of [true, false]) $(lower ? '#lower' : '#title').onclick = () => {
        const Y = lower ? .82 : .5
        edit('title', {
            Title: {
                Text: lower ? 'Your name' : 'Your title',
                Frames: 75,
                Start: current,
                Ease: 'smooth',
                From: {
                    X: .04,
                    Y,
                    Scale: .75,
                    Opacity: .2
                },
                To: {
                    X: lower ? .15 : .5,
                    Y,
                    Scale: 1,
                    Opacity: 1
                }
            }
        }, r => ({
            track: 'Titles',
            index: r.Project.Titles.length - 1
        }))
    }
    $('#toolsMenu').addEventListener('ui:select', e => perform(e.detail.value))
    $('#trackAdd').addEventListener('ui:select', e => edit('addtrack', {
        Kind: e.detail.value
    }))
    $('#quick').onclick = () => perform('split')
    $('#play').onclick = toggle
    for (const [id, ratio] of [
            ['less', .5],
            ['fit', 0],
            ['more', 2]
        ]) $('#' + id).onclick = () => {
        zoom = Math.min(64, Math.max(1, zoom * ratio))
        draw()
        follow()
    }
    connectDrops()
    draw()
    destroy = init()
    inspect()
    const video = $('video')
    if (video) {
        video.onloadedmetadata = () => video.currentTime = current / FPS
        video.ontimeupdate = () => {
            current = Math.round(video.currentTime * FPS)
            sync()
            if (!video.paused) follow()
        }
        video.onplay = () => $('#play').textContent = 'Ⅱ'
        video.onpause = () => $('#play').textContent = '▷'
    }
}

// ---------- timeline drawing ----------
// Markup carries computed styles in data-style and they are applied through the CSSOM, because
// the Content-Security-Policy (RayCut's and Sol's) forbids inline style attributes.
function styled(root) {
    for (const el of root.querySelectorAll('[data-style]')) el.style.cssText = el.dataset.style
}

function captionLane() {
    const buttons = []
    for (const t of p.Tracks) {
        if (t.Mute) continue
        for (const clip of t.Clips) {
            const cues = p.Assets[clip.Asset].Cues || []
            for (const [index, q] of cues.entries()) {
                if (q.In >= clip.In + clip.Frames) break
                if (q.Out <= clip.In) continue
                const start = clip.Start + Math.max(q.In - clip.In, 0)
                const length = Math.min(q.Out, clip.In + clip.Frames) - Math.max(q.In, clip.In)
                buttons.push(`<button data-cue="${start}" data-index="${index}" data-source="${clip.Asset}" data-style="left:${start*px}px;width:${Math.max(1,length*px-1)}px" title="${esc(q.Text)}" class="${q.Highlight?'highlight':''}">${esc(q.Text)}</button>`)
                if (buttons.length >= 2000) return '<div class="lane cc"><b>Captions</b><small>Open source captions to review this dense cut</small></div>'
            }
        }
    }
    return buttons.length ? `<div class="lane cc"><b>Captions</b><div class=body>${buttons.join('')}</div></div>` : ''
}

function draw() {
    const sc = $('#tracks')
    const width = Math.min(100000, Math.max(440, sc.clientWidth - (mobile() ? 66 : 132)) * zoom)
    px = width / span
    const step = Math.max(1, Math.ceil(78 / px / FPS)) * FPS
    let ticks = ''
    for (let n = 0; n < span; n += step) ticks += `<small data-style="left:${px*n}px">${clock(n).slice(0,5)}</small>`
    const ends = []
    const titles = p.Titles.map((c, i) => {
        let lane = ends.findIndex(e => e <= c.Start)
        if (lane < 0) lane = ends.length
        ends[lane] = c.Start + c.Frames
        return clipButton('Titles', i, c, lane)
    }).join('')
    const head = t => `<b><button class=grip data-grip="${t.ID}" aria-label="Reorder ${esc(t.Name)}: drag, or Alt Shift arrow keys" title="Drag to reorder">⠿</button><span>${esc(t.Name)}</span><button class=mute data-mute="${t.ID}" aria-pressed=${t.Mute} aria-label="${t.Mute?'Unmute':'Mute'} ${esc(t.Name)}" title="${t.Kind==='video'?'Hide and mute':'Mute'}">${t.Mute?'◌':'●'}</button><button class=tmenu data-ui-menu="tm-${t.ID}" aria-label="${esc(t.Name)} options">${svg('more')}</button></b>${menu('tm-'+t.ID,t.Name,[['up','Move track up'],['down','Move track down'],['mute',t.Mute?'Unmute track':(t.Kind==='video'?'Hide and mute track':'Mute track')],['name','Rename track'],['drop','Remove empty track']])}`
    const rows = p.Tracks.map(t => `<div class="lane ${t.Kind==='video'?'Video':'Music'} ${t.Mute?'muted':''}" data-track="${t.ID}" data-kind="${t.Kind}">${head(t)}<div class=body>${t.Clips.map((c,k)=>clipButton(t.ID,k,c,0)).join('')||'<small>Drop clips here</small>'}</div></div>`).join('')
    const captions = captionLane()
    sc.innerHTML = `<div class=roll data-style="--width:${width}px"><div class="lane scale"><b>Time</b><div id=ruler>${ticks}</div></div><div class="lane Titles" data-track=Titles data-style="height:calc(${Math.max(1,ends.length)} * var(--lane))"><b><span>Titles</span></b><div class=body>${titles||'<small>Use Title or Lower third</small>'}</div></div>${captions}${rows}<div id=needle></div><div id=ghost hidden><span></span></div><div id=slot hidden></div></div>`
    styled(sc)
    all('[data-cue]').forEach(b => b.onclick = () => {
        seek(+b.dataset.cue)
        production('Captions', +b.dataset.source)
        const input = all('.cue input[name=Text]')[+b.dataset.index]
        input?.focus()
    })
    sc.scrollLeft = scrollX
    sc.onscroll = () => scrollX = sc.scrollLeft
    const ruler = $('#ruler')
    const target = e => Math.max(0, Math.round((e.clientX - ruler.getBoundingClientRect().left) / px))
    ruler.onpointerdown = e => {
        ruler.setPointerCapture(e.pointerId)
        seek(target(e))
    }
    ruler.onpointermove = e => {
        if (ruler.hasPointerCapture(e.pointerId)) seek(target(e))
    }
    all('[data-clip]').forEach(b => {
        b.onpointerdown = e => pointerStart(e, b)
        b.onclick = e => {
            if (b.dataset.dragged) return delete b.dataset.dragged
            select(b.dataset.clip, +b.dataset.i)
            seek(e.detail ? target(e) : itemOf(sel).Start)
        }
        b.oncontextmenu = e => {
            e.preventDefault()
            if (drag) return
            select(b.dataset.clip, +b.dataset.i)
            seek(target(e))
            const m = $('#toolsMenu')
            if ($('#tools').getAttribute('aria-expanded') !== 'true') $('#tools').click()
            m.style.left = Math.max(6, Math.min(e.clientX, innerWidth - m.offsetWidth - 8)) + 'px'
            m.style.top = Math.max(6, Math.min(e.clientY, innerHeight - m.offsetHeight - 8)) + 'px'
        }
    })
    all('[data-grip]').forEach(g => {
        g.onpointerdown = e => pointerStart(e, g)
        g.onkeydown = e => {
            if (e.altKey && e.shiftKey && (e.key === 'ArrowUp' || e.key === 'ArrowDown')) {
                e.preventDefault()
                e.stopPropagation()
                moveTrack(g.dataset.grip, e.key === 'ArrowUp' ? -1 : 1)
            }
        }
    })
    all('[data-mute]').forEach(b => b.onclick = () => {
        const t = trackOf(b.dataset.mute)
        edit('trackset', {
            Track: t.ID,
            Mute: !t.Mute
        })
    })
    for (const t of p.Tracks) $('#tm-' + t.ID).addEventListener('ui:select', e => {
        const v = e.detail.value
        if (v === 'up' || v === 'down') moveTrack(t.ID, v === 'up' ? -1 : 1)
        if (v === 'mute') edit('trackset', {
            Track: t.ID,
            Mute: !t.Mute
        })
        if (v === 'drop') edit('removetrack', {
            Track: t.ID
        })
        if (v === 'name') {
            const Name = prompt('Track name', t.Name)
            if (Name) edit('trackset', {
                Track: t.ID,
                Name,
                Mute: t.Mute
            })
        }
    })
    sync()
}

function clipButton(track, i, c, lane) {
    const title = track === 'Titles'
    const name = title ? c.Text : p.Assets[c.Asset].Name
    const gone = !title && missing.includes(c.Asset)
    const pic = title || gone ? '' : `<i data-style="background-image:url('${esc(art(track,i))}')"></i>`
    return `<button data-clip="${track}" data-i="${i}" class="${gone?'gone':''}" data-style="left:${px*c.Start}px;width:${Math.max(6,px*c.Frames)}px;top:calc(${lane} * var(--lane) + 3px)" title="${esc(name)} · ${seconds(c.Frames)}${gone?' · missing':''}"><span>${esc(name)} · ${seconds(c.Frames)}</span>${pic}<em class="edge l" data-edge=l></em><em class="edge r" data-edge=r></em></button>`
}

function select(track, index) {
    sel = {
        track,
        index
    }
    inspect()
    sync()
}

function sync() {
    $('#time').textContent = clock(current)
    $('#needle').style.left = 'calc(var(--label) + var(--width) * ' + current / span + ')'
    if ($('#still')) {
        const top = topVisual(current)
        const key = top ? top.join(':') : 'gap'
        if ($('#still').dataset.key !== key) {
            $('#still').dataset.key = key
            if (top) $('#still').src = art(...top)
            else $('#still').removeAttribute('src')
            $('#badge').textContent = top ? 'Source still, not a render' : 'Gap · black in the render'
        }
    }
    all('[data-clip]').forEach(b => b.setAttribute('aria-pressed', b.dataset.clip === sel.track && +b.dataset.i === sel.index))
    const c = itemOf(sel),
        title = sel.track === 'Titles',
        at = c ? current - c.Start : 0
    const disabled = {
        up: title || !neighbour(-1),
        down: title || !neighbour(1),
        mute: title,
        split: title || !c || at <= 0 || at >= c.Frames,
        trimStart: !c || at <= 0 || at >= c.Frames,
        trimEnd: !c || at <= 0 || at >= c.Frames
    }
    $('#tools').disabled = !c
    $('#quick').disabled = disabled.split
    for (const b of all('#toolsMenu button')) b.disabled = !!disabled[b.dataset.value]
}

function follow() {
    const sc = $('#tracks'),
        x = $('#needle').offsetLeft - sc.scrollLeft
    if (x > sc.clientWidth - 16 || x < $('#ruler').offsetLeft) sc.scrollLeft = $('#needle').offsetLeft - sc.clientWidth / 2
}

function seek(n) {
    current = Math.min(Math.max(0, span - 1), Math.max(0, n))
    if ($('video')) $('video').currentTime = Math.min(current, total) / FPS
    sync()
}

function toggle() {
    const v = $('video')
    if (!v) {
        build('preview')
        return
    }
    if (v.paused) v.play().catch(() => message('Press play on the video'))
    else v.pause()
}

// ---------- dragging clips, edges and tracks ----------
// Mouse and pen drags start after a few pixels. On touch a drag starts only after a press and
// hold, so an ordinary swipe scrolls the timeline and never moves a clip.
let drag = null

function pointerStart(e, el) {
    if (busy || e.button > 0) return
    const touch = e.pointerType === 'touch'
    const grip = el.dataset.grip
    const edge = e.target.dataset?.edge
    const d = drag = {
        el,
        id: e.pointerId,
        x: e.clientX,
        y: e.clientY,
        touch,
        live: false,
        grip,
        mode: grip ? 'track' : edge ? 'trim' + edge.toUpperCase() : 'move'
    }
    if (!grip) {
        d.track = el.dataset.clip
        d.index = +el.dataset.i
        d.item = {
            ...itemOf({
                track: d.track,
                index: d.index
            })
        }
    }
    if (touch) d.timer = setTimeout(() => {
        if (drag === d) begin(d)
    }, 380)
    addEventListener('pointermove', pointerMove)
    addEventListener('pointerup', pointerEnd)
    addEventListener('pointercancel', pointerEnd)
}

function begin(d) {
    d.live = true
    try {
        d.el.setPointerCapture(d.id)
    } catch {}
    d.el.classList.add('dragging')
    document.body.classList.add('dragging')
    if (navigator.vibrate && d.touch) navigator.vibrate(10)
}
document.addEventListener('touchmove', e => {
    if (drag?.live) e.preventDefault()
}, {
    passive: false
})

function pointerMove(e) {
    const d = drag
    if (!d || e.pointerId !== d.id) return
    const dx = e.clientX - d.x,
        dy = e.clientY - d.y
    if (!d.live) {
        if (Math.hypot(dx, dy) > 8) {
            if (d.touch) return cancel() // a swipe: let the browser scroll
            begin(d)
        } else return
    }
    if (d.mode === 'track') return trackHover(d, e)
    plan(d, e)
}

function snapPoints(skipTrack, skipIndex) {
    const pts = [0, current]
    for (const t of p.Tracks) t.Clips.forEach((c, i) => {
        if (t.ID !== skipTrack || i !== skipIndex) pts.push(c.Start, c.Start + c.Frames)
    })
    p.Titles.forEach((c, i) => {
        if (skipTrack !== 'Titles' || i !== skipIndex) pts.push(c.Start, c.Start + c.Frames)
    })
    return pts
}

function snap(frame, pts) {
    let best = frame,
        dist = 8 / px
    for (const q of pts)
        if (Math.abs(q - frame) <= dist) {
            dist = Math.abs(q - frame)
            best = q
        }
    return best
}

// plan works out where the drag would land and draws the landing ghost.
function plan(d, e) {
    const c = d.item,
        title = d.track === 'Titles'
    const delta = Math.round((e.clientX - d.x) / px)
    const pts = snapPoints(d.track, d.index)
    let dest = d.track,
        start = c.Start,
        frames = c.Frames,
        inPoint = c.In,
        why = ''
    if (d.mode === 'move') {
        start = Math.max(0, c.Start + delta)
        const a = snap(start, pts),
            b = snap(start + frames, pts) - frames
        start = Math.max(0, Math.abs(a - start) <= Math.abs(b - start) ? a : b)
        if (!title) {
            const lane = document.elementFromPoint(e.clientX, e.clientY)?.closest('.lane[data-track]')
            if (lane) dest = lane.dataset.track
        }
    } else if (d.mode === 'trimR') {
        const stop = snap(c.Start + c.Frames + delta, pts)
        frames = Math.max(1, Math.min(stop - c.Start, title ? 90000 - c.Start : sourceLength(c) - c.In))
    } else if (d.mode === 'trimL') {
        let shift = snap(c.Start + delta, pts) - c.Start
        shift = Math.max(shift, -c.Start, title ? -Infinity : -c.In)
        shift = Math.min(shift, c.Frames - 1)
        start = c.Start + shift
        frames = c.Frames - shift
        if (!title) inPoint = c.In + shift
    }
    if (!title) {
        const t = trackOf(dest)
        if (!t) why = 'Drop on a video or audio track'
        else if (!fits(t, p.Assets[c.Asset])) why = t.Kind === 'video' ? 'Video tracks take pictures' : 'This clip has no sound for an audio track'
        else {
            const hit = blocker(t, start, frames, dest === d.track ? d.index : -1)
            if (hit) why = `Overlaps ${p.Assets[hit.Asset].Name}`
        }
    }
    d.plan = {
        dest,
        start,
        frames,
        inPoint,
        why
    }
    const where = trackOf(dest)
    showGhost(where ? dest : d.track, start, frames, why ? 'Can’t drop: ' + why : d.mode === 'move' ? `${clock(start)}${dest!==d.track?' · '+where.Name:''}` : seconds(frames), !!why)
}

function showGhost(track, start, frames, label, bad) {
    const g = $('#ghost'),
        lane = document.querySelector(`.lane[data-track="${track}"]`)
    if (!lane) return g.hidden = true
    const roll = $('.roll').getBoundingClientRect(),
        r = lane.getBoundingClientRect()
    g.hidden = false
    g.classList.toggle('bad', bad)
    g.style.left = `calc(var(--label) + ${start * px}px)`
    g.style.width = Math.max(6, frames * px) + 'px'
    g.style.top = r.top - roll.top + 'px'
    g.style.height = r.height + 'px'
    g.querySelector('span').textContent = label
}

function trackHover(d, e) {
    const lanes = all('.lane[data-kind]')
    const from = p.Tracks.findIndex(t => t.ID === d.grip)
    let to = lanes.length - 1
    for (let i = 0; i < lanes.length; i++) {
        const r = lanes[i].getBoundingClientRect()
        if (e.clientY < r.top + r.height / 2) {
            to = i
            break
        }
    }
    const below = e.clientY >= lanes[to].getBoundingClientRect().top + lanes[to].getBoundingClientRect().height / 2
    const edgeY = below ? lanes[to].getBoundingClientRect().bottom : lanes[to].getBoundingClientRect().top
    // gap index in the list without the dragged track
    let gap = below ? to + 1 : to
    if (gap > from) gap--
    d.to = gap
    const slot = $('#slot'),
        roll = $('.roll').getBoundingClientRect()
    slot.hidden = false
    slot.style.top = edgeY - roll.top - 2 + 'px'
}

function pointerEnd(e) {
    const d = drag
    if (!d || e.pointerId !== d.id) return
    clearTimeout(d.timer)
    cleanup(d)
    if (!d.live || e.type === 'pointercancel') return
    d.el.dataset.dragged = 1
    setTimeout(() => delete d.el.dataset.dragged, 0)
    if (d.mode === 'track') {
        const from = p.Tracks.findIndex(t => t.ID === d.grip)
        if (d.to !== undefined && d.to !== from) edit('order', {
            Track: d.grip,
            To: d.to
        })
        return
    }
    const q = d.plan
    if (!q) return
    if (q.why) return message('Drop refused: ' + q.why, 'error')
    const c = d.item
    if (d.track === 'Titles') {
        if (q.start === c.Start && q.frames === c.Frames) return
        return edit('motion', {
            Track: 'Titles',
            Index: d.index,
            Title: {
                ...c,
                Start: q.start,
                Frames: q.frames
            }
        }, () => ({
            track: 'Titles',
            index: d.index
        }))
    }
    if (d.mode === 'move') {
        if (q.start === c.Start && q.dest === d.track) return
        return edit('place', {
            Track: d.track,
            Index: d.index,
            Dest: q.dest,
            Clip: {
                Start: q.start
            }
        }, r => at(r, q.dest, q.start))
    }
    if (q.start === c.Start && q.frames === c.Frames) return
    edit('set', {
        Track: d.track,
        Index: d.index,
        Clip: {
            ...c,
            Start: q.start,
            In: q.inPoint,
            Frames: q.frames,
            Fade: Math.min(c.Fade, Math.floor(q.frames / 2))
        }
    }, r => at(r, d.track, q.start))
}

function cancel() {
    const d = drag
    if (!d) return
    clearTimeout(d.timer)
    cleanup(d)
}

function cleanup(d) {
    removeEventListener('pointermove', pointerMove)
    removeEventListener('pointerup', pointerEnd)
    removeEventListener('pointercancel', pointerEnd)
    d.el.classList.remove('dragging')
    document.body.classList.remove('dragging')
    if ($('#ghost')) $('#ghost').hidden = true
    if ($('#slot')) $('#slot').hidden = true
    drag = null
}
const at = (r, track, start) => ({
    track,
    index: Math.max(0, r.Project.Tracks.find(t => t.ID === track).Clips.findIndex(c => c.Start === start))
})

function moveTrack(id, d) {
    const from = p.Tracks.findIndex(t => t.ID === id),
        to = from + d
    if (to < 0 || to >= p.Tracks.length) return message('That track is already at the ' + (d < 0 ? 'top' : 'bottom'))
    edit('order', {
        Track: id,
        To: to
    })
}

// neighbour is the nearest compatible track above (-1) or below (1) the selection.
function neighbour(d) {
    const c = itemOf(sel)
    if (!c || sel.track === 'Titles') return null
    const a = p.Assets[c.Asset]
    for (let i = p.Tracks.findIndex(t => t.ID === sel.track) + d; i >= 0 && i < p.Tracks.length; i += d)
        if (fits(p.Tracks[i], a)) return p.Tracks[i]
    return null
}

// ---------- dropping files and media ----------
let relinking = -1,
    dragAsset = -1

function dropTarget(e) {
    const lane = document.elementFromPoint(e.clientX, e.clientY)?.closest('.lane[data-track]')
    if (!lane || lane.dataset.track === 'Titles') return null
    const t = trackOf(lane.dataset.track)
    const body = lane.querySelector('.body').getBoundingClientRect()
    return {
        t,
        start: landing(t, snap(Math.max(0, Math.round((e.clientX - body.left) / px)), snapPoints('', -1)))
    }
}

function dragKinds(dt) {
    if (dt.types.includes('application/x-raycut-asset')) return ['asset']
    return [...dt.items].filter(i => i.kind === 'file').map(i => fileKind(i.type))
}

function connectDrops() {
    const tracks = $('#tracks'),
        bin = $('#rail')
    tracks.ondragover = e => {
        const kinds = dragKinds(e.dataTransfer)
        if (!kinds.length) return
        e.preventDefault()
        const at = dropTarget(e)
        let why = ''
        if (!at) why = 'drop on a video or audio track'
        else if (kinds[0] === 'asset') {
            const a = p.Assets[dragAsset]
            if (a && !fits(at.t, a)) why = at.t.Kind === 'video' ? 'video tracks take pictures' : 'audio tracks take sound'
        } else if (kinds.some(k => !k || !fileFits(at.t, k))) why = at.t.Kind === 'video' ? 'video tracks take video and photos' : 'audio tracks take audio or video with sound'
        e.dataTransfer.dropEffect = why ? 'none' : 'copy'
        if (at) showGhost(at.t.ID, at.start, 4 * FPS, why ? 'Can’t drop here: ' + why : `Drop here · ${at.t.Name} at ${clock(at.start)}`, !!why)
        else $('#ghost').hidden = true
    }
    tracks.ondragleave = e => {
        if (!tracks.contains(e.relatedTarget)) $('#ghost').hidden = true
    }
    tracks.ondrop = e => {
        e.preventDefault()
        $('#ghost').hidden = true
        const at = dropTarget(e)
        if (!at) return message('Drop refused: drop on a video or audio track', 'error')
        if (e.dataTransfer.types.includes('application/x-raycut-asset')) {
            const i = +e.dataTransfer.getData('application/x-raycut-asset'),
                a = p.Assets[i]
            if (!fits(at.t, a)) return message('Drop refused: ' + (at.t.Kind === 'video' ? 'video tracks take pictures' : 'audio tracks take sound'), 'error')
            return insertAsset(i, at.t, at.start)
        }
        const files = [...e.dataTransfer.files]
        const bad = files.find(f => !fileFits(at.t, fileKind(f.type)))
        if (bad) return message(`Drop refused: ${bad.name} doesn’t fit ${at.t.Name}`, 'error')
        upload(files, at.t.ID, at.start)
    }
    bin.ondragover = e => {
        if (!e.dataTransfer.types.includes('Files')) return
        e.preventDefault()
        bin.classList.add('over')
    }
    bin.ondragleave = e => {
        if (!bin.contains(e.relatedTarget)) bin.classList.remove('over')
    }
    bin.ondrop = e => {
        e.preventDefault()
        bin.classList.remove('over')
        upload([...e.dataTransfer.files])
    }
    all('[data-asset]').forEach(el => el.ondragstart = e => {
        dragAsset = +el.dataset.asset
        e.dataTransfer.setData('application/x-raycut-asset', el.dataset.asset)
        e.dataTransfer.effectAllowed = 'copy'
    })
    $('#monitor').ondragover = e => {
        if (e.dataTransfer.types.includes('Files')) e.preventDefault()
    }
    $('#monitor').ondrop = e => {
        e.preventDefault()
        upload([...e.dataTransfer.files])
    }
}
// Files dropped anywhere else would make the browser leave the editor.
window.addEventListener('dragover', e => {
    if (!e.defaultPrevented && e.dataTransfer?.types.includes('Files')) {
        e.preventDefault()
        e.dataTransfer.dropEffect = 'none'
    }
})
window.addEventListener('drop', e => {
    if (!e.defaultPrevented) e.preventDefault()
})

// upload imports files. With a track each file also lands on it, one after another, and each
// import-and-place is a single undoable edit.
function upload(files, track = '', start = 0) {
    if (!files.length) return
    task(async () => {
        let r, last = null
        try {
            for (const file of files) {
                r = await api('import', {}, file, track ? {
                    track,
                    start
                } : {})
                rev = r.Revision
                if (track) {
                    const t = r.Project.Tracks.find(t => t.ID === track)
                    const asset = r.Project.Assets.length - 1
                    const k = t.Clips.findIndex(c => c.Asset === asset)
                    last = {
                        track,
                        index: k
                    }
                    start = t.Clips[k].Start + t.Clips[k].Frames
                }
            }
        } finally {
            if (last) sel = last
            preview = ''
            await update(r || await api('inspect'))
            if (mobile() && !track) document.body.classList.add('drawer')
        }
        message(track ? `Placed ${files.length} on ${trackOf(track).Name}` : `Imported ${files.length} into Media`)
    })
}

function relink(i, file) {
    relinking = -1
    if (!file) return
    task(async () => {
        const r = await api('relink', {}, file, {
            op: 'relink',
            index: i
        })
        await update(r)
        message('Relinked ' + p.Assets[i].Name)
    })
}

function addAsset(i) {
    const a = p.Assets[i]
    const t = p.Tracks.find(t => fits(t, a) && (visual(a) ? t.Kind === 'video' : true))
    if (!t) return message('Add a ' + (visual(a) ? 'video' : 'audio') + ' track first', 'error')
    document.body.classList.remove('drawer')
    insertAsset(i, t, landing(t, current))
}

function insertAsset(i, t, start) {
    const a = p.Assets[i]
    const Frames = Math.min(a.Kind === 'photo' ? 5 * FPS : a.Frames, 90000 - start)
    edit('insert', {
        Track: t.ID,
        Index: 0,
        Clip: {
            Asset: i,
            Frames,
            Start: start,
            Gain: 1
        }
    }, r => at(r, t.ID, start))
}

// ---------- commands ----------
function perform(action) {
    const c = itemOf(sel)
    if (!c || $('#toolsMenu [data-value="' + action + '"]')?.disabled) return
    const title = sel.track === 'Titles',
        here = current - c.Start
    switch (action) {
        case 'inspect':
            $('#inspector').scrollIntoView({
                block: 'nearest'
            })
            $('#inspector input')?.focus()
            break
        case 'duplicate':
            if (title) edit('title', {
                Title: {
                    ...c,
                    Start: Math.min(90000 - c.Frames, c.Start + c.Frames)
                }
            })
            else edit('insert', {
                Clip: {
                    ...c,
                    Start: c.Start + c.Frames
                }
            }, r => at(r, sel.track, c.Start + c.Frames))
            break
        case 'mute':
            edit('set', {
                Clip: {
                    ...c,
                    Gain: c.Gain ? 0 : 1
                }
            })
            break
        case 'split':
            edit('split', {
                At: here
            }, () => ({
                ...sel,
                index: sel.index + 1
            }))
            break
        case 'trimStart':
        case 'trimEnd': {
            const keep = action === 'trimStart' ? {
                Start: current,
                Frames: c.Frames - here
            } : {
                Frames: here
            }
            if (title) edit('motion', {
                Title: {
                    ...c,
                    ...keep
                }
            })
            else edit('set', {
                Clip: {
                    ...c,
                    ...keep,
                    In: action === 'trimStart' ? c.In + here : c.In,
                    Fade: Math.min(c.Fade, Math.floor(keep.Frames / 2))
                }
            }, r => at(r, sel.track, keep.Start ?? c.Start))
            break
        }
        case 'earlier':
        case 'later': {
            const Start = Math.max(0, c.Start + (action === 'later' ? FPS : -FPS))
            if (title) edit('motion', {
                Title: {
                    ...c,
                    Start
                }
            })
            else edit('place', {
                Clip: {
                    Start
                }
            }, r => at(r, sel.track, Start))
            break
        }
        case 'up':
        case 'down': {
            const t = neighbour(action === 'up' ? -1 : 1)
            if (t) edit('place', {
                Dest: t.ID,
                Clip: {
                    Start: c.Start
                }
            }, r => at(r, t.ID, c.Start))
            break
        }
        case 'remove':
            edit('remove')
            break
    }
}
document.addEventListener('keydown', e => {
    if (e.key === 'Escape') {
        document.body.classList.remove('drawer')
        if (drag) cancel()
    }
    if (!p || busy || sheet.open || e.target.closest('input,select,textarea,[role=menu],video') || e.repeat && !e.key.startsWith('Arrow')) return
    let key = e.key.toLowerCase()
    if (e.ctrlKey || e.metaKey) {
        if (key === 'z') key = e.shiftKey ? 'redo' : 'undo'
        else if (key === 'y') key = 'redo'
        else return
    }
    if (e.altKey) key = (e.shiftKey ? 'altshift' : 'alt') + key
    const fn = ({
        ' ': toggle,
        p: () => build('preview'),
        i: () => $('#import').click(),
        undo: () => $('#undo').click(),
        redo: () => $('#redo').click(),
        '?': () => $('#help').click(),
        s: () => perform('split'),
        m: () => perform('mute'),
        '[': () => perform('trimStart'),
        ']': () => perform('trimEnd'),
        delete: () => perform('remove'),
        backspace: () => perform('remove'),
        d: e.shiftKey ? () => perform('duplicate') : null,
        enter: e.target.closest('button:not([data-clip]),a') ? null : () => perform('inspect'),
        f10: e.shiftKey ? () => $('#tools').click() : null,
        altarrowleft: () => perform('earlier'),
        altarrowright: () => perform('later'),
        altarrowup: () => perform('up'),
        altarrowdown: () => perform('down'),
        altshiftarrowup: () => sel.track && sel.track !== 'Titles' && moveTrack(sel.track, -1),
        altshiftarrowdown: () => sel.track && sel.track !== 'Titles' && moveTrack(sel.track, 1),
        arrowleft: () => {
            seek(current - 1)
            follow()
        },
        arrowright: () => {
            seek(current + 1)
            follow()
        }
    })[key]
    if (fn) {
        e.preventDefault()
        fn()
    }
})
document.addEventListener('pointerdown', e => {
    if (document.body.classList.contains('drawer') && !e.target.closest('#rail,#drawer')) {
        document.body.classList.remove('drawer')
        e.preventDefault()
    }
})
let timer
window.addEventListener('resize', () => {
    clearTimeout(timer)
    timer = setTimeout(() => {
        if (p && $('#tracks')) draw()
    }, 120)
})

// edit sends one command. pick chooses the selection from the result.
function edit(op, data = {}, pick) {
    task(async () => {
        const r = await api(op, {
            Revision: rev,
            Track: sel.track,
            Index: sel.index,
            ...data
        })
        if (pick) sel = pick(r)
        if (mobile() && ['title', 'insert'].includes(op)) document.body.classList.remove('drawer')
        preview = ''
        await update(r)
        if (mobile() && op === 'title') perform('inspect')
        message(op === 'undo' ? 'Undone' : op === 'redo' ? 'Redone' : 'Saved · build a preview to see the change')
    })
}

function build(op) {
    task(async () => {
        message('Rendering ' + op + '…')
        const r = await api(op, {
            Revision: rev
        })
        preview = movie(r.Output.split('/').pop())
        await update(r)
        message(r.ProxyAssets?.length ? `Preview ready · ${r.ProxyAssets.length} proxy source(s)` : r.Output)
        $('video').play().catch(() => {})
    })
}

function inspect() {
    const box = $('#inspector'),
        c = itemOf(sel),
        title = sel.track === 'Titles'
    if (!c) {
        box.innerHTML = '<h2>Inspector</h2><p>Select a clip to adjust it. Drag clips to move them, drag their edges to trim, and drag a track grip to reorder tracks.</p>'
        return
    }
    const t = trackOf(sel.track)
    const field = (id, label, n) => `<label>${label}<input id="${id}" type=number step=any value="${n}"></label>`,
        val = id => Number($('#' + id).value),
        frames = id => Math.round(val(id) * FPS)
    const others = title ? [] : p.Tracks.filter(o => fits(o, p.Assets[c.Asset]))
    box.innerHTML = `<h2>${title?'Title motion':'Clip settings'}</h2><p class=selection>${esc(nameOf(sel,c))} · ${title?'Titles':esc(t.Name)}</p>${title?`<label>Text<input id=text value="${esc(c.Text)}"></label>`:''}<div class=fields>${field('start','Start (s)',c.Start/FPS)}${title?'':field('in','Source in (s)',c.In/FPS)}${field('length','Duration (s)',c.Frames/FPS)}${title?`<label>Easing<select id=ease><option>smooth</option><option>linear</option></select></label>`:field('gain','Volume %',+(c.Gain*100).toFixed(1))+field('fade','Fade in/out (s)',c.Fade/FPS)}</div>
 ${title?`<small>From → To · X, Y and opacity 0–1</small><div class=fields>${['X','Y','Scale','Opacity'].map(k=>['From','To'].map(d=>field(d+k,d+' '+k,c[d][k])).join('')).join('')}</div>`:`<label>Track<select id=dest>${others.map(o=>`<option value="${o.ID}">${esc(o.Name)}</option>`).join('')}</select></label><div class=fields>${field('at','Split after (s)',+(c.Frames/50).toFixed(2))}<button id=split>Split</button></div>`}
 ${!title && t.Kind==='video'?`<details><summary>Reframe & color</summary><label><input id=fill type=checkbox ${c.Transform?.Fill?'checked':''}> Fill frame</label><label><input id=flip type=checkbox ${c.Transform?.Mirror?'checked':''}> Mirror</label><div class=fields>${field('fx','Focus X',c.Transform?.X??.5)+field('fy','Focus Y',c.Transform?.Y??.5)+field('light','Brightness',c.Transform?.Light??0)+field('color','Saturation',c.Transform?.Color??1)+field('size','Inset size (0 off)',c.Transform?.Size??0)+field('left','Inset X',c.Transform?.Left??0)+field('top','Inset Y',c.Transform?.Top??0)}</div></details>`:''}
 <div class=row><button id=apply class=primary>Apply</button><button id=remove>Remove</button></div>`
    $('#remove').onclick = () => edit('remove')
    if (title) $('#ease').value = c.Ease
    else {
        $('#dest').value = t.ID
        $('#split').onclick = () => edit('split', {
            At: frames('at')
        }, () => ({
            ...sel,
            index: sel.index + 1
        }))
    }
    $('#apply').onclick = () => {
        const Frames = frames('length'),
            Start = frames('start')
        const pose = d => ({
            X: val(d + 'X'),
            Y: val(d + 'Y'),
            Scale: val(d + 'Scale'),
            Opacity: val(d + 'Opacity')
        })
        if (title) return edit('motion', {
            Title: {
                Text: $('#text').value,
                Frames,
                Start,
                Ease: $('#ease').value,
                From: pose('From'),
                To: pose('To')
            }
        })
        const dest = $('#dest').value
        const next = {
            ...c,
            Frames,
            Start,
            In: frames('in'),
            Gain: val('gain') / 100,
            Fade: frames('fade')
        }
        if ($('#fill') && dest===t.ID) {
            next.Transform={Fill:$('#fill').checked,Mirror:$('#flip').checked,X:val('fx'),Y:val('fy'),Light:val('light'),Color:val('color'),Size:val('size'),Left:val('left'),Top:val('top')}
            if (!next.Transform.Size && !next.Transform.Fill && !next.Transform.Mirror && next.Transform.Light===0 && next.Transform.Color===1) delete next.Transform
        }
        if (dest !== t.ID) {
            if (Frames !== c.Frames || next.In !== c.In || next.Gain !== c.Gain || next.Fade !== c.Fade) return message('Apply the clip settings first, then change the track', 'error')
            return edit('place', {
                Dest: dest,
                Clip: {
                    Start
                }
            }, r => at(r, dest, Start))
        }
        edit('set', {
            Clip: next
        }, r => at(r, t.ID, Start))
    }
}

// Production uses the same revision, editor and undo stack as timeline edits.
const platforms = {
    youtube: 'YouTube',
    shorts: 'Shorts',
    tiktok: 'TikTok',
    reels: 'Reels',
    spotlight: 'Spotlight',
    square: 'Square',
}
const selectedSource = () => itemOf(sel)?.Asset ?? 0
const activeJobs = new Map()
let watcher, guidesObserver
function productionControls() {
    $('#binsearch').oninput = (e) =>
        all('.asset').forEach(
            (el) => (el.hidden = !p.Assets[+el.dataset.asset].Name.toLowerCase().includes(e.target.value.toLowerCase())),
        )
    all('[data-caption]').forEach((b) => (b.onclick = () => production('Captions', +b.dataset.caption)))
    $('#produce').onclick = () => production('Delivery')
    $('#downloads').onclick = () =>
        task(async () => {
            const files = byFiles(await api('list'))
            dialog(
                'Files & exports',
                `<p>${esc(folder)}/exports</p><input id=findExport type=search aria-label="Find export" placeholder="Find export">` +
                    files.map((x) => `<a download href="${esc(movie(x))}">${esc(x)}</a>`).join(''),
            )
            $('#findExport').oninput = (e) =>
                all('#sheet a').forEach((a) => (a.hidden = !a.textContent.includes(e.target.value.toLowerCase())))
        })
    const byFiles = (data) => data.Items.find((v) => v.Path === folder).Exports
    guidesObserver?.disconnect()
    const monitor = $('#monitor'),
        guides = $('#guides')
    guidesObserver = new ResizeObserver(() => {
        const ratio = p?.Aspect === '9:16' ? 9 / 16 : 16 / 9
        const width = Math.min(monitor.clientWidth, monitor.clientHeight * ratio)
        guides.style.width = width * 0.8 + 'px'
        guides.style.height = (width / ratio) * 0.8 + 'px'
    })
    guidesObserver.observe(monitor)
    $('#safe').onclick = (e) => {
        guides.hidden = !guides.hidden
        e.currentTarget.setAttribute('aria-pressed', !guides.hidden)
    }
    if (!activeJobs.has(folder) && item.LatestJob) activeJobs.set(folder, item.LatestJob)
    watchJob()
}
function watchJob() {
    clearTimeout(watcher)
    const path = folder,
        id = activeJobs.get(path)
    if (!id || !$('#produce')) return
    const button = $('#produce')
    api('job', { Name: id })
        .then(({ Job: j }) => {
            if (!button.isConnected || activeJobs.get(path) !== id) return
            const running = ['running', 'queued'].includes(j.State)
            button.textContent = running ? `${j.Completed?.length || 0}/${j.Total} · ${j.Current || j.State}` : 'Produce'
            if ($('#jobState')) {
                $('#jobState').textContent = [
                    j.State,
                    j.Current && `${j.Current} · ${j.Frame} / ${j.Frames} frames`,
                    j.Error,
                    ...(j.Completed || []).map(
                        (d) => d.Variant.Platform + ' · ' + d.Levels.join(' · ') + (d.PeakWarning ? ' · Check peaks' : ''),
                    ),
                ]
                    .filter(Boolean)
                    .join('\n')
                $('#cancelJob').hidden = !running
                $('#retryJob').hidden = !['cancelled', 'failed'].includes(j.State)
            }
            if (running) watcher = setTimeout(watchJob, 800)
            else if (!busy && $('#jobState')) message(j.Error || 'Batch ' + j.State + ' · Files & exports')
        })
        .catch((e) => message(e.message, 'error'))
}

// Poll a background job without holding the editor busy. Never apply a draft
// to a different source, revision or newly opened sheet.
function sourceJob(op, asset, button, status, done) {
    const label = button.textContent, revision = rev
    let id
    button.onclick = async () => {
        try {
            if (id) {
                await api('cancel', {Name:id})
                status.textContent = 'Stopping…'
                return
            }
            button.disabled = true
            const {Job} = await api(op, {Index:asset, Revision:revision, API:1})
            id = Job.ID
            button.textContent = 'Cancel ' + op
            button.disabled = false
            while (button.isConnected && sheet.open && revision === rev) {
                const {Job:j} = await api('job',{Name:id})
                if (!button.isConnected || !sheet.open || revision !== rev) return
                status.textContent = j.Error || [j.State, j.Current, j.Frames ? Math.floor(100*j.Frame/j.Frames)+'%' : ''].filter(Boolean).join(' · ')
                if (!['running','queued'].includes(j.State)) {
                    id = null
                    button.textContent = label
                    if (j.State === 'complete') {
                        if (button.disabled || j.Revision !== rev) throw Error('Draft was not applied because the editor changed.')
                        done(j)
                    }
                    return
                }
                await new Promise(resolve => setTimeout(resolve,600))
            }
        } catch (e) {
            status.textContent = e.message
            button.textContent = label
            button.disabled = false
            id = null
        }
    }
}

function production(tab, asset = selectedSource(), draft = null) {
    const a = p.Assets[asset],
        source = a?.Source || {},
        brief = p.Brief || {}
    const tabs = ['Brief', 'Sources', 'Captions', 'Delivery']
    const field = (k, value = '') => `<label>${k}<input name="${k}" value="${esc(value)}"></label>`
    const tick = (k, label, on) =>
        `<label class=tick><input type=checkbox name="${k}" ${on ? 'checked' : ''}>${label}</label>`
    const area = (k, s) => `<label>${k}<textarea name="${k}" rows=4>${esc(s || '')}</textarea></label>`
    let body = ''
    if (tab === 'Brief') {
        body =
            area('Script', brief.Script) +
            area('Shots', brief.Shots?.join('\n')) +
            '<h3>Claims & sources</h3>' +
            [...(brief.Claims || []), {}]
                .map(
                    (c) =>
                        `<fieldset>${field('Statement', c.Statement) + field('Reference', c.Reference) + tick('Approved', 'Verified against source', c.Approved)}</fieldset>`,
                )
                .join('')
    } else if (tab === 'Delivery') {
        body =
            '<p>One master · separate local files. Each includes a poster and QA report. Timed cues also export as SRT and VTT.</p>' +
            Object.entries(platforms)
                .map(([key, label]) => {
                    const v = p.Variants?.find((x) => x.Platform === key)
                    const aspect = key === 'youtube' ? '16:9' : key === 'square' ? '1:1' : '9:16'
                    return `<fieldset data-platform="${key}">${tick('Enabled', label + ' · ' + aspect, v)}<details><summary>Picture, sound & captions</summary>
            ${tick('Fill', 'Fill frame', v?.Fill ?? true) + tick('Burn', 'Burn captions', v?.Burn ?? true) + tick('Normalize', 'Normalize audio', v?.Normalize ?? true)}
            <div class=fields>${field('X', v?.X ?? 0.5) + field('Y', v?.Y ?? 0.5) + field('Poster', v?.Poster ?? 0)}</div><small>Focus X/Y from 0 to 1 · Poster in frames</small></details></fieldset>`
                })
                .join('')
    } else if (a) {
        body = `<select id=sourcePick aria-label="Source asset">${p.Assets.map((v, i) => `<option value=${i} ${i === asset ? 'selected' : ''}>${esc(v.Name)}</option>`).join('')}</select>`
        if (tab === 'Sources')
            body +=
                (a.Kind === 'video' ? `<fieldset><b>Preview media</b>
                <small>Local 640 px proxy · 512 MiB project limit. Exports use original media.</small>
                <div class=row><button type=button id=proxy>Build proxy</button><button type=button id=purge>Clear all proxies</button></div>
                <output id=proxyStatus role=status></output></fieldset>` : '') +
                '<p>Record the origin, usage rights, consent and AI disclosure. Enter “none” where applicable.</p>' +
                ['Origin', 'Rights', 'Consent', 'Disclosure'].map((k) => field(k, source[k])).join('') +
                tick('Approved', 'Cleared for the planned use', source.Approved)
        else
            body += `${a.Audio ? '<button type=button id=speech>Transcribe locally</button><output id=speechStatus role=status></output>' : ''}
        ${draft ? '<p class=review>Unsaved machine draft · Check names, technical words and timing. Save replaces this source’s captions. Close to discard.</p>' : ''}
        <label>Replace cues from SRT or VTT<input id=subtitle type=file accept=".vtt,.srt"></label>
        <p>Source times in frames at 25 fps. Save changes before inserting or splitting.</p>
        ${(draft || a.Cues || [])
            .map(
                (
                    q,
                    i,
                ) => `<fieldset class=cue><div class=row><code>${clock(q.In)} → ${clock(q.Out)}</code>${tick('Highlight', 'Highlight', q.Highlight)}</div>
        ${field('Text', q.Text)}<div class=fields>${field('In', q.In) + field('Out', q.Out)}</div>${field('Constraint', q.Constraint)}
        <div class=row><button type=button data-select=${i}>Insert at playhead</button><button type=button data-split=${i}>Split selected</button></div></fieldset>`,
            )
            .join('')}`
    }
    dialog(
        'Production',
        `<div class=prodTabs>${tabs.map((k) => `<button aria-pressed=${k === tab}>${k}</button>`).join('')}</div>
        <form id=production>${body || '<p>Import media first.</p>'}${body ? '<button class=primary>Save ' + tab.toLowerCase() + '</button>' : ''}</form>
        ${
            tab === 'Delivery'
                ? `<div class=review><small>Saved cut · ${rev.slice(0, 12)}</small>
        <p>${p.Variants?.map((v) => platforms[v.Platform]).join(' · ') || 'Save destinations first'}</p>
        <button id=queue ${p.Variants?.length ? '' : 'disabled'}>Review & render saved cut</button>
        <output id=jobState></output><button id=cancelJob hidden>Cancel batch</button><button id=retryJob hidden>Retry batch</button></div>`
                : ''
        }
        <p id=problem role=alert></p>`,
    )
    const form = $('#production')
    const act = (fn) =>
        task(async () => {
            try {
                await fn()
            } catch (e) {
                $('#problem').textContent = e.message
                message(e.message, 'error')
            }
        })
    all('.prodTabs button').forEach((b) => (b.onclick = () => production(b.textContent, asset)))
    if ($('#proxy')) {
        sourceJob('proxy', asset, $('#proxy'), $('#proxyStatus'), j => {
            $('#proxyStatus').textContent = `Ready · ${(j.Proxy.Bytes / 1048576).toFixed(2)} MiB · Rebuild preview to use`
        })
        $('#purge').onclick = () => {
            if (!confirm('Clear all preview proxies for this project? Original media and exports stay in place.')) return
            act(async () => {
                await api('clearproxies', {API:1, Revision:rev})
                $('#proxyStatus').textContent = 'Cleared all project proxies'
            })
        }
    }
    if ($('#sourcePick')) $('#sourcePick').onchange = (e) => production(tab, +e.target.value)
    if (draft) all('.cue button').forEach(b => b.disabled = true)
    if ($('#speech')) sourceJob('speech', asset, $('#speech'), $('#speechStatus'), j => {
        const cues = j.Draft?.Candidates
        if (!cues?.length) throw Error('No speech found. Existing captions are unchanged.')
        production(tab,asset,cues)
    })
    all('.cue button').forEach(
        (b) =>
            (b.onclick = () => {
                const split = b.dataset.split != null
                const t = trackOf(sel.track)
                const track = t && fits(t, a) ? t : p.Tracks.find((x) => fits(x, a))
                if (!track || (split && itemOf(sel)?.Asset !== asset)) {
                    $('#problem').textContent = 'Select a matching clip first'
                    return
                }
                sheet.close()
                edit(split ? 'splitcue' : 'select', {
                    Clip: { Asset: asset },
                    Index: +(b.dataset.split ?? b.dataset.select),
                    Track: track.ID,
                    At: split ? itemOf(sel).Start : current,
                })
            }),
    )
    const values = (root) =>
        Object.fromEntries(
            [...root.querySelectorAll('[name]')].map((el) => [el.name, el.type === 'checkbox' ? el.checked : el.value]),
        )
    form.oninput = () => all('#queue,.cue button,#speech').forEach((b) => (b.disabled = true))
    form.onsubmit = (e) => {
        e.preventDefault()
        act(async () => {
            let data
            const fields = all('#production fieldset').map(values)
            if (tab === 'Sources') data = { Op: 'source', Index: asset, Source: values(form) }
            if (tab === 'Brief')
                data = {
                    Op: 'brief',
                    Brief: {
                        Script: form.elements.Script.value,
                        Shots: form.elements.Shots.value.split('\n').filter(Boolean),
                        Claims: fields.filter((x) => x.Statement || x.Reference),
                    },
                }
            if (tab === 'Delivery')
                data = {
                    Op: 'variants',
                    Variants: fields.flatMap(({ Enabled, X, Y, Poster, ...options }, i) =>
                        Enabled ? [{ ...options, Platform: Object.keys(platforms)[i], X: +X, Y: +Y, Poster: +Poster }] : [],
                    ),
                }
            if (tab === 'Captions') {
                const file = $('#subtitle').files[0]
                data = {
                    Op: 'transcript',
                    Clip: { Asset: asset },
                    Cues: fields.map((q) => ({ ...q, In: +q.In, Out: +q.Out })),
                }
                if (file) {
                    const Subtitles = await file.text()
                    if (!Subtitles.trim()) throw Error('Empty subtitle file')
                    data = { Op: 'transcript', Clip: { Asset: asset }, Subtitles }
                }
            }
            const r = await api(data.Op, { ...data, Revision: rev })
            preview = ''
            await update(r)
            production(tab, asset)
            message(tab + ' saved')
        })
    }
    if (tab === 'Delivery') {
        const run = (op) =>
            act(async () => {
                const { Job } = await api(op, {
                    API: 1,
                    Name: op === 'queue' ? 'approved' : activeJobs.get(folder),
                    Revision: rev,
                })
                activeJobs.set(folder, Job.ID)
                watchJob()
            })
        $('#queue').onclick = () => {
            if (
                confirm(
                    'Approve this exact local render?\n' +
                        rev +
                        '\n' +
                        p.Variants.map((v) => platforms[v.Platform]).join(', ') +
                        '\nConfirm the edit, claims and source rights. No upload.',
                )
            )
                run('queue')
        }
        $('#cancelJob').onclick = () => run('cancel')
        $('#retryJob').onclick = () => run('retry')
        watchJob()
    }
}

task(home)
