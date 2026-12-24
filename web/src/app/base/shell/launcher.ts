import { Component, DestroyRef, ElementRef, HostListener, Injector, Type, afterNextRender, computed, effect, inject, output, runInInjectionContext, signal, viewChild } from '@angular/core';
import { NavigationEnd, Router } from '@angular/router';
import { Api, Found, Hit, Place, Rec } from '../api';
import { press } from '../chord';
import { t } from '../i18n';
import { app } from '../manifest';
import { partOf } from '../parts';
import { Command, Commands } from './commands';
import { LauncherList } from './launcher-list';
import { Glyph, Key } from '../marks/marks-shell';
import { Shell } from './shell';

declare module '../parts' {
  interface Places { launch: { is: Type<unknown>; reads: string[] }; commands: () => () => Command[] }
}

interface Row { does?: Command; place?: Place; hit?: Hit; away?: string }

@Component({
  selector: 'app-launcher',
  imports: [Glyph, Key, LauncherList],
  host: { class: 'launchw' },
  template: `
    <label class="gsearch" [class.focus]="open()">
      <app-i m="search" [s]="18" />
      <input #field type="search" [placeholder]="t('launcher.placeholder', 'Search or go to')" [attr.aria-label]="t('launcher.label', 'Search everything, or go to a page')" role="combobox" [attr.aria-expanded]="open()" aria-controls="launcher" autocomplete="off" [attr.readonly]="api.browser ? null : ''"
        [value]="q()" (input)="typed(field.value)" (focus)="open.set(true)" (keydown)="key($event)" />
      @if (q()) {
        <button type="button" class="gclear" [attr.aria-label]="t('common.clear', 'Clear')" (click)="typed(''); field.focus()"><app-i m="close" [s]="14" [b]="true" /></button>
      } @else {
        <app-key>{{ press('K') }}</app-key>
      }
    </label>
    @defer (on idle; when open()) {<app-launcher-list />}
  `,
})
export class Launcher {
  protected readonly api = inject(Api);
  protected readonly t = t;
  protected readonly press = press;
  private readonly router = inject(Router);
  private readonly shell = inject(Shell);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  private readonly injector = inject(Injector);
  private readonly input = viewChild.required<ElementRef<HTMLInputElement>>('field');
  readonly opened = output<boolean>();
  readonly q = signal('');
  private readonly commands = inject(Commands);
  readonly open = this.commands.open;
  readonly at = signal(0);
  readonly waiting = signal(false);
  private readonly found = signal<Found>({ go: [], records: [] });
  readonly starred = signal<Found>({ go: [], records: [] });
  readonly read = signal(new Map<number, Rec>());
  readonly places = computed(() => {
    if (!this.q()) return this.starred().go;
    const all = this.found().go.filter(p => !(this.api.cat()?.alone && (p.kind === 'people' || p.name === 'access')));
    return [...all.filter(p => p.kind !== 'thing').slice(0, 5), ...all.filter(p => p.kind === 'thing').slice(0, 5)];
  });
  readonly hits = computed<Hit[]>(() => {
    const starred = this.starred().records;
    if (!this.q()) return [...starred, ...this.api.recent().filter(r => !starred.some(s => s.id === r.id)).slice(0, 6)];
    const all = this.found().records, leads = app.apps[this.shell.app()]?.leads, lead = all.filter(h => h.object === leads);
    return [...lead, ...all.filter(h => !lead.includes(h))].slice(0, 6);
  });
  readonly does = computed(() => this.commands.found(this.q()));
  private readonly doRows = computed(() => this.does().map(does => ({ does }) as Row));
  private readonly placeRows = computed(() => this.places().map(place => ({ place }) as Row));
  private readonly hitRows = computed(() => this.hits().map(hit => ({ hit }) as Row));
  /** What other apps answer to what is typed, once they have. */
  readonly elsewhere = signal<Row[] | undefined>([]);
  readonly rows = computed(() => [...this.doRows(), ...this.placeRows(), ...this.hitRows(), ...(this.elsewhere() ?? [])]);
  private from?: HTMLElement | null;
  private asked = 0;
  private supplied?: Promise<void>;

  constructor() {
    this.shell.search = () => this.focus();
    effect(() => { if (this.open() && this.api.me()) this.api.starred().then(all => { this.starred.set({ go: all.go.slice(0, 6), records: all.records.slice(0, 6) }); return this.reads(this.hits()); }); });
    this.router.events.subscribe(e => {
      if (!(e instanceof NavigationEnd)) return;
      // The page's own arrival, which a quick press on a phone comes before.
      if (e.id > 1) this.close();
      if (e.urlAfterRedirects.startsWith('/search')) this.q.set(this.router.parseUrl(e.urlAfterRedirects).queryParams['q'] ?? '');
    });
  }

  @HostListener('document:keydown', ['$event'])
  protected hotkey(e: KeyboardEvent) {
    if (!e.defaultPrevented && (e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
      e.preventDefault();
      this.focus();
    }
  }
  @HostListener('focusout', ['$event'])
  protected gone(e: FocusEvent) {
    if (this.open() && e.relatedTarget && !this.host.nativeElement.contains(e.relatedTarget as Node)) this.close();
  }
  @HostListener('document:pointerdown', ['$event'])
  protected away(e: Event) {
    if (this.open() && !this.host.nativeElement.contains(e.target as Node)) this.close();
  }

  focus() {
    const field = this.input().nativeElement, shut = !this.open();
    if (shut) this.from = document.activeElement as HTMLElement | null;
    this.open.set(true);
    if (shut) this.opened.emit(true);
    field.focus();
    // On a phone the box is there only once it is drawn open.
    if (document.activeElement !== field) afterNextRender(() => field.focus(), { injector: this.injector });
  }

  close() {
    if (!this.open()) return;
    this.open.set(false);
    this.opened.emit(false);
    this.input().nativeElement.blur();
  }

  // What an app draws its own hits with is read with them.
  private async reads(hits: Hit[]) {
    await (this.supplied ??= Promise.resolve(app.parts['launch']?.()).then(() => {
      const own = partOf('commands', '*');
      if (own) this.commands.add(runInInjectionContext(this.injector, own), this.injector.get(DestroyRef));
    }));
    const pages = await Promise.all([...new Set(hits.map(h => h.object))].flatMap(object => {
      const part = partOf('launch', object), ids = hits.filter(h => h.object === object).map(h => h.id);
      return part ? [this.api.list(object, { filters: [{ field: 'id', op: 'in', value: ids }], fields: part.reads, limit: ids.length })] : [];
    }));
    this.read.update(was => new Map([...was, ...pages.flatMap(p => p.records).map(r => [r['id'], r] as const)]));
  }

  protected async typed(q: string) {
    this.entered = undefined;
    if (q !== this.q()) this.elsewhere.set(undefined);
    this.q.set(q);
    this.open.set(true);
    this.at.set(0);
    const mine = ++this.asked;
    this.waiting.set(!!q.trim());
    if (!q.trim()) return this.found.set({ go: [], records: [] });
    try {
      const found = await this.api.search(q.trim());
      await this.reads(found.records);
      if (mine !== this.asked) return;
      this.found.set(found);
      this.at.set(0);
    } finally { if (mine === this.asked) this.waiting.set(false); }
    if (this.entered) this.enter(this.entered);
  }

  protected key(e: KeyboardEvent) {
    const n = this.rows().length;
    if (e.key === 'Escape') {
      e.preventDefault();
      this.typed('');
      this.close();
      return this.from?.focus();
    }
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault();
      if (n) this.at.update(i => (i + (e.key === 'ArrowDown' ? 1 : n - 1)) % n);
    } else if (e.key === 'Enter') {
      e.preventDefault();
      this.waiting() && !this.rows()[this.at()]?.does ? (this.entered = e) : this.enter(e);
    }
  }

  entered?: Event;
  enter(e: Event) {
    this.entered = undefined;
    const row = this.rows()[this.at()];
    // With nothing here, what the other apps answer is waited for: a key of theirs goes to its record.
    if (!row && this.q().trim() && !this.elsewhere()) return void (this.entered = e);
    row ? this.go(e, row) : this.q().trim() && this.all(e);
  }

  go(e: Event, row: Row) {
    if (row.away) return location.assign(row.away);
    if (row.place?.kind === 'people') return e.type === 'click' ? undefined : void window.open(this.shell.address(row.place)!, '_blank');
    e.preventDefault();
    this.typed('');
    this.close();
    // Once the page is back under the box: on a phone it was gone.
    if (row.does) return void afterNextRender(row.does.run, { injector: this.injector });
    row.place ? this.shell.go(row.place) : this.router.navigate(['/o', row.hit!.object, row.hit!.id]);
  }

  results() {
    const q = this.q().trim(), to = app.results?.(q) ?? { link: ['/search'], query: { q } };
    return this.router.createUrlTree(to.link, { queryParams: to.query });
  }
  all(e: Event) {
    e.preventDefault();
    const to = this.results();
    if (app.results) this.typed('');
    this.close();
    this.router.navigateByUrl(to);
  }
}
