import { Component, ViewEncapsulation, computed, effect, inject, input, signal } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { Api, Rec, refusal } from './base/api';
import { when } from './base/format';
import { plural } from './plural';
import { Count, Glyph, Share, Status } from './base/marks/marks';
import { Shell } from './base/shell/shell';
import { State } from './base/marks/state';

export const articleFields = ['title', 'slug', 'category', 'visibility', 'published_at', 'helpful', 'unhelpful', 'updated_at'];
/** Where an article stands: a draft, published, or published with changes readers do not see yet. */
export const standing = (a: Rec): 'draft' | 'published' | 'edited' => (!a['published_at'] ? 'draft' : a['is_edited'] ? 'edited' : 'published');

/**
 * Knowledge: the articles agents answer with and customers read in the help center, by
 * category. Each says by mark whether it is a draft, whether only colleagues read it, and how
 * readers answered "Was this helpful?".
 */
@Component({
  selector: 'app-knowledge',
  styleUrls: ['./knowledge.css', './crm/knowledge.css'],
  encapsulation: ViewEncapsulation.None,
  imports: [Count, Glyph, RouterLink, Share, State, Status],
  template: `
    @if (api.cat() && !o()) {
      <app-state m="bullets" line="There’s no such list, or it isn’t yours to see."><a class="btn" href="/">Go home</a></app-state>
    } @else {
    <div class="viewbar">
      <nav class="views kn-views" aria-label="Which articles">
        @for (v of views(); track v.name) {
          <a [class.on]="v.name === current()" [attr.aria-current]="v.name === current() ? 'true' : null" [routerLink]="[]" [queryParams]="{ show: v.name }" queryParamsHandling="merge">{{ v.label }}<app-count [n]="v.count" /></a>
        }
      </nav>
      <div class="viewbar-a">
        <a class="btn quiet hide-phone" href="/help" target="_blank" rel="noopener"><app-i m="out" [s]="18" />Help center</a>
        @if (o()?.may?.create) {<button type="button" class="btn newbtn" title="New article" (click)="shell.new('article')"><app-i m="new" [s]="18" />New</button>}
      </div>
    </div>
    <div class="filterbar kn-bar">
      <label class="kn-find"><app-i m="search" [s]="18" /><input type="search" aria-label="Find an article" placeholder="Find an article" [value]="q()" #box (input)="q.set(box.value)" /></label>
      <a class="btn quiet only-phone" href="/help" target="_blank" rel="noopener"><app-i m="out" [s]="18" />Help center</a>
      <!-- The cards' own heads are the filter; the one chosen stands here, to let go of. -->
      @if (category()) {<button type="button" class="chip on" aria-pressed="true" [attr.aria-label]="'Showing ' + category() + '. Show them all'" (click)="category.set('')">{{ category() }}<app-i m="remove" [s]="12" [b]="true" /></button>}
    </div>

    @if (state() === 'failed') {
      <div class="state" role="alert"><span class="lg"><app-i m="failed" [s]="24" /></span><h2>The articles didn’t load</h2><p>{{ problem() }}</p><button type="button" class="btn" (click)="load()"><app-i m="refresh" [s]="18" />Try again</button></div>
    } @else if (state() === 'loading') {
      <div class="sheet" role="status" aria-label="Loading">@for (w of [52, 38, 60, 44, 56]; track $index) {<div class="skel-r"><span class="skel sq"></span><span class="skel" [style.width.%]="w"></span><span class="grow"></span><span class="skel" [style.width.px]="64"></span></div>}</div>
    } @else if (!all().length) {
      <div class="state"><span class="lg"><app-i m="knowledge" [s]="24" /></span><h2>No articles yet</h2><p>Write the answers you give most. Agents drop them into replies, and customers find them in the help center.</p>
        @if (o()?.may?.create) {<button type="button" class="btn primary" (click)="shell.new('article')">Write the first article</button>}
      </div>
    } @else if (!groups().length) {
      <div class="state"><span class="lg"><app-i m="search" [s]="24" /></span><h2>No article like that</h2><button type="button" class="btn" (click)="q.set(''); category.set('')">Show them all</button></div>
    } @else {
      <div class="kn">
        @for (g of groups(); track g.name) {
          <section class="sheet" [attr.aria-label]="g.name || 'No category'">
            <div class="card-h"><h2>@if (g.name && !category()) {<button type="button" class="kn-cat" [attr.aria-label]="'Only ' + g.name" [title]="'Only ' + g.name" (click)="category.set(g.name)">{{ g.name }}</button>} @else {{{ g.name || 'No category' }}}</h2><span class="n">{{ plural(g.articles.length, 'article') }}</span></div>
            @for (a of g.articles; track a['id']) {
              <a class="kn-row" [routerLink]="['/o', 'article', a['id']]">
                <app-i [m]="a['visibility'] === 'public' ? 'knowledge' : 'internal'" [s]="18" [title]="a['visibility'] === 'public' ? 'In the help center' : 'Internal: only colleagues read it'" />
                <span class="kn-t"><b>{{ a['title'] }}</b>@if (a['visibility'] !== 'public') {<span class="meta">Internal</span>}</span>
                @if (votes(a); as v) {<span class="kn-v" [title]="v.yes + ' of ' + v.of + ' readers found it helpful'"><app-share [p]="v.p" /><span class="meta">{{ v.yes }} of {{ v.of }} helpful</span></span>}
                @switch (standing(a)) {
                  @case ('draft') {<app-status tone="hold">Draft</app-status>}
                  @case ('edited') {<app-status tone="pending">Edited since</app-status>}
                }
                <time class="meta hide-phone">{{ when(a['updated_at']) }}</time>
              </a>
            }
          </section>
        }
      </div>
    }
    }
  `,
})
export class Knowledge {
  readonly show = input<string>();
  protected readonly api = inject(Api);
  protected readonly shell = inject(Shell);
  private readonly router = inject(Router);
  protected readonly when = when;
  protected readonly plural = plural;
  protected readonly standing = standing;
  protected readonly all = signal<Rec[]>([]);
  protected readonly state = signal<'loading' | 'ready' | 'failed'>('loading');
  protected readonly problem = signal('');
  protected readonly q = signal('');
  protected readonly category = signal('');

  protected readonly o = computed(() => this.api.object('article'));
  protected readonly current = computed(() => (['published', 'drafts', 'internal'].includes(this.show() ?? '') ? this.show()! : 'all'));
  private readonly kinds: Record<string, (a: Rec) => boolean> = { all: () => true, published: a => !!a['published_at'], drafts: a => standing(a) !== 'published', internal: a => a['visibility'] !== 'public' };
  protected readonly views = computed(() => [['all', 'All'], ['published', 'Published'], ['drafts', 'Drafts'], ['internal', 'Internal']].map(([name, label]) => ({ name, label, count: this.all().filter(this.kinds[name]).length })));
  private readonly listed = computed(() => {
    const q = this.q().trim().toLowerCase();
    return this.all().filter(this.kinds[this.current()]).filter(a => !q || String(a['title']).toLowerCase().includes(q));
  });
  /** The help center's sections, in the order Setup gives them, each with how many of the articles shown it holds. */
  protected readonly categories = computed(() => {
    const order = (this.api.field('article', 'category')?.values ?? []).filter(v => v.is_active).map(v => v.value);
    return order.map(name => ({ name, count: this.listed().filter(a => a['category'] === name).length })).filter(c => c.count);
  });
  protected readonly groups = computed(() => {
    const order = [...this.categories().map(c => c.name), ''], named = new Set(order);
    return order.filter(name => !this.category() || name === this.category()).map(name => ({ name, articles: this.listed().filter(a => (named.has(a['category'] ?? '') ? (a['category'] ?? '') : '') === name) })).filter(g => g.articles.length);
  });

  constructor() {
    effect(() => {
      if (this.o()) this.load();
    });
    const stop = this.api.onChange(object => (object === 'article' || object === '*') && this.load());
    effect(onCleanup => onCleanup(stop));
  }

  /** How readers answered "Was this helpful?": nothing until someone has. */
  protected votes(a: Rec) {
    const yes = a['helpful'] ?? 0, of = yes + (a['unhelpful'] ?? 0);
    return of ? { yes, of, p: Math.round((yes / of) * 100) } : undefined;
  }

  protected async load() {
    try {
      const out: Rec[] = [];
      for (let after = '', page = 0; page < 10; page++) {
        const got = await this.api.list('article', { fields: articleFields, sort: ['title'], limit: 200, after });
        out.push(...got.records);
        if (!(after = got.next ?? '')) break;
      }
      this.all.set(out);
      this.state.set('ready');
    } catch (e) {
      this.problem.set(refusal(e).lines[0].text);
      this.state.set('failed');
    }
  }
}
