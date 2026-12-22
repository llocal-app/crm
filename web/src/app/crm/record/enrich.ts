import { Component, ViewEncapsulation, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Api } from '../../base/api';
import { when } from '../../base/format';
import { t } from '../../base/i18n';
import { Agent, Glyph } from '../../base/marks/marks';
import { Pop } from '../../base/marks/pop';
import type { Doing, RecordView } from '../../base/record/kind';
import { AgentValue, EnrichApi, pageName } from '../../enrich-api';
import { Toasts } from '../../ui';

export class Filled {
  private readonly toasts = inject(Toasts);
  private readonly values = signal(new Map<string, AgentValue>());

  constructor(private readonly page: RecordView, private readonly company: () => string) {
    const enrich = inject(EnrichApi);
    effect(() => {
      const id = page.rec()?.['id'];
      if (id) untracked(async () => this.values.set(new Map((await enrich.filled(page.object(), id)).map(a => [a.field, a]))));
    });
  }
  of(field: string) { return this.values().get(field); }
  spark(field: string) { return this.of(field) && Spark; }
  doing(): Doing { return { glyph: 'agent', word: t('record.enrich', 'Fill in company data with your agent'), run: () => this.copy() }; }

  private copy() {
    const crm = location.origin, line = t('agent.line.enrich_one', 'Use the skill at {skill} to fill in the empty company fields of {name} ({link}) in the CRM at {crm}, from public pages.',
      { skill: `${crm}/skills/crm-enrich-companies`, name: this.company(), link: `${crm}/o/${this.page.object()}/${this.page.rec()!['id']}`, crm });
    navigator.clipboard.writeText(line).then(() => this.toasts.show(t('agent.copied', 'Copied. Paste it into your AI agent.')));
  }
}

@Component({
  selector: 'app-filled-spark',
  encapsulation: ViewEncapsulation.None,
  styles: `
.ab-agv{display:inline-grid;place-items:center;flex:none;width:22px;height:22px;margin-inline-start:2px;border-radius:7px;color:var(--ink-mute);cursor:pointer;vertical-align:middle}
@media (hover:hover){.ab-agv:hover{background:var(--wash);color:var(--ink)}}
@media (pointer:coarse){.ab-agv{width:36px;height:36px}}
.ab-agp{max-inline-size:min(340px,calc(100vw - 24px))}
.ab-agh{display:flex;align-items:center;gap:10px;margin:0}
.ab-agh>span{display:grid;gap:2px;min-width:0}
.ab-agc{margin:8px 0 0}
.ab-ags{display:grid;gap:2px;margin:10px 0 0;padding:0;list-style:none}
.ab-agl{display:flex;align-items:center;gap:8px;min-height:36px;padding:0 8px;border-radius:9px;color:var(--ink);text-decoration:none;overflow-wrap:anywhere}
.ab-agl app-i{flex:none;color:var(--ink-mute)}
@media (hover:hover){.ab-agl:hover{background:var(--wash);color:var(--accent-ink)}}`,
  imports: [Agent, Glyph, Pop, RouterLink],
  host: { style: 'display:contents' },
  template: `
    @if (kind().filled.of(field()); as a) {
      <button type="button" class="ab-agv" #av [attr.aria-label]="t('about.filled_by', 'Filled by {agent}: where it came from', { agent: a.through ?? '' })" (click)="$event.stopPropagation(); pop.toggle(av)" (dblclick)="$event.stopPropagation()"><app-agent [mini]="true" /></button>
      <app-pop #pop look="pop ab-agp" [role]="'dialog'" [label]="t('about.filled_from', 'Where this came from')" align="right">
        <p class="ab-agh"><app-agent /><span><b>{{ t('about.filled_by_agent', 'Filled by {agent}', { agent: a.through ?? '' }) }}</b><span class="meta">{{ api.cat()?.alone || !a['user_id.name'] ? when(a.at) : t('about.filled_for', 'For {who} · {when}', { who: a['user_id.name'], when: when(a.at) }) }}</span></span></p>
        @if (a['decided_by.name']; as who) {<p class="meta ab-agc">{{ t('enrich.chose', '{name} chose this company', { name: who }) }}</p>}
        @if (a.sources.length) {<ul class="ab-ags">@for (s of a.sources; track s) {<li><a class="ab-agl" [href]="s" target="_blank" rel="noopener noreferrer"><app-i m="out" [s]="14" /><span>{{ pageName(s) }}</span></a></li>}</ul>}
        <div class="pop-f"><a class="btn sm" [routerLink]="['/company-data', a.run]" (click)="pop.close()">{{ t('about.see_run', 'See the run') }}</a></div>
      </app-pop>
    }
  `,
})
export class Spark {
  readonly kind = input.required<{ filled: Filled }>();
  readonly field = input.required<string>();
  protected readonly api = inject(Api);
  protected readonly t = t;
  protected readonly when = when;
  protected readonly pageName = pageName;
}
