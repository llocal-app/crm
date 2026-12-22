import { Component, ElementRef, ViewEncapsulation, afterRenderEffect, computed, input, model, signal, viewChild } from '@angular/core';
import { Count, Face, Glyph as ShellGlyph, Key, Meaning, Tile } from './marks-shell';

// The dictionary (docs/DESIGN-CRM.md, section 4). One mark, one meaning; a screen asks for a
// glyph by what it means and for a mark by its component, never by a class. The glyph table
// and the marks the shell draws are in marks-shell.ts, so the first load carries them alone;
// this file says them too. marks_test.go walks both: a drawing in one entry, a meaning in one
// entry, no two marks of one kind, and no screen that writes a mark's class by hand.

export * from './marks-shell';

/**
 * A glyph, as the shell's: a screen's also brings the drawings only screens use (glyphs.css) the
 * first time one is drawn. Its exportAs gives it an id of its own: Angular keys a component's
 * styles by a hash of its shape, which its styles are not part of, and this one is shaped as the shell's.
 */
@Component({ selector: 'app-i', exportAs: 'glyph', template: '', styleUrl: './glyphs.css', encapsulation: ViewEncapsulation.None })
export class Glyph extends ShellGlyph {}

// [class, name, kind]: the marks that are drawn. No two share a kind.
export const marks = [
  ['stg', 'Stage', 'four dashes'],
  ['age', 'Stalled', 'amber dot with words'],
  ['ring', 'Clock, running', 'stopwatch'],
  ['met', 'Clock, met', 'tick with words'],
  ['held', 'Clock, stopped', 'two bars'],
  ['late', 'Overdue or failed', 'alert with red words'],
  ['likely', 'How likely', 'solid disc'],
  ['share', 'Share of a whole', 'thin bar'],
  ['lscore', 'Score', 'half ring'],
  ['pr', 'Priority', 'solid triangle'],
  ['st', 'Status', 'word in a pill'],
  ['lnk', 'Connection', 'two dots and a line'],
  ['run', 'Run', 'row of dots'],
  ['delta', 'Against the pace', 'signed number'],
  ['pacem', 'Pace', 'dashed line'],
  ['steps', 'Access', 'rising steps'],
  ['needs', 'A stage needs', 'checklist line'],
  ['rated', 'Rating', 'face with a count'],
  ['av', 'Person', 'grey circle'],
  ['yours', 'Your turn', 'blue circle'],
  ['team', 'Team', 'outlined square'],
  ['none', 'Nobody yet', 'dashed circle'],
  ['agt', 'Agent', 'dark tile'],
  ['tile', 'Object tile', 'tinted tile'],
  ['bare', 'Other object', 'bare glyph'],
  ['tk', 'Task', 'hollow circle'],
  ['addone', 'Empty', 'plus with a word'],
  ['req', 'Required', 'asterisk'],
  ['count', 'Count', 'number in a pill'],
  ['tip', '(i)', 'i in a circle'],
  ['was', 'Changed', 'struck value'],
  ['kbd', 'Key', 'key cap'],
  ['ftype', 'File', 'letters in a box'],
  ['swatch', 'Swatch', 'small square'],
  ['hid', 'Hidden', 'struck eye'],
  ['skc', 'Skill', 'rosette in a pill'],
] as const;

/**
 * Stage: a dash for each open stage of the record's own pipeline, filled as far as it has come,
 * so no two stages look alike; one green bar is won; all hollow is lost. A bare number is of four.
 */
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

/** How long since anyone touched it; the amber dot when stalled. */
@Component({ selector: 'app-age', host: { class: 'age', '[class.stale]': 'stale()' }, template: `@if (stale()) {<i></i>}<ng-content />` })
export class Age {
  readonly stale = input(false);
}

/** Overdue or failed: the one red, always with what or when. */
@Component({ selector: 'app-late', imports: [Glyph], host: { class: 'late' }, template: `<app-i m="late" [s]="14" [b]="true" /><ng-content />` })
export class Late {}

/** How likely: the disc, with its percent. */
@Component({ selector: 'app-likely', host: { class: 'likely', '[style.--p]': 'p()', role: 'img', '[attr.aria-label]': 'p() + "% likely"' }, template: `<i></i>{{ p() }}%` })
export class Likely {
  readonly p = input.required<number>();
}

/** A share of a whole: the thin bar; its count stands beside it. */
@Component({ selector: 'app-share', host: { class: 'share', '[style.--p]': 'p()', role: 'img', '[attr.aria-label]': 'p() + "%"' }, template: `<i></i>` })
export class Share {
  readonly p = input.required<number>();
}

/** A lead's score: a half ring filled as far as the score goes, out of a hundred; its word and number beside it. */
@Component({
  selector: 'app-score',
  host: { class: 'lscore', role: 'img', '[attr.aria-label]': '"Scores " + n()' },
  template: `<svg viewBox="0 0 24 14" aria-hidden="true"><path d="M3 12a9 9 0 0 1 18 0" /><path class="on" d="M3 12a9 9 0 0 1 18 0" pathLength="100" [attr.stroke-dasharray]="n() + ' 100'" /></svg>`,
})
export class Score {
  readonly n = input.required<number>();
}

/**
 * Time left on a promise: a stopwatch, its crown at twelve and its ring emptying toward it, so a full one is never the
 * task's hollow circle; amber once it runs out within the hours At risk counts. Past its time it is the late mark.
 */
@Component({
  selector: 'app-clock',
  imports: [Glyph],
  host: { '[class]': 'p() <= 0 ? "late" : soon() ? "sla low" : "sla"' },
  template: `@if (p() <= 0) {<app-i m="late" [s]="14" [b]="true" />} @else {<svg class="ring" viewBox="0 0 16 16" aria-hidden="true" [style.--p]="p()"><path d="M6 1.25h4M8 1.25V3.5" /><circle class="tr" cx="8" cy="9.75" r="5.25" /><circle cx="8" cy="9.75" r="5.25" pathLength="100" transform="rotate(-90 8 9.75)" [attr.stroke-dasharray]="p() + ' 100'" [attr.stroke-dashoffset]="p() - 100" /></svg>}<ng-content />`,
})
export class Clock {
  /** How full: its counted time left against the promise's length. */
  readonly p = input.required<number>();
  /** It runs out within the hours the queue calls soon. */
  readonly soon = input(false);
}

const priorities: Record<string, Meaning> = { urgent: 'urgent', high: 'high', low: 'low' };
/** Priority: a solid shape in ink. Normal has no mark. */
@Component({
  selector: 'app-priority',
  imports: [Glyph],
  host: { '[class]': 'glyph() ? "pr " + glyph() : "sr-only"', '[title]': 'level() + " priority"' },
  template: `@if (glyph(); as g) {<app-i [m]="g" [s]="16" />}<span class="sr-only">{{ level() }}</span>`,
})
export class Priority {
  readonly level = input.required<string>();
  protected readonly glyph = computed(() => priorities[this.level().toLowerCase()]);
}

/** A status: the word in a pill of its tone (new, open, pending, hold, solved, closed). */
@Component({
  selector: 'app-status',
  imports: [Glyph],
  host: { '[class]': '"st " + tone()' },
  template: `@if (tone() === 'solved') {<app-i m="done" [s]="12" [b]="true" />}<ng-content />`,
})
export class Status {
  readonly tone = input.required<string>();
}

/** A task's circle: hollow to do, ticked when done. The only hollow circle. */
@Component({
  selector: 'app-task',
  imports: [Glyph],
  host: { class: 'tk', '[class.done]': 'done()' },
  template: `@if (done()) {<app-i m="done" [s]="12" [b]="true" />}`,
})
export class TaskMark {
  readonly done = input(false);
}

/** Nothing here yet: a plus and the word for what to add. */
@Component({ selector: 'app-add', imports: [Glyph], host: { class: 'addone' }, template: `<app-i m="add" [s]="12" [b]="true" /><ng-content />` })
export class Add {}

@Component({ selector: 'app-req', host: { class: 'req', title: 'Required' }, template: `*` })
export class Req {}

/** (i): an explanation behind a press, and on a computer behind the pointer too. */
@Component({
  selector: 'app-info',
  imports: [Glyph],
  template: `<button type="button" class="tip" [attr.aria-label]="text()" [attr.aria-expanded]="below() ? open() : null" (click)="open.set(!open())" (blur)="!below() && open.set(false)" (keydown.escape)="(open() || over()) && shut($event)" (pointerenter)="near($event, true)" (pointerleave)="near($event, false)"><app-i m="info" [s]="12" [b]="true" />@if ((open() || over()) && !below()) {<span class="ipop" role="tooltip" #pop>{{ text() }}</span>}</button>`,
})
export class Info {
  readonly text = input.required<string>();
  /** The sentence unfolds below its line, where the screen puts it, instead of over the page. */
  readonly below = input(false);
  readonly open = model(false);
  protected readonly over = signal(false);
  private readonly pop = viewChild<ElementRef<HTMLElement>>('pop');
  constructor() {
    // The sentence stays inside the window: slid along its line by as much as it would cross an edge.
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
  /** Escape puts the sentence away first, and nothing around it. */
  protected shut(e: Event) { e.stopPropagation(); this.open.set(false); this.over.set(false); }
}

/** What it was, what it is. */
@Component({ selector: 'app-was', imports: [Glyph], host: { class: 'wasw' }, template: `<span class="was">{{ old() }}</span> <app-i m="then" [s]="12" [b]="true" /> <b><ng-content /></b>` })
export class Was {
  readonly old = input.required<string>();
}

/** A field the viewer's role may not see. */
@Component({ selector: 'app-hidden', imports: [Glyph], host: { class: 'hid', title: 'Hidden from your role' }, template: `<app-i m="hidden" [s]="16" /><ng-content />` })
export class Hidden {}

/** A skill: what a case needs of whoever takes it, and what a person holds. <app-skill>Spanish</app-skill> */
@Component({ selector: 'app-skill', imports: [Glyph], host: { class: 'skc' }, template: `<app-i m="skill" [s]="12" /><span><ng-content /></span>` })
export class SkillMark {}

/** Against the pace: ahead is green, behind amber; a change that is neither better nor worse by itself, ink. The words say against what. */
@Component({ selector: 'app-delta', host: { '[class]': '"delta " + tone()' }, template: `<ng-content />` })
export class Delta {
  readonly tone = input.required<'good' | 'bad' | 'plain'>();
}

/** What a stage needs: done, a tick; must be done before the move, the blocks glyph in bold; worth doing, a dot. */
@Component({
  selector: 'app-needs',
  imports: [Glyph],
  host: { '[class]': '"needs " + kind()' },
  template: `@if (kind() === 'done') {<app-i m="done" [s]="14" [b]="true" />} @else if (kind() === 'blocks') {<app-i m="blocks" [s]="16" />} @else {<i class="soft"></i>}<ng-content />`,
})
export class Needs {
  readonly kind = input.required<'done' | 'blocks' | 'reminds'>();
}

/** An agent did this: the dark tile with the spark; beside a value an agent changed, the spark alone. */
@Component({
  selector: 'app-agent',
  imports: [Glyph],
  host: { '[class]': 'mini() ? "agtm" : "agt"', role: 'img', '[attr.aria-label]': '"An agent"', '[attr.title]': 'mini() ? null : "Done by an agent"' },
  template: `<app-i m="agent" [s]="mini() ? 12 : 14" />`,
})
export class Agent {
  readonly mini = input(false);
}

/** A file, by its kind: the letters of its ending in a box. */
@Component({ selector: 'app-file', host: { class: 'ftype' }, template: `{{ letters() }}` })
export class FileMark {
  readonly name = input.required<string>();
  protected readonly letters = computed(() => (/\.([a-z0-9]{1,4})$/i.exec(this.name())?.[1] ?? 'file').toUpperCase());
}

/** Access's four verbs, in the order of its steps. */
export const accessVerbs = ['see', 'create', 'change', 'delete'];
/** What a role may do, in those verbs: "see, change", or "nothing". */
export const mayDo = (can: boolean[]) => accessVerbs.filter((_, i) => can[i]).join(', ') || 'nothing';
/** Access: four rising steps, each filled where a role may do its verb: see, create, change, delete. As far as n, or each of can. */
@Component({
  selector: 'app-steps',
  host: { class: 'steps', role: 'img', '[attr.aria-label]': 'label() || "May " + say()' },
  template: `@for (on of on(); track $index) {<i [class.on]="on"></i>}`,
})
export class Steps {
  readonly n = input<0 | 1 | 2 | 3 | 4>(0);
  readonly can = input<boolean[]>();
  readonly label = input('');
  protected readonly on = computed(() => this.can() ?? [1, 2, 3, 4].map(k => k <= this.n()));
  protected readonly say = computed(() => mayDo(this.on()));
}

/** A picklist value's own colour: one of three muted swatches, or none. */
@Component({ selector: 'app-swatch', host: { '[class]': '"swatch " + (c() ?? "")', 'aria-hidden': 'true' }, template: `` })
export class Swatch {
  readonly c = input<string | undefined>('');
}

/** A promise kept: the green tick, with how long it took. */
@Component({ selector: 'app-met', imports: [Glyph], host: { class: 'sla met' }, template: `<app-i m="met" [s]="14" [b]="true" /><ng-content />` })
export class Met {}

/** A clock stopped while the customer is asked something: two bars, with the time left. */
@Component({ selector: 'app-held', imports: [Glyph], host: { class: 'sla held' }, template: `<app-i m="held" [s]="14" /><ng-content />` })
export class HeldClock {}

/** Rating: the face, with how many of the last ratings were good, or what one was. */
@Component({ selector: 'app-rated', imports: [Glyph], host: { class: 'rated' }, template: `<app-i [m]="bad() ? 'unhappy' : 'rating'" [s]="18" /><ng-content />` })
export class Rated {
  readonly bad = input(false);
}

export const Marks = [Agent, FileMark, Needs, Glyph, Tile, StageMark, Age, Late, Likely, Share, Clock, Met, HeldClock, Rated, Priority, Status, Face, TaskMark, Add, Req, Count, Info, Was, Key, Hidden, Delta, Steps, Swatch] as const;
