import { Component, ElementRef, input, output, signal, viewChild } from '@angular/core';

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

const kept = '.hd-top';

export function placement(el: HTMLElement, opener: HTMLElement, align: 'left' | 'right' | 'side') {
  const w = el.offsetWidth, h = el.offsetHeight, at = opener.getBoundingClientRect(), gap = 6;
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
    const cost = (wrong ? 1e5 : 0) + filled.reduce((n, f) => n + (!meets(box, f) ? 0 : holds(box, f) ? 150 : 300), 0) + t.ask + Math.abs(left - t.left);
    if (cost < best.cost) best = { left, top, cost, wrong };
  }
  return { left: best.left, top: best.top, sheet: best.wrong };
}

@Component({
  selector: 'app-pop',
  // The name and the role are the box's own.
  host: { '[attr.role]': 'null' },
  template: `<div #el popover="manual" class="cpop" [class]="look()" [class.under]="under()" [attr.role]="role()" [attr.aria-label]="label()" (keydown)="key($event)" (click)="chose($event)"><ng-content /></div>`,
})
export class Pop {
  readonly look = input('cmenu');
  readonly role = input<string | null>(null);
  readonly label = input<string | null>(null);
  readonly align = input<'left' | 'right' | 'side'>('left');
  readonly hold = input(false);
  readonly under = input(false);
  readonly fits = input(false);
  readonly closed = output();
  readonly open = signal(false);
  private readonly el = viewChild.required<ElementRef<HTMLElement>>('el');
  private opener?: HTMLElement;
  private pressed?: HTMLElement;
  private unfollow?: () => void;
  private sized?: ResizeObserver;
  private padded?: { box: HTMLElement; was: string };

  private readonly escape = (e: KeyboardEvent) => {
    if (e.key !== 'Escape' || this.el().nativeElement.contains(document.activeElement)) return;
    // The dialog it is in stays open.
    e.preventDefault();
    this.close();
  };
  private readonly outside = (e: Event) => {
    const t = e.target as Node;
    if (!this.el().nativeElement.contains(t) && !this.opener?.contains(t) && !this.pressed?.contains(t)) this.close(false);
  };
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
    el.style.removeProperty('max-height');
    let p = placement(el, opener, this.align());
    // Out of a form it opens under its button where there is any room, never over what is being filled in.
    const inForm = !!opener.closest('[popover], dialog'), below = innerHeight - at.bottom;
    if (p.sheet && (this.fits() || inForm)) {
      el.style.maxHeight = `${(inForm && below > 200 ? below : Math.max(below, at.top)) - 16}px`;
      el.style.overflowY = 'auto';
      p = placement(el, opener, this.align());
    }
    if (p.sheet) {
      el.classList.add('side');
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

  private hang(el: HTMLElement, opener: HTMLElement) {
    el.style.width = `${Math.max(opener.offsetWidth, 220)}px`;
    const floor = () => Math.min(innerHeight, opener.closest('dialog')?.querySelector('.dialog-foot')?.getBoundingClientRect().top ?? innerHeight) - 8;
    const short = Math.min(220, el.scrollHeight + 12) - (floor() - opener.getBoundingClientRect().bottom);
    if (short > 0) {
      let box = opener.parentElement;
      while (box && !/auto|scroll/.test(getComputedStyle(box).overflowY)) box = box.parentElement;
      if (box && box !== document.body && box !== document.documentElement) {
        this.padded ??= { box, was: box.style.paddingBottom };
        box.style.paddingBottom = `${parseFloat(getComputedStyle(box).paddingBottom) + short}px`;
        box.scrollTop += short;
      } else opener.scrollIntoView({ block: 'start' });
    }
    const at = opener.getBoundingClientRect(), room = floor() - at.bottom - 6;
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

  show(opener: HTMLElement, by = opener) {
    if (this.open()) return;
    this.opener = by;
    this.pressed = opener;
    const el = this.el().nativeElement;
    el.showPopover();
    this.open.set(true);
    this.place();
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
    return [...this.el().nativeElement.querySelectorAll<HTMLElement>('[role=menuitem],[role=option],[role=menuitemradio],[role=menuitemcheckbox]')].filter(i => i.checkVisibility());
  }

  protected key(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      e.stopPropagation();
      e.preventDefault();
      return this.close();
    }
    if (this.role() === 'menu' && e.key.length === 1 && e.key !== ' ' && !e.ctrlKey && !e.metaKey && !e.altKey && !(e.target as HTMLElement).closest('input, textarea, select')) return this.find(e);
    if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return;
    const items = this.items(), at = items.indexOf(document.activeElement as HTMLElement);
    if (!items.length) return;
    e.preventDefault();
    items[(at + (e.key === 'ArrowDown' ? 1 : items.length - 1) + (at < 0 && e.key === 'ArrowUp' ? 1 : 0)) % items.length].focus();
  }

  private typed = '';
  private typedAt = 0;
  private find(e: KeyboardEvent) {
    e.preventDefault();
    e.stopPropagation();
    this.typed = (e.timeStamp - this.typedAt > 1000 ? '' : this.typed) + e.key.toLocaleLowerCase();
    this.typedAt = e.timeStamp;
    const said = this.items().map(el => ({ el, text: el.textContent!.trim().toLocaleLowerCase() }));
    (said.find(i => i.text.startsWith(this.typed)) ?? said.find(i => i.text.includes(' ' + this.typed)))?.el.focus();
  }

  protected chose(e: Event) {
    if ((e.target as HTMLElement).closest('[role=menuitem]')) this.close();
  }

  ngOnDestroy() {
    this.close(false);
  }
}
