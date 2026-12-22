import { Component, ElementRef, input, output, signal, viewChild } from '@angular/core';

/**
 * A sheet on a phone follows the finger down from where it starts at the top of its scroll,
 * and goes when let go far enough down; otherwise it settles back. Returns how to stop.
 */
export function followFinger(el: HTMLElement, close: () => void) {
  let from: number | undefined, by = 0;
  const down = (e: PointerEvent) => {
    if (innerWidth >= 640 || el.scrollTop > 0 || (e.target as HTMLElement).closest('input, select, textarea, [contenteditable]')) return;
    from = e.clientY;
    by = 0;
  };
  const move = (e: PointerEvent) => {
    if (from === undefined) return;
    by = Math.max(0, e.clientY - from);
    el.style.transition = 'none';
    el.style.translate = `0 ${by}px`;
  };
  const up = () => {
    if (from === undefined) return;
    from = undefined;
    el.style.removeProperty('transition');
    el.style.removeProperty('translate');
    if (by > Math.min(120, el.offsetHeight / 3)) close();
  };
  // A sheet as tall as its content is the finger's to drag; one that scrolls keeps its scroll.
  requestAnimationFrame(() => (el.style.touchAction = el.scrollHeight > el.clientHeight ? '' : 'none'));
  el.addEventListener('pointerdown', down);
  addEventListener('pointermove', move);
  addEventListener('pointerup', up);
  addEventListener('pointercancel', up);
  return () => {
    el.removeEventListener('pointerdown', down);
    removeEventListener('pointermove', move);
    removeEventListener('pointerup', up);
    removeEventListener('pointercancel', up);
  };
}

type Box = { left: number; top: number; right: number; bottom: number };
const meets = (a: Box, b: Box, by = 0) => a.left < b.right + by && b.left < a.right + by && a.top < b.bottom + by && b.top < a.bottom + by;
const holds = (a: Box, b: Box) => b.left >= a.left && b.right <= a.right && b.top >= a.top && b.bottom <= a.bottom;

/** What a popover never lies on, unless it was opened from inside it: a record's head. */
const kept = '.hd-top';

/**
 * Where a popover goes on a computer: by its opener, as a layer over the page. It hangs under
 * its opener (or the line its opener stands in, so that line stays whole), at the edge asked
 * for, moved along only as far as the window makes it; over it where there is no room under;
 * beside it for `side`. It never lies on its opener, that line, or a record's head, and keeps
 * off the view's filled button where a place as near does (covering it whole before cutting it). Only where no place by its opener
 * fits in the window is it a sheet at the window's side (`sheet`).
 */
export function placement(el: HTMLElement, opener: HTMLElement, align: 'left' | 'right' | 'side') {
  const w = el.offsetWidth, h = el.offsetHeight, at = opener.getBoundingClientRect(), gap = 6;
  // The line it stands in is kept whole where it is a line: a row of a list, a card's head. Anything taller is a surface.
  const line = opener.closest('li, tr, [role=row], .card-h, .pth-row')?.getBoundingClientRect(), row = line && line.height <= 72 ? line : at;
  const view: Box = { left: 8, top: 8, right: innerWidth - 8, bottom: innerHeight - 8 };
  const off = (n: Element) => el.contains(n) || !!n.closest('[popover]:popover-open, .cpop');
  const never = [...document.querySelectorAll<HTMLElement>(kept)].filter(k => !k.contains(opener) && !off(k)).map(k => k.getBoundingClientRect());
  const filled = [...document.querySelectorAll<HTMLElement>('.btn.primary')].filter(b => !off(b)).map(b => b.getBoundingClientRect()).filter(r => r.width && meets(r, view));
  const tries: { left: number; top: number; ask: number }[] = [];
  const wanted = align === 'right' ? at.right - w : align === 'side' ? at.right + 8 : at.left;
  if (align === 'side') {
    for (const left of [at.right + 8, at.left - w - 8]) for (let top = at.top + 24 - h; top <= at.bottom - 24; top += 8) tries.push({ left, top, ask: Math.abs(left - wanted) + Math.abs(top - at.top) });
  }
  for (const top of [row.bottom + gap, row.top - h - gap]) {
    for (let left = at.left - w + 24; left <= at.right - 24; left += 8) tries.push({ left, top, ask: Math.abs(left - wanted) + (top < at.top ? 400 : 0) + (align === 'side' ? 800 : 0) });
    tries.push({ left: wanted, top, ask: (top < at.top ? 400 : 0) + (align === 'side' ? 800 : 0) });
  }
  let best = { left: wanted, top: row.bottom + gap, cost: Infinity, wrong: true };
  for (const t of tries) {
    const left = Math.max(8, Math.min(t.left, innerWidth - w - 8)), top = t.top;
    const box = { left, top, right: left + w, bottom: top + h };
    const wrong = !holds(view, box) || meets(box, at, 2) || meets(box, row) || never.some(f => meets(box, f));
    // Lying on the filled button costs a place its nearness; cutting through it costs more than covering it whole.
    const cost = (wrong ? 1e5 : 0) + filled.reduce((n, f) => n + (!meets(box, f) ? 0 : holds(box, f) ? 150 : 300), 0) + t.ask + Math.abs(left - t.left);
    if (cost < best.cost) best = { left, top, cost, wrong };
  }
  return { left: best.left, top: best.top, sheet: best.wrong };
}

/**
 * A menu or small form that opens from the control that asked for it: under it on a
 * computer, a sheet from the bottom on a phone. It sits above everything (the browser's own
 * popover), closes on Escape, on a press outside and on choosing a menu item, and gives
 * focus back to what opened it. Arrow keys walk its items.
 *
 *   <button type="button" #b (click)="m.toggle(b)">More</button>
 *   <app-pop #m class="cmenu"><button role="menuitem">Clone</button></app-pop>
 */
@Component({
  selector: 'app-pop',
  template: `<div #el popover="manual" class="cpop" [class]="look()" [class.under]="under()" [attr.role]="role()" [attr.aria-label]="label()" (keydown)="key($event)" (click)="chose($event)"><ng-content /></div>`,
})
export class Pop {
  /** 'cmenu' for a list of choices, 'pop' for a small form. */
  readonly look = input('cmenu');
  readonly role = input<string | null>(null);
  readonly label = input<string | null>(null);
  /** Which edge of the opener it lines up with; or beside it, on whichever side has room. */
  readonly align = input<'left' | 'right' | 'side'>('left');
  /** Focus stays where it is: the field being typed in, whose choices these are. */
  readonly hold = input(false);
  /** It hangs under its opener at the opener's width, on a phone too: a field's choices, never a sheet over a sheet. */
  readonly under = input(false);
  /** Where no place by its opener holds it whole, it gives up height and scrolls before it would become a sheet: it opens one way every time. */
  readonly fits = input(false);
  readonly closed = output();
  readonly open = signal(false);
  private readonly el = viewChild.required<ElementRef<HTMLElement>>('el');
  private opener?: HTMLElement;
  private pressed?: HTMLElement;
  private unfollow?: () => void;
  private sized?: ResizeObserver;
  /** The scroller given room at its foot while a field's choices hang open, and what its padding was. */
  private padded?: { box: HTMLElement; was: string };

  // Escape closes it even when what had focus inside it was redrawn away.
  private readonly escape = (e: KeyboardEvent) => {
    if (e.key === 'Escape' && !this.el().nativeElement.contains(document.activeElement)) this.close();
  };
  private readonly outside = (e: Event) => {
    const t = e.target as Node;
    if (!this.el().nativeElement.contains(t) && !this.opener?.contains(t) && !this.pressed?.contains(t)) this.close(false);
  };
  /** Where it was put, from its opener's corner: a scroll moves both together, so it keeps it. */
  private at?: { x: number; y: number };
  private readonly follow = () => {
    if (!this.at || innerWidth < 640 && !this.under()) return;
    const el = this.el().nativeElement, at = this.opener!.getBoundingClientRect();
    el.style.left = `${at.left + this.at.x}px`;
    el.style.top = `${at.top + this.at.y}px`;
  };
  private readonly place = () => {
    const el = this.el().nativeElement, opener = this.opener!;
    if (this.under()) return this.hang(el, opener);
    if (innerWidth < 640) {
      el.style.removeProperty('top');
      el.style.removeProperty('left');
      return;
    }
    el.classList.remove('side');
    delete el.dataset['title'];
    const at = opener.getBoundingClientRect();
    if (this.fits()) el.style.removeProperty('max-height');
    let p = placement(el, opener, this.align());
    if (p.sheet && this.fits()) {
      el.style.maxHeight = `${Math.max(innerHeight - at.bottom, at.top) - 16}px`;
      el.style.overflowY = 'auto';
      p = placement(el, opener, this.align());
    }
    if (p.sheet) {
      // Under the shell's bar, so the bell or menu that opened it stays in view; named, where it has no heading of its own.
      el.classList.add('side');
      // What it holds may be drawn a moment after it opens, and a sheet's size does not change when it is.
      const name = () => (el.querySelector('h2, .clf-t') ? null : this.label() ?? el.querySelector('[aria-label]:is(form, [role=group])')?.getAttribute('aria-label'));
      const title = () => { const n = name(); if (n && el.classList.contains('side')) el.dataset['title'] = n; };
      title();
      requestAnimationFrame(title);
      el.style.top = `${document.querySelector('.top')?.getBoundingClientRect().bottom ?? 0}px`;
      el.style.removeProperty('left');
      return (this.at = undefined);
    }
    this.at = { x: p.left - at.left, y: p.top - at.top };
    el.style.left = `${p.left}px`;
    el.style.top = `${p.top}px`;
  };

  /**
   * A field's choices hang under it at its width, so the labels above it are never half
   * covered; in a dialog they stop short of its foot, and where too little room is left the
   * dialog scrolls the field up first.
   */
  private hang(el: HTMLElement, opener: HTMLElement) {
    el.style.width = `${Math.max(opener.offsetWidth, 220)}px`;
    const floor = () => Math.min(innerHeight, opener.closest('dialog')?.querySelector('.dialog-foot')?.getBoundingClientRect().top ?? innerHeight) - 8;
    const short = Math.min(220, el.scrollHeight + 12) - (floor() - opener.getBoundingClientRect().bottom);
    if (short > 0) {
      // What the field stands in scrolls it up, given room at its foot to do so while the choices are open.
      let box = opener.parentElement;
      while (box && !/auto|scroll/.test(getComputedStyle(box).overflowY)) box = box.parentElement;
      if (box && box !== document.body && box !== document.documentElement) {
        this.padded ??= { box, was: box.style.paddingBottom };
        box.style.paddingBottom = `${parseFloat(getComputedStyle(box).paddingBottom) + short}px`;
        box.scrollTop += short;
      } else opener.scrollIntoView({ block: 'start' });
    }
    const at = opener.getBoundingClientRect(), room = floor() - at.bottom - 6;
    // Where nothing scrolls it up (a sheet pinned to the foot), it opens over the field instead.
    const over = room < Math.min(160, el.scrollHeight) && at.top > room;
    el.style.maxHeight = `${Math.max(120, over ? at.top - 14 : room)}px`;
    el.style.left = `${Math.max(8, Math.min(at.left, innerWidth - el.offsetWidth - 8))}px`;
    const y = over ? -el.offsetHeight - 6 : at.height + 6;
    el.style.top = `${at.top + y}px`;
    this.at = { x: parseFloat(el.style.left) - at.left, y };
  }

  toggle(opener: HTMLElement, by = opener) {
    this.open() ? this.close() : this.show(opener, by);
  }

  /** Opens by what was pressed, or by another thing on the page when its place should not depend on which control asked: focus still goes back to the one pressed. */
  show(opener: HTMLElement, by = opener) {
    if (this.open()) return;
    this.opener = by;
    this.pressed = opener;
    const el = this.el().nativeElement;
    el.showPopover();
    this.open.set(true);
    this.place();
    // What is inside may arrive later (a list being fetched): it is placed again as it grows.
    this.sized = new ResizeObserver(() => this.place());
    this.sized.observe(el);
    requestAnimationFrame(() => {
      if (!this.hold()) (el.querySelector<HTMLElement>('[autofocus]') ?? this.items()[0])?.focus();
    });
    document.addEventListener('pointerdown', this.outside, true);
    document.addEventListener('keydown', this.escape);
    this.unfollow = this.under() ? undefined : followFinger(el, () => this.close());
    addEventListener('resize', this.place);
    addEventListener('scroll', this.follow, true);
  }

  close(refocus = true) {
    if (!this.open()) return;
    this.el().nativeElement.hidePopover();
    this.open.set(false);
    document.removeEventListener('pointerdown', this.outside, true);
    document.removeEventListener('keydown', this.escape);
    this.unfollow?.();
    this.sized?.disconnect();
    if (this.padded) this.padded.box.style.paddingBottom = this.padded.was;
    this.padded = undefined;
    removeEventListener('resize', this.place);
    removeEventListener('scroll', this.follow, true);
    this.at = undefined;
    if (refocus && !this.hold()) this.pressed?.focus();
    this.closed.emit();
  }

  private items() {
    return [...this.el().nativeElement.querySelectorAll<HTMLElement>('[role=menuitem],[role=option],[role=menuitemradio],[role=menuitemcheckbox]')].filter(i => !i.closest('[hidden]'));
  }

  protected key(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      e.stopPropagation();
      e.preventDefault();
      return this.close();
    }
    if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return;
    const items = this.items(), at = items.indexOf(document.activeElement as HTMLElement);
    if (!items.length) return;
    e.preventDefault();
    items[(at + (e.key === 'ArrowDown' ? 1 : items.length - 1) + (at < 0 && e.key === 'ArrowUp' ? 1 : 0)) % items.length].focus();
  }

  protected chose(e: Event) {
    if ((e.target as HTMLElement).closest('[role=menuitem]')) this.close();
  }

  ngOnDestroy() {
    this.close(false);
  }
}
