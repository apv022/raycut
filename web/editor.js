import {
    init
} from './kit/menu.js'
const $ = s => document.querySelector(s),
    main = $('main'),
    nav = $('nav'),
    esc = s => String(s).replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;').replaceAll('"', '&quot;')
let folder = '',
    p, rev, list, track = 'Video',
    index = 0,
    busy = false,
    preview = ''
const message = s => {
    const status = $('#status')
    status.textContent = s
    status.title = s
    status.classList.toggle('output', s.endsWith('.mp4'))
    status.dataset.label = s.includes('/exports/preview-') ? 'Preview ready' : 'Export saved · File → Folder & exports'
}
async function task(fn) {
    if (busy) return
    busy = true;
    document.body.classList.add('busy');
    message('Working…')
    try {
        await fn();
        if ($('#status').textContent === 'Working…') message('')
    } catch (e) {
        message(e.message)
    } finally {
        busy = false;
        document.body.classList.remove('busy')
    }
}
async function api(Op, data = {}, file) {
    const params = new URLSearchParams({
        project: folder,
        name: file?.name || '',
        rev: rev || ''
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
    const r = await response.json();
    if (r.Error) throw Error(r.Error);
    return r
}

function movie(path) {
    return '/movie?' + new URLSearchParams({
        project: folder,
        path: 'exports/' + path
    })
}
const all = s => [...document.querySelectorAll(s)]
const svg = id => `<svg class="ui-icon" aria-hidden="true"><use href="/web/kit/icons.svg#${id}"/></svg>`
const btn = (id, label, icon, extra = '') => `<button class="ui-button" id="${id}" ${extra}>${icon?svg(icon):''}${label}</button>`
const primary = 'data-variant="primary"'
const mobile = () => matchMedia('(max-width: 900px)').matches
let destroy = () => {},
    current = 0,
    zoom = 1,
    span = 0,
    total = 0,
    starts = [],
    item, scrollX = 0
const sheet = $('#sheet')
$('#close').onclick = () => sheet.close()

function dialog(title, html) {
    sheet.querySelector('h2').textContent = title
    $('#content').innerHTML = html
    sheet.showModal()
}

function projects() {
    return list.Items.map((v, i) => `<div class="project row ${v.Folder===folder?'selected':''}"><button data-open="${i}">${svg('folder')}<span>${esc(v.Name)}</span></button>${v.Recent?`<button title="Remove from recent" aria-label="Remove from recent" data-hide="${i}">${svg('close')}</button>`:''}</div>`).join('') || '<p>No projects yet</p>'
}

function connectProjects() {
    all('[data-open]').forEach(b => b.onclick = () => task(() => openProject(list.Items[b.dataset.open].Folder)))
    all('[data-hide]').forEach(b => b.onclick = () => task(async () => {
        const old = folder
        try {
            folder = list.Items[b.dataset.hide].Folder;
            await api('forget')
        } finally {
            folder = old
        }
        if (old) await update(await api('inspect'));
        else await home()
    }))
}
async function home() {
    list = await api('list');
    destroy();
    folder = '';
    preview = '';
    p = null;
    document.body.className = 'library';
    document.title = 'Projects · RayCut'
    nav.innerHTML = '<b>Projects</b>'
    const groups = recent => list.Items.map((v, i) => v.Recent === recent ? `<article class=row><div>${svg('folder')} <b>${esc(v.Name)}</b><p>${esc(v.Path)} · ${v.Exports.length} renders</p></div><button class="ui-button" data-open=${i}>Open</button>${recent?`<button title="Remove from recent" aria-label="Remove from recent" data-hide=${i}>${svg('close')}</button>`:''}</article>` : '').join('')
    main.innerHTML = `<div class="home ui-stack"><h1>Projects</h1><p>${esc(list.Root)}</p>${list.Single?'':`<form class=row><input required aria-label="Project name" placeholder="Project name" maxlength=90>${btn('new','Create project','plus',primary)}</form>`}<h2>Recent</h2>${groups(true)||'<p>No recent projects</p>'}${groups(false)?'<h2>Other projects</h2>'+groups(false):''}</div>`
    if ($('form')) $('form').onsubmit = e => {
        e.preventDefault();
        task(() => openProject($('form input').value, 'init'))
    }
    connectProjects()
}
async function openProject(s, op = 'open') {
    const old = folder;
    folder = s
    let result
    try {
        result = await api(op)
    } catch (e) {
        folder = old;
        throw e
    }
    track = 'Video';
    index = 0;
    preview = '';
    current = 0;
    zoom = 1;
    scrollX = 0
    document.body.classList.remove('library', 'drawer')
    await update(result)
}

function art(track, i) {
    return '/art?' + new URLSearchParams({
        project: folder,
        track,
        i,
        rev
    })
}

function media() {
    return p.Assets.map((a, i) => `<div class="asset">${a.Kind!=='audio'?`<img alt="" loading="lazy" src="${esc(art('Assets',i))}">`:'<span class=note>♫</span>'}<div><b>${esc(a.Name)}</b><small>${a.Kind==='photo'?'Photo':a.Frames/25+' s'}</small></div><div class=row>${a.Kind!=='audio'?`<button data-add=${i}>＋ Video</button>`:''}${a.Audio?`<button data-music=${i}>＋ Music</button>`:''}</div></div>`).join('') || '<p>Import a video, photo or audio file to start.</p>'
}

function menu(id, label, entries) {
    return `<div class="ui-menu" role=menu id="${id}" aria-label="${label}" popover>${entries.map(([action,text,key])=>`<button role="menuitem" data-value="${action}">${text}<kbd>${key||''}</kbd></button>`).join('')}</div>`
}
const actions = [
    ['inspect', 'Edit properties', 'Enter'],
    ['split', 'Split at playhead', 'S'],
    ['left', 'Move earlier', 'Alt ←'],
    ['right', 'Move later', 'Alt →'],
    ['duplicate', 'Duplicate', 'Shift D'],
    ['mute', 'Mute / set 100%', 'M'],
    ['remove', 'Remove', 'Del']
]
const keys = [
    ['Play or pause', 'Space'],
    ['Build preview', 'P'],
    ['Undo', 'Ctrl Z'],
    ['Step frame', '← →'],
    ['Clip tools', 'Shift F10'],
    ['Import', 'I'], ...actions.map(([, name, key]) => [name, key])
]
async function update(r) {
    destroy()
    p = r.Project;
    document.title = p.Name + ' · RayCut';
    rev = r.Revision;
    list = await api('list');
    item = list.Items.find(i => i.Folder === folder)
    if (!item) throw Error('Project unavailable. Reload.')
    if (!preview) {
        const match = item.Exports.find(x => x.includes('-' + rev.slice(0, 12) + '-'))
        if (match) preview = movie(match)
    }
    total = 0;
    starts = p.Video.map(c => {
        const at = total;
        total += c.Frames;
        return at
    })
    span = Math.max(25, total, ...[...p.Titles, ...p.Music].map(c => c.Start + c.Frames))
    current = Math.min(current, Math.max(0, total - 1));
    index = Math.min(index, Math.max(0, p[track].length - 1))
    const duration = total / 25
    nav.innerHTML = `
 ${btn('drawer','', 'menu','aria-label="Projects and media"')}
 ${btn('back','Projects','folder')}${btn('files','File','chevron-down','data-ui-menu="filemenu"')}
 ${menu('filemenu','File',[['library','Projects'],['rename','Rename project'],['downloads','Folder & exports'],['help','Keyboard shortcuts','?']])}
 <b id="project">${esc(p.Name)}</b>
 ${btn('rename','','edit','title="Rename project" aria-label="Rename project"')}
 <span class=ui-spacer></span>
 ${btn('import','Import','upload','title="Import (I)"')}<input type=file multiple hidden accept="video/*,audio/*,image/*">
 ${btn('undo','<span>Undo</span>','undo',p.Parent?'title="Undo (Ctrl Z)"':'disabled')}
 ${btn('title','Title','plus')}${btn('lower','Lower third')}
 <select aria-label=Aspect><option>16:9</option><option>9:16</option></select>
 ${btn('export','Export MP4',null,primary)}`
    main.innerHTML = `<aside id=rail>
 <div class=row><h2>Projects</h2><button id=all title="All projects" aria-label="All projects">${svg('folder')}</button><button id=hideRail aria-label="Close sidebar">${svg('close')}</button></div>
 <div class=projects>${projects()}</div>
 <div class=row><h2>Media <small>${p.Assets.length}</small></h2><button id=add title="Import files" aria-label="Import files">${svg('plus')}</button></div>
 <div id=media>${media()}</div>
 <footer><button id=downloads>${svg('file')} Files & exports</button><button id=help title="Shortcuts (?)" aria-label="Keyboard shortcuts">?</button><small>${rev.slice(0,12)}</small></footer></aside>
 <div class=work>
 <div class=upper><section class=stage><div id=monitor>${preview?`<video playsinline controls preload="auto" src="${esc(preview)}"></video>`:total?'<img id=still alt="Source still"><small id=badge>Source still</small>':'<p>Add a clip to Video to start your cut.</p>'}</div>
 <div class=transport>${btn('play','▷',null,'aria-label="Play or pause (Space)"')}<code id=time></code><small>/ ${clock(total)}</small>${btn('preview',preview?'Rebuild':'Preview','refresh','title="Render preview (P)"')}</div></section>
 <aside id=inspector></aside></div>
 <section class=timeline><div class=bar><h2>Timeline</h2><small>25 fps</small>
 ${btn('tools','Clip tools','more','data-ui-menu="toolsMenu"')}${menu('toolsMenu','Clip tools',actions)}
 ${btn('quick','Split',null,'title="Split at playhead (S)"')}
 <span class=ui-spacer></span>${btn('less','','minus','aria-label="Zoom out"')}${btn('fit','Fit')}${btn('more','','plus','aria-label="Zoom in"')}</div>
 <div id=tracks></div></section></div>`
    connectProjects()
    $('#drawer').onclick = () => document.body.classList.toggle('drawer')
    $('#hideRail').onclick = () => document.body.classList.remove('drawer')
    $('#back').onclick = $('#all').onclick = () => task(home)
    $('#import').onclick = $('#add').onclick = () => $('input[type=file]').click()
    $('#help').onclick = () => dialog('Keyboard shortcuts', keys.map(([name, key]) => `<div class=row>${name}<kbd>${key}</kbd></div>`).join(''))
    $('#downloads').onclick = () => dialog('Files & exports', `<p>${esc(item.Path)}/exports</p>` + item.Exports.map(x => `<a download href="${esc(movie(x))}">${esc(x)}</a>`).join(''))
    $('#filemenu').addEventListener('ui:select', e => $(e.detail.value === 'library' ? '#back' : '#' + e.detail.value).click())
    $('#rename').onclick = () => {
        const Name = prompt('Display name', p.Name);
        if (Name) edit('rename', {
            Name
        })
    }
    $('#undo').onclick = () => edit('undo')
    $('select').value = p.Aspect;
    $('select').onchange = e => edit('aspect', {
        Aspect: e.target.value
    })
    $('#export').onclick = () => build('export')
    $('#undo').setAttribute('aria-label', 'Undo')

    $('#preview').onclick = () => build('preview')
    $('input[type=file]').onchange = e => task(async () => {
        try {
            for (const file of Array.from(e.target.files)) {
                const r = await api('import', {}, file);
                rev = r.Revision
            }
        } finally {
            await update(await api('inspect'));
            if (mobile()) document.body.classList.add('drawer')
        }
    })
    main.querySelectorAll('[data-add],[data-music]').forEach(b => b.onclick = () => {
        const Asset = +(b.dataset.add ?? b.dataset.music),
            a = p.Assets[Asset];
        const target = b.dataset.add ? 'Video' : 'Music'
        document.body.classList.remove('drawer');
        edit('insert', {
            Track: target,
            Index: p[target].length,
            Clip: {
                Asset,
                Frames: a.Kind === 'photo' ? 75 : a.Frames,
                Gain: target === 'Music' ? .35 : 1
            }
        })
    })
    for (const lower of [true, false]) $(lower ? '#lower' : '#title').onclick = () => {

        const Y = lower ? .82 : .5
        edit('title', {
            Title: {
                Text: lower ? 'Your name' : 'Your title',
                Frames: Math.min(75, Math.round(duration * 25) || 75),
                Start: 0,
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
        })
    }
    $('#toolsMenu').addEventListener('ui:select', e => perform(e.detail.value))
    $('#quick').onclick = () => perform('split')
    $('#play').onclick = toggle
    for (const [id, ratio] of [
            ['less', .5],
            ['fit', 0],
            ['more', 2]
        ]) $('#' + id).onclick = () => {
        zoom = Math.min(64, Math.max(1, zoom * ratio));
        draw();
        follow()
    }
    destroy = init()
    draw()
    inspect()
    const video = $('video')
    if (video) {
        video.onloadedmetadata = () => video.currentTime = current / 25
        video.ontimeupdate = () => {
            current = Math.round(video.currentTime * 25);
            sync();
            if (!video.paused) follow()
        }
        video.onplay = () => $('#play').textContent = 'Ⅱ'
        video.onpause = () => $('#play').textContent = '▷'
    }
}

function clock(frame) {
    const s = Math.floor(frame / 25)
    return [Math.floor(s / 60), s % 60, frame % 25].map(n => String(n).padStart(2, '0')).join(':')
}

function offset(t, i) {
    return t === 'Video' ? starts[i] : p[t][i].Start
}

function draw() {
    const sc = $('#tracks')
    const width = Math.min(100000, Math.max(440, sc.clientWidth - (mobile() ? 66 : 108)) * zoom)
    const px = width / span
    const step = Math.max(1, Math.ceil(78 / px / 25)) * 25
    let ticks = ''
    for (let n = 0; n < span; n += step) ticks += `<small style="left:${px*n}px">${clock(n).slice(0,5)}</small>`
    const rows = ['Titles', 'Video', 'Music'].map(t => {
        const ends = []
        const clips = p[t].map((c, i) => {
            const start = offset(t, i)
            let lane = ends.findIndex(end => end <= start)
            if (lane < 0) lane = ends.length
            ends[lane] = start + c.Frames
            const name = c.Text || p.Assets[c.Asset].Name
            const visual = t === 'Titles' ? '' : `<i style="background-image:url('${esc(art(t,i))}')"></i>`
            return `<button data-track="${t}" data-i="${i}" style="left:${px*start}px;width:${px*c.Frames}px;top:calc(${lane} * var(--lane) + 3px)" title="${esc(name)} · ${c.Frames/25}s"><span>${esc(name)} · ${c.Frames/25}s</span>${visual}</button>`
        }).join('')
        return `<div class="lane ${t}" style="height:calc(${Math.max(1,ends.length)} * var(--lane))"><b>${t}</b><div>${clips||'<small>Empty</small>'}</div></div>`
    }).join('')
    sc.innerHTML = `<div class=roll style="--width:${width}px"><div class="lane scale"><b>Time</b><div id=ruler>${ticks}</div></div>${rows}<div id=needle></div></div>`
    sc.scrollLeft = scrollX
    sc.onscroll = () => scrollX = sc.scrollLeft
    const ruler = $('#ruler')
    const target = e => Math.max(0, Math.round((e.clientX - ruler.getBoundingClientRect().left) / px))
    ruler.onpointerdown = e => {
        ruler.setPointerCapture(e.pointerId);
        seek(target(e))
    }
    ruler.onpointermove = e => {
        if (ruler.hasPointerCapture(e.pointerId)) seek(target(e))
    }
    all('[data-track]').forEach(b => {
        b.onclick = e => {
            selectClip(b);
            seek(e.detail ? target(e) : offset(track, index))
        }
        b.oncontextmenu = e => {
            e.preventDefault();
            selectClip(b);
            seek(target(e))
            const m = $('#toolsMenu')
            if ($('#tools').getAttribute('aria-expanded') !== 'true') $('#tools').click()
            m.style.left = Math.max(6, Math.min(e.clientX, innerWidth - m.offsetWidth - 8)) + 'px'
            m.style.top = Math.max(6, Math.min(e.clientY, innerHeight - m.offsetHeight - 8)) + 'px'
        }
    })
    sync()
}

function selectClip(b) {
    track = b.dataset.track;
    index = +b.dataset.i;
    inspect();
    sync()
}

function sync() {
    $('#time').textContent = clock(current)
    $('#needle').style.left = 'calc(var(--label) + var(--width) * ' + current / span + ')'
    if ($('#still')) {
        const i = Math.max(0, starts.findLastIndex(n => n <= current))
        if ($('#still').dataset.i !== String(i)) {
            $('#still').src = art('Video', i);
            $('#still').dataset.i = i
        }
    }
    all('[data-track]').forEach(b => b.setAttribute('aria-pressed', b.dataset.track === track && +b.dataset.i === index))
    const c = p[track][index],
        title = track === 'Titles',
        at = c ? current - offset(track, index) : 0
    const disabled = {
        left: title || index === 0,
        right: title || index + 1 >= p[track].length,
        mute: title,
        split: title || !c || at <= 0 || at >= c.Frames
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
    current = Math.min(Math.max(0, total - 1), Math.max(0, n))
    if ($('video')) $('video').currentTime = current / 25
    sync()
}

function toggle() {
    const v = $('video')
    if (!v) {
        build('preview');
        return
    }
    if (v.paused) v.play().catch(() => message('Press play on the video'))
    else v.pause()
}

function perform(action) {
    const c = p[track][index]
    if (!c || $('#toolsMenu [data-value="' + action + '"]')?.disabled) return
    switch (action) {
        case 'inspect':
            $('#inspector').scrollIntoView({
                block: 'nearest'
            });
            $('#inspector input')?.focus();
            break
        case 'duplicate':
            if (track === 'Titles') {
                edit('title', {
                    Title: {
                        ...c,
                        Start: Math.min(89999, c.Start + c.Frames)
                    }
                })
            } else edit('insert', {
                Index: index + 1,
                Clip: track === 'Music' ? {
                    ...c,
                    Start: c.Start + c.Frames
                } : c
            })
            break
        case 'mute':
            edit('set', {
                Clip: {
                    ...c,
                    Gain: c.Gain ? 0 : 1
                }
            });
            break
        case 'split':
            edit('split', {
                At: current - offset(track, index)
            });
            break
        default:
            $('#' + action)?.click()
    }
}
document.addEventListener('keydown', e => {
    if (e.key === 'Escape') document.body.classList.remove('drawer')
    if (!p || busy || sheet.open || e.target.closest('input,select,textarea,[role=menu],video') || e.repeat && !e.key.startsWith('Arrow')) return
    let key = e.key.toLowerCase()
    if (e.ctrlKey || e.metaKey) {
        if (key !== 'z') return;
        key = 'undo'
    }
    if (e.altKey) key = 'alt' + key
    const fn = ({
        ' ': toggle,
        p: () => build('preview'),
        i: () => $('#import').click(),
        undo: () => $('#undo').click(),
        '?': () => $('#help').click(),
        s: () => perform('split'),
        m: () => perform('mute'),
        delete: () => perform('remove'),
        d: e.shiftKey ? () => perform('duplicate') : null,
        enter: e.target.closest('button:not([data-track]),a') ? null : () => perform('inspect'),
        f10: e.shiftKey ? () => $('#tools').click() : null,
        altarrowleft: () => perform('left'),
        altarrowright: () => perform('right'),
        arrowleft: () => {
            seek(current - 1);
            follow()
        },
        arrowright: () => {
            seek(current + 1);
            follow()
        }
    })[key]
    if (fn) {
        e.preventDefault();
        fn()
    }
})
document.addEventListener('pointerdown', e => {
    if (document.body.classList.contains('drawer') && !e.target.closest('#rail,#drawer')) {
        document.body.classList.remove('drawer');
        e.preventDefault()
    }
})
let timer
window.addEventListener('resize', () => {
    clearTimeout(timer);
    timer = setTimeout(() => {
        if (p && $('#tracks')) draw()
    }, 120)
})

function edit(op, data = {}) {
    task(async () => {
        const r = await api(op, {
            Revision: rev,
            Track: track,
            Index: index,
            ...data
        });
        if (op === 'move') index = data.To;
        if (op === 'insert') {
            track = data.Track ?? track;
            index = data.Index ?? index
        }
        if (op === 'title') {
            track = 'Titles';
            index = r.Project.Titles.length - 1
        }
        if (op === 'split') index++;
        if (mobile() && ['title', 'insert'].includes(op)) document.body.classList.remove('drawer');
        preview = '';
        await update(r);
        if (mobile() && op === 'title') perform('inspect');
        message(preview ? 'Saved' : 'Saved · build preview to see changes')
    })
}

function build(op) {
    task(async () => {
        message('Rendering ' + op + '…');
        const r = await api(op, {
            Revision: rev
        });
        preview = movie(r.Output.split('/').pop());
        await update(r);
        message(r.Output);
        $('video').play().catch(() => {})
    })
}

function inspect() {
    const box = $('#inspector'),
        c = p[track][index],
        title = track === 'Titles'
    if (!c) {
        box.innerHTML = '<h2>Inspector</h2><p>Select a timeline item to adjust it. Add a title to animate text.</p>';
        return
    }
    const field = (id, label, n) => `<label>${label}<input id="${id}" type=number step=any value="${n}"></label>`,
        val = id => Number($('#' + id).value),
        frames = id => Math.round(val(id) * 25)
    box.innerHTML = `<h2>${title?'Title motion':'Clip settings'}</h2><p class=selection>${esc(c.Text||p.Assets[c.Asset].Name)} · ${track} ${index+1}</p>${title?`<label>Text<input id=text value="${esc(c.Text)}"></label>`:''}<div class=fields>${track==='Video'?'':field('start','Start (s)',c.Start/25)}${title?'':field('in','Source in (s)',c.In/25)}${field('length','Duration (s)',c.Frames/25)}${title?`<label>Easing<select id=ease><option>smooth</option><option>linear</option></select></label>`:field('gain','Volume %',c.Gain*100)+field('fade','Fade in/out (s)',c.Fade/25)}</div>
 ${title?`<small>From → To · X, Y and opacity 0–1</small><div class=fields>${['X','Y','Scale','Opacity'].map(k=>['From','To'].map(d=>field(d+k,d+' '+k,c[d][k])).join('')).join('')}</div>`:`<div class=row><button id=left ${index?'':'disabled'}>← Earlier</button><button id=right ${index+1<p[track].length?'':'disabled'}>Later →</button></div><div class=fields>${field('at','Split after (s)',c.Frames/50)}<button id=split>Split</button></div>`}
 <div class=row><button id=apply class=primary>Apply</button><button id=remove>Remove</button></div>`
    $('#remove').onclick = () => edit('remove')
    if (title) $('#ease').value = c.Ease
    else {
        $('#split').onclick = () => edit('split', {
            At: frames('at')
        })
        for (const [id, d] of [
                ['left', -1],
                ['right', 1]
            ]) $('#' + id).onclick = () => {
            const Index = index;
            edit('move', {
                Index,
                To: index + d
            })
        }
    }
    $('#apply').onclick = () => {
        const Frames = frames('length'),
            Start = track === 'Video' ? 0 : frames('start')
        const pose = d => ({
            X: val(d + 'X'),
            Y: val(d + 'Y'),
            Scale: val(d + 'Scale'),
            Opacity: val(d + 'Opacity')
        })
        if (title) edit('motion', {
            Title: {
                Text: $('#text').value,
                Frames,
                Start,
                Ease: $('#ease').value,
                From: pose('From'),
                To: pose('To')
            }
        })
        else edit('set', {
            Clip: {
                ...c,
                Frames,
                Start,
                In: frames('in'),
                Gain: val('gain') / 100,
                Fade: frames('fade')
            }
        })
    }
}
task(home)
