// Menu button (WAI-ARIA APG). Markup:
//   <button class="ui-button" data-ui-menu="m1">Actions</button>
//   <div class="ui-menu" id="m1" role="menu" popover aria-label="Actions">
//     <button role="menuitem" data-value="rename">Rename</button> ...
//   </div>
// Place the menu right after its trigger in the DOM so reading order matches focus order.
// Events: `ui:select` on the menu ({detail: {value, item, trigger}}), `ui:menu-open`, `ui:menu-close`.

const ITEM = '[role="menuitem"], [role="menuitemcheckbox"], [role="menuitemradio"]';
const supportsPopover = typeof HTMLElement !== 'undefined' && 'popover' in HTMLElement.prototype;

export function init(root = document) {
  const doc = root.ownerDocument ?? root;
  const win = doc.defaultView;
  const ac = new AbortController();
  const {signal} = ac;
  let open = null; // {menu, trigger}
  let typed = '';
  let typedAt = 0;

  const menuFor = trigger => doc.getElementById(trigger.dataset.uiMenu);
  const items = menu => [...menu.querySelectorAll(ITEM)].filter(el => !el.hidden && !el.parentElement.closest('[hidden]:not([role="menu"])'));
  const enabled = menu => items(menu).filter(el => el.getAttribute('aria-disabled') !== 'true' && !el.disabled);

  for (const trigger of root.querySelectorAll('[data-ui-menu]')) wire(trigger);

  function wire(trigger) {
    const menu = menuFor(trigger);
    if (!menu) return;
    trigger.setAttribute('aria-haspopup', 'menu');
    trigger.setAttribute('aria-expanded', 'false');
    trigger.setAttribute('aria-controls', menu.id);
    if (!menu.hasAttribute('role')) menu.setAttribute('role', 'menu');
    if (!supportsPopover) { menu.removeAttribute('popover'); menu.hidden = true; }
    for (const item of menu.querySelectorAll(ITEM)) item.tabIndex = -1;
    if (supportsPopover) {
      menu.addEventListener('toggle', event => {
        if (event.newState === 'closed' && open?.menu === menu) finish(false);
      }, {signal});
    }
  }

  function show(trigger, focusLast = false) {
    const menu = menuFor(trigger);
    if (!menu) return;
    if (open) finish(false);
    if (supportsPopover) menu.showPopover(); else { menu.hidden = false; menu.dataset.uiOpen = 'true'; }
    open = {menu, trigger};
    trigger.setAttribute('aria-expanded', 'true');
    place(menu, trigger);
    const list = enabled(menu);
    // APG: focus the first item. A menu made only of radio items behaves like a picker and starts on the checked one.
    const picker = list.length && list.every(el => el.getAttribute('role') === 'menuitemradio');
    const checked = picker ? list.find(el => el.getAttribute('aria-checked') === 'true') : null;
    (focusLast ? list.at(-1) : checked ?? list[0])?.focus();
    menu.dispatchEvent(new CustomEvent('ui:menu-open', {bubbles: true, detail: {trigger}}));
  }

  // Close without re-entrancy; restore focus to the trigger when asked.
  function finish(restore) {
    if (!open) return;
    const {menu, trigger} = open;
    open = null;
    if (supportsPopover) { try { if (menu.matches(':popover-open')) menu.hidePopover(); } catch { /* already hidden */ } }
    else { menu.hidden = true; delete menu.dataset.uiOpen; }
    trigger.setAttribute('aria-expanded', 'false');
    if (restore && trigger.isConnected) trigger.focus();
    menu.dispatchEvent(new CustomEvent('ui:menu-close', {bubbles: true, detail: {trigger}}));
  }

  function place(menu, trigger) {
    const gap = 4;
    const margin = 8;
    const r = trigger.getBoundingClientRect();
    menu.style.position = 'fixed';
    menu.style.inset = 'auto';
    menu.style.margin = '0';
    const m = menu.getBoundingClientRect();
    const vw = doc.documentElement.clientWidth;
    const vh = win.innerHeight;
    const rtl = win.getComputedStyle(trigger).direction === 'rtl';
    const alignEnd = (trigger.dataset.uiAlign === 'end') !== rtl;
    let left = alignEnd ? r.right - m.width : r.left;
    left = Math.min(Math.max(margin, left), Math.max(margin, vw - m.width - margin));
    const below = vh - r.bottom - gap - margin;
    const above = r.top - gap - margin;
    let top = r.bottom + gap;
    if (m.height > below && above > below) top = Math.max(margin, r.top - gap - Math.min(m.height, above));
    menu.style.left = `${Math.round(left)}px`;
    menu.style.top = `${Math.round(top)}px`;
    menu.style.maxBlockSize = `${Math.round(Math.max(below, above, 160))}px`;
  }

  function move(menu, current, delta) {
    const list = enabled(menu);
    if (!list.length) return;
    const i = list.indexOf(current);
    list[(i + delta + list.length) % list.length].focus();
  }

  function typeahead(menu, key) {
    const now = Date.now();
    typed = (now - typedAt > 700 ? '' : typed) + key.toLowerCase();
    typedAt = now;
    const list = enabled(menu);
    const start = Math.max(0, list.indexOf(doc.activeElement));
    const ordered = [...list.slice(start + (typed.length === 1 ? 1 : 0)), ...list.slice(0, start + 1)];
    ordered.find(el => el.textContent.trim().toLowerCase().startsWith(typed))?.focus();
  }

  function activate(item) {
    if (!open || item.getAttribute('aria-disabled') === 'true') return;
    const {menu, trigger} = open;
    const role = item.getAttribute('role');
    if (role === 'menuitemcheckbox') item.setAttribute('aria-checked', String(item.getAttribute('aria-checked') !== 'true'));
    if (role === 'menuitemradio') {
      const group = item.closest('[role="group"]') ?? menu;
      for (const other of group.querySelectorAll('[role="menuitemradio"]')) other.setAttribute('aria-checked', String(other === item));
    }
    // Items that open a dialog hand focus to it; dialog.js returns focus to this trigger afterwards.
    const opensDialog = item.hasAttribute('data-ui-dialog');
    finish(!opensDialog && item.tagName !== 'A');
    menu.dispatchEvent(new CustomEvent('ui:select', {bubbles: true, detail: {value: item.dataset.value ?? item.textContent.trim(), item, trigger, checked: item.getAttribute('aria-checked')}}));
  }

  root.addEventListener('click', event => {
    const trigger = event.target.closest?.('[data-ui-menu]');
    if (trigger && root.contains(trigger)) {
      event.preventDefault();
      if (open?.trigger === trigger) finish(true); else show(trigger);
      return;
    }
    const item = event.target.closest?.(ITEM);
    if (item && open?.menu.contains(item)) {
      if (item.getAttribute('aria-disabled') === 'true') { event.preventDefault(); return; }
      activate(item);
      return;
    }
    if (open && !supportsPopover && !open.menu.contains(event.target)) finish(false);
  }, {signal});

  root.addEventListener('keydown', event => {
    const trigger = event.target.closest?.('[data-ui-menu]');
    if (trigger && !open && ['ArrowDown', 'ArrowUp'].includes(event.key)) {
      event.preventDefault();
      show(trigger, event.key === 'ArrowUp');
      return;
    }
    if (!open || !open.menu.contains(event.target)) return;
    const {menu} = open;
    switch (event.key) {
      case 'ArrowDown': event.preventDefault(); move(menu, event.target, 1); break;
      case 'ArrowUp': event.preventDefault(); move(menu, event.target, -1); break;
      case 'Home': case 'PageUp': event.preventDefault(); enabled(menu)[0]?.focus(); break;
      case 'End': case 'PageDown': event.preventDefault(); enabled(menu).at(-1)?.focus(); break;
      case 'Escape': event.preventDefault(); finish(true); break;
      case 'Tab': finish(false); break; // focus continues to the next element after the trigger region
      case 'Enter': case ' ':
        if (event.target.matches(ITEM)) { event.preventDefault(); event.target.click(); } // one path: links follow, dialog openers open
        break;
      default:
        if (event.key.length === 1 && !event.ctrlKey && !event.metaKey && !event.altKey) typeahead(menu, event.key);
    }
  }, {signal});

  root.addEventListener('focusout', event => {
    if (!open) return;
    const next = event.relatedTarget;
    if (next && !open.menu.contains(next) && next !== open.trigger) finish(false);
  }, {signal});

  const reposition = () => { if (open) place(open.menu, open.trigger); };
  win.addEventListener('resize', reposition, {signal});
  win.addEventListener('scroll', reposition, {signal, passive: true, capture: true});

  return function destroy() { finish(false); ac.abort(); };
}
