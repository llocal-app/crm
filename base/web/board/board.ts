import { NgTemplateOutlet } from '@angular/common';
import { Component, ElementRef, Injector, afterNextRender, computed, effect, inject, input, output, signal, untracked, viewChild } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { Api, Field, Group, Obj, Pipeline, Query, Rec, Totals, refusal } from '../api';
import { again } from '../again';
import { Toasts } from '../../ui';
import { daysTo, plural, quietDays } from '../format';
import { RecordForm } from '../form/form';
import { Age, Count, Glyph, Hidden, StageMark } from '../marks/marks';
import { Pop } from '../marks/pop';
import { summary } from '../list/table';
import { ValueOf } from '../list/value';
import { State } from '../marks/state';

interface Drag { rec: Rec; from: Group; x: number; y: number; dx: number; dy: number; w: number; over?: Group; live: boolean }
/** A move the stage refused: the ghost dropped, the record as it stands, and whether the drop opened a strip. */
interface Blocked { rec: Rec; was: Rec; from: Group; to: Group; lines: { field: string; text: string }[]; unfolded: boolean }

/**
 * The board: a column for each stage or status, headed by its mark, name, count and total. A
 * card is dragged to move it; with keys or on a phone it moves by "Move to" in its menu. The
 * move shows at once. If the stage refuses it, the card rests ringed where it was dropped
 * with what is needed, and nothing is saved until that is supplied, with the move, or the card
 * is put back. Columns share the board's width, none narrower than a card reads at; Lost is a
 * strip, and Won one too where the board would otherwise scroll; past that it scrolls inside
 * itself, and a card held near either end scrolls it.
 */
@Component({
  selector: 'app-board',
  imports: [State, Age, Count, Glyph, Hidden, NgTemplateOutlet, Pop, RecordForm, RouterLink, StageMark, ValueOf],
  template: `
    @let o = object();
    @if (state() === 'failed') {
      <app-state m="failed" tone="bad" [line]="problem() || 'The board didn’t load.'"><button type="button" class="btn" (click)="load()"><app-i m="refresh" [s]="18" />Try again</button></app-state>
    } @else if (state() === 'loading') {
      <nav class="stagestrip only-phone" aria-hidden="true">@for (w of [96, 110, 84]; track $index) {<span class="bone-chip"><span class="skel" [style.width.px]="w"></span></span>}</nav>
      <div class="brd" role="status" aria-label="Loading">
        @for (c of [3, 4, 2, 3, 1]; track $index) {
          <section class="bcol"><div class="bcol-h"><span class="skel" [style.width.px]="34"></span><span class="skel" [style.width.px]="80"></span><span class="skel end" [style.width.px]="40"></span></div>@for (k of [].constructor(c); track $index) {<div class="kc3 bone"><span class="skel" [style.width.%]="70"></span><span class="skel" [style.width.%]="45"></span><span class="skel" [style.width.%]="30"></span></div>}</section>
        }
      </div>
    } @else {
      <nav class="stagestrip only-phone" aria-label="Stage">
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
                  <span class="meta" [class.pv]="by">{{ plural(g.count + by, object().label.toLowerCase(), object().plural_label.toLowerCase()) }}</span>@if (sumField(); as f) {@if (by || g.sums?.[f.name]) {<b [class.pv]="by">{{ api.short((g.sums?.[f.name] ?? 0) + by * (drag()?.rec?.[f.name] ?? 0)) }}</b>}}
                </span>
              </div>
              @if (dropsOn(g)) {<div class="slot" aria-hidden="true"></div>}
              @for (r of shownOf(g); track r['id']) {
                @if (blocked()?.rec === r) {
                  <div class="landed">
                    <ng-container *ngTemplateOutlet="card; context: { $implicit: r, g, placed: true }" />
                    <div class="pop needpop" role="alertdialog" [attr.aria-label]="g.label + ' needs'">
                      @for (l of blocked()!.lines; track $index) {<p class="needl"><app-i m="blocks" [s]="16" />{{ l.text }}</p>}
                      <div class="pop-f"><button type="button" class="btn quiet sm" (click)="putBack()">Put it back</button>@if (fixable().length) {<button type="button" class="btn primary sm" autofocus (click)="fixing.set(true)">{{ fixWord() }}</button>}</div>
                    </div>
                  </div>
                } @else if (drag()?.rec !== r || !drag()?.live) {
                  <ng-container *ngTemplateOutlet="card; context: { $implicit: r, g }" />
                }
              }
              @if (kind(g) === 'won' && g.count > 3) {
                <a class="morec" [routerLink]="['/o', o.name]" [queryParams]="allOf(g)">{{ g.count - 3 }} more</a>
              } @else if (g.next) {
                <button type="button" class="morec" (click)="more(g)">{{ g.count - (g.records?.length ?? 0) }} more</button>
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
              <span class="nx">@if (r[f.name]) {<span class="nxt" [title]="r[f.name]">{{ r[f.name] }}</span>} @else {<span class="nonext">No next step</span>}@if (stale(r)) {<app-age [stale]="true">{{ days(r) }}d quiet</app-age>}</span>
            }
          }
          <span class="ft">
            @if (s().amount; as f) {@if (r[f.name] > 0) {<i class="amb" [class.stale]="stale(r)" [class.rest]="api.closed(o.name, r)" [style.inline-size.px]="4 + share(r) * 0.36" aria-hidden="true"></i>}<b>@if (r[f.name] != null) {{{ api.money(r[f.name]) }}}</b>} @else if (s().masked.length) {<app-hidden />}
            @else if (!path() && s().rest[1]; as f) {<app-value [object]="o.name" [field]="f" [rec]="r" [bare]="true" />}
            <span class="grow"></span>
            @if (s().date; as f) {@if (r[f.name]) {<span class="meta"><app-value [object]="o.name" [field]="f" [rec]="r" /></span>}}
            @if (o.may.change) {
              <button type="button" class="kmove" #mv [attr.aria-label]="'Move ' + r[s().name!.name]" title="Move to" aria-haspopup="menu" (pointerdown)="$event.stopPropagation()" (click)="mover.toggle(mv)"><app-i m="more" [s]="16" /></button>
              <app-pop #mover role="menu" align="right">
                <p class="cmenu-h">Move to</p>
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
  readonly object = input.required<Obj>();
  protected readonly plural = plural;
  readonly query = input.required<Query>();
  /** The field whose values are the columns: a stage or a status. */
  readonly group = input.required<string>();
  /** The pipeline it shows: the object's default unless another is chosen. */
  readonly pipeline = input<Pipeline>();
  /** Counted up by the screen when someone else changed these records. */
  readonly refresh = input(0);
  readonly totals = output<Totals>();
  protected readonly api = inject(Api);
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
  /** The card this person moved last. */
  private readonly lastMoved = signal<number | undefined>(undefined);
  private loads = 0;
  /** The board's room, as its CSS gives it: the width inside it, the narrowest a column may be, a strip's width and the gap. */
  private readonly room = signal<{ width: number; col: number; strip: number; gap: number } | undefined>(undefined);
  /** Won as a strip, as Lost is, where as a column it would push the board past its width. Never on a phone, which shows a column at a time. */
  private readonly wonFolds = computed(() => {
    const r = this.room(), all = this.groups();
    if (!r || innerWidth < 640) return false;
    const strips = all.filter(g => this.kind(g) === 'lost' && !this.opened().has(g.value)).length;
    return (all.length - strips) * r.col + strips * r.strip + (all.length - 1) * r.gap > r.width;
  });

  protected readonly s = computed(() => summary(this.api, this.object()));
  protected readonly sumField = computed(() => this.s().amount);
  protected readonly path = computed(() => this.api.field(this.object().name, this.group())?.type === 'stage' && this.api.isPath(this.pipeline() ?? this.api.pipeline(this.object().name)));
  /** The fields of a refusal that the form can supply. */
  protected readonly fixable = computed(() => (this.blocked()?.lines ?? []).map(l => l.field).filter(f => f && f !== this.group()));
  protected readonly fixWord = computed(() => {
    const f = this.api.field(this.object().name, this.fixable()[0]);
    return f ? `Add the ${f.label.toLowerCase()}` : 'Fill it in';
  });
  /** What the form saves besides what is typed: the stage the card was dropped on. */
  protected readonly moving = computed((): Rec => { const b = this.blocked(); return b ? { [this.group()]: b.to.value } : {}; });

  constructor() {
    effect(() => {
      this.query(); this.group(); this.object();
      untracked(() => this.load());
    });
    // What others change reads it again, one read at a time however fast the changes come.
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

  protected kind(g: Group) { return this.api.field(this.object().name, this.group())?.type === 'stage' ? (this.api.stage(g.value)?.category ?? '') : ''; }
  /** A board's last columns are Won and Lost, whatever the stages are called. */
  protected word(g: Group) { return this.kind(g) === 'won' ? 'Won' : this.kind(g) === 'lost' ? 'Lost' : g.label; }
  /** A closed column drawn as a strip: its mark, its name and its count, until it is opened. */
  protected folded(g: Group) { return !this.opened().has(g.value) && (this.kind(g) === 'lost' || (this.kind(g) === 'won' && this.wonFolds())); }
  /** What is won is done with: its first few show, the rest are a list away; a card just moved there is one of them, however the board is read again. */
  protected shownOf(g: Group) {
    const all = g.records ?? [], just = all.find(r => r['id'] === this.lastMoved());
    return this.kind(g) !== 'won' ? all : just ? [just, ...all.filter(r => r !== just).slice(0, 2)] : all.slice(0, 3);
  }
  protected allOf(g: Group) { return { scope: this.query().scope, as: 'list', f: JSON.stringify([...(this.query().filters ?? []), { field: this.group(), op: '=', value: g.value }]) }; }
  /** The column under a dragged card, when it is not the one the card came from: the board may have been read again meanwhile. */
  protected dropsOn(g: Group) { const d = this.drag(); return !!d?.over && d.over.value === g.value && d.from.value !== g.value; }
  /** The column a dragged card would leave, while it is held over another: its head counts what would stay. */
  protected leaves(g: Group) { const d = this.drag(); return !!d?.over && d.from.value === g.value && d.over.value !== g.value; }
  /** A card's amount as a length: its share of the largest on the board, drawn as the block before its figure. */
  private readonly most = computed(() => Math.max(1, ...this.groups().flatMap(g => (g.records ?? []).map(r => +(r[this.s().amount?.name ?? ''] ?? 0)))));
  protected share(r: Rec) { return Math.round((100 * +(r[this.s().amount?.name ?? ''] ?? 0)) / this.most()); }
  /** A card carries one mark of trouble: a close date gone by is the red one, and then quiet is not said beside it. */
  protected stale(r: Rec) { const d = this.s().date; return this.api.stalled(r) && !this.api.closed(this.object().name, r) && !(d && r[d.name] && daysTo(r[d.name]) < 0); }
  protected days(r: Rec) { return quietDays(r['last_activity_at']); }

  async load() {
    const mine = ++this.loads, o = this.object();
    if (this.blocked()) return;
    try {
      const sums = this.sumField() ? [this.sumField()!.name] : [];
      const board = await this.api.board(o.name, { ...this.query(), fields: this.s().asked }, sums, this.group(), 20);
      if (mine !== this.loads) return;
      // The pipeline's own stages, and another pipeline's only where a record stands in it.
      const main = this.api.field(o.name, this.group())?.type === 'stage' ? ((this.pipeline() ?? this.api.pipeline(o.name))?.stages.map(st => st.id) ?? []) : [];
      const groups = (board.groups ?? []).filter(g => g.count || g.value != null && (!main.length || main.includes(g.value as number)));
      // A card that has focus keeps it, though its place in the column moves as the board is read again.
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

  /** What stands at the board's right: how many are still open, and their sum. */
  private openTotals(groups: Group[], sum?: string): Totals {
    const open = groups.filter(g => !['won', 'lost', 'solved', 'closed'].includes(this.kind(g)));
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

  /** A strip opened into its column, and brought into view: by a press, or by a card dropped on it. */
  private unfold(g: Group) {
    this.opened.update(s => new Set(s).add(g.value));
    afterNextRender(() => this.host.nativeElement.querySelector(`.bcol[data-g="${g.value}"]`)?.scrollIntoView({ behavior: 'smooth', inline: 'nearest', block: 'nearest' }), { injector: this.injector });
  }

  private fold(g: Group) {
    this.opened.update(s => new Set([...s].filter(v => v !== g.value)));
  }

  // ---- Dragging: the card lifts and follows the pointer; the column under it tints and a slot opens.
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

  /** A card held near either end of a board wider than its room scrolls the board that way, a step a frame, while it is held there. */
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
      // Focus goes with the card, so the next key moves it on.
      afterNextRender(() => this.host.nativeElement.querySelector<HTMLElement>(`.bcol[data-g="${to.value}"] a.n[href$="/${r['id']}"]`)?.focus(), { injector: this.injector });
    }
  }

  /** A card put in another column; with counted, the two heads' counts and sums go with it. */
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

  /**
   * The card moves at once. A refusal about the stage's own needs puts it back and rests a ghost of it where it was
   * dropped with what is missing: every head counts the cards under it, since nothing moved; any other puts it back with a toast.
   */
  protected async move(rec: Rec, from: Group, to: Group) {
    const field = this.group(), at = (from.records ?? []).indexOf(rec), unfolded = this.folded(to);
    const moved = { ...rec, [field]: to.value };
    // A read asked before the move would put the card back where it was: its answer is let go, and the move's own change reads it again.
    this.loads++;
    this.place(moved, from, to);
    this.lastMoved.set(rec['id']);
    // A strip dropped on opens, so the card is seen where it went.
    if (unfolded) this.unfold(to);
    try {
      const saved = await this.api.change(this.object().name, rec['id'], { [field]: to.value }, { [field]: from.value });
      this.groups.update(all => all.map(g => ({ ...g, records: g.records?.map(r => (r['id'] === rec['id'] ? { ...moved, ...saved } : r)) })));
    } catch (e) {
      const said = refusal(e);
      if (said.status === 400) {
        // Nothing moved: the card is back where it was, and a ghost of it rests where it was dropped, in no head's count, with what the stage needs.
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

  /** The ghost taken away, and the board read again. */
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

  /** What the stage needed, saved with the move in one go: the card stands where it was dropped. */
  protected fixed(saved: Rec) {
    const b = this.blocked()!;
    this.settle(b);
    if (saved[this.group()] === b.to.value) this.place({ ...b.rec, ...saved }, b.from, b.to);
    else if (b.unfolded) this.fold(b.to);
  }

  // ---- A phone: one column and the edge of the next, under a strip of stage chips.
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
