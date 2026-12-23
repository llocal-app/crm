import { Component, computed, input, output, signal } from '@angular/core';
import { t } from '../i18n';
import { Gadget, Kind, Saved, own } from '../reports/api';
import { Mini } from '../plots/mini';
import { gadgetKind } from './kind';

@Component({
  selector: 'app-gallery',
  imports: [Mini],
  template: `
    <input class="in" autofocus [placeholder]="t('gadget.find', 'Find a gadget or a report')" [attr.aria-label]="t('gadget.find', 'Find a gadget or a report')" #q (input)="typed.set(q.value)" />
    @for (g of groups(); track g.name) {
      <section [attr.aria-label]="g.name"><h3>{{ g.name }}</h3>
        <div class="gl-grid">@for (x of g.of; track $index) {<button type="button" class="gl" [title]="x.about" (click)="x.pick()"><app-mini [kind]="x.picture" [object]="x.object" /><b>{{ x.title }}</b></button>}</div></section>
    }
    @if (!groups().length) {<p class="meta">{{ t('input.none', 'No match') }}</p>}
  `,
})
export class Gallery {
  readonly gadgets = input.required<Gadget[]>();
  readonly kinds = input.required<Kind[]>();
  readonly reports = input.required<Saved[]>();
  readonly pictured = input.required<(r: Saved) => string>();
  readonly gadget = output<Gadget>();
  readonly kind = output<Kind>();
  readonly report = output<Saved>();
  protected readonly t = t;
  protected readonly typed = signal('');
  protected readonly groups = computed(() => {
    const q = this.typed().trim().toLowerCase(), found = <T extends { title: string }>(of: T[]) => of.filter(x => x.title.toLowerCase().includes(q));
    return [
      { name: t('gadget.gadgets', 'Gadgets'), of: found(this.gadgets().filter(g => g.name !== 'report' && gadgetKind(g.name)).map(g => ({ title: g.title, about: g.about, object: '', picture: gadgetKind(g.name)?.picture ?? g.name, pick: () => this.gadget.emit(g) }))) },
      { name: t('gadget.charts', 'Charts'), of: found(this.kinds().map(k => ({ title: k.title, about: k.about, object: k.object, picture: own(k.object)?.pictures?.[k.name] ?? k.chart, pick: () => this.kind.emit(k) }))) },
      { name: t('gadget.saved', 'Saved reports'), of: found(this.reports().map(r => ({ title: r.name, about: r.folder, object: r.object, picture: this.pictured()(r), pick: () => this.report.emit(r) }))) },
    ].filter(g => g.of.length);
  });
}
