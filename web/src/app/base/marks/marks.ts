import { Component, ElementRef, ViewEncapsulation, afterRenderEffect, computed, input, model, signal, viewChild } from '@angular/core';
import { Part, t } from '../i18n';
import { Count, Face, Glyph as ShellGlyph, Key, Meaning, Tile } from './marks-shell';

export * from './marks-shell';

// Its styles are keyed by a hash of its shape, which is the shell's glyph's too: exportAs tells the two apart.
@Component({ selector: 'app-i', exportAs: 'glyph', template: '', styleUrl: './glyphs.css', encapsulation: ViewEncapsulation.None })
export class Glyph extends ShellGlyph {}

@Component({
  selector: 'app-stage',
  host: { class: 'stg', '[class.won]': 'n() === "won"', '[class.lost]': 'n() === "lost" || n() === 0 || $any(n())[0] === 0', role: 'img', '[attr.aria-label]': 'label()' },
  template: `@if (n() === 'won') {<i></i>} @else {@for (d of dashes(); track $index) {<i [class.on]="d"></i>}}`,
})
export class StageMark {
  readonly n = input.required<number | readonly [number, number] | 'won' | 'lost'>();
  readonly label = input('');
  protected readonly dashes = computed(() => {
    const n = this.n(), [at, of] = typeof n === 'number' ? [n, 4] : n === 'won' || n === 'lost' ? [0, 4] : n;
    return Array.from({ length: of }, (_, i) => i < at);
  });
}

@Component({ selector: 'app-age', host: { class: 'age', '[class.stale]': 'stale()' }, template: `@if (stale()) {<i></i>}<ng-content />` })
export class Age {
  readonly stale = input(false);
}

@Component({ selector: 'app-late', imports: [Glyph], host: { class: 'late' }, template: `<app-i m="late" [s]="14" [b]="true" /><ng-content />` })
export class Late {}

@Component({ selector: 'app-likely', host: { class: 'likely', '[style.--p]': 'p()', role: 'img', '[attr.aria-label]': 'said()' }, template: `<i></i>{{ p() }}%` })
export class Likely {
  readonly p = input.required<number>();
  protected readonly said = computed(() => t('marks.likely', '{p}% likely', { p: this.p() }));
}

@Component({ selector: 'app-share', host: { class: 'share', '[style.--p]': 'p()', role: 'img', '[attr.aria-label]': 'p() + "%"' }, template: `<i></i>` })
export class Share {
  readonly p = input.required<number>();
}

@Component({
  selector: 'app-score',
  host: { class: 'lscore', role: 'img', '[attr.aria-label]': 'said()' },
  template: `<svg viewBox="0 0 24 14" aria-hidden="true"><path d="M3 12a9 9 0 0 1 18 0" /><path class="on" d="M3 12a9 9 0 0 1 18 0" pathLength="100" [attr.stroke-dasharray]="n() + ' 100'" /></svg>`,
})
export class Score {
  readonly n = input.required<number>();
  protected readonly said = computed(() => t('marks.scores', 'Scores {n}', { n: this.n() }));
}

@Component({
  selector: 'app-clock',
  imports: [Glyph],
  host: { '[class]': 'p() <= 0 ? "late" : soon() ? "sla low" : "sla"' },
  template: `@if (p() <= 0) {<app-i m="late" [s]="14" [b]="true" />} @else {<svg class="ring" viewBox="0 0 16 16" aria-hidden="true" [style.--p]="p()"><path d="M6 1.25h4M8 1.25V3.5" /><circle class="tr" cx="8" cy="9.75" r="5.25" /><circle cx="8" cy="9.75" r="5.25" pathLength="100" transform="rotate(-90 8 9.75)" [attr.stroke-dasharray]="p() + ' 100'" [attr.stroke-dashoffset]="p() - 100" /></svg>}<ng-content />`,
})
export class Clock {
  readonly p = input.required<number>();
  readonly soon = input(false);
}

const priorities: Record<string, Meaning> = { urgent: 'urgent', high: 'high', low: 'low' };
@Component({
  selector: 'app-priority',
  imports: [Glyph],
  host: { '[class]': 'glyph() ? "pr " + glyph() : "sr-only"', '[title]': 'said()' },
  template: `@if (glyph(); as g) {<app-i [m]="g" [s]="16" />}<span class="sr-only">{{ level() }}</span>`,
})
export class Priority {
  readonly level = input.required<string>();
  protected readonly said = computed(() => t('marks.priority', '{level} priority', { level: this.level() }));
  protected readonly glyph = computed(() => priorities[this.level().toLowerCase()]);
}

@Component({
  selector: 'app-status',
  imports: [Glyph],
  host: { '[class]': '"st " + tone()' },
  template: `@if (tone() === 'solved') {<app-i m="done" [s]="12" [b]="true" />}<ng-content />`,
})
export class Status {
  readonly tone = input.required<string>();
}

@Component({
  selector: 'app-task',
  imports: [Glyph],
  host: { class: 'tk', '[class.done]': 'done()' },
  template: `@if (done()) {<app-i m="done" [s]="12" [b]="true" />}`,
})
export class TaskMark {
  readonly done = input(false);
}

@Component({ selector: 'app-add', imports: [Glyph], host: { class: 'addone' }, template: `<app-i m="add" [s]="12" [b]="true" /><ng-content />` })
export class Add {}

@Component({ selector: 'app-req', host: { class: 'req', '[title]': 'said()' }, template: `*` })
export class Req {
  protected readonly said = () => t('marks.required', 'Required');
}

@Component({
  selector: 'app-info',
  imports: [Glyph],
  template: `<button type="button" class="tip" [attr.aria-label]="text()" [attr.aria-expanded]="below() ? open() : null" (click)="open.set(!open())" (blur)="!below() && open.set(false)" (keydown.escape)="(open() || over()) && shut($event)" (pointerenter)="near($event, true)" (pointerleave)="near($event, false)"><app-i m="info" [s]="12" [b]="true" />@if ((open() || over()) && !below()) {<span class="ipop" role="tooltip" #pop>{{ text() }}</span>}</button>`,
})
export class Info {
  readonly text = input.required<string>();
  readonly below = input(false);
  readonly open = model(false);
  protected readonly over = signal(false);
  private readonly pop = viewChild<ElementRef<HTMLElement>>('pop');
  constructor() {
    afterRenderEffect(() => {
      const el = this.pop()?.nativeElement;
      if (!el) return;
      el.style.translate = '';
      // The window's own width: on a phone innerWidth grows with whatever sticks out past it.
      const r = el.getBoundingClientRect(), wide = document.documentElement.clientWidth;
      el.style.translate = `${Math.max(12 - r.left, Math.min(0, wide - 12 - r.right))}px`;
    });
  }
  protected near(e: PointerEvent, on: boolean) { if (e.pointerType === 'mouse') this.over.set(on); }
  protected shut(e: Event) { e.stopPropagation(); this.open.set(false); this.over.set(false); }
}

@Component({ selector: 'app-was', imports: [Glyph], host: { class: 'wasw' }, template: `<span class="was">{{ old() }}</span> <app-i m="then" [s]="12" [b]="true" /> <b><ng-content /></b>` })
export class Was {
  readonly old = input.required<string>();
}

@Component({ selector: 'app-hidden', imports: [Glyph], host: { class: 'hid', '[title]': 'said()' }, template: `<app-i m="hidden" [s]="16" /><ng-content />` })
export class Hidden {
  protected readonly said = () => t('marks.hidden', 'Hidden from your role');
}

@Component({ selector: 'app-skill', imports: [Glyph], host: { class: 'skc' }, template: `<app-i m="skill" [s]="12" /><span><ng-content /></span>` })
export class SkillMark {}

@Component({ selector: 'app-delta', host: { '[class]': '"delta " + tone()' }, template: `<ng-content />` })
export class Delta {
  readonly tone = input.required<'good' | 'bad' | 'plain'>();
}

@Component({
  selector: 'app-needs',
  imports: [Glyph],
  host: { '[class]': '"needs " + kind()' },
  template: `@if (kind() === 'done') {<app-i m="done" [s]="14" [b]="true" />} @else if (kind() === 'blocks') {<app-i m="blocks" [s]="16" />} @else {<i class="soft"></i>}<ng-content />`,
})
export class Needs {
  readonly kind = input.required<'done' | 'blocks' | 'reminds'>();
}

@Component({
  selector: 'app-agent',
  imports: [Glyph],
  host: { '[class]': 'mini() ? "agtm" : "agt"', role: 'img', '[attr.aria-label]': 'said().is', '[attr.title]': 'mini() ? null : said().did' },
  template: `<app-i m="agent" [s]="mini() ? 12 : 14" />`,
})
export class Agent {
  readonly mini = input(false);
  protected readonly said = () => ({ is: t('marks.agent', 'An agent'), did: t('marks.by_agent', 'Done by an agent') });
}

@Component({ selector: 'app-file', host: { class: 'ftype' }, template: `{{ letters() }}` })
export class FileMark {
  readonly name = input.required<string>();
  protected readonly letters = computed(() => (/\.([a-z0-9]{1,4})$/i.exec(this.name())?.[1] ?? 'file').toUpperCase());
}

export const accessVerbs = () => [t('access.see', 'see'), t('access.create', 'create'), t('access.change', 'change'), t('access.delete', 'delete')];
export const mayDo = (can: boolean[]) => accessVerbs().filter((_, i) => can[i]).join(', ') || t('access.nothing', 'nothing');
@Component({
  selector: 'app-steps',
  host: { class: 'steps', role: 'img', '[attr.aria-label]': 'label() || say()' },
  template: `@for (on of on(); track $index) {<i [class.on]="on"></i>}`,
})
export class Steps {
  readonly n = input<0 | 1 | 2 | 3 | 4>(0);
  readonly can = input<boolean[]>();
  readonly label = input('');
  protected readonly on = computed(() => this.can() ?? [1, 2, 3, 4].map(k => k <= this.n()));
  protected readonly say = computed(() => t('access.may', 'May {do}', { do: mayDo(this.on()) }));
}

@Component({ selector: 'app-swatch', host: { '[class]': '"swatch " + (c() ?? "")', 'aria-hidden': 'true' }, template: `` })
export class Swatch {
  readonly c = input<string | undefined>('');
}

@Component({ selector: 'app-met', imports: [Glyph], host: { class: 'sla met' }, template: `<app-i m="met" [s]="14" [b]="true" /><ng-content />` })
export class Met {}

@Component({ selector: 'app-held', imports: [Glyph], host: { class: 'sla held' }, template: `<app-i m="held" [s]="14" /><ng-content />` })
export class HeldClock {}

@Component({ selector: 'app-rated', imports: [Glyph], host: { class: 'rated' }, template: `<app-i [m]="bad() ? 'unhappy' : 'rating'" [s]="18" /><ng-content />` })
export class Rated {
  readonly bad = input(false);
}

@Component({ selector: 'app-phrase', host: { style: 'display:contents' }, template: `@for (p of of(); track $index) {@if (p.bold) {<b>{{ p.bold }}</b>} @else {{{ p.text }}}}` })
export class Phrase {
  readonly of = input.required<Part[]>();
}

export const Marks = [Agent, FileMark, Needs, Glyph, Tile, StageMark, Age, Late, Likely, Share, Clock, Met, HeldClock, Rated, Priority, Status, Face, TaskMark, Add, Phrase, Req, Count, Info, Was, Key, Hidden, Delta, Steps, Swatch] as const;
