import { NgTemplateOutlet } from '@angular/common';
import { Component, ElementRef, Injector, afterNextRender, computed, effect, inject, input, output, signal, untracked, viewChild } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { Api, Group, Obj, Pipeline, Query, Rec, Totals, refusal } from '../api';
import { again } from '../again';
import { Toasts } from '../../ui';
import { daysTo, quietDays } from '../format';
import { RecordForm } from '../form/form';
import { Age, Count, Glyph, Hidden, StageMark } from '../marks/marks';
import { Pop } from '../marks/pop';
import { ListApi } from '../list/api';
import { summary } from '../list/table';
import { ValueOf } from '../list/value';
import { State } from '../marks/state';
import { t } from '../i18n';

interface Drag { rec: Rec; from: Group; x: number; y: number; dx: number; dy: number; w: number; over?: Group; live: boolean }
interface Blocked { rec: Rec; was: Rec; from: Group; to: Group; lines: { field: string; text: string }[]; unfolded: boolean }

@Component({
  selector: 'app-board',
  imports: [State, Age, Count, Glyph, Hidden, NgTemplateOutlet, Pop, RecordForm, RouterLink, StageMark, ValueOf],
  template: `
    @let o = object();
    @if (state() === 'failed') {
      <app-state m="failed" tone="bad" [line]="problem() || t('board.failed', 'The board didn’t load.')"><button type="button" class="btn" (click)="load()"><app-i m="refresh" [s]="18" />{{ t('common.try_again', 'Try again') }}</button></app-state>
    } @else if (state() === 'loading') {
      <nav class="stagestrip only-phone" aria-hidden="true">@for (w of [96, 110, 84]; track $index) {<span class="bone-chip"><span class="skel" [style.width.px]="w"></span></span>}</nav>
      <div class="brd" role="status" [attr.aria-label]="t('common.loading', 'Loading')">
        @for (c of [3, 4, 2, 3, 1]; track $index) {
          <section class="bcol"><div class="bcol-h"><span class="skel" [style.width.px]="34"></span><span class="skel" [style.width.px]="80"></span><span class="skel end" [style.width.px]="40"></span></div>@for (k of [].constructor(c); track $index) {<div class="kc3 bone"><span class="skel" [style.width.%]="70"></span><span class="skel" [style.width.%]="45"></span><span class="skel" [style.width.%]="30"></span></div>}</section>
        }
      </div>
    } @else {
      <nav class="stagestrip only-phone" [attr.aria-label]="t('board.stage', 'Stage')">
        @for (g of groups(); track g.value) {
          <button type="button" [class.on]="g === showing()" (click)="reveal(g)">
            @if (path()) {<app-stage [n]="api.dashes(g.value)" />}{{ g.label }}<span class="meta">{{ g.count }}</span>@if (sumField() && g === showing() && g.sums?.[sumField()!.name] != null) {<b>{{ api.short(g.sums![sumField()!.name]!) }}</b>}
          </button>
        }
      </nav>
      <div class="brd" #brd [class.dragging]="drag()?.live" (scroll)="scrolled($event)">
        @for (g of groups(); track g.value) {
          @if (folded(g)) {
            <button type="button" class="bcol strip" [class.over]="drag()?.over?.value === g.value" [attr.data-g]="g.value" [attr.aria-label]="g.label + ', ' + g.count + '. Open'" (click)="open(g)">
              <app-stage [n]="kind(g) === 'won' ? 'won' : 'lost'" /><span>{{ word(g) }}</span><app-count [n]="g.count" />
            </button>
          } @else {
            <section class="bcol" [class.wonc]="kind(g) === 'won'" [class.over]="dropsOn(g)" [attr.data-g]="g.value" [attr.aria-label]="g.label">
              <div class="bcol-h">
                @if (path()) {<app-stage [n]="api.dashes(g.value)" />}
                <h2>{{ word(g) }}</h2>
                <span class="bcol-n">
                  @let by = dropsOn(g) ? 1 : leaves(g) ? -1 : 0;
                  <span class="meta" [class.pv]="by">{{ t('table.count', '{n, plural, one {# {one, lower}} other {# {many, lower}}}', { n: g.count + by, one: object().label, many: object().plural_label }) }}</span>@if (sumField(); as f) {@if (by || g.sums?.[f.name]) {<b [class.pv]="by">{{ api.short((g.sums?.[f.name] ?? 0) + by * (drag()?.rec?.[f.name] ?? 0)) }}</b>}}
                </span>
              </div>
              @if (dropsOn(g)) {<div class="slot" aria-hidden="true"></div>}
              @for (r of shownOf(g); track r['id']) {
                @if (blocked()?.rec === r) {
                  <div class="landed">
                    <ng-container *ngTemplateOutlet="card; context: { $implicit: r, g, placed: true }" />
                    <div class="pop needpop" role="alertdialog" [attr.aria-label]="g.label + ' needs'">
                      @for (l of blocked()!.lines; track $index) {<p class="needl"><app-i m="blocks" [s]="16" />{{ l.text }}</p>}
                      <div class="pop-f"><button type="button" class="btn quiet sm" (click)="putBack()">{{ t('board.put_back', 'Put it back') }}</button>@if (fixable().length) {<button type="button" class="btn primary sm" autofocus (click)="fixing.set(true)">{{ fixWord() }}</button>}</div>
                    </div>
                  </div>
                } @else if (drag()?.rec !== r || !drag()?.live) {
                  <ng-container *ngTemplateOutlet="card; context: { $implicit: r, g }" />
                }
              }
              @if (kind(g) === 'won' && g.count > 3) {
                <a class="morec" [routerLink]="['/o', o.name]" [queryParams]="allOf(g)">{{ t('board.more', '{n, number} more', { n: g.count - 3 }) }}</a>
              } @else if (g.next) {
                <button type="button" class="morec" (click)="more(g)">{{ t('board.more', '{n, number} more', { n: g.count - (g.records?.length ?? 0) }) }}</button>
              }
            </section>
          }
        }
      </div>
      @if (drag(); as d) {
        @if (d.live) {
          <article class="kc3 drag" aria-hidden="true" [style.left.px]="d.x - d.dx" [style.top.px]="d.y - d.dy" [style.width.px]="d.w">
            <span class="n">{{ d.rec[s().name!.name] }}</span>
            @if (s().sub; as f) {<span class="a">{{ d.rec[f.name + '.name'] }}</span>}
            @if (s().amount; as f) {<span class="ft"><b>@if (d.rec[f.name] != null) {{{ api.money(d.rec[f.name]) }}}</b></span>}
          </article>
        }
      }
      <ng-template #card let-r let-g="g" let-placed="placed">
        <article class="kc3" [class.placed]="placed" [class.live]="lit().has(r['id'])" (pointerdown)="down($event, r, g)">
          <a class="n" [routerLink]="['/o', o.name, r['id']]" draggable="false" (keydown)="keyed($event, r, g)">{{ r[s().name!.name] }}</a>
          @if (s().sub; as f) {@if (r[f.name + '.name']) {<span class="a">{{ r[f.name + '.name'] }}</span>}}
          @else if (s().rest[0]; as f) {<span class="a"><app-value [object]="o.name" [field]="f" [rec]="r" [bare]="true" [plain]="true" /></span>}
          @if (s().next; as f) {
            @if (r[f.name] || !api.closed(o.name, r)) {
              <span class="nx">@if (r[f.name]) {<span class="nxt" [title]="r[f.name]">{{ r[f.name] }}</span>} @else {<span class="nonext">{{ t('timeline.no_next', 'No next step') }}</span>}@if (stale(r)) {<app-age [stale]="true">{{ t('board.quiet', '{n}d quiet', { n: days(r) }) }}</app-age>}</span>
            }
          }
          <span class="ft">
            @if (s().amount; as f) {@if (r[f.name] > 0) {<i class="amb" [class.stale]="stale(r)" [class.rest]="api.closed(o.name, r)" [style.inline-size.px]="4 + share(r) * 0.36" aria-hidden="true"></i>}<b>@if (r[f.name] != null) {{{ api.money(r[f.name]) }}}</b>} @else if (s().masked.length) {<app-hidden />}
            @else if (!path() && s().rest[1]; as f) {<app-value [object]="o.name" [field]="f" [rec]="r" [bare]="true" />}
            <span class="grow"></span>
            @if (s().date; as f) {@if (r[f.name]) {<span class="meta"><app-value [object]="o.name" [field]="f" [rec]="r" /></span>}}
            @if (o.may.change) {
              <button type="button" class="kmove" #mv [attr.aria-label]="t('board.move', 'Move {name}', { name: r[s().name!.name] })" [title]="t('record.move_to', 'Move to')" aria-haspopup="menu" (pointerdown)="$event.stopPropagation()" (click)="mover.toggle(mv)"><app-i m="more" [s]="16" /></button>
              <app-pop #mover role="menu" align="right">
                <p class="cmenu-h">{{ t('record.move_to', 'Move to') }}</p>
                @for (to of groups(); track to.value) {
                  <button type="button" role="menuitem" [class.on]="to === g" [attr.aria-current]="to === g ? 'true' : null" [disabled]="to === g" (click)="move(r, g, to)">@if (path()) {<app-stage [n]="api.dashes(to.value)" />}{{ word(to) }}@if (to === g) {<app-i m="done" [s]="16" class="cur" />}</button>
                }
              </app-pop>
            }
          </span>
        </article>
      </ng-template>
      @if (blocked(); as b) {
        <app-record-form [object]="o.name" [rec]="b.was" [preset]="moving()" [need]="fixable()" [(open)]="fixing" (saved)="fixed($event)" />
      }
    }
  `,
})
export class Board {
  protected readonly t = t;
  readonly object = input.required<Obj>();
  readonly query = input.required<Query>();
  readonly group = input.required<string>();
  readonly pipeline = input<Pipeline>();
  readonly refresh = input(0);
  readonly totals = output<Totals>();
  protected readonly api = inject(Api);
  private readonly lists = inject(ListApi);
  private readonly toasts = inject(Toasts);
  private readonly router = inject(Router);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  private readonly injector = inject(Injector);
  private readonly brd = viewChild<ElementRef<HTMLElement>>('brd');

  protected readonly state = signal<'loading' | 'ready' | 'failed'>('loading');
  protected readonly problem = signal('');
  protected readonly groups = signal<Group[]>([]);
  protected readonly drag = signal<Drag | undefined>(undefined);
  protected readonly blocked = signal<Blocked | undefined>(undefined);
  protected readonly fixing = signal(false);
  protected readonly opened = signal(new Set<any>());
  protected readonly showing = signal<Group | undefined>(undefined);
  protected readonly lit = signal(new Set<number>());
  private readonly lastMoved = signal<number | undefined>(undefined);
  private loads = 0;
  private readonly room = signal<{ width: number; col: number; strip: number; gap: number } | undefined>(undefined);
  private readonly wonFolds = computed(() => {
    const r = this.room(), all = this.groups();
    if (!r || innerWidth < 640) return false;
    const strips = all.filter(g => this.kind(g) === 'lost' && !this.opened().has(g.value)).length;
    return (all.length - strips) * r.col + strips * r.strip + (all.length - 1) * r.gap > r.width;
  });

  protected readonly s = computed(() => summary(this.api, this.object()));
  protected readonly sumField = computed(() => this.s().amount);
  protected readonly path = computed(() => this.api.field(this.object().name, this.group())?.type === 'stage' && this.api.isPath(this.pipeline() ?? this.api.pipeline(this.object().name)));
  protected readonly fixable = computed(() => (this.blocked()?.lines ?? []).map(l => l.field).filter(f => f && f !== this.group()));
  protected readonly fixWord = computed(() => {
    const f = this.api.field(this.object().name, this.fixable()[0]);
    return f ? t('record.add_the', 'Add the {field, lower}', { field: f.label }) : t('board.fill', 'Fill it in');
  });
  protected readonly moving = computed((): Rec => { const b = this.blocked(); return b ? { [this.group()]: b.to.value } : {}; });

  constructor() {
    effect(() => {
      this.query(); this.group(); this.object();
      untracked(() => this.load());
    });
    const live = again(() => this.load());
    let was = this.refresh();
    effect(() => {
      if (this.refresh() === was) return;
      was = this.refresh();
      untracked(() => live());
    });
    effect(onCleanup => {
      const move = (e: PointerEvent) => this.moved(e), up = () => this.dropped();
      addEventListener('pointermove', move);
      addEventListener('pointerup', up);
      addEventListener('pointercancel', up);
      onCleanup(() => { removeEventListener('pointermove', move); removeEventListener('pointerup', up); removeEventListener('pointercancel', up); });
    });
    effect(onCleanup => {
      const el = this.brd()?.nativeElement;
      if (!el) return;
      const watch = new ResizeObserver(() => {
        const css = getComputedStyle(el), px = (name: string) => parseFloat(css.getPropertyValue(name));
        this.room.set({ width: el.clientWidth - px('padding-inline-start') - px('padding-inline-end'), col: px('--col'), strip: px('--strip'), gap: px('column-gap') });
      });
      watch.observe(el);
      onCleanup(() => watch.disconnect());
    });
  }

  private stage(g: Group) { return this.api.field(this.object().name, this.group())?.type === 'stage' ? this.api.stage(g.value) : undefined; }
  protected kind(g: Group) { return this.stage(g)?.category ?? ''; }
  protected word(g: Group) { return this.kind(g) === 'won' ? t('record.won', 'Won') : this.kind(g) === 'lost' ? t('record.lost', 'Lost') : g.label; }
  protected folded(g: Group) { return !this.opened().has(g.value) && (this.kind(g) === 'lost' || (this.kind(g) === 'won' && this.wonFolds())); }
  protected shownOf(g: Group) {
    const all = g.records ?? [], just = all.find(r => r['id'] === this.lastMoved());
    return this.kind(g) !== 'won' ? all : just ? [just, ...all.filter(r => r !== just).slice(0, 2)] : all.slice(0, 3);
  }
  protected allOf(g: Group) { return { scope: this.query().scope, as: 'list', f: JSON.stringify([...(this.query().filters ?? []), { field: this.group(), op: '=', value: g.value }]) }; }
  protected dropsOn(g: Group) { const d = this.drag(); return !!d?.over && d.over.value === g.value && d.from.value !== g.value; }
  protected leaves(g: Group) { const d = this.drag(); return !!d?.over && d.from.value === g.value && d.over.value !== g.value; }
  private readonly most = computed(() => Math.max(1, ...this.groups().flatMap(g => (g.records ?? []).map(r => +(r[this.s().amount?.name ?? ''] ?? 0)))));
  protected share(r: Rec) { return Math.round((100 * +(r[this.s().amount?.name ?? ''] ?? 0)) / this.most()); }
  protected stale(r: Rec) { const d = this.s().date; return this.api.stalled(r) && !this.api.closed(this.object().name, r) && !(d && r[d.name] && daysTo(r[d.name]) < 0); }
  protected days(r: Rec) { return quietDays(r['last_activity_at']); }

  async load() {
    const mine = ++this.loads, o = this.object();
    if (this.blocked()) return;
    try {
      const sums = this.sumField() ? [this.sumField()!.name] : [];
      const board = await this.lists.board(o.name, { ...this.query(), fields: this.s().asked }, sums, this.group(), 20);
      if (mine !== this.loads) return;
      const main = this.api.field(o.name, this.group())?.type === 'stage' ? ((this.pipeline() ?? this.api.pipeline(o.name))?.stages.map(st => st.id) ?? []) : [];
      const groups = (board.groups ?? []).filter(g => g.count || g.value != null && (!main.length || main.includes(g.value as number)));
      const held = this.host.nativeElement.contains(document.activeElement) ? (document.activeElement as HTMLElement).closest('a.n')?.getAttribute('href') : null;
      this.groups.set(groups);
      if (held) afterNextRender(() => this.host.nativeElement.querySelector<HTMLElement>(`a.n[href="${held}"]`)?.focus(), { injector: this.injector });
      this.showing.set(groups.find(g => g.value === this.showing()?.value) ?? groups[0]);
      this.totals.emit(this.openTotals(groups, sums[0]));
      this.state.set('ready');
    } catch (e) {
      if (mine !== this.loads || this.state() === 'ready') return;
      this.problem.set(refusal(e).lines[0].text);
      this.state.set('failed');
    }
  }

  private openTotals(groups: Group[], sum?: string): Totals {
    const open = groups.filter(g => !this.stage(g)?.is_over);
    return { count: open.reduce((n, g) => n + g.count, 0), sums: sum ? { [sum]: open.reduce((n, g) => n + (g.sums?.[sum] ?? 0), 0) } : {} };
  }

  protected async more(g: Group) {
    const o = this.object();
    const page = await this.api.list(o.name, { ...this.query(), filters: [...(this.query().filters ?? []), { field: this.group(), op: '=', value: g.value }], fields: this.s().asked, after: g.next, limit: 20 });
    this.groups.update(all => all.map(x => (x === g ? { ...g, records: [...(g.records ?? []), ...page.records], next: page.next } : x)));
  }

  protected open(g: Group) {
    if (!this.drag()?.live) this.unfold(g);
  }

  private unfold(g: Group) {
    this.opened.update(s => new Set(s).add(g.value));
    afterNextRender(() => this.host.nativeElement.querySelector(`.bcol[data-g="${g.value}"]`)?.scrollIntoView({ behavior: 'smooth', inline: 'nearest', block: 'nearest' }), { injector: this.injector });
  }

  private fold(g: Group) {
    this.opened.update(s => new Set([...s].filter(v => v !== g.value)));
  }

  protected down(e: PointerEvent, rec: Rec, from: Group) {
    if (e.pointerType !== 'mouse' || e.button !== 0 || !this.object().may.change || this.blocked() || (e.target as HTMLElement).closest('button, .cpop')) return;
    const box = (e.currentTarget as HTMLElement).getBoundingClientRect();
    this.drag.set({ rec, from, x: e.clientX, y: e.clientY, dx: e.clientX - box.left, dy: e.clientY - box.top, w: box.width, live: false });
  }

  private moved(e: PointerEvent) {
    const d = this.drag();
    if (!d) return;
    if (!d.live && Math.hypot(e.clientX - d.x, e.clientY - d.y) < 5) return;
    this.drag.set({ ...d, x: e.clientX, y: e.clientY, over: this.under(e.clientX, e.clientY), live: true });
    this.roll(e.clientX);
    e.preventDefault();
  }

  private under(x: number, y: number) {
    const col = document.elementsFromPoint(x, y).find(el => el.matches('.bcol')) as HTMLElement | undefined;
    return col && this.groups().find(g => String(g.value) === col.dataset['g']);
  }

  private rolling = 0;
  private roll(x: number) {
    cancelAnimationFrame(this.rolling);
    const brd = this.brd()!.nativeElement, box = brd.getBoundingClientRect();
    const by = x > box.right - 64 ? 1 : x < box.left + 64 ? -1 : 0;
    if (!by || brd.scrollWidth <= brd.clientWidth) return;
    const step = () => {
      const d = this.drag();
      if (!d?.live) return;
      brd.scrollBy({ left: by * 14 });
      const over = this.under(d.x, d.y);
      if (over?.value !== d.over?.value) this.drag.set({ ...d, over });
      this.rolling = requestAnimationFrame(step);
    };
    this.rolling = requestAnimationFrame(step);
  }

  private dropped() {
    const d = this.drag();
    if (!d) return;
    cancelAnimationFrame(this.rolling);
    this.drag.set(undefined);
    if (!d.live) return;
    // The click that ends a drag is not a press of the card's link.
    const eat = (e: Event) => { e.preventDefault(); e.stopPropagation(); };
    addEventListener('click', eat, { capture: true, once: true });
    setTimeout(() => removeEventListener('click', eat, true));
    if (d.over && d.over.value !== d.from.value) this.move(d.rec, this.groups().find(g => g.value === d.from.value)!, d.over);
  }

  protected keyed(e: KeyboardEvent, r: Rec, g: Group) {
    const at = this.groups().indexOf(g), to = e.key === ']' ? this.groups()[at + 1] : e.key === '[' ? this.groups()[at - 1] : undefined;
    if (to && this.object().may.change) {
      e.preventDefault();
      this.move(r, g, to);
      afterNextRender(() => this.host.nativeElement.querySelector<HTMLElement>(`.bcol[data-g="${to.value}"] a.n[href$="/${r['id']}"]`)?.focus(), { injector: this.injector });
    }
  }

  private place(rec: Rec, from: Group, to: Group, at: 'start' | number = 'start', counted = true) {
    const sum = this.sumField()?.name, amount = sum ? (rec[sum] ?? 0) : 0;
    const shift = (g: Group, by: number): Group => (counted ? { ...g, count: g.count + by, sums: sum ? { ...g.sums, [sum]: (g.sums?.[sum] ?? 0) + by * amount } : g.sums } : g);
    this.groups.update(all => all.map(g => {
      if (g.value === from.value) return { ...shift(g, -1), records: (g.records ?? []).filter(r => r['id'] !== rec['id']) };
      if (g.value === to.value) { const records = [...(g.records ?? [])]; records.splice(at === 'start' ? 0 : at, 0, rec); return { ...shift(g, 1), records }; }
      return g;
    }));
    this.totals.emit(this.openTotals(this.groups(), sum));
  }

  protected async move(rec: Rec, from: Group, to: Group) {
    const field = this.group(), at = (from.records ?? []).indexOf(rec), unfolded = this.folded(to);
    const moved = { ...rec, [field]: to.value };
    // A read asked before the move would put the card back where it was: its answer is let go, and the move's own change reads it again.
    this.loads++;
    this.place(moved, from, to);
    this.lastMoved.set(rec['id']);
    if (unfolded) this.unfold(to);
    try {
      const saved = await this.api.change(this.object().name, rec['id'], { [field]: to.value }, { [field]: from.value });
      this.groups.update(all => all.map(g => ({ ...g, records: g.records?.map(r => (r['id'] === rec['id'] ? { ...moved, ...saved } : r)) })));
    } catch (e) {
      const said = refusal(e);
      if (said.status === 400) {
        this.place(rec, to, from, Math.max(0, at));
        this.groups.update(all => all.map(g => (g.value === to.value ? { ...g, records: [moved, ...(g.records ?? [])] } : g)));
        this.blocked.set({ rec: moved, was: { ...rec, [field]: from.value }, from: this.groups().find(g => g.value === from.value)!, to: this.groups().find(g => g.value === to.value)!, lines: said.lines, unfolded });
      } else {
        this.place(rec, to, from, Math.max(0, at));
        if (unfolded) this.fold(to);
        this.toasts.show(said.lines.map(l => l.text).join(' '));
      }
    }
  }

  private settle(b: Blocked) {
    this.blocked.set(undefined);
    this.groups.update(all => all.map(g => (g.value === b.to.value ? { ...g, records: (g.records ?? []).filter(r => r !== b.rec) } : g)));
    this.load();
  }

  protected putBack() {
    const b = this.blocked();
    if (!b) return;
    if (b.unfolded) this.fold(b.to);
    this.settle(b);
  }

  protected fixed(saved: Rec) {
    const b = this.blocked()!;
    this.settle(b);
    if (saved[this.group()] === b.to.value) this.place({ ...b.rec, ...saved }, b.from, b.to);
    else if (b.unfolded) this.fold(b.to);
  }

  protected reveal(g: Group) {
    this.showing.set(g);
    if (this.kind(g) === 'lost') this.opened.update(s => new Set(s).add(g.value));
    setTimeout(() => this.host.nativeElement.querySelector(`.bcol[data-g="${g.value}"]`)?.scrollIntoView({ behavior: 'smooth', inline: 'start', block: 'nearest' }));
  }

  protected scrolled(e: Event) {
    if (innerWidth >= 640) return;
    const brd = e.target as HTMLElement, left = brd.getBoundingClientRect().left;
    const at = [...brd.querySelectorAll<HTMLElement>('.bcol')].find(c => c.getBoundingClientRect().right > left + 40);
    const g = at && this.groups().find(x => String(x.value) === at.dataset['g']);
    if (g && g !== this.showing()) this.showing.set(g);
  }
}
