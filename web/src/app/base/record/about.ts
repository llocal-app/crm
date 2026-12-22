import { NgTemplateOutlet } from '@angular/common';
import { Component, ElementRef, Injector, afterNextRender, computed, effect, inject, input, output, signal, untracked, ViewEncapsulation } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Api, Field, Rec, Tag, refusal } from '../api';
import { FileInfo, RecordApi, RelatedList } from './api';
import { BytesPipe, Toasts, quote } from '../../ui';
import { t } from '../i18n';
import { lower, when } from '../format';
import { Talking } from '../talk/timeline';
import { freshFields } from './fresh';
import { InputOf } from '../form/input';
import { Lines } from '../../crm/lines';
import { Add, Agent, Count, Face, FileMark, Glyph, Hidden, Info, Late, Meaning, StageMark, Status, Tile } from '../marks/marks';
import { Pop } from '../marks/pop';
import { AgentValue, EnrichApi, pageName } from '../../enrich-api';
import { Shell } from '../shell/shell';
import { AccountSummary, SalesApi } from '../../sales-api';
import { summary } from '../list/table';
import { ValueOf } from '../list/value';

/** "Decision Maker" as "Decision maker": a picklist's words as every screen writes words. */
export const sentence = (s: unknown) => String(s ?? '').split(' ').map((w, i) => (i && /^[A-Z][a-z]+$/.test(w) ? w.toLowerCase() : w)).join(' ');
/** What a person does in a deal, in a word: "Decides" for a Decision Maker. A role with no word of its own is said as written. */
const roles: Record<string, string> = { 'Decision Maker': 'Decides', Evaluator: 'Evaluates', 'Economic Buyer': 'Pays', Influencer: 'Influences', 'Executive Sponsor': 'Sponsors', 'Business User': 'Uses it', 'Technical Buyer': 'Checks the tech' };
/** A record known by a number is called by it as people say it: "#2". */
export const numbered = (n: unknown) => '#' + String(n ?? '').replace(/^0+(?=\d)/, '');

interface List { key: string; object: string; field: string; label: string; count: number; records: Rec[]; sum?: number; all?: boolean; of?: Rec; closed?: { count: number; records: Rec[] } }

/**
 * The quiet rest of a record, beside what happened: what it is, a row a field (its name,
 * quiet, then its value) and the description as prose, each changed where it stands; then
 * who and what belong to it; its files, tags and followers. What is empty is a plus and its
 * name. "All fields" opens the rest in the same rows, section by section.
 *
 *   <app-about object="opportunity" [rec]="rec" [related]="lists" [head]="shownAbove" (saved)="rec.set($event)" />
 */
@Component({
  selector: 'app-about',
  encapsulation: ViewEncapsulation.None,
  styles: `/* Someone else's change, waiting for the person's choice. */
.fe-c{display:grid;gap:10px;margin-top:8px;padding:10px 12px;border-radius:12px;background:var(--warn-wash)}
.fe-v{display:grid;grid-template-columns:auto minmax(0,1fr);align-items:baseline;gap:6px 12px;margin:0}
.fe-v dt{color:var(--ink-mute);font-size:var(--m);font-weight:var(--weight-strong)}
.fe-v dd{display:flex;flex-wrap:wrap;align-items:center;gap:4px 8px;min-width:0;margin:0;overflow-wrap:anywhere}
.fe-v dd b{font-weight:var(--weight-strong)}
.fe-v .meta{display:inline-flex;align-items:center;gap:6px}
.fe-b{display:flex;gap:6px}
/* A value an agent filled: its spark, and what a press on it opens. */
.ab-agv{display:inline-grid;place-items:center;flex:none;width:22px;height:22px;margin-inline-start:2px;border-radius:7px;color:var(--ink-mute);cursor:pointer;vertical-align:middle}
@media (hover:hover){.ab-agv:hover{background:var(--wash);color:var(--ink)}}
@media (pointer:coarse){.ab-agv{width:36px;height:36px}}
.ab-agp{max-inline-size:min(340px,calc(100vw - 24px))}
.ab-agh{display:flex;align-items:center;gap:10px;margin:0}
.ab-agh>span{display:grid;gap:2px;min-width:0}
.ab-agc{margin:8px 0 0}
.ab-ags{display:grid;gap:2px;margin:10px 0 0;padding:0;list-style:none}
.ab-ags a{display:flex;align-items:center;gap:8px;min-height:36px;padding:0 8px;border-radius:9px;color:var(--ink);text-decoration:none;overflow-wrap:anywhere}
.ab-ags a app-i{flex:none;color:var(--ink-mute)}
@media (hover:hover){.ab-ags a:hover{background:var(--wash);color:var(--accent-ink)}}`,
  imports: [Add, Agent, BytesPipe, Count, Face, FileMark, Glyph, Hidden, Info, InputOf, Late, Lines, NgTemplateOutlet, Pop, RouterLink, StageMark, Status, Tile, ValueOf],
  host: { class: 'about' },
  template: `
    @let r = rec();
    @let ob = o();
    @if (sections().length || tags().length || followers().length) {
      <section class="card ab" aria-label="Details">
        @if (!all()) {
          @if (facts().length) {
            <dl class="fl">@for (f of facts(); track f.name) {<ng-container *ngTemplateOutlet="row; context: { $implicit: f }" />}</dl>
          }
          @for (f of prose(); track f.name) {
            @if (editing() === f.name) {
              <div class="fact-e"><label [for]="'e-' + f.name">{{ f.label }}</label><ng-container *ngTemplateOutlet="ed; context: { $implicit: f }" /></div>
            } @else {
              <p class="ab-p" [class.can]="can(f)" [title]="f.label" (dblclick)="dbl(f)" (click)="tap(f)"><app-value [object]="ob.name" [field]="f" [rec]="r" [long]="true" /><ng-container *ngTemplateOutlet="byAgent; context: { $implicit: f }" />@if (can(f)) {<button type="button" class="pen" [attr.aria-label]="'Edit ' + lower(f.label)" (click)="edit(f)"><app-i m="edit" [s]="12" [b]="true" /></button>}</p>
            }
          }
          @if (offering().length || editingAdd()) {
            <div class="adds">
              @for (f of offering(); track f.name) {
                @if (editing() === f.name) {
                  <div class="fact-e"><label [for]="'e-' + f.name">{{ f.label }}</label><ng-container *ngTemplateOutlet="ed; context: { $implicit: f }" /></div>
                } @else {
                  <button type="button" class="addb" (click)="edit(f)"><app-add>{{ f.label }}</app-add></button>
                }
              }
            </div>
          }
        } @else {
          @for (sec of sections(); track sec.label) {
            @if (shown(sec.fields).length || unfolded().has(sec.label)) {
              <h3 class="fl-h">{{ sec.label }}</h3>
              <dl class="fl">@for (f of shown(sec.fields); track f.name) {<ng-container *ngTemplateOutlet="row; context: { $implicit: f, sec: sec.label }" />}</dl>
              @if (lacking(sec.fields).length) {
                <div class="adds">@for (f of lacking(sec.fields); track f.name) {<button type="button" class="addb" (click)="edit(f)"><app-add>{{ f.label }}</app-add></button>}</div>
              }
            } @else {
              <div class="adds"><button type="button" class="addb" (click)="unfold(sec.label)"><app-add>{{ sec.label }}</app-add></button></div>
            }
          }
        }
        @if (domains(); as ds) {
          <div class="ab-dm" role="group" aria-label="Domains">
            @for (d of ds; track d) {<span class="chip tagc"><app-i m="web" [s]="14" />{{ d }}@if (may()) {<button type="button" [attr.aria-label]="'Remove the domain ' + d" (click)="setDomains(ds, d)"><app-i m="remove" [s]="12" [b]="true" /></button>}</span>}
            @if (may()) {
              @if (addingDomain()) {
                <input class="chip chipin" #dm aria-label="Domain" placeholder="acme.com" autocomplete="off" (keydown.enter)="setDomains(ds, '', dm.value); dm.value = ''" (keydown.escape)="$event.stopPropagation(); addingDomain.set(false)" (blur)="setDomains(ds, '', dm.value); addingDomain.set(false)" />
              } @else {
                <span class="ab-dma"><button type="button" class="addb" (click)="startDomain()"><app-add>Domain</app-add></button><app-info text="Mail from these domains is matched to this account, a lead at one is offered it on Convert, and the duplicate check reads them." /></span>
              }
            } @else {<app-info text="Mail from these domains is matched to this account, a lead at one is offered it on Convert, and the duplicate check reads them." />}
          </div>
        }
        <div class="ab-f">
          @for (t of tags(); track t.name) {
            <span class="chip tagc">{{ t.name }}@if (may()) {<button type="button" [attr.aria-label]="'Remove the tag ' + t.name" (click)="untag(t.name)"><app-i m="remove" [s]="12" [b]="true" /></button>}</span>
          }
          @if (may()) {
            @if (tagging()) {
              <input class="chip chipin" #tg aria-label="Tag" placeholder="Tag" list="ab-tags" (keydown.enter)="tag(tg.value); tg.value = ''" (keydown.escape)="$event.stopPropagation(); tagging.set(false)" (blur)="tag(tg.value); tagging.set(false)" (input)="suggest(tg.value)" />
              <datalist id="ab-tags">@for (t of known(); track t.name) {<option [value]="t.name"></option>}</datalist>
            } @else {
              <button type="button" class="addb" (click)="startTag()"><app-add>Tag</app-add></button>
            }
            @if (calm() && !files().length) {<button type="button" class="addb" (click)="pick.click()"><app-add>{{ t('about.file', 'File') }}</app-add></button>}
          }
          <span class="grow"></span>
          @if (followers().length) {
            <span class="flw" [attr.aria-label]="'Followed by ' + followerNames()" [title]="'Following: ' + followerNames()"><span class="meta">{{ t('about.following', 'Following') }}</span><span class="avs lap">@for (p of followers().slice(0, 4); track p.id) {<app-face [name]="p.name" size="sm" />}</span></span>
          }
          @if (sections().length) {
            <button type="button" class="morefields" [attr.aria-expanded]="all()" (click)="all.set(!all())"><app-i [m]="all() ? 'folds' : 'opens'" [s]="12" [b]="true" />{{ all() ? 'Fewer' : 'All fields' }}</button>
          }
        </div>
      </section>
    }

    @if (lists(); as cards) {
      @for (l of cards; track l.key) {
        @if (l.key === 'family') {
          <section class="card fam" aria-label="Family">
            <div class="card-h"><h2>Family<app-count [n]="family().length" /></h2>@if (familyOpen(); as fo) {<a class="rel-sum" [routerLink]="['/o', 'opportunity']" [queryParams]="fo.query" [title]="'Open across the family'">@if (fo.hidden) {<app-hidden />} @else {{{ api.money(fo.amount) }}}<span class="meta">open</span></a>}</div>
            <ul class="fam-t">
              @for (n of family(); track n.id) {
                <li [style.--d]="n.depth" [class.sub]="n.depth > 0" [class.here]="n.id === r['id']">@if (n.id === r['id']) {<span class="fam-n" aria-current="page"><app-tile object="account" size="xs" />{{ n.name }}</span>} @else {<a class="fam-n" [routerLink]="['/o', 'account', n.id]"><app-tile object="account" size="xs" />{{ n.name }}</a>}</li>
              }
            </ul>
          </section>
        } @else if (l.key === 'lines') {
          <app-lines [object]="$any(object())" [id]="r['id']" [may]="may()" [tick]="tick()" (changed)="reload.emit()" (total)="lines.emit($event)" />
        } @else if (l.count || offers(l).length || bare(l)) {
          <section class="card" [attr.aria-label]="l.label">
            @if (bare(l)) {
              <div class="card-h"><h2>{{ l.label }}</h2></div>
              <div class="rel-row rel-empty"><app-face [name]="null" /><span class="t meta">{{ t('about.no_contacts', 'No contacts yet') }}</span>@if (addable(l)) {<button type="button" class="btn sm" (click)="add(l)"><app-i m="add" [s]="16" />{{ t('about.add_contact', 'Add contact') }}</button>}</div>
            }
            @if (!bare(l)) {<div class="card-h"><h2>@if (l.all) {<a [routerLink]="['/o', l.object]" [queryParams]="allOf(l)">{{ l.label }}</a>} @else {{{ l.label }}}@if (l.count) {<app-count [n]="l.count" />}</h2>@if (l.sum != null) {<b class="rel-sum">{{ api.money(l.sum) }}</b>}@if (addable(l)) {<button type="button" class="btn quiet sm icon" [attr.aria-label]="'New ' + lower(api.object(l.object)!.label)" (click)="add(l)"><app-i m="add" /></button>}</div>}
            @for (c of l.records; track c['id']) {
              @switch (l.object) {
                @case ('opportunity_contact_role') {
                  @if (c['opportunity_id'] != null) {
                    <a class="rel-row" [routerLink]="['/o', 'opportunity', c['opportunity_id']]"><div><span class="t">{{ c['opportunity_id.name'] }}</span></div><span class="role" [title]="sentence(c['role'])">{{ does(c['role']) }}</span></a>
                  } @else {
                    <a class="rel-row" [class.landed]="c['contact_id'] === landed()" [routerLink]="['/o', 'contact', c['contact_id']]"><app-face [name]="c['contact_id.name']" /><div><span class="t">{{ c['contact_id.name'] }}</span></div><span class="role" [title]="sentence(c['role'])">{{ does(c['role']) }}</span></a>
                  }
                }
                @case ('contact') {
                  <div class="rel-row"><app-face [name]="c['name']" /><a [routerLink]="['/o', 'contact', c['id']]"><span class="t">{{ c['name'] }}</span>@if (c['title']) {<span class="m">{{ c['title'] }}</span>}</a>
                    @if (c['email']) {<a class="rbtn" [href]="'mailto:' + c['email']" [attr.aria-label]="'Email ' + c['name']" [title]="c['email']"><app-i m="mail" [s]="16" /></a>}
                    @if (c['phone'] || c['mobile']; as n) {<a class="rbtn" [href]="'tel:' + n" [attr.aria-label]="'Call ' + c['name']" [title]="n"><app-i m="call" [s]="16" /></a>}
                  </div>
                }
                @case ('opportunity') {
                  <a class="rel-row" [routerLink]="['/o', 'opportunity', c['id']]"><div><span class="t">{{ c['name'] }}</span><span class="m stage"><app-stage [n]="api.dashes(c['stage_id'])" />{{ c['stage_id.name'] }}</span></div>@if (c['amount'] != null) {<span class="end">{{ api.money(c['amount']) }}</span>} @else if (noAmounts()) {<app-hidden />}</a>
                }
                @case ('account_person') {
                  @if (object() === 'account') {
                    <a class="rel-row" [routerLink]="['/o', 'contact', c['person_id']]"><app-face [name]="c['person_id.name']" /><div><span class="t">{{ c['person_id.name'] }}</span>@if (c['roles']?.length) {<span class="m">{{ said(field('account_person', 'roles'), c) }}</span>}</div></a>
                  } @else {
                    <a class="rel-row" [routerLink]="['/o', 'account', c['account_id']]"><app-tile object="account" size="sm" /><div><span class="t">{{ c['account_id.name'] }}</span>@if (c['roles']?.length) {<span class="m">{{ said(field('account_person', 'roles'), c) }}</span>}</div></a>
                  }
                }
                @case ('case') {
                  <a class="rel-row" [routerLink]="['/o', 'case', c['id']]"><div><span class="t">{{ c['subject'] }}</span><span class="m">{{ numbered(c['number']) }}</span></div><app-status [tone]="api.tone(c['stage_id'])">{{ c['stage_id.name'] }}</app-status></a>
                }
                @case ('opportunity_line_item') {
                  <a class="rel-row" [routerLink]="['/o', l.object, c['id']]"><div><span class="t">{{ c['name'] }}</span>@if (c['quantity'] > 1) {<span class="m">{{ c['quantity'] }} × {{ api.money(c['unit_price']) }}</span>}</div><span class="end">{{ api.money(c['total']) }}</span></a>
                }
                @case ('quote') {
                  <a class="rel-row" [routerLink]="['/o', 'quote', c['id']]"><div><span class="t">{{ c['number'] }}</span><span class="m">{{ sentence(c['status']) }}</span></div>@if (c['total'] != null) {<span class="end">{{ api.money(c['total']) }}</span>}</a>
                }
                @default {
                  @let row = relRow(l, c);
                  <a class="rel-row" [routerLink]="['/o', l.object, c['id']]">
                    @if (row.face) {<app-face [name]="row.title" />}
                    <div><span class="t">{{ row.title }}</span>@if (row.meta) {<span class="m">{{ row.meta }}</span>}</div>
                    @if (row.end; as f) {<span class="end"><app-value [object]="l.object" [field]="f" [rec]="c" [bare]="true" [plain]="true" /></span>}
                  </a>
                }
              }
            }
            @if (l.closed; as cl) {
              @let shown = closedOpen() ?? !l.records.length;
              <button type="button" class="rel-row rel-fold" [attr.aria-expanded]="shown" (click)="closedOpen.set(!shown)"><span class="t">{{ t('about.won_lost', 'Won and lost') }}</span><app-count [n]="cl.count" /><span class="grow"></span><app-i [m]="shown ? 'folds' : 'opens'" [s]="12" [b]="true" /></button>
              @if (shown) {
                @for (c of cl.records; track c['id']) {
                  <a class="rel-row closed" [routerLink]="['/o', 'opportunity', c['id']]"><div><span class="t">{{ c['name'] }}</span><span class="m stage"><app-stage [n]="api.dashes(c['stage_id'])" />{{ c['stage_id.name'] }}@if (c['close_date']) {<span> · {{ when(c['close_date']) }}</span>}</span></div>@if (c['amount'] != null) {<span class="end">{{ api.money(c['amount']) }}</span>} @else if (noAmounts()) {<app-hidden />}</a>
                }
              }
            }
            @for (p of offers(l); track p.id) {
              <div class="rel-row offer"><app-face [name]="p.name" /><div><span class="t">{{ p.name }}</span><span class="m">{{ t('about.in_mails', '{n, plural, one {In # mail here} other {In # mails here}}', { n: p.mails }) }}</span></div>
                <button type="button" class="btn sm" [attr.aria-expanded]="picking() === p.id" [attr.aria-label]="t('about.add_person', 'Add {name} to its people', { name: p.name })" (click)="picking.set(picking() === p.id ? 0 : p.id)"><app-i [m]="picking() === p.id ? 'close' : 'add'" [s]="16" />@if (picking() !== p.id) {{{ t('about.add_to_deal', 'Add to deal') }}}</button>
                @if (picking() === p.id) {<div class="rel-roles" role="group" [attr.aria-label]="t('about.add_as', '{name} in this deal', { name: p.name })">@for (v of roleValues(); track v.value) {<button type="button" class="chip" (click)="join(p, v.value)">{{ does(v.value) }}</button>}</div>}
              </div>
            }
            @if (l.count > l.records.length) {<a class="rel-row rel-all" [routerLink]="['/o', l.object]" [queryParams]="allOf(l)">All {{ l.count }}<app-i m="go" [s]="14" [b]="true" /></a>}
          </section>
        }
      }
      @if (files().length) {
        <section class="card" aria-label="Files">
          <div class="card-h"><h2>Files<app-count [n]="files().length" /></h2>@if (may()) {<button type="button" class="btn quiet sm icon" aria-label="Add a file" (click)="pick.click()"><app-i m="add" /></button>}</div>
          @for (f of files(); track f.id) {
            <div class="rel-row"><app-file [name]="f.name" /><a [href]="'/api/files/' + f.id" target="_blank" rel="noopener"><span class="t">{{ f.name }}</span></a><span class="end meta">{{ f.size | bytes }}</span>
              @if (may()) {<button type="button" class="rel-x" [attr.aria-label]="'Remove ' + f.name" (click)="removeFile(f)"><app-i m="remove" [s]="12" [b]="true" /></button>}
            </div>
          }
        </section>
      }
      @if (empties(cards).length || (may() && !files().length && !calm())) {
        <section class="card rel-none" aria-label="Add">
          @for (l of empties(cards); track l.key) {<button type="button" class="addb" (click)="add(l)"><app-add>{{ word(l) }}</app-add></button>}
          @if (may() && !files().length && !calm()) {<button type="button" class="addb" (click)="pick.click()"><app-add>Files</app-add></button>}
        </section>
      }
    } @else {
      <section class="card skel-c" role="status" aria-label="Loading"><span class="skel" [style.width.%]="30"></span><span class="skel" [style.width.%]="70"></span><span class="skel" [style.width.%]="55"></span></section>
    }
    <input type="file" hidden multiple #pick aria-label="Files to add" (change)="addFiles(pick.files); pick.value = ''" />

    <ng-template #row let-f let-sec="sec">
      <div class="fl-r" [class.can]="can(f)" [class.long]="isLong(f)" [class.reach]="!!glyphOf(f)" (dblclick)="api.kind(f) !== 'checkbox' && dbl(f)" (click)="editing() !== f.name && api.kind(f) !== 'checkbox' && tap(f)">
        @if (!(isLong(f) && f.label === sec)) {<dt>@if (editing() === f.name) {<label [for]="'e-' + f.name">{{ f.label }}</label>} @else {{{ f.label }}}@if (f.help) {<app-info [text]="f.help" />}</dt>}
        <dd>
          @if (editing() === f.name) {
            <ng-container *ngTemplateOutlet="ed; context: { $implicit: f }" />
          } @else {
            @if (api.kind(f) === 'checkbox' && can(f)) {
              <button type="button" role="switch" class="sw" [class.on]="!!r[f.name]" [attr.aria-checked]="!!r[f.name]" [attr.aria-label]="f.label" (click)="$event.stopPropagation(); edit(f)"></button>
            } @else {
              @if (chipped(f) && api.kind(f) !== 'checkbox') {<span>{{ said(f, r) }}</span>} @else {<app-value [object]="ob.name" [field]="f" [rec]="r" [long]="true" />}
              <ng-container *ngTemplateOutlet="byAgent; context: { $implicit: f }" />
              @if (can(f)) {<button type="button" class="pen" [attr.aria-label]="'Edit ' + lower(f.label)" (click)="edit(f)"><app-i m="edit" [s]="12" [b]="true" /></button>}
            }
          }
          @if (f.problem) {<app-late>{{ f.problem }}</app-late>}
        </dd>
      </div>
    </ng-template>
    <!-- A value the person's own agent filled from public pages: its spark, which a press opens on the pages it came from and its run. -->
    <ng-template #byAgent let-f>
      @if (agentFilled().get(f.name); as a) {<button type="button" class="ab-agv" #av [attr.aria-label]="t('about.filled_by', 'Filled by {agent}: where it came from', { agent: a.through ?? '' })" (click)="$event.stopPropagation(); shownAgent.set(a); agentPop.toggle(av)" (dblclick)="$event.stopPropagation()"><app-agent [mini]="true" /></button>}
    </ng-template>
    <app-pop #agentPop look="pop ab-agp" [role]="'dialog'" [label]="t('about.filled_from', 'Where this came from')" align="right">
      @if (shownAgent(); as a) {
        <p class="ab-agh"><app-agent /><span><b>{{ t('about.filled_by_agent', 'Filled by {agent}', { agent: a.through ?? '' }) }}</b><span class="meta">{{ api.cat()?.alone || !a['user_id.name'] ? when(a.at) : t('about.filled_for', 'For {who} · {when}', { who: a['user_id.name'], when: when(a.at) }) }}</span></span></p>
        @if (a['decided_by.name']; as who) {<p class="meta ab-agc">{{ t('enrich.chose', '{name} chose this company', { name: who }) }}</p>}
        @if (a.sources.length) {<ul class="ab-ags">@for (s of a.sources; track s) {<li><a [href]="s" target="_blank" rel="noopener noreferrer"><app-i m="out" [s]="14" /><span>{{ pageName(s) }}</span></a></li>}</ul>}
        <div class="pop-f"><a class="btn sm" [routerLink]="['/company-data', a.run]" (click)="agentPop.close()">{{ t('about.see_run', 'See the run') }}</a></div>
      }
    </app-pop>
    <ng-template #ed let-f>
      <div class="fe" (keydown.escape)="$event.stopPropagation(); cancel()" (focusout)="left($event)" >
        <app-input [object]="ob.name" [field]="f" [rec]="draft()" [for]="'e-' + f.name" [invalid]="!!error()" (changed)="typed($event)" (done)="save()" />
        @if (theirs()) {
          <div class="fe-c" role="alert" [title]="error()">
            <span class="sr-only">{{ error() }}</span>
            <dl class="fe-v">
              <dt>Yours</dt><dd>{{ textOf(draft(), f.name) || 'empty' }}</dd>
              <dt>Theirs</dt><dd><b>{{ textOf(theirs()!, f.name) || 'empty' }}</b>@if (theirs()!['updated_by.name']; as who) {<span class="meta"><app-face [name]="who" size="sm" />{{ who }} · {{ when(theirs()!['updated_at']) }}</span>}</dd>
            </dl>
            <span class="fe-b"><button type="button" class="btn sm primary" [attr.aria-label]="'Use ' + theirWord()" (click)="useTheirs()">Use theirs</button><button type="button" class="btn sm" (click)="save()">Keep mine</button></span>
          </div>
        } @else if (error()) {<p class="field-error" role="alert"><app-i m="late" [s]="14" [b]="true" />{{ error() }}</p>}
      </div>
    </ng-template>
  `,
})
export class About {
  readonly object = input.required<string>();
  readonly rec = input.required<Rec>();
  /** What points at it, as the server lists it; undefined while it loads. */
  readonly related = input<RelatedList[]>();
  /** An account's people, open opportunities and open cases, read in one go. */
  readonly account = input<AccountSummary>();
  /** Amounts are hidden from the person's role: the Hidden mark stands where one would. */
  protected readonly noAmounts = computed(() => !!this.account()?.hidden.includes('amount'));
  /** The contacts its mail is with, as the timeline found them: a deal offers the ones not among its people yet. */
  readonly talking = input<Talking[]>([]);
  /** The fields the head already says: each fact is on the page once. */
  readonly head = input(new Set<string>());
  /** Fields the path asks for under its step. */
  readonly asked = input<string[]>([]);
  /** Counts up when the record was read again: its files, tags and followers are too. */
  readonly tick = input(0);
  /** Beside a conversation it keeps quiet: a file is added from its foot, and the customer's other cases are the page's own to list. */
  readonly calm = input(false);
  readonly saved = output<Rec>();
  readonly reload = output();
  /** What the record's lines add up to as they are typed, while it has any. */
  readonly lines = output<number | undefined>();
  /** Someone else's change waits for the person's choice: that choice is then the view's one filled button. */
  readonly asking = output<boolean>();
  protected readonly api = inject(Api);
  private readonly records = inject(RecordApi);
  private readonly sales = inject(SalesApi);
  private readonly shell = inject(Shell);
  private readonly toasts = inject(Toasts);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  private readonly injector = inject(Injector);
  protected readonly lower = lower;
  protected readonly sentence = sentence;
  protected does(role: string) { return roles[role] ?? sentence(role); }
  protected readonly t = t;
  /** The person offered whose part in the deal is being picked: the parts open in their row, a press each. */
  protected readonly picking = signal(0);
  /** The person just added: their row is lit for a moment where it landed. */
  protected readonly landed = signal(0);
  protected readonly roleValues = computed(() => (this.api.field('opportunity_contact_role', 'role')?.values ?? []).filter(v => v.is_active));
  /** Who a deal is already writing to and has not named among its people: offered, never added by itself. */
  private readonly offered = computed(() => {
    const people = this.related()?.find(l => l.object === 'opportunity_contact_role' && l.field === 'opportunity_id');
    if (this.object() !== 'opportunity' || !people || !this.may() || !this.api.object('opportunity_contact_role')?.may.create) return [];
    return this.talking().filter(p => !people.records.some(c => c['contact_id'] === p.id)).slice(0, 3);
  });
  protected offers(l: List) { return l.object === 'opportunity_contact_role' && l.field === 'opportunity_id' ? this.offered() : []; }
  protected async join(p: Talking, role: string) {
    try {
      await this.api.create('opportunity_contact_role', { opportunity_id: this.id(), contact_id: p.id, role });
      this.landed.set(p.id);
      this.picking.set(0);
      this.reload.emit();
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }
  protected readonly numbered = numbered;
  /** An account's won and lost deals, folded under its open ones; unfolded where none is open. */
  protected readonly closedOpen = signal<boolean | undefined>(undefined);

  protected readonly o = computed(() => this.api.object(this.object())!);
  protected readonly may = computed(() => this.o().may.change && this.rec()['_may']?.change !== false);
  protected readonly all = signal(false);
  protected readonly editing = signal('');
  protected readonly draft = signal<Rec>({});
  protected readonly error = signal('');
  /** What someone else saved meanwhile, while the person's own typing stays in the box. */
  protected readonly theirs = signal<Rec | undefined>(undefined);
  /** The record as it stood when the field was opened: a change someone makes meanwhile, read in live, is theirs to clash with, not the base mine is saved over. */
  private base: Rec = {};
  /** What the field held when the person began, before someone else changed it. */
  protected readonly started = signal('');
  protected readonly files = signal<FileInfo[]>([]);
  protected readonly tags = signal<Tag[]>([]);
  protected readonly known = signal<Tag[]>([]);
  protected readonly tagging = signal(false);
  protected readonly followers = signal<{ id: number; name: string }[]>([]);
  /** The deals a contact has a part in, each with the part. */
  private readonly parts = signal<Rec[]>([]);
  protected readonly followerNames = computed(() => this.followers().map(p => p.name).join(', '));
  /** On a touch screen a value is changed by touching it: there is no hover to show a pencil. */
  protected readonly touch = this.api.browser && matchMedia('(pointer: coarse)').matches;

  /** Every field a person reads or fills, section by section, less what the head says. */
  protected readonly sections = computed(() => {
    const o = this.o(), r = this.rec(), alone = !!this.api.cat()?.alone;
    return (o.sections ?? []).map(sec => ({ label: sec.label, fields: sec.fields.flatMap(n => o.fields.filter(f => f.name === n && !this.head().has(n) && !n.startsWith('has_manual_') && !(alone && (n.startsWith('owner_') || /_by$/.test(n))) && (this.has(r, f) || this.can(f)))) })).filter(sec => sec.fields.length);
  });
  /** What it is, at a glance: the first section's fields that hold something. */
  protected readonly facts = computed(() => (this.sections()[0]?.fields ?? []).filter(f => !this.isLong(f) && !f.name.startsWith('owner_') && (this.has(this.rec(), f) || this.editing() === f.name) && !this.adds().includes(f)));
  protected readonly prose = computed(() => this.sections().flatMap(sec => sec.fields).filter(f => this.isLong(f) && (this.has(this.rec(), f) || this.editing() === f.name)));
  /** What it lacks and the person may fill, offered quietly: at most three. */
  protected readonly adds = computed(() => (this.sections()[0]?.fields ?? []).filter(f => !this.has(this.rec(), f) && this.can(f) && !f.name.startsWith('owner_') && this.api.kind(f) !== 'checkbox' && !this.isLong(f) && !/_reason$|^lost_to$/.test(f.name) && !this.asked().includes(f.name)));
  protected readonly editingAdd = computed(() => this.adds().some(f => f.name === this.editing()) || this.fresh().some(f => f.name === this.editing()));
  /** Fields an Admin just made here: offered at once, wherever on the page they landed, so their maker sees them. */
  private readonly fresh = computed(() => { const names = freshFields(this.object()); return this.sections().flatMap(sec => sec.fields).filter(f => names.includes(f.name) && !this.has(this.rec(), f) && this.can(f)); });
  protected readonly offering = computed(() => [...new Set([...this.adds().slice(0, 3), ...this.fresh()])]);
  /** In the list of every field, a section with nothing in it is one plus and its name until it is opened. */
  protected readonly unfolded = signal(new Set<string>());
  protected unfold(label: string) { this.unfolded.update(s => new Set(s).add(label)); }
  protected shown(fields: Field[]) { return fields.filter(f => this.has(this.rec(), f) || this.editing() === f.name); }
  /** What is empty and may be filled; what closing asks (why it was lost, and to whom) only once it is closed. */
  protected lacking(fields: Field[]) { return fields.filter(f => !this.has(this.rec(), f) && this.editing() !== f.name && this.can(f) && !this.asked().includes(f.name) && (this.closed() || !/_reason$|^lost_to$/.test(f.name))); }
  private readonly closed = computed(() => this.api.closed(this.object(), this.rec()));
  /** What someone else saved, said on the button that takes it, where it is a few words. */
  protected readonly theirWord = computed(() => {
    const f = this.o().fields.find(x => x.name === this.editing()), v = this.theirs()?.[this.editing()];
    return f && !f.values && f.type !== 'lookup' && (typeof v === 'string' || typeof v === 'number') && String(v).length <= 24 ? String(v) : 'theirs';
  });

  /** Who and what belong to it: one card an object, never the tasks and events the timeline shows. */
  protected readonly lists = computed<List[] | undefined>(() => {
    const related = this.related(), sum = this.account();
    if (!related) return undefined;
    const out: List[] = [];
    // An account's people, open deals and open cases lead; on a record of an account's (a case), the account's other ones follow.
    const own = this.object() === 'account', here = this.rec()['id'];
    for (const [key, object, field] of [['people', 'contact', 'account_id'], ['opportunities', 'opportunity', 'account_id'], ['cases', 'case', 'account_id']] as const) {
      const l = sum?.[key], records = (l?.records ?? []).filter(r => r['id'] !== here);
      if (!l || (!own && (key === 'people' || !records.length)) || (this.calm() && object === this.object())) continue;
      // An account's own deals are all here: the open ones first, and those won or lost a press away.
      const closed = own && key === 'opportunities' ? sum?.closed : undefined;
      out.push({ key: object, object, field, label: key === 'people' ? 'People' : closed ? (this.api.object(object)?.plural_label ?? key) : `${own || object !== this.object() ? 'Open' : 'Other open'} ${lower(this.api.object(object)?.plural_label ?? key)}`,
        count: l.count - (l.records.length - records.length) + (closed?.count ?? 0), records: records.slice(0, 5), all: true, of: own ? undefined : sum!.account, closed: closed?.count ? { count: closed.count, records: closed.records.slice(0, 5) } : undefined });
    }
    // A deal's products and a quote's lines are typed where they stand.
    const lines = ['opportunity', 'quote'].includes(this.object()) ? this.object() + '_line_item' : '';
    if (this.object() === 'quote') out.push({ key: 'lines', object: lines, field: '', label: '', count: 0, records: [] });
    for (const l of related) {
      if (l.object === lines && this.object() === 'opportunity') out.push({ key: 'lines', object: lines, field: '', label: '', count: 0, records: [] });
      if (['task', 'event', 'quote_line_item'].includes(l.object) || l.object === lines || (own && l.object === 'account' && this.family().length) || (own && out.some(x => x.object === l.object))) continue;
      const same = out.find(x => x.object === l.object);
      if (same) { same.count += l.count; same.records.push(...l.records.filter(r => !same.records.some(x => x['id'] === r['id']))); continue; }
      // A deal's people each have a part in it; a person's parts are the deals they have one in.
      const parts = l.object === 'opportunity_contact_role' && l.field === 'contact_id';
      const label = parts ? 'Opportunities' : l.object === 'opportunity_contact_role' ? 'People' : l.object === 'opportunity_line_item' ? 'Products'
        : l.object === 'account_person' ? (own ? 'People from other accounts' : 'Other accounts') : sentence(l.label);
      out.push({ key: l.object + l.field, object: l.object, field: l.field, label, count: l.count, records: parts ? this.parts() : l.object.endsWith('_line_item') ? [...l.records].sort((a, b) => a['id'] - b['id']) : [...l.records], sum: l.object === 'opportunity_line_item' && l.count && !this.o().hidden.includes('amount') ? l.records.reduce((n, r) => n + (r['total'] ?? 0), 0) : undefined });
    }
    if (own && this.family().length) out.push({ key: 'family', object: 'account', field: 'parent_id', label: 'Family', count: this.family().length, records: [] });
    return out;
  });

  /** The tree of accounts this one is in, each at its depth under the top one, in order down the tree. */
  protected readonly family = computed(() => {
    const all = this.account()?.family?.accounts ?? [], out: { id: number; name: string; depth: number }[] = [];
    const walk = (parent: number | null, depth: number) => all.filter(a => a.parent_id === parent).forEach(a => { out.push({ ...a, depth }); walk(a.id, depth + 1); });
    walk(null, 0);
    return out;
  });
  protected readonly familyOpen = computed(() => {
    const open = this.account()?.family?.open, ids = this.family().map(a => a.id);
    // The family's sum is said where it says something the head does not: when the others hold some of it.
    const own = this.account()?.opportunities;
    if (!open?.count || (open.count === own?.count && open.sums?.['amount'] === own?.sums?.['amount'])) return undefined;
    return { amount: open.sums?.['amount'] ?? 0, hidden: open.sums?.['amount'] == null, query: { scope: 'all', f: JSON.stringify([{ field: 'account_id', op: 'in', value: ids }, { field: 'is_closed', op: '=', value: false }]) } };
  });
  /** An account's web domains, as last saved. */
  private readonly saidDomains = signal<string[] | undefined>(undefined);
  protected readonly domains = computed(() => (this.object() === 'account' && this.account() ? (this.saidDomains() ?? this.account()!.domains) : undefined));
  protected readonly addingDomain = signal(false);
  private domainAsk = 0;
  protected field(object: string, name: string) { return this.api.field(object, name)!; }

  constructor() {
    effect(() => {
      const object = this.object(), id = this.rec()['id'] as number;
      this.tick();
      untracked(async () => {
        const [files, tags, followers] = await Promise.all([this.records.files(object, id), this.records.tags(object, id), this.records.followers(object, id)]);
        this.files.set(files); this.tags.set(tags); this.followers.set(followers);
        if (object === 'contact' && this.api.object('opportunity_contact_role')) this.parts.set((await this.api.list('opportunity_contact_role', { filters: [{ field: 'contact_id', op: '=', value: id }], fields: ['opportunity_id', 'role'], limit: 5 })).records);
      });
    });
    effect(() => {
      const object = this.object(), id = this.rec()['id'] as number;
      this.rec();
      untracked(async () => {
        const got = object === 'account' || object === 'lead' ? await this.enrich.filled(object, id) : [];
        if (this.id() === id) this.agentFilled.set(new Map(got.map(a => [a.field, a])));
      });
    });
    effect(() => this.asking.emit(!!this.theirs()));
    effect(() => {
      this.object(); this.id();
      untracked(() => { this.editing.set(''); this.all.set(false); this.tagging.set(false); this.unfolded.set(new Set()); this.saidDomains.set(undefined); this.addingDomain.set(false); });
    });
  }
  private readonly id = computed(() => this.rec()['id'] as number);
  private readonly enrich = inject(EnrichApi);
  protected readonly pageName = pageName;
  /** The values agents filled that the record still holds, by field: each has its spark. */
  protected readonly agentFilled = signal(new Map<string, AgentValue>());
  protected readonly shownAgent = signal<AgentValue | undefined>(undefined);
  protected readonly when = when;
  protected textOf(r: Rec, name: string) { return this.valueOf(r, name); }
  private valueOf(r: Rec, name: string) { const v = r[name + '.name'] ?? r[name]; return v == null ? '' : String(v); }

  protected has(r: Rec, f: Field) { const v = r[f.name]; return v != null && v !== '' && !(Array.isArray(v) && !v.length) && !(this.api.kind(f) === 'checkbox' && !v); }
  protected can(f: Field) { return this.api.editable(this.o(), f, this.rec()); }
  protected isLong(f: Field) { return ['long_text', 'rich_text'].includes(this.api.kind(f)); }
  protected glyphOf(f: Field): Meaning | undefined { const k = this.api.kind(f); return k === 'phone' ? 'call' : k === 'email' ? 'mail' : k === 'url' ? 'web' : k === 'checkbox' ? 'yes' : undefined; }
  /** A picklist's value is said in the company's words, as every screen writes words. */
  protected chipped(f: Field) { return ['picklist', 'multi_picklist', 'checkbox'].includes(this.api.kind(f)) && f.name !== 'priority'; }
  protected said(f: Field, r: Rec) {
    const v = r[f.name];
    if (this.api.kind(f) === 'checkbox') return f.label;
    return (Array.isArray(v) ? v : [v]).map(x => this.does(f.values?.find(o => o.value === x)?.label ?? x)).join(', ');
  }

  // ---- A field changed where it stands: the pencil or a double-click opens it with what it holds
  // selected; Enter, a pick with the pointer or leaving it saves; Escape puts it back. Nothing is
  // sent while it is typed.
  protected edit(f: Field) {
    this.base = this.rec();
    // A yes or no is one press: it flips and saves where it stands, as a switch does.
    if (this.api.kind(f) === 'checkbox') {
      this.draft.set({ ...this.rec(), [f.name]: !this.rec()[f.name] });
      this.editing.set(f.name);
      return void this.save();
    }
    this.draft.set({ ...this.rec() });
    this.error.set('');
    this.theirs.set(undefined);
    this.editing.set(f.name);
    this.focus();
  }

  /** The caret is in the box as soon as it is drawn, with what it holds selected: typing replaces it. */
  private focus() {
    afterNextRender(() => {
      const el = this.host.nativeElement.querySelector<HTMLInputElement>('.fe :is(input, select, textarea, [contenteditable])');
      el?.focus();
      if (el?.select && !['checkbox', 'date', 'datetime-local'].includes(el.type)) el.select();
    }, { injector: this.injector });
  }

  protected cancel() { this.editing.set(''); }
  /** A double-click opens a value to change it; on a touch screen one touch does, except on a number or an address, which it calls or writes to. */
  protected dbl(f: Field) { if (this.can(f) && this.editing() !== f.name) this.edit(f); }
  protected tap(f: Field) { if (this.touch && this.can(f) && !this.glyphOf(f)) this.edit(f); }

  protected typed(change: Rec) { this.draft.update(d => ({ ...d, ...change })); }

  protected left(e: FocusEvent) {
    const to = e.relatedTarget as HTMLElement | null;
    if (!(e.currentTarget as HTMLElement).contains(to) && !to?.closest('.cpop')) this.save();
  }

  /** The value shows at once; a refusal puts the field back in its box with the sentence under it. */
  protected async save() {
    const name = this.editing(), was = this.theirs() ?? this.base, now = this.draft();
    if (!name) return;
    this.editing.set('');
    if (JSON.stringify(now[name] ?? null) === JSON.stringify(was[name] ?? null)) return;
    this.saved.emit({ ...this.rec(), [name]: now[name], [name + '.name']: now[name + '.name'], [name + '.object']: now[name + '.object'] });
    try {
      this.saved.emit(await this.api.change(this.object(), was['id'], { [name]: now[name] ?? null }, { [name]: was[name] ?? null }));
      this.theirs.set(undefined);
      this.reload.emit();
    } catch (e) {
      const told = refusal(e);
      // Someone else changed it meanwhile: what they saved is read, and what was typed stays in the box.
      const fresh = told.status === 409 ? await this.api.get(this.object(), was['id']) : was;
      this.saved.emit(fresh);
      this.theirs.set(told.status === 409 ? fresh : undefined);
      if (told.status === 409) this.started.set(this.valueOf(was, name));
      this.draft.set({ ...fresh, [name]: now[name], [name + '.name']: now[name + '.name'] });
      this.editing.set(name);
      this.error.set(told.lines.map(l => l.text).join(' '));
      this.focus();
    }
  }

  protected useTheirs() {
    this.theirs.set(undefined);
    this.editing.set('');
  }

  // ---- Who and what belong to it.
  protected addable(l: List) { return !l.of && !!this.api.object(l.object)?.may.create && this.may(); }
  protected empties(lists: List[]) { return lists.filter(l => !l.count && !this.offers(l).length && l.key !== 'lines' && l.object !== this.object() && this.addable(l) && !this.bare(l)); }
  /** An account's people when it has none: said, not folded into the row of pluses. */
  protected bare(l: List) { return !l.count && this.object() === 'account' && l.key === 'contact'; }
  protected word(l: List) { return l.label.replace(/^Open (.)/, (_, c: string) => c.toUpperCase()); }

  protected relRow(l: List, c: Rec) {
    const child = this.api.object(l.object)!, sum = summary(this.api, child);
    const columns = (child.views?.find(v => v.scope === 'all')?.columns ?? []).flatMap(n => child.fields.filter(f => f.name === n && n !== l.field));
    // A record known by a number leads with what it is about; its number is the quiet line.
    const told = sum.name?.type === 'auto_number' ? columns.find(f => f.type === 'text') : undefined;
    const lead = told ?? sum.name ?? columns.find(f => f.type === 'lookup');
    const title = lead ? String(lead.type === 'lookup' ? (c[lead.name + '.name'] ?? '') : (c[lead.name] ?? '')) : '';
    const others = columns.filter(f => f !== lead && !f.name.startsWith('owner_') && f.name !== 'priority' && c[f.name] != null && c[f.name] !== '' && c[f.name] !== false);
    const end = others.find(f => ['currency', 'stage', 'date', 'datetime', 'picklist'].includes(this.api.kind(f)));
    const meta = others.filter(f => f !== end && ['text', 'picklist', 'lookup', 'auto_number'].includes(this.api.kind(f))).slice(0, 2).map(f => (f.type === 'lookup' ? c[f.name + '.name'] : f.type === 'auto_number' ? numbered(c[f.name]) : this.does(f.values?.find(v => v.value === c[f.name])?.label ?? c[f.name]))).filter(Boolean).join(' · ');
    return { title, meta, end, face: ['contact', 'lead'].includes(l.object) || (lead?.type === 'lookup' && ['contact', 'person', 'lead', 'user'].includes(lead.lookup ?? '')) };
  }

  protected async add(l: List) {
    const r = this.rec(), name = r[this.o().name_field ?? 'name'];
    if (l.object === 'quote') {
      try { await this.sales.makeQuote(r['id']); this.reload.emit(); } catch (e) { this.toasts.show(refusal(e).lines.map(x => x.text).join(' ')); }
      return;
    }
    this.shell.new(l.object, { [l.field]: r['id'], [l.field + '.name']: name, [l.field + '.object']: this.object() }, true);
  }

  protected allOf(l: List) {
    const of = l.of ?? this.rec();
    return { scope: 'all', f: JSON.stringify([{ field: l.field, op: '=', value: of['id'], name: of[l.of ? 'name' : (this.o().name_field ?? 'name')] }]) };
  }

  // ---- Files and tags.
  protected async addFiles(files: FileList | null) {
    for (const file of Array.from(files ?? [])) {
      try {
        const got = await this.records.addFile(this.object(), this.id(), file);
        this.files.update(all => [got, ...all]);
      } catch (e) {
        this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
      }
    }
  }

  protected removeFile(f: FileInfo) {
    this.files.update(all => all.filter(x => x.id !== f.id));
    this.toasts.show(`Removed ${quote(f.name)}`, { undo: () => this.files.update(all => [f, ...all]), commit: () => this.records.removeFile(f.id) });
  }

  protected startDomain() {
    this.addingDomain.set(true);
    afterNextRender(() => this.host.nativeElement.querySelector<HTMLElement>('.ab-dm input')?.focus(), { injector: this.injector });
  }

  /** The account's domains less one, or with one more: shown at once, put back with the sentence if refused. */
  protected async setDomains(was: string[], drop: string, add = '') {
    const typed = add.trim().toLowerCase().replace(/^https?:\/\//, '').replace(/^www\./, '').replace(/\/.*$/, '');
    if (!drop && (!typed || was.includes(typed))) return;
    const now = drop ? was.filter(d => d !== drop) : [...was, typed];
    this.saidDomains.set(now);
    // On a slow line two saves can be in flight: only the last one's answer is what stands.
    const mine = ++this.domainAsk;
    try {
      const said = (await this.sales.setDomains(this.id(), now)).domains;
      if (mine === this.domainAsk) this.saidDomains.set(said);
    } catch (e) {
      if (mine === this.domainAsk) this.saidDomains.set(was);
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }

  protected startTag() {
    this.tagging.set(true);
    this.suggest('');
    afterNextRender(() => this.host.nativeElement.querySelector<HTMLElement>('.ab-f input')?.focus(), { injector: this.injector });
  }

  protected async suggest(typed: string) { this.known.set((await this.records.tagNames(typed)).filter(t => !this.tags().some(x => x.name === t.name))); }

  protected async tag(name: string) {
    if (!name.trim() || this.tags().some(t => t.name === name.trim())) return;
    try { this.tags.set(await this.records.tag(this.object(), this.id(), name)); } catch (e) { this.toasts.show(refusal(e).lines.map(l => l.text).join(' ')); }
  }

  protected async untag(name: string) {
    this.tags.update(all => all.filter(t => t.name !== name));
    try { this.tags.set(await this.records.untag(this.object(), this.id(), name)); } catch (e) { this.toasts.show(refusal(e).lines.map(l => l.text).join(' ')); }
  }
}
