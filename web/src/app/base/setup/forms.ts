import { Component, computed, inject, input, signal } from '@angular/core';
import { Api, Field, refusal } from '../api';
import { plural } from '../format';
import { Face, Glyph, Info, Tile } from '../marks/marks';
import { Pop } from '../marks/pop';
import { AccessSettings, SetupApi, WebForm } from './api';
import { Toasts, quote } from '../../ui';

const asks = ['text', 'long_text', 'email', 'phone', 'url', 'number', 'currency', 'percent', 'date', 'checkbox', 'picklist', 'multi_picklist'];
const inputs: Record<string, string> = { email: 'email', phone: 'tel', url: 'url', number: 'number', currency: 'number', percent: 'number', date: 'date' };

/** A form as its visitor will see it: the page the server sends, drawn from what is on the screen now. A picture: nothing in it can be pressed. */
@Component({
  selector: 'app-form-view',
  host: { class: 'fv', role: 'img', '[attr.aria-label]': '"The form as its visitor will see it: " + asked()', '[attr.inert]': '""' },
  template: `
    @for (x of form().fields; track x.field) {
      @let f = field(x.field);
      <label>{{ x.label }}@if (x.required) { *}
        @if (f?.type === 'long_text') {<textarea rows="3" tabindex="-1"></textarea>}
        @else if (f?.values?.length) {<select tabindex="-1"><option></option></select>}
        @else if (f?.type === 'checkbox') {<input type="checkbox" tabindex="-1" />}
        @else {<input [type]="inputs[f?.type ?? ''] ?? 'text'" tabindex="-1" />}
      </label>
    } @empty {
      <p class="fv-none">Nothing asked yet</p>
    }
    @if (form().consent_text) {<label class="fv-tick"><input type="checkbox" tabindex="-1" /> {{ form().consent_text }}</label>}
    <span class="fv-send">Send</span>
  `,
})
export class FormView {
  readonly form = input.required<WebForm>();
  private readonly api = inject(Api);
  protected readonly inputs = inputs;
  protected readonly asked = computed(() => this.form().fields.map(f => f.label).join(', ') || 'nothing yet');
  protected field(name: string) { return this.api.field(this.form().object, name); }
}

/**
 * Forms on the company's own site: each makes a lead or a case from what is sent. A form is
 * edited beside itself as its visitor will see it, which follows every change; its link and
 * the code that puts it on a page are each one press to copy.
 */
@Component({
  selector: 'app-setup-forms',
  imports: [Face, FormView, Glyph, Info, Pop, Tile],
  template: `
    <header class="su-head"><h1>Forms</h1><app-info text="A form on your site makes a lead or a case from what people send, or matches one with the same email. It has a hidden field and a limit per address against spam, and no outside captcha." /><span class="grow"></span>
      @if (!editing() && forms()?.length) {<button type="button" class="btn primary" (click)="start()"><app-i m="add" [s]="18" />New form</button>}
    </header>
    @if (editing(); as f) {
      <div class="seg fm-tabs only-phone" role="tablist" aria-label="Form"><button type="button" role="tab" [attr.aria-selected]="!previewing()" [class.on]="!previewing()" (click)="previewing.set(false)">Edit</button><button type="button" role="tab" [attr.aria-selected]="previewing()" [class.on]="previewing()" (click)="previewing.set(true)">Preview</button></div>
      <div class="fm" [class.previewing]="previewing()">
        <form class="card formf" (submit)="$event.preventDefault(); save()">
          <div class="field"><label for="fm-n">Name</label><input id="fm-n" [value]="f.name" placeholder="Talk to us" (input)="set({ name: $any($event.target).value })" /></div>
          <div class="field"><span class="field-label">Makes a</span>
            <div class="seg" role="radiogroup" aria-label="Makes a">@for (o of ['lead', 'case']; track o) {<button type="button" role="radio" [attr.aria-checked]="f.object === o" [class.on]="f.object === o" (click)="set({ object: o, fields: asked(o) })"><app-tile [object]="o" size="xs" />{{ api.object(o)?.label }}</button>}</div>
          </div>
          <div class="field"><span class="field-label ff-h"><span class="grow">Asks for</span>@if (f.fields.length) {<span>Required</span>}</span>
            <ol class="ff">@for (x of f.fields; track x.field; let i = $index) {<li draggable="true" (dragstart)="drag = i" (dragover)="$event.preventDefault()" (drop)="drop(i)">
              <button type="button" class="vgrip" [attr.aria-label]="'Move ' + label(x.field) + ' with the arrow keys'" (keydown)="moveKey($event, i)"><app-i m="drag" [s]="14" /></button>
              <span class="grow">{{ label(x.field) }}</span>
              <input type="checkbox" role="switch" class="swi" [checked]="x.required" [attr.aria-label]="label(x.field) + ' is required'" (change)="req(i, $any($event.target).checked)" />
              <button type="button" class="btn quiet sm icon" [attr.aria-label]="'Stop asking for ' + label(x.field)" (click)="set({ fields: f.fields.filter((_, j) => j !== i) })"><app-i m="close" [s]="14" [b]="true" /></button></li>}
              @if (offer().length) {<li class="ff-add"><button type="button" #ab aria-haspopup="menu" (click)="adder.toggle(ab)"><app-i m="add" [s]="14" [b]="true" />Field</button></li>}
            </ol>
            <app-pop #adder role="menu" [label]="'Ask for'">@for (x of offer(); track x.name) {<button type="button" role="menuitem" (click)="set({ fields: [...f.fields, ask(x)] })">{{ x.label }}</button>}</app-pop>
          </div>
          @if (!api.cat()?.alone) {
            <div class="field"><span class="field-label">Goes to<app-info text="Who gets each lead or case the form makes: a person, or the members of a team in turn." /></span>
              <p class="fm-own">@if (f.owner_team_id) {<button type="button" class="chip" #ob aria-haspopup="menu" [attr.aria-label]="'Goes to ' + teamName(f.owner_team_id) + ', in turn. Press to change'" (click)="owners.toggle(ob)"><app-face [name]="teamName(f.owner_team_id)" size="sm" [team]="true" />{{ teamName(f.owner_team_id) }}</button><span class="meta">in turn</span>}
                @else {<button type="button" class="chip" #ob aria-haspopup="menu" [attr.aria-label]="'Goes to ' + personName(f.owner_id) + '. Press to change'" (click)="owners.toggle(ob)"><app-face [name]="personName(f.owner_id)" size="sm" />{{ personName(f.owner_id) }}</button>}</p>
              <app-pop #owners role="menu" [label]="'Goes to'">
                @for (t of access()?.teams ?? []; track t.id) {<button type="button" role="menuitem" (click)="set({ owner_team_id: t.id, owner_id: null }); owners.close()"><app-face [name]="t.name" size="sm" [team]="true" />{{ t.name }}, in turn</button>}
                @if (access()?.teams?.length) {<hr />}
                @for (p of access()?.people ?? []; track p.id) {<button type="button" role="menuitem" (click)="set({ owner_id: p.id, owner_team_id: null }); owners.close()"><app-face [name]="p.name" size="sm" />{{ p.name }}</button>}
              </app-pop>
            </div>
          }
          <div class="field"><label for="fm-c">Consent line<app-info text="Shown beside a tick box; what each sender agreed to is kept with what they sent." /></label><input id="fm-c" [value]="f.consent_text" placeholder="None" (input)="set({ consent_text: $any($event.target).value })" /></div>
          <div class="field"><label for="fm-t">After sending</label><input id="fm-t" [value]="f.thanks_text" placeholder="Thanks. We’ll be in touch." (input)="set({ thanks_text: $any($event.target).value })" /></div>
          @if (problem()) {<p class="form-error" role="alert"><app-i m="late" [s]="18" />{{ problem() }}</p>}
          <div class="nf3-f"><button type="button" class="btn quiet" (click)="editing.set(undefined)">Cancel</button><button class="btn primary" [disabled]="!f.name.trim() || !f.fields.length">Save form</button></div>
        </form>
        <section class="fm-prev" aria-label="Preview">
          <div class="fm-win">
            <p class="fm-bar"><i></i><i></i><i></i><span><app-i m="web" [s]="14" />{{ f.link ? f.link.replace('https://', '').replace('http://', '') : 'Your site' }}</span></p>
            <app-form-view [form]="f" />
          </div>
          @if (f.link) {
            <div class="fm-copy"><button type="button" class="btn sm" (click)="copy(f.link!, 'link')"><app-i m="link" [s]="16" />Copy link</button><button type="button" class="btn sm" (click)="copy(f.snippet!, 'code')"><app-i m="copy" [s]="16" />Copy embed code</button></div>
          }
        </section>
      </div>
    } @else if (failed()) {
      <div class="state" role="alert"><span class="lg"><app-i m="failed" [s]="24" /></span><h2>Forms didn’t load</h2><p>{{ failed() }}</p><button type="button" class="btn" (click)="load()"><app-i m="refresh" [s]="18" />Try again</button></div>
    } @else if (!forms()) {
      <ul class="formsl" role="status" aria-label="Loading">@for (r of [0, 1]; track r) {<li class="card"><div class="fl-mini bone"><span class="skel" style="width:50%"></span><span class="skel" style="width:100%;height:22px"></span><span class="skel" style="width:40%"></span><span class="skel" style="width:100%;height:22px"></span></div><div class="fl-b"><span class="skel" style="width:50%;height:14px"></span></div></li>}</ul>
    } @else if (!forms()!.length) {
      <div class="state"><span class="lg"><app-i m="web" [s]="24" /></span><h2>No forms yet</h2><p>A form on your site makes a lead or a case from what people send.</p><button type="button" class="btn primary" (click)="start()">New form</button></div>
    } @else {
      <ul class="formsl">
        @for (f of forms(); track f.id) {
          <li class="card" [class.off]="!f.is_active">
            <button type="button" class="fl-mini" [class.long]="f.fields.length + (f.consent_text ? 1 : 0) > 2" [attr.aria-label]="'Edit ' + f.name" (click)="start(f)"><app-form-view [form]="f" /></button>
            <div class="fl-b">
              <div class="fl-h"><app-tile [object]="f.object" size="sm" /><button type="button" class="fl-n" (click)="start(f)"><b>{{ f.name }}</b><span class="meta">{{ plural(f.fields.length, 'field') }}</span></button>
                <label class="pp-on"><input type="checkbox" role="switch" class="swi" [checked]="f.is_active" [attr.aria-label]="f.name + ' is on'" (change)="onOff(f, $any($event.target).checked)" /><span>{{ f.is_active ? 'On' : 'Off' }}</span></label></div>
              <div class="fm-copy"><button type="button" class="btn sm" (click)="copy(f.link!, 'link')"><app-i m="link" [s]="16" />Copy link</button><button type="button" class="btn sm" (click)="copy(f.snippet!, 'code')"><app-i m="copy" [s]="16" />Copy embed code</button></div>
            </div>
          </li>
        }
      </ul>
    }
  `,
})
export class SetupForms {
  protected readonly api = inject(Api);
  private readonly setup = inject(SetupApi);
  private readonly toasts = inject(Toasts);
  protected readonly plural = plural;
  protected readonly forms = signal<WebForm[] | undefined>(undefined);
  /** The people and teams a form's records may go to. */
  protected readonly access = signal<AccessSettings | undefined>(undefined);
  protected readonly editing = signal<WebForm | undefined>(undefined);
  protected readonly previewing = signal(false);
  protected readonly failed = signal('');
  protected readonly problem = signal('');
  protected drag = -1;
  protected readonly offer = computed(() => {
    const f = this.editing();
    return (this.api.object(f?.object ?? '')?.fields ?? []).filter(x => asks.includes(x.type) && !x.is_read_only && !f!.fields.some(y => y.field === x.name));
  });

  constructor() {
    if (this.api.browser) this.load();
  }
  protected async load() {
    this.failed.set('');
    this.setup.access().then(a => this.access.set(a), () => {});
    try {
      this.forms.set(await this.setup.forms());
    } catch (e) {
      this.failed.set(refusal(e).lines[0].text);
    }
  }
  protected personName(id?: number | null) { return this.access()?.people.find(p => p.id === id)?.name ?? this.api.people().get(id ?? 0) ?? 'Whoever saves it'; }
  protected teamName(id: number) { return this.access()?.teams.find(t => t.id === id)?.name ?? 'A team'; }
  protected label(field: string) { return this.api.field(this.editing()!.object, field)?.label ?? field; }
  protected start(f?: WebForm) {
    this.problem.set('');
    this.previewing.set(false);
    this.editing.set(f ? structuredClone(f) : { name: '', slug: '', object: 'lead', fields: this.asked('lead'), consent_text: '', thanks_text: '', campaign_id: null, owner_id: this.api.me()?.id ?? null, is_active: true });
  }
  /** A field as a form asks it: required where the record needs it, and an email always, since a sender is matched and answered by it. */
  protected ask(x: Field) { return { field: x.name, label: x.label, required: !!x.is_required || x.type === 'email' }; }
  /** What a new form asks first: what its record needs, and the sender's email. */
  protected asked(object: string) { return (this.api.object(object)?.fields ?? []).filter(x => asks.includes(x.type) && !x.is_read_only && (x.is_required || x.type === 'email')).map(x => this.ask(x)); }
  protected set(patch: Partial<WebForm>) { this.editing.update(f => ({ ...f!, ...patch })); this.problem.set(''); }
  protected req(i: number, on: boolean) { this.set({ fields: this.editing()!.fields.map((x, j) => (j === i ? { ...x, required: on } : x)) }); }
  protected drop(to: number) {
    const from = this.drag, fields = [...this.editing()!.fields];
    this.drag = -1;
    if (from < 0 || from === to) return;
    fields.splice(to, 0, fields.splice(from, 1)[0]);
    this.set({ fields });
  }
  protected moveKey(e: KeyboardEvent, i: number) {
    const to = e.key === 'ArrowUp' ? i - 1 : e.key === 'ArrowDown' ? i + 1 : -1;
    if (to < 0 || to >= this.editing()!.fields.length) return;
    e.preventDefault();
    this.drag = i;
    this.drop(to);
    setTimeout(() => document.querySelectorAll<HTMLElement>('.ff .vgrip')[to]?.focus());
  }
  protected async save() {
    try {
      const f = this.editing()!;
      await this.setup.saveForm({ ...f, slug: f.id ? f.slug : '' });
      this.editing.set(undefined);
      this.toasts.show(`Saved ${quote(f.name)}`);
      await this.load();
    } catch (e) {
      this.problem.set(refusal(e).lines[0].text);
    }
  }
  protected async onOff(f: WebForm, on: boolean) {
    try {
      await this.setup.saveForm({ ...f, is_active: on });
      await this.load();
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    }
  }
  protected async copy(text: string, what: string) {
    await navigator.clipboard.writeText(text);
    this.toasts.show(`Copied the ${what}`);
  }
}
