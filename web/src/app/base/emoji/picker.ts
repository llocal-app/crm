import { Component, ElementRef, ViewEncapsulation, computed, effect, inject, output, signal, untracked, viewChild } from '@angular/core';
import { Api } from '../api';
import { t } from '../i18n';
import { Glyph } from '../marks/marks';
import { Emoji, Emojis, Smile, kinds, pictured, tones } from './emoji';
import { OwnEmoji } from './own';

const faces: Record<(typeof kinds)[number], string> = { people: '😀', nature: '🐻', food: '🍔', activity: '⚽', travel: '🚗', objects: '💡', symbols: '🔣', flags: '🚩' };
const across = matchMedia('(pointer: coarse)').matches ? 8 : 9;
let made = 0;

interface Section { key: string; label: string; face: string; smiles: Smile[] }

@Component({
  selector: 'app-emoji-picker',
  styleUrls: ['./emoji.css', './picker.css'],
  encapsulation: ViewEncapsulation.None,
  imports: [Emoji, Glyph, OwnEmoji],
  host: { class: 'ep' },
  template: `
    @if (adding()) {
      <app-own-emoji (done)="adding.set(false)" />
    } @else {
      <div class="ep-top">
        <input #q class="in" type="search" autocomplete="off" role="combobox" aria-expanded="true" aria-autocomplete="list" [attr.aria-controls]="id" [attr.aria-activedescendant]="on() < 0 ? null : id + '-' + on()"
          [attr.aria-label]="t('line.find_emoji', 'Find an emoji')" [placeholder]="t('line.find_emoji', 'Find an emoji')" (input)="search(q.value)" (keydown)="key($event)" />
        <button type="button" class="ep-tone" aria-haspopup="true" [attr.aria-expanded]="toning()" [attr.aria-label]="t('emoji.tone', 'Skin tone')" [title]="t('emoji.tone', 'Skin tone')" (click)="toning.set(!toning())">{{ '✋' + tones[emojis.tone()] }}</button>
      </div>
      @if (toning()) {
        <div class="ep-tones" role="radiogroup" [attr.aria-label]="t('emoji.tone', 'Skin tone')">@for (tone of tones; track tone; let i = $index) {<button type="button" role="radio" [attr.aria-checked]="emojis.tone() === i" [attr.aria-label]="toneNames[i]" [title]="toneNames[i]" (click)="emojis.skin(i); toning.set(false)">{{ '✋' + tone }}</button>}</div>
      } @else if (!words()) {
        <div class="ep-tabs" role="toolbar" [attr.aria-label]="t('emoji.groups', 'Groups')">
          @for (s of sections(); track s.key) {<button type="button" [class.on]="s.key === at()" [attr.aria-pressed]="s.key === at()" [attr.aria-label]="s.label" [title]="s.label" (click)="go(s.key)">@if (s.key === 'often') {<app-i m="history" [s]="18" />} @else {<app-emoji [is]="s.face" />}</button>}
        </div>
      }
      <div #all class="ep-all" role="listbox" tabindex="-1" [id]="id" [attr.aria-label]="t('editor.emoji', 'Emoji')" [attr.aria-busy]="!ready()" (scroll)="scrolled()" (pointermove)="over($event)" (click)="pressed($event)"></div>
      <div class="ep-foot">
        @if (chosen(); as s) {<app-emoji class="ep-big" [is]="emojis.put(s)" /><span class="ep-name"><b>{{ s.label }}</b><span class="meta">{{ typedAs(s) }}</span></span>}
        @else if (failed()) {<span class="ep-name meta">{{ t('emoji.failed', 'They didn’t come. Check your connection.') }}</span><button type="button" class="btn sm" (click)="load()">{{ t('common.try_again', 'Try again') }}</button>}
        @else if (ready() && words()) {<span class="ep-name meta">{{ t('emoji.nothing', 'Nothing by that name.') }}</span>}
        @if (may()) {<button type="button" class="btn quiet sm ep-add" (click)="adding.set(true)"><app-i m="add" [s]="16" [b]="true" />{{ t('emoji.add', 'Add emoji') }}</button>}
      </div>
    }
  `,
})
export class EmojiPicker {
  readonly picked = output<string>();
  protected readonly emojis = inject(Emojis);
  private readonly api = inject(Api);
  private readonly list = viewChild<ElementRef<HTMLElement>>('all');
  private readonly q = viewChild<ElementRef<HTMLInputElement>>('q');
  protected readonly t = t;
  protected readonly tones = tones;
  protected readonly touch = matchMedia('(pointer: coarse)').matches;
  protected readonly id = `ep${++made}`;
  protected readonly toneNames = [t('emoji.no_tone', 'No tone'), t('emoji.light', 'Light'), t('emoji.medium_light', 'Medium-light'), t('emoji.medium', 'Medium'), t('emoji.medium_dark', 'Medium-dark'), t('emoji.dark', 'Dark')];
  private readonly names: Record<string, string> = {
    often: t('emoji.often', 'Used most'), people: t('emoji.people', 'Smileys and people'), nature: t('emoji.nature', 'Animals and nature'), food: t('emoji.food', 'Food and drink'), activity: t('emoji.activity', 'Activities'),
    travel: t('emoji.travel', 'Travel and places'), objects: t('emoji.objects', 'Objects'), symbols: t('emoji.symbols', 'Symbols'), flags: t('emoji.flags', 'Flags'),
  };
  protected readonly words = signal('');
  private readonly found = signal<Smile[]>([]);
  protected readonly on = signal(-1);
  protected readonly at = signal('often');
  protected readonly ready = signal(false);
  protected readonly failed = signal(false);
  protected readonly toning = signal(false);
  protected readonly adding = signal(false);
  protected readonly may = computed(() => this.api.admin() || !!this.api.cat()?.company.emoji_open);

  protected readonly sections = computed<Section[]>(() => {
    const all = this.emojis.all(), own = all.at(-1)!;
    return [
      { key: 'often', label: this.names['often'], face: '', smiles: this.often() },
      ...kinds.map((key, i) => ({ key, label: this.names[key], face: faces[key], smiles: (all.length > i + 1 && all[i]) || [] })),
      ...(own.length ? [{ key: 'own', label: this.api.cat()?.company.name || t('emoji.own', 'Your own'), face: own[0].is, smiles: own }] : []),
    ];
  });
  // What is used most stays as it was when this opened, so that nothing moves under the hand.
  private readonly often = signal<Smile[]>([]);
  private readonly shown = computed(() => (this.words() ? this.found() : this.sections().flatMap(s => s.smiles)));
  protected readonly chosen = computed(() => this.shown()[this.on()] as Smile | undefined);

  constructor() {
    this.load();
    // On a phone its keyboard would cover what there is to choose from.
    effect(() => { if (!this.touch) this.q()?.nativeElement.focus(); });
    effect(() => {
      const list = this.list()?.nativeElement, one = this.words() ? [{ key: '', label: '', face: '', smiles: this.found() }] : this.sections(), tone = this.emojis.tone();
      if (list) untracked(() => this.draw(list, one, tone));
    });
    effect(() => {
      const on = this.on(), list = this.list()?.nativeElement;
      list?.querySelector('.on')?.classList.remove('on');
      const now = list && this.option(on);
      now?.classList.add('on');
      if (this.moved) now?.scrollIntoView({ block: 'nearest' });
      this.moved = false;
    });
  }

  protected load() {
    this.failed.set(false);
    this.emojis.load().then(() => { const most = this.emojis.oftenOf(2 * across); this.often.set(most.slice(0, Math.max(across, most.length - (most.length % across)))); this.ready.set(true); }, () => this.failed.set(true));
  }

  // Two thousand buttons are a third of a second on a slow phone: the groups in sight are made at once, and each other in a frame of its own.
  private draw(list: HTMLElement, sections: Section[], _tone: number) {
    let n = 0;
    const later: (() => void)[] = [], next = () => { if (this.making === later && later.length) { later.shift()!(); requestAnimationFrame(next); } };
    this.making = later;
    list.replaceChildren(...sections.map((s, i) => {
      const box = document.createElement('section'), grid = document.createElement('div');
      if (s.label) { const head = document.createElement('h3'); head.textContent = s.label; box.append(head); }
      box.dataset['key'] = s.key;
      box.style.setProperty('--n', String(s.smiles.length));
      const from = n;
      n += s.smiles.length;
      const fill = () => grid.append(...s.smiles.map((smile, i) => {
        const one = document.createElement('button');
        one.type = 'button';
        one.tabIndex = -1;
        one.id = `${this.id}-${from + i}`;
        one.setAttribute('role', 'option');
        one.ariaLabel = one.title = smile.label;
        one.append(smile.own ? pictured(smile.own) : this.emojis.put(smile));
        return one;
      }));
      if (i < 2) fill(); else later.push(fill);
      box.append(grid);
      return box;
    }));
    requestAnimationFrame(next);
  }
  private making?: unknown;

  protected async search(typed: string) {
    const q = typed.trim();
    if (!q) { this.words.set(''); return this.on.set(-1); }
    const found = await this.emojis.find(q, 90);
    this.found.set(found);
    this.words.set(q);
    this.on.set(found.length ? 0 : -1);
  }

  private moved = false;
  private option(i: number) { return document.getElementById(`${this.id}-${i}`); }
  private move(to: number) { if (to >= 0 && to < this.shown().length) { this.moved = true; this.on.set(to); } }
  // The nearest in the next row, whichever group that is of.
  private beside(by: 1 | -1) {
    const from = this.option(this.on())?.getBoundingClientRect();
    if (!from) return by > 0 ? 0 : -1;
    let best = -1, far = Infinity, row: number | undefined;
    for (let i = this.on() + by, at; (at = this.option(i)?.getBoundingClientRect()); i += by) {
      if (Math.abs(at.top - from.top) < 4) continue;
      if (Math.abs((row ??= at.top) - at.top) > 4) break;
      if (Math.abs(at.left - from.left) < far) { best = i; far = Math.abs(at.left - from.left); }
    }
    return best;
  }

  protected key(e: KeyboardEvent) {
    const to = { ArrowRight: () => this.on() + 1, ArrowLeft: () => this.on() - 1, ArrowDown: () => this.beside(1), ArrowUp: () => this.beside(-1) }[e.key];
    if (e.key === 'Enter') { e.preventDefault(); if (this.chosen()) this.pick(this.chosen()!); }
    // The letters keep the arrows to the side until one of the faces is chosen.
    if (!to || (this.on() < 0 && e.key !== 'ArrowDown')) return;
    e.preventDefault();
    e.stopPropagation();
    this.move(to());
  }

  private smileOf(e: Event) { const at = (e.target as HTMLElement).closest<HTMLElement>('[role=option]'); return at ? Number(at.id.slice(this.id.length + 1)) : -1; }
  // What comes under a hand that rests isn't chosen by it.
  protected over(e: PointerEvent) { const i = this.smileOf(e); if (i >= 0 && e.pointerType === 'mouse' && (e.movementX || e.movementY)) this.on.set(i); }
  protected pressed(e: Event) { const i = this.smileOf(e); if (i >= 0) this.pick(this.shown()[i]); }
  private pick(s: Smile) { this.emojis.use(s.is); this.picked.emit(this.emojis.put(s)); }

  private gone = false;
  protected go(key: string) { const list = this.list()!.nativeElement, was = list.scrollTop; list.scrollTop = list.querySelector<HTMLElement>(`[data-key=${key}]`)!.offsetTop; this.gone = list.scrollTop !== was; this.at.set(key); }
  protected scrolled() {
    // The last group may be too short to come to the top.
    if (this.gone || this.words()) return void (this.gone = false);
    const list = this.list()!.nativeElement, past = [...list.children].filter(s => (s as HTMLElement).offsetTop <= list.scrollTop + 8) as HTMLElement[];
    if (past.length) this.at.set(past.at(-1)!.dataset['key']!);
  }
  protected typedAs(s: Smile) { return s.names.slice(0, 3).map(n => `:${n}:`).join(' '); }
}
