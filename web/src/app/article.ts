import { Component, ElementRef, ViewEncapsulation, computed, effect, inject, input, signal, untracked, viewChild } from '@angular/core';
import { Title } from '@angular/platform-browser';
import { Router, RouterLink } from '@angular/router';
import { Api, Rec, refusal } from './base/api';
import { appName } from './base/shell/app';
import { Dialog } from './base/form/form';
import { when } from './base/format';
import { Count, Glyph, Share, Status } from './base/marks/marks';
import { Pop } from './base/marks/pop';
import { Support, Version } from './crm/support';
import { standing } from './knowledge';
import { Toasts, quote } from './ui';

interface Part { t: string; k: '' | 'new' | 'old' }
/** Formatted text as its words: a blank line between blocks. */
const plain = (html: string) => (new DOMParser().parseFromString(html.replace(/<\/(p|li|h[1-6]|div|blockquote)>|<br\s*\/?>/gi, '$&\n'), 'text/html').body.textContent ?? '').split('\n').map(l => l.trim()).filter(Boolean).join('\n\n');
/** What changed between two texts, word by word: what stayed, what is new, what went. */
export function diff(a: string, b: string): Part[] {
  const x = a.split(/(\s+)/).filter(Boolean), y = b.split(/(\s+)/).filter(Boolean), n = x.length, m = y.length;
  if (n * m > 2_000_000) return [{ t: a, k: 'old' }, { t: b, k: 'new' }];
  const most = Array.from({ length: n + 1 }, () => new Uint16Array(m + 1));
  for (let i = n - 1; i >= 0; i--) for (let j = m - 1; j >= 0; j--) most[i][j] = x[i] === y[j] ? most[i + 1][j + 1] + 1 : Math.max(most[i + 1][j], most[i][j + 1]);
  const out: Part[] = [], put = (t: string, k: Part['k']) => (out.at(-1)?.k === k ? (out.at(-1)!.t += t) : out.push({ t, k }));
  let i = 0, j = 0;
  while (i < n && j < m) {
    if (x[i] === y[j]) { put(x[i], ''); i++; j++; }
    else if (most[i + 1][j] >= most[i][j + 1]) put(x[i++], 'old');
    else put(y[j++], 'new');
  }
  while (i < n) put(x[i++], 'old');
  while (j < m) put(y[j++], 'new');
  return out;
}

/**
 * One article: written at the left and shown at the right as the help center will show it,
 * in a frame with its address, following every keystroke. What is typed is the draft, kept as
 * it is written; Publish makes it what readers see, as a new numbered version, and Versions
 * says what changed each time, and what publishing now would change.
 */
@Component({
  selector: 'app-article',
  styleUrls: ['./knowledge.css', './crm/knowledge.css'],
  encapsulation: ViewEncapsulation.None,
  imports: [Count, Dialog, Glyph, Pop, RouterLink, Share, Status],
  template: `
    <div class="ar-bar">
      <a class="back" [routerLink]="['/o', 'article']"><app-i m="back" [s]="14" [b]="true" />Knowledge</a>
      <span class="grow"></span>
      <span class="ar-saved" aria-live="polite">{{ saved() }}</span>
    </div>
    @if (rec(); as r) {
      <header class="ar-h">
        <span class="ar-g"><app-i m="knowledge" [s]="24" /></span>
        <div>
          @if (may()) {<h1 class="sr-only">{{ title() }}</h1><input class="ar-title" aria-label="Title" placeholder="Title" [value]="title()" #ti (input)="title.set(ti.value); changed()" />} @else {<h1>{{ r['title'] }}</h1>}
          <div class="ar-sub">
            @switch (stands()) {
              @case ('draft') {<app-status tone="hold">Draft</app-status>}
              @case ('edited') {<app-status tone="pending">Edited since</app-status>}
              @default {<app-status tone="solved">Published</app-status>}
            }
            @if (may()) {
              <label class="chip pickc"><select aria-label="Category" #cs (change)="category.set(cs.value); changed()"><option value="" [selected]="!category()">No category</option>@for (c of categories(); track c.value) {<option [value]="c.value" [selected]="category() === c.value">{{ c.label }}</option>}</select><app-i m="opens" [s]="12" [b]="true" /></label>
              <div class="seg" role="radiogroup" aria-label="Who reads it">
                <button type="button" role="radio" [class.on]="visibility() === 'public'" [attr.aria-checked]="visibility() === 'public'" title="In the help center, for anyone" (click)="visibility.set('public'); changed()"><app-i m="web" [s]="16" />Public</button>
                <button type="button" role="radio" [class.on]="visibility() === 'internal'" [attr.aria-checked]="visibility() === 'internal'" title="For colleagues only" (click)="visibility.set('internal'); changed()"><app-i m="internal" [s]="16" />Internal</button>
              </div>
            } @else {
              @if (r['category']) {<span>{{ r['category'] }}</span>}
              @if (r['visibility'] !== 'public') {<span><app-i m="internal" [s]="14" /> Internal</span>}
            }
            @if (votes(); as v) {<span class="kn-v" [title]="v.yes + ' of ' + v.of + ' readers found it helpful'"><app-share [p]="v.p" />{{ v.yes }} of {{ v.of }} helpful</span>}
          </div>
        </div>
        @if (may()) {
          <div class="ar-act">
            <button type="button" class="btn icon" #mb aria-label="More: the help center, Unpublish, Delete" aria-haspopup="menu" (click)="menu.toggle(mb)"><app-i m="more" /></button>
            @if (stands() !== 'published') {<button type="button" class="btn primary" [disabled]="busy() || !title().trim() || !words()" (click)="publish()">{{ r['published_at'] ? 'Publish changes' : 'Publish' }}</button>}
          </div>
          <app-pop #menu role="menu" align="right">
            @if (r['published_at'] && r['visibility'] === 'public') {<a role="menuitem" [href]="'/help/articles/' + r['slug']" target="_blank" rel="noopener"><app-i m="out" [s]="18" />Read it in the help center</a>}
            @if (r['published_at']) {<button type="button" role="menuitem" (click)="unpublish()"><app-i m="hidden" [s]="18" />Unpublish</button>}
            @if (r['_may']?.delete) {<hr /><button type="button" role="menuitem" (click)="deleting.set(true)"><app-i m="delete" [s]="18" />Delete</button>}
          </app-pop>
        }
      </header>
      <nav class="rtabs ar-tabs" aria-label="Sections">
        @if (may()) {<a href="" [class.on]="pane() === 'write'" (click)="$event.preventDefault(); pane.set('write')">Write</a>}
        <a href="" [class.on]="pane() === 'preview'" (click)="$event.preventDefault(); pane.set('preview')">Preview</a>
        <a href="" [class.on]="pane() === 'versions'" (click)="$event.preventDefault(); pane.set('versions')">Versions</a>
      </nav>

      <div [class]="'ar t-' + pane()" [class.alone]="!may()">
        @if (may()) {
          <section class="card ar-write" aria-label="The article">
            <div class="ar-tools" role="toolbar" aria-label="Formatting">
              <button type="button" class="btn quiet sm icon" aria-label="Bold" title="Bold" (pointerdown)="$event.preventDefault()" (click)="run('bold')"><b>B</b></button>
              <button type="button" class="btn quiet sm icon" aria-label="Heading" title="Heading" (pointerdown)="$event.preventDefault()" (click)="heading()"><b>H</b></button>
              <button type="button" class="btn quiet sm icon" aria-label="Bulleted list" title="Bulleted list" (pointerdown)="$event.preventDefault()" (click)="run('insertUnorderedList')"><app-i m="bullets" [s]="18" /></button>
              <button type="button" class="btn quiet sm icon" aria-label="Numbered list" title="Numbered list" (pointerdown)="$event.preventDefault()" (click)="run('insertOrderedList')"><b>1.</b></button>
              <button type="button" class="btn quiet sm icon" aria-label="Link" title="Select an address, then press Link" (pointerdown)="$event.preventDefault()" (click)="link()"><app-i m="link" [s]="18" /></button>
            </div>
            <div class="ar-body" #ed contenteditable="true" role="textbox" aria-multiline="true" aria-label="The article’s words" data-hint="Write the answer" (input)="typed()" (focus)="paragraphs()"></div>
          </section>
        }
        <aside class="ar-side">
          <div class="seg" role="radiogroup" aria-label="Beside it">
            <button type="button" role="radio" [class.on]="side() === 'preview'" [attr.aria-checked]="side() === 'preview'" (click)="pane.set('preview')">As readers see it</button>
            <button type="button" role="radio" [class.on]="side() === 'versions'" [attr.aria-checked]="side() === 'versions'" (click)="pane.set('versions')">Versions<app-count [n]="versions().length" /></button>
          </div>
          <div class="hc" [class.off]="side() !== 'preview'" aria-label="As readers see it">
            <div class="hc-bar">
              @if (visibility() === 'public') {
                <app-i m="web" [s]="14" /><span>help › articles › {{ r['slug'] }}</span>
                @if (r['published_at'] && r['visibility'] === 'public') {<a [href]="'/help/articles/' + r['slug']" target="_blank" rel="noopener" aria-label="Open it in the help center" title="Open it in the help center"><app-i m="out" [s]="16" /></a>}
              } @else {
                <app-i m="internal" [s]="14" /><span>Internal: colleagues find it from a reply, never the help center</span>
              }
            </div>
            <div class="hc-page">
              <span class="hc-brand"><i aria-hidden="true">{{ initial() }}</i>{{ api.cat()?.company?.name }}</span>
              <span class="hc-crumbs"><span>Help</span>@if (category()) {<span aria-hidden="true">›</span><span>{{ category() }}</span>}</span>
              @if (title().trim() || words()) {
                <article class="hc-card"><div class="hc-title" role="heading" aria-level="2">{{ title() || 'Untitled' }}</div><span class="meta">Updated {{ when(r['updated_at']) }}</span><div class="hc-body" [innerHTML]="body()"></div></article>
                @if (visibility() === 'public') {<div class="hc-card hc-ask" aria-hidden="true">Was this helpful?<span><i><app-i m="rating" [s]="18" />Yes</i><i><app-i m="unhappy" [s]="18" />No</i></span></div>}
              } @else {
                <div class="hc-card hc-none"><app-i m="knowledge" [s]="24" />Nothing written yet</div>
              }
            </div>
          </div>
          <section class="card vs-w" [class.off]="side() !== 'versions'" aria-label="Versions">
            @if (entries().length) {
              <ul class="vs">
                @for (e of entries(); track e.key) {
                  <li>
                    <button type="button" class="vs-h" [attr.aria-expanded]="shown() === e.key" (click)="opened.set(shown() === e.key ? '' : e.key)">
                      @if (e.n) {<span class="vs-n">v{{ e.n }}</span>} @else {<app-i m="edit" [s]="16" />}
                      <b>{{ e.label }}</b><span class="meta">{{ e.meta }}</span>
                      @if (e.live) {<app-status tone="solved">Readers see this</app-status>}
                      <app-i [m]="shown() === e.key ? 'folds' : 'opens'" [s]="14" [b]="true" />
                    </button>
                    @if (shown() === e.key) {<p class="vs-d">@for (p of changes(e.key); track $index) {<span [class.new]="p.k === 'new'" [class.old]="p.k === 'old'">{{ p.t }}</span>}</p>}
                  </li>
                }
              </ul>
            } @else {
              <div class="hc-none"><app-i m="history" [s]="24" />No version yet. Publish makes the first.</div>
            }
          </section>
        </aside>
      </div>
      <app-dialog [open]="deleting()" (closed)="deleting.set(false)">
        <h2 head>Delete {{ quote(r['title']) }}?</h2>
        <div class="dialog-body"><p>It leaves the help center at once, and waits in the Recycle Bin.</p></div>
        <footer class="dialog-foot"><button type="button" class="btn quiet" (click)="deleting.set(false)">Cancel</button><button type="button" class="btn primary" (click)="remove()">Delete</button></footer>
      </app-dialog>
    } @else if (problem(); as p) {
      <div class="state" [attr.role]="p.gone ? null : 'alert'"><span class="lg"><app-i m="knowledge" [s]="24" /></span><h2>{{ p.gone ? 'There’s no such article' : 'The article didn’t load' }}</h2><p>{{ p.gone ? 'It may have been deleted, or it isn’t yours to see.' : p.text }}</p>
        @if (p.gone) {<a class="btn" [routerLink]="['/o', 'article']">All articles</a>} @else {<button type="button" class="btn" (click)="load()"><app-i m="refresh" [s]="18" />Try again</button>}
      </div>
    } @else {
      <header class="ar-h" role="status" aria-label="Loading"><span class="skel sq lg"></span><span class="skel-col"><span class="skel tall" [style.width.px]="300"></span><span class="skel" [style.width.px]="180"></span></span></header>
      <div class="ar"><section class="card skel-c"><span class="skel" [style.width.%]="80"></span><span class="skel" [style.width.%]="64"></span><span class="skel" [style.width.%]="72"></span></section><span class="skel block" [style.height.px]="260"></span></div>
    }
  `,
})
export class ArticlePage {
  readonly id = input.required<string>();
  protected readonly api = inject(Api);
  private readonly desk = inject(Support);
  private readonly router = inject(Router);
  private readonly toasts = inject(Toasts);
  private readonly tabTitle = inject(Title);
  private readonly ed = viewChild<ElementRef<HTMLElement>>('ed');
  protected readonly when = when;
  protected readonly quote = quote;

  protected readonly rec = signal<Rec | undefined>(undefined);
  protected readonly problem = signal<{ gone: boolean; text: string } | undefined>(undefined);
  protected readonly versions = signal<Version[]>([]);
  protected readonly title = signal('');
  protected readonly body = signal('');
  protected readonly category = signal('');
  protected readonly visibility = signal<'public' | 'internal'>('internal');
  protected readonly pane = signal<'write' | 'preview' | 'versions'>('write');
  /** The entry opened by hand; until one is, the first: what publishing would change, or the last version. */
  protected readonly opened = signal<string | undefined>(undefined);
  protected readonly saved = signal('');
  protected readonly busy = signal(false);
  protected readonly deleting = signal(false);
  private readonly dirty = signal(false);
  private timer?: ReturnType<typeof setTimeout>;
  private drawn = 0;

  protected readonly may = computed(() => !!this.api.object('article')?.may.change && this.rec()?.['_may']?.change !== false);
  protected readonly side = computed(() => (this.pane() === 'versions' ? 'versions' : 'preview'));
  protected readonly categories = computed(() => (this.api.field('article', 'category')?.values ?? []).filter(v => v.is_active || v.value === this.category()));
  protected readonly words = computed(() => plain(this.body()));
  protected readonly initial = computed(() => (this.api.cat()?.company.name ?? '?').charAt(0).toUpperCase());
  /** Where it stands, counting what is typed and not yet kept. */
  protected readonly stands = computed(() => (this.dirty() && this.rec()?.['published_at'] ? 'edited' : standing(this.rec()!)));
  protected readonly votes = computed(() => {
    const r = this.rec()!, yes = r['helpful'] ?? 0, of = yes + (r['unhelpful'] ?? 0);
    return of ? { yes, of, p: Math.round((yes / of) * 100) } : undefined;
  });
  /** The draft, where it differs from what readers see, then each version, newest first. */
  protected readonly entries = computed(() => {
    const all = this.versions(), live = all.find(v => v.is_published), out: { key: string; n?: number; label: string; meta: string; live?: boolean }[] = [];
    if (this.may() && this.stands() !== 'published' && (all.length || this.words())) out.push({ key: 'draft', label: 'Draft', meta: live ? 'Unpublished changes' : all.length ? 'not what readers see' : 'not published yet' });
    for (const v of all) out.push({ key: String(v.id), n: v.number, label: when(v.created_at), meta: v['created_by.name'] ?? '', live: v.is_published });
    return out;
  });

  protected readonly shown = computed(() => this.opened() ?? this.entries()[0]?.key);

  constructor() {
    effect(() => {
      this.id();
      if (!this.api.cat()) return;
      untracked(() => {
        this.flush();
        this.rec.set(undefined); this.versions.set([]); this.saved.set(''); this.drawn = 0;
        this.load();
      });
    });
    effect(() => {
      if (this.rec()) this.tabTitle.setTitle(`${this.title() || 'Article'} · ${appName}`);
    });
    // The draft is put in the editor once it is there; after that the editor is the draft.
    effect(() => {
      const el = this.ed()?.nativeElement, r = this.rec();
      if (el && r && this.drawn !== r['id']) {
        el.innerHTML = r['body'] ?? '';
        this.drawn = r['id'];
      }
    });
    effect(onCleanup => onCleanup(() => this.flush()));
  }

  protected async load() {
    const id = +this.id();
    this.problem.set(undefined);
    try {
      const [rec, versions] = await Promise.all([this.api.get('article', id), this.desk.versions(id)]);
      this.title.set(rec['title'] ?? ''); this.body.set(rec['body'] ?? ''); this.category.set(rec['category'] ?? ''); this.visibility.set(rec['visibility'] ?? 'internal');
      this.rec.set(rec); this.versions.set(versions);
      this.api.seen('article', id, rec['title']);
      if (!(this.api.object('article')?.may.change && rec['_may']?.change !== false) && this.pane() === 'write') this.pane.set('preview');
      this.opened.set(undefined);
    } catch (e) {
      const told = refusal(e);
      this.problem.set({ gone: told.status === 404 || told.status === 403, text: told.lines[0].text });
    }
  }

  /** What an entry changed: the draft against what readers see, a version against the one before it. */
  protected changes(key: string) {
    const all = this.versions(), text = (v?: { title: string; body: string }) => (v ? `${v.title}\n\n${plain(v.body)}` : '');
    if (key === 'draft') return diff(text(all.find(v => v.is_published) ?? all[0]), text({ title: this.title(), body: this.body() }));
    const at = all.findIndex(v => String(v.id) === key);
    return diff(text(all[at + 1]), text(all[at]));
  }

  // ---- Writing: what is typed is kept a moment after the typing stops.
  protected run(command: string, value?: string) {
    document.execCommand(command, false, value);
    this.typed();
  }
  protected paragraphs() { document.execCommand('defaultParagraphSeparator', false, 'p'); }
  protected heading() { this.run('formatBlock', document.queryCommandValue('formatBlock').toLowerCase() === 'h2' ? 'p' : 'h2'); }
  protected link() {
    const picked = getSelection()?.toString().trim() ?? '';
    if (/^(https?:\/\/|mailto:)\S+$/.test(picked)) this.run('createLink', picked);
    else if (/^[\w-]+(\.[\w-]+)+\S*$/.test(picked)) this.run('createLink', 'https://' + picked);
    else this.toasts.show('Select an address in the text, then press Link.');
  }
  protected typed() {
    this.body.set(this.ed()!.nativeElement.innerHTML);
    this.changed();
  }
  protected changed() {
    this.dirty.set(true);
    this.saved.set('');
    clearTimeout(this.timer);
    this.timer = setTimeout(() => this.save(), 900);
  }
  private flush() {
    clearTimeout(this.timer);
    if (this.dirty()) void this.save();
  }
  protected async save(): Promise<boolean> {
    const r = this.rec();
    clearTimeout(this.timer);
    if (!r || !this.dirty()) return true;
    const now: Rec = { title: this.title().trim(), body: this.body(), category: this.category() || null, visibility: this.visibility() }, values: Rec = {}, was: Rec = {};
    for (const k of Object.keys(now)) if ((now[k] ?? null) !== (r[k] ?? null)) { values[k] = now[k]; was[k] = r[k] ?? null; }
    if (!Object.keys(values).length) return this.dirty.set(false), true;
    if (!now['title']) return this.saved.set('Give it a title to keep it'), false;
    try {
      const kept = await this.api.change('article', r['id'], values, was);
      if (this.rec()?.['id'] !== kept['id']) return true;
      this.rec.set(kept);
      // Typing went on while it was kept: the next save carries the rest.
      if (this.title().trim() === now['title'] && this.body() === now['body']) this.dirty.set(false);
      this.saved.set(`Draft kept ${when(kept['updated_at'])}`);
      return true;
    } catch (e) {
      this.saved.set(refusal(e).lines.map(l => l.text).join(' '));
      return false;
    }
  }

  protected async publish() {
    this.busy.set(true);
    try {
      if (!(await this.save())) return;
      this.rec.set(await this.desk.publish(+this.id()));
      this.versions.set(await this.desk.versions(+this.id()));
      this.opened.set(undefined);
      this.saved.set('');
      this.toasts.show(this.visibility() === 'public' ? 'Published: it is in the help center' : 'Published for colleagues');
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    } finally {
      this.busy.set(false);
    }
  }
  protected async unpublish() {
    try {
      this.rec.set(await this.desk.unpublish(+this.id()));
      this.versions.set(await this.desk.versions(+this.id()));
      this.toasts.show('Unpublished: readers no longer see it');
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }
  protected async remove() {
    const r = this.rec()!;
    this.deleting.set(false);
    this.dirty.set(false);
    try {
      await this.api.remove('article', r['id']);
      this.api.forget(r['id']);
      this.toasts.show(`Deleted ${quote(r['title'])}`, { undo: async () => { await this.api.restore(r['id']); this.router.navigate(['/o', 'article', r['id']]); } });
      this.router.navigate(['/o', 'article']);
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }
}
