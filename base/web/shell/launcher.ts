import { Component, ElementRef, HostListener, Injector, afterNextRender, computed, inject, output, signal, viewChild } from '@angular/core';
import { NavigationEnd, Router } from '@angular/router';
import { Api, Hit, Place } from '../api';
import { t } from '../i18n';
import { app } from '../manifest';
import { LauncherList } from './launcher-list';
import { Glyph, Key } from '../marks/marks-shell';
import { Shell } from './shell';

interface Row { place?: Place; hit?: Hit }

/**
 * "Search or go to": the one field that reaches everything. Typing lists the places whose
 * name, or whose name in another system, starts with it, then the records it is found in;
 * with nothing typed, what was opened lately. Arrow keys move, Enter goes, Escape closes.
 */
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
        <app-key>⌘K</app-key>
      }
    </label>
    <!-- The list is fetched once the first screen is drawn, or at once if the field opens before. -->
    @defer (on idle; when open()) {<app-launcher-list />}
  `,
})
export class Launcher {
  protected readonly api = inject(Api);
  protected readonly t = t;
  private readonly router = inject(Router);
  private readonly shell = inject(Shell);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  private readonly injector = inject(Injector);
  private readonly input = viewChild.required<ElementRef<HTMLInputElement>>('field');
  /** Open or not, for the shell: on a phone the field takes the whole top row. */
  readonly opened = output<boolean>();
  readonly q = signal('');
  readonly open = signal(false);
  readonly at = signal(0);
  readonly waiting = signal(false);
  private readonly found = signal<{ go: Place[]; records: Hit[] }>({ go: [], records: [] });
  /** Alone, the CRM draws nothing about people or access: neither is a place to go. */
  readonly places = computed(() => (this.q() ? this.found().go.filter(p => !(this.api.cat()?.alone && (p.kind === 'people' || p.name === 'access'))).slice(0, 5) : []));
  /** What it found, the records first that the open app works on: on the desk, its cases lead, so Enter opens one. */
  readonly hits = computed<Hit[]>(() => {
    if (!this.q()) return this.api.recent().slice(0, 6);
    const all = this.found().records, leads = app.apps[this.shell.app()]?.leads, lead = all.filter(h => h.object === leads);
    return [...lead, ...all.filter(h => !lead.includes(h))].slice(0, 6);
  });
  private readonly placeRows = computed(() => this.places().map(place => ({ place }) as Row));
  private readonly hitRows = computed(() => this.hits().map(hit => ({ hit }) as Row));
  readonly rows = computed(() => [...this.placeRows(), ...this.hitRows()]);
  private asked = 0;

  constructor() {
    this.router.events.subscribe(e => {
      if (!(e instanceof NavigationEnd)) return;
      this.close();
      // On the results page the field holds what was searched.
      if (e.urlAfterRedirects.startsWith('/search')) this.q.set(this.router.parseUrl(e.urlAfterRedirects).queryParams['q'] ?? '');
    });
  }

  @HostListener('document:keydown', ['$event'])
  protected hotkey(e: KeyboardEvent) {
    if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
      e.preventDefault();
      this.focus();
    }
  }
  @HostListener('document:pointerdown', ['$event'])
  protected away(e: Event) {
    if (this.open() && !this.host.nativeElement.contains(e.target as Node)) this.close();
  }

  focus() {
    // Focused once it is drawn open, whenever that is (a timer can come before the drawing); at once if it is open already.
    if (this.open()) return this.input().nativeElement.focus();
    this.open.set(true);
    this.opened.emit(true);
    afterNextRender(() => this.input().nativeElement.focus(), { injector: this.injector });
  }

  close() {
    if (!this.open()) return;
    this.open.set(false);
    this.opened.emit(false);
    this.input().nativeElement.blur();
  }

  protected async typed(q: string) {
    this.q.set(q);
    this.open.set(true);
    this.at.set(0);
    const mine = ++this.asked;
    if (!q.trim()) return this.found.set({ go: [], records: [] });
    this.waiting.set(true);
    const found = await this.api.search(q.trim());
    if (mine !== this.asked) return;
    this.found.set(found);
    // What it found is what Enter opens: its top row, whatever was chosen among the rows before it came.
    this.at.set(0);
    this.waiting.set(false);
  }

  protected key(e: KeyboardEvent) {
    const n = this.rows().length;
    if (e.key === 'Escape') return this.close();
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault();
      if (n) this.at.update(i => (i + (e.key === 'ArrowDown' ? 1 : n - 1)) % n);
    } else if (e.key === 'Enter') {
      e.preventDefault();
      const row = this.rows()[this.at()];
      row ? this.go(e, row) : this.q().trim() && this.all(e);
    }
  }

  go(e: Event, row: Row) {
    if (row.place?.kind === 'people') return e.type === 'click' ? undefined : void window.open(this.shell.address(row.place)!, '_blank');
    e.preventDefault();
    this.typed('');
    this.close();
    row.place ? this.shell.go(row.place) : this.router.navigate(['/o', row.hit!.object, row.hit!.id]);
  }

  all(e: Event) {
    e.preventDefault();
    const q = this.q().trim();
    this.close();
    this.router.navigate(['/search'], { queryParams: { q } });
  }
}
