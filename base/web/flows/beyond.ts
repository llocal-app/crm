import { Component, computed, inject, input, resource, signal } from '@angular/core';
import { linkedApps, sentence } from '../api';
import { t } from '../i18n';
import { LinkedApi, Tool } from '../linked/api';
import { Info, Late } from '../marks/marks';
import type { FlowStep } from './step';
import { FlowValues } from './values';

type Arg = NonNullable<Tool['args']>[number];
interface Given { name: string; type: string; value: string }

/** Do in another app: which of a linked app's tools, and what of the record goes to each of its arguments. */
@Component({
  selector: 'app-flow-beyond',
  imports: [FlowValues, Info, Late],
  host: { style: 'display:contents' },
  template: `
    @let f = at();
    @let s = f.step();
    @if (apps().length > 1 || f.bad('app')) {
      <div class="field"><label [for]="f.id + 'ap'">{{ t('flow.step.app', 'App') }}</label><select [id]="f.id + 'ap'" [class.invalid]="!!f.bad('app')" (change)="f.patch({ app: $any($event.target).value, tool: '', title: '', args: [] })"><option value="">{{ t('in.choose', 'Choose') }}</option>@for (a of apps(); track a.slug) {<option [value]="a.slug" [selected]="slug() === a.slug">{{ a.name }}</option>}</select>@if (f.bad('app'); as e) {<app-late>{{ e.text }}</app-late>}</div>
    }
    <div class="field"><label [for]="f.id + 'tl'">{{ t('flow.step.do', 'Do') }}</label>
      <select [id]="f.id + 'tl'" [class.invalid]="!!f.bad('tool')" (change)="choose($any($event.target).value)">
        <option value="">{{ s['tool'] && !tools.hasValue() ? s['title'] : t('in.choose', 'Choose') }}</option>
        @for (x of tools.value(); track x.name) {<option [value]="x.name" [selected]="s['tool'] === x.name">{{ x.title }}</option>}
      </select>
      @if (f.bad('tool'); as e) {<app-late>{{ e.text }}</app-late>}
      @if (tools.error()) {<app-late>{{ t('flow.step.no_tools', 'That app didn’t say what it lets a flow do. Try again in a moment.') }}</app-late>}
    </div>
    @for (a of shown(); track a.name) {
      <div class="field"><label [for]="f.id + a.name">{{ worded(a.name) }}@if (a.about) {<app-info [text]="a.about" />}</label>
        <span class="fs-inp"><textarea #v rows="1" [id]="f.id + a.name" [value]="given(a.name)?.value ?? ''" [class.invalid]="!!f.bad('args.' + a.name)" (input)="put(a, v.value)"></textarea><app-flow-values [into]="v" [row]="f.row()" /></span>
        @if (f.bad('args.' + a.name); as e) {<app-late>{{ e.text }}</app-late>}</div>
    }
    @if (rest().length) {<select class="fs-more" [attr.aria-label]="t('flow.step.more_args', 'More fields')" #m (change)="more.set([...more(), m.value]); m.value = ''"><option value="">{{ t('flow.step.more_args', 'More fields') }}</option>@for (a of rest(); track a.name) {<option [value]="a.name">{{ worded(a.name) }}</option>}</select>}
    <p class="meta">{{ t('flow.beyond_how', 'The {app} does it with nobody there, as the other app allows.') }}</p>
  `,
})
export class FlowBeyond {
  readonly at = input.required<FlowStep>();
  private readonly linked = inject(LinkedApi);
  protected readonly t = t;
  protected readonly apps = linkedApps;
  protected readonly more = signal<string[]>([]);
  protected readonly slug = computed<string>(() => this.at().step()['app'] || (this.apps().length === 1 ? this.apps()[0].slug : ''));
  protected readonly tools = resource({ params: () => this.slug() || undefined, loader: ({ params }) => this.linked.tools(params) });
  private readonly tool = resource({ params: () => (this.slug() && this.at().step()['tool'] ? { app: this.slug(), tool: this.at().step()['tool'] as string } : undefined), loader: ({ params }) => this.linked.tools(params.app, params.tool) });
  private readonly args = computed<Arg[]>(() => (this.tool.hasValue() ? this.tool.value()[0]?.args : undefined) ?? this.all().map(g => ({ name: g.name, type: g.type })));
  private readonly wanted = (a: Arg) => !!a.is_needed || !!this.given(a.name) || this.more().includes(a.name);
  protected readonly shown = computed(() => this.args().filter(this.wanted));
  protected readonly rest = computed(() => this.args().filter(a => !this.wanted(a)));

  private all(): Given[] { return this.at().step()['args'] ?? []; }
  protected given(name: string) { return this.all().find(g => g.name === name); }
  protected worded(name: string) { const said = name.replace(/_/g, ' '); return sentence(said.charAt(0).toUpperCase() + said.slice(1)); }
  protected choose(tool: string) { this.more.set([]); this.at().patch({ app: this.slug(), tool, title: this.tools.value()?.find(x => x.name === tool)?.title ?? '', args: [] }); }
  protected put(a: Arg, value: string) {
    const all = this.all().filter(g => g.name !== a.name);
    this.at().patch({ args: value ? [...all, { name: a.name, type: a.type, value }] : all });
    if (!value) this.more.set([...this.more(), a.name]);
  }
}
