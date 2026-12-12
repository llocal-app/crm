import { Component, ViewEncapsulation, computed, effect, inject, input, output, signal, untracked } from '@angular/core';
import { Api, Field } from './api';
import { list, num } from './crm/format';
import { Face, Glyph, Info, Late, Tile } from './crm/marks';
import { t } from './i18n';
import { FieldMap, ImportPlan, ImportRun, Mapping, Needed, Noted, ObjectMap, SetupApi, UserMap, plainName } from './setup-api';
import { heldOf, sourceIn, sourceOf } from './setup-move-track';

interface Line { om: ObjectMap; fm: FieldMap }
const key = (l: Line) => l.om.source + '\u0000' + l.fm.source;

/** What a source object may become besides one of the objects. */
const specials = ['activity', 'file'];

/**
 * What goes where, where an Admin decides. Every line is one grid, so every choice shares one
 * left edge: what is there, an arrow, a slot for our mark, and the choice. What is new is
 * marked New and said before it is made; what is left out says why; red is only what must be
 * fixed. Once the move has run it is a record of what was done, no longer a form.
 */
@Component({
  selector: 'app-move-map',
  styleUrls: ['./crm/import.css'],
  encapsulation: ViewEncapsulation.None,
  imports: [Face, Glyph, Info, Late, Tile],
  template: `
    @let m = mapping();
    @let r = run();
    @let edit = editable();
    <section class="card mv-map" [attr.aria-label]="title()">
      <h2>{{ title() }}<span class="meta">{{ held().length }}</span>
        @if (edit) {<crm-info [text]="t('move.map.objects.info', 'Each object there, and what its records become here. An object of your own there can be made here as it is.')" />}</h2>
      <p class="mv-cols" aria-hidden="true"><span>{{ sourceOf(r) }}</span><span></span><span>{{ t('move.here', 'This CRM') }}</span></p>
      <ul class="mv-rows">
        @for (om of held(); track om.source) {
          <li [class.red]="!!om.problem && !om.needs?.length" [class.out]="!om.to && !om.make">
            <span class="mv-src">
              <span class="mv-nm"><b>{{ om.plural || nameOf(om) }}</b>@if (om.label && om.label !== om.source) {<crm-info [text]="there(om.source)" />}</span>
              <span class="meta">{{ t('move.n_rows_of', '{n, plural, one {# record} other {# records}}', { n: om.count }) }}</span>
            </span>
            <crm-i m="then" [s]="16" />
            <span class="mv-to">
              <span class="mv-slot">
                @if (om.make) {<crm-i m="add" [s]="16" [b]="true" />} @else if (om.to === 'activity') {<crm-i m="note" [s]="18" />} @else if (om.to === 'file') {<crm-i m="attach" [s]="18" />} @else if (om.to) {<crm-tile [object]="om.to" size="xs" />}
              </span>
              @if (edit) {
                <select [attr.aria-label]="t('move.map.becomes', 'What {what} becomes', { what: nameOf(om) })" [class.unset]="!om.to && !om.make" (change)="becomes(om.source, $any($event.target).value)">
                  <option value="" [selected]="!om.to && !om.make">{{ t('move.map.left_out', 'Left out') }}</option>
                  <option value="+" [selected]="om.make">{{ t('move.map.new_object', 'New object: {name}', { name: nameOf(om) }) }}</option>
                  @for (o of objects(); track o.name) {<option [value]="o.name" [selected]="om.to === o.name && !om.make">{{ o.plural_label }}</option>}
                  @for (k of specials; track k) {<option [value]="k" [selected]="om.to === k">{{ special(k) }}</option>}
                </select>
              } @else {
                <span class="mv-fixed"><b>{{ om.to ? target(om.to) : t('move.map.left_out', 'Left out') }}</b>@if (madeObject(om.to)) {<span class="mv-flag">{{ t('move.made_flag', 'Made for this move') }}</span>}</span>
              }
            </span>
            <span class="mv-notes">
              @if (om.make) {<span class="mv-flag new">{{ t('move.new', 'New') }}</span><span>{{ t('move.map.object_made', 'An object called {name} is made in Setup, with its fields, when the trial or the move starts.', { name: nameOf(om) }) }}</span>}
              @if (om.said) {<span class="mv-watch">{{ t('move.map.short', 'Holds {count} of the {said} that {source} counted.', { count: num(om.count), said: num(om.said), source: sourceIn(r) }) }}</span>}
              @if (om.unread) {<span class="mv-watch">{{ t('move.map.unread', '{n, plural, one {# line can’t be read as a record} other {# lines can’t be read as records}}: listed after the move.', { n: om.unread }) }}</span>}
              @if (edit && !om.to && !om.make && om.count) {<span class="mv-quiet">{{ t('move.map.stays', '{n, plural, one {Its # record stays behind} other {Its # records stay behind}}.', { n: om.count }) }}</span>}
              @if (om.problem && !om.needs?.length) {<crm-late>{{ om.problem }}</crm-late>}
            </span>
          </li>
          @if (om.duplicates && (om.to || om.make)) {
            <li class="sub">
              <span class="mv-src"><b>{{ t('move.map.like', 'A row like a record already here') }}</b><crm-info [text]="t('move.map.like.info', 'A person with the same email, or anything else with the same name.')" /></span>
              <crm-i m="then" [s]="16" />
              <span class="mv-to"><span class="mv-slot"></span>
                @if (edit) {
                  <select [attr.aria-label]="t('move.map.like_does', 'What a duplicate of {what} does', { what: nameOf(om) })" (change)="duplicates(om.source, $any($event.target).value)">
                    @for (d of dups; track d) {<option [value]="d" [selected]="om.duplicates === d">{{ dup(d) }}</option>}
                  </select>
                } @else {<span class="mv-fixed"><b>{{ dup(om.duplicates, r.state === 'done' || r.state === 'undone') }}</b></span>}
              </span>
              @if (om.matched) {<span class="mv-notes"><span class="mv-quiet">{{ om.matched === 'id' ? t('move.map.matched.id', 'A row is matched by its id column: to the record it made before, never by its place in the file.') : t('move.map.matched.identity', 'This file has no id column: a row is matched by its email, or else its name, never by its place, so another file of the same name is never taken for this one.') }}</span></span>}
            </li>
          }
          @if ((om.to || om.make) && om.count && (om.here || om.fill)) {
            <li class="sub">
              <span class="mv-src"><b>{{ t('move.map.here', 'What records already here have') }}</b><span class="meta">{{ t('move.map.here_all', '{objects} here now, all told: {n}', { objects: target(om.to), n: num(om.here ?? 0) }) }}</span></span>
              <crm-i m="then" [s]="16" />
              <span class="mv-to"><span class="mv-slot"></span>
                @if (edit) {
                  <select [attr.aria-label]="t('move.map.fill_does', 'What {what} does to records already here', { what: nameOf(om) })" (change)="fill(om.source, $any($event.target).value)">
                    <option value="" [selected]="!om.fill">{{ t('move.map.fill.empty', 'Kept: only empty fields filled') }}</option>
                    <option value="replace" [selected]="om.fill === 'replace'">{{ t('move.map.fill.replace', 'Replaced with the file’s') }}</option>
                  </select>
                } @else {<span class="mv-fixed"><b>{{ om.fill === 'replace' ? t('move.map.fill.replaced', 'Replaced with the file’s') : t('move.map.fill.kept', 'Kept: only what was empty was filled') }}</b></span>}
              </span>
              @if (edit) {<span class="mv-notes"><span class="mv-quiet">{{ om.fill === 'replace' ? t('move.map.fill.replace_note', 'A value the file has is written over what the record has. Undo puts it back.') : t('move.map.fill.empty_note', 'A record matched here keeps every value it has; the file fills only what it lacks.') }}</span></span>}
            </li>
          }
          @for (n of asked(om); track n.field) {
            <li class="sub" [class.red]="edit && !om.defaults?.[n.field]">
              <span class="mv-src"><span class="mv-nm"><b>{{ n.label }}</b></span><span class="meta">{{ !n.rows ? t('move.map.need_given', 'Given to those that lack one') : n.stage ? t('move.map.need_at', 'Asked for at {stage} · {n, plural, one {# record lacks it} other {# records lack it}}', { stage: n.stage, n: n.rows }) : t('move.map.need_all', 'Every {object} needs one · {n, plural, one {# record lacks it} other {# records lack it}}', { object: one(om.to), n: n.rows }) }}</span></span>
              <crm-i m="then" [s]="16" />
              <span class="mv-to"><span class="mv-slot"></span>
                @if (!edit) {
                  <span class="mv-fixed"><b>{{ om.defaults?.[n.field] }}</b></span>
                } @else if (choices(om.to, n.field); as values) {
                  <select [attr.aria-label]="t('move.map.need_give', 'The {field} those that lack one are given', { field: n.label })" (change)="give(om, n, $any($event.target).value)">
                    <option value="" [selected]="!om.defaults?.[n.field]">{{ t('move.map.need_pick', 'Pick one for those that lack it') }}</option>
                    @for (v of values; track v.value) {<option [value]="'=' + v.value" [selected]="om.defaults?.[n.field] === v.value">{{ v.label }}</option>}
                    @for (fm of unmapped(om); track fm.source) {<option [value]="'@' + fm.source">{{ t('move.map.need_column', 'From the column {name}', { name: nameOf(fm) }) }}</option>}
                  </select>
                } @else {
                  <input type="text" [value]="om.defaults?.[n.field] ?? ''" [attr.aria-label]="t('move.map.need_give', 'The {field} those that lack one are given', { field: n.label })" [placeholder]="t('move.map.need_type', 'One for those that lack it')" (change)="give(om, n, '=' + $any($event.target).value)" />
                }
              </span>
              <!-- Put right, its line stays and says so, so nothing under the picker moves as its red goes. -->
              @if (edit) {<span class="mv-notes">@if (!om.defaults?.[n.field]) {<crm-late>{{ t('move.map.need_why', 'This CRM won’t keep one without it: give a value, or the column it is in.') }}</crm-late>} @else {<span class="mv-quiet"><crm-i m="done" [s]="14" [b]="true" />{{ t('move.map.need_given_now', 'This CRM won’t keep one without it: those that lack one are given this.') }}</span>}</span>}
            </li>
          }
        }
      </ul>
      @if (empty().length) {<p class="meta">{{ t('move.map.empty', 'Nothing to bring, as {source} holds none: {what}.', { source: sourceIn(r), what: listed(empty()) }) }}</p>}
      @for (om of notRead(); track om.source) {<p class="mv-watch">{{ t('move.map.not_read', 'Not read: {what}. {why}', { what: om.plural || nameOf(om), why: om.not_read }) }}</p>}
      @if (edit && ownerless()) {<p class="meta">{{ t('move.map.owner_yours', 'A record with no owner there is yours, as the one moving it: hand it on after, with Change owner.') }}</p>}
    </section>

    @if (edit) {
      <section class="card mv-map" [attr.aria-label]="t('move.map.fields', 'Fields')">
        <h2>{{ t('move.map.fields', 'Fields') }}<span class="meta">{{ allLines().length }}</span><span class="grow"></span>
          @if (toLook().length && toLook().length < allLines().length) {
            <span class="mv-seg" role="group" [attr.aria-label]="t('move.map.show', 'Which fields show')">
              <button type="button" [attr.aria-pressed]="!all()" (click)="all.set(false)">{{ t('move.map.to_look', 'To look at') }}<b>{{ toLook().length }}</b></button>
              <button type="button" [attr.aria-pressed]="all()" (click)="all.set(true)">{{ t('move.map.all', 'All') }}<b>{{ allLines().length }}</b></button>
            </span>
          }
        </h2>
        @if (!toLook().length && !pinned().size && !all()) {
          <p class="mv-allgood"><crm-i m="done" [s]="16" [b]="true" />{{ t('move.map.all_match', '{n, plural, one {The one field matches a field here} other {All # fields match fields here}}.', { n: allLines().length }) }}
            <button type="button" class="btn quiet small" (click)="all.set(true)">{{ t('move.map.show_them', 'Show them') }}</button></p>
        } @else {
          @if (leftOut()) {<p class="meta">{{ t('move.map.left_how', '{n, plural, one {# is left out, having nothing like it here} other {# are left out, having nothing like them here}}: pick a field for one, or New field, to bring it.', { n: leftOut() }) }}</p>}
          <p class="mv-cols" aria-hidden="true"><span>{{ sourceOf(r) }}</span><span></span><span>{{ t('move.here', 'This CRM') }}</span></p>
          <ul class="mv-rows">
            @for (l of lines(); track l.om.source + l.fm.source; let first = $first) {
              @if (first || l.om !== lines()[$index - 1].om) {<li class="mv-obj"><crm-i m="objects" [s]="14" />{{ nameOf(l.om) }}</li>}
              <li [class.red]="!!l.fm.problem && !stagesOf(l)" [class.out]="!l.fm.to && l.fm.note !== 'id' && l.fm.note !== 'created'">
                <span class="mv-src"><span class="mv-nm"><b>{{ nameOf(l.fm) }}</b><crm-info [text]="becomesOf(l)" /></span></span>
                <crm-i m="then" [s]="16" />
                <span class="mv-to">
                  <span class="mv-slot">@if (l.fm.make) {<crm-i m="add" [s]="16" [b]="true" />}</span>
                  <select [attr.aria-label]="t('move.map.fills', 'What {what} fills', { what: nameOf(l.fm) })" [class.unset]="!l.fm.to && l.fm.note !== 'id' && l.fm.note !== 'created'" [disabled]="!l.om.to && !l.om.make" (change)="fills(l, $any($event.target).value)">
                    <option value="" [selected]="!l.fm.to">{{ l.fm.note === 'id' ? t('move.map.id_kept', 'Kept as the record’s id there') : l.fm.note === 'created' ? t('move.map.created_kept', 'Kept as when the record was made') : t('move.map.left_out', 'Left out') }}</option>
                    @if (!specials.includes(l.om.to)) {<option value="+" [selected]="l.fm.make">{{ t('move.map.new_field', 'New field: {name}', { name: nameOf(l.fm) }) }}</option>}
                    @for (f of targets(l.om); track f.name) {<option [value]="f.name" [selected]="l.fm.to === f.name && !l.fm.make">{{ f.label }}</option>}
                  </select>
                </span>
                <span class="mv-notes">
                  @if (l.fm.make) {<span class="mv-flag new">{{ t('move.new', 'New') }}</span><span>{{ l.om.make ? t('move.map.field_with', 'A field of {object}, made with it.', { object: nameOf(l.om) }) : t('move.map.field_made', 'A field on {object}, made in Setup when the trial or the move starts.', { object: target(l.om.to) }) }}</span>}
                  @if (l.fm.adds?.length) {<span class="mv-watch">{{ t('move.map.adds', '{n, plural, one {Adds a choice to the list here: {values}} other {Adds # choices to the list here: {values}}}.', { n: l.fm.adds!.length, values: listed(l.fm.adds!) }) }}</span>}
                  @if (!l.fm.to && l.fm.no_match) {<span class="mv-quiet">{{ t('move.map.no_match', 'Nothing like it here') }}</span>}
                  @if (!l.fm.to && l.fm.note === 'second') {<span class="mv-quiet">{{ t('move.map.second', '{by} fills that here already', { by: l.fm.by }) }}</span>}
                  @if (!l.fm.to && l.fm.note === 'created') {<span class="mv-quiet">{{ t('move.map.created_note', 'It fills no field: each record keeps it as the day it was made.') }}</span>}
                  @if (!l.fm.to && l.fm.note === 'id') {<span class="mv-quiet">{{ t('move.map.id_note', 'It fills no field: each record keeps it out of sight, so a second run finds the record again. Pick New field to show it as well.') }}</span>}
                  @if (l.fm.to === 'owner_id') {<span class="mv-quiet">{{ t('move.map.owner', 'Each owner is matched to a person here, under People.') }}</span>}
                  @if (stagesOf(l)) {<span class="mv-quiet">{{ t('move.map.stages', 'Each stage there becomes a stage here:') }}</span>}
                  @else if (l.fm.problem) {<crm-late>{{ l.fm.problem }}</crm-late>}
                </span>
              </li>
              @if (stagesOf(l); as seen) {
                @for (v of seen; track v) {
                  @let made = l.fm.values?.[v] === '+';
                  <li class="sub" [class.red]="!made && !stageOf(l.om.to, l.fm.values?.[v] || v)">
                    <span class="mv-src"><b>{{ said(v) }}</b></span>
                    <crm-i m="then" [s]="16" />
                    <span class="mv-to"><span class="mv-slot">@if (made) {<crm-i m="add" [s]="16" [b]="true" />}</span>
                      <select [attr.aria-label]="t('move.map.stage', 'The stage {stage} becomes', { stage: said(v) })" (change)="stage(l, v, $any($event.target).value)">
                        @if (!made && !stageOf(l.om.to, l.fm.values?.[v] || v)) {<option value="" selected>{{ t('move.map.pick_stage', 'Pick a stage') }}</option>}
                        @for (s of stages(l.om.to); track s.id) {<option [value]="s.name" [selected]="!made && (l.fm.values?.[v] || v).toLowerCase() === s.name.toLowerCase()">{{ s.name }}</option>}
                        @if (!stageOf(l.om.to, v)) {<option value="+" [selected]="made">{{ t('move.map.new_stage', 'New stage: {name}', { name: said(v) }) }}</option>}
                      </select>
                    </span>
                    <!-- A stage with none of its name here has two lines, set or not, so nothing under it moves as its red goes: what is wrong or done, then the nearest to use or what it became. -->
                    @if (!stageOf(l.om.to, v)) {
                      <span class="mv-notes">
                        @if (made) {<span class="mv-quiet"><span class="mv-flag new">{{ t('move.new', 'New') }}</span>{{ t('move.map.stage_new', 'No stage of that name here: one is made') }}</span>}
                        @else if (!stageOf(l.om.to, l.fm.values?.[v] || v)) {<crm-late>{{ t('move.map.no_stage', 'No stage of that name here: pick the one it becomes') }}</crm-late>}
                        @else {<span class="mv-quiet"><crm-i m="done" [s]="14" [b]="true" />{{ t('move.map.stage_picked', 'No stage of that name here: it becomes the one picked') }}</span>}
                        <span class="mv-near">
                          @if (made) {<span class="mv-quiet">{{ t('move.map.becomes_new', 'Becomes a new stage of {object}', { object: target(l.om.to) }) }}</span><crm-info [text]="t('move.map.stage_made', 'A stage of {object}, made in Setup when the trial or the move starts.', { object: target(l.om.to) })" />}
                          @else if (stageOf(l.om.to, l.fm.values?.[v] || v); as st) {<span class="mv-quiet">{{ t('move.map.becomes_stage', 'Becomes {stage}', { stage: st.name }) }}</span>}
                          @else if (l.fm.nearest?.[v]; as near) {<button type="button" class="btn small" (click)="stage(l, v, near)">{{ t('move.map.use_near', 'Use {stage}', { stage: near }) }}</button><crm-info [text]="t('move.map.near_why', 'The stage here nearest it, by its probability there, or else by its place in the pipeline.')" />}
                        </span>
                      </span>
                    }
                  </li>
                }
              }
            }
          </ul>
        }
      </section>
    } @else {
      <details class="card mv-fold">
        <summary><h2>{{ t('move.map.fields', 'Fields') }}<span class="meta">{{ allLines().length }}</span></h2><crm-i m="opens" [s]="16" /></summary>
        <ul class="mv-rows">
          @for (l of allLines(); track l.om.source + l.fm.source; let first = $first) {
            @if (first || l.om !== allLines()[$index - 1].om) {<li class="mv-obj"><crm-i m="objects" [s]="14" />{{ nameOf(l.om) }}</li>}
            <li [class.out]="!l.fm.to && l.fm.note !== 'id' && l.fm.note !== 'created'">
              <span class="mv-src"><b>{{ nameOf(l.fm) }}</b></span>
              <crm-i m="then" [s]="16" />
              <span class="mv-to"><span class="mv-slot"></span><span class="mv-fixed"><b>{{ l.fm.to ? fieldLabel(l) : l.fm.note === 'id' ? t('move.map.id_kept', 'Kept as the record’s id there') : l.fm.note === 'created' ? t('move.map.created_kept', 'Kept as when the record was made') : t('move.map.left_out', 'Left out') }}</b>@if (madeField(l)) {<span class="mv-flag">{{ t('move.made_flag', 'Made for this move') }}</span>}</span></span>
            </li>
          }
        </ul>
      </details>
    }

    @if (m.users.length && withPeople()) {
      <section class="card mv-map" [attr.aria-label]="t('move.people', 'People')">
        <h2>{{ t('move.people', 'People') }}<span class="meta">{{ t('move.people.matched_any', '{n} of {of} matched', { n: matched().length, of: people().length }) }}</span>
          <crm-info [text]="t('move.people.info_name', 'People there are matched to people here by email, then by name. Someone not here yet keeps their records under their name, and has them the day they join; or hand theirs to someone here now.')" /></h2>
        @if (matched().length) {
          <p class="mv-faces"><crm-i m="done" [s]="16" [b]="true" /><span class="avs">@for (u of matched().slice(0, 12); track u.source) {<crm-face [name]="u.name" size="sm" />}</span><span class="meta">{{ t('move.people.matched_names', 'Matched: {names}', { names: listed(matchedNames()) }) }}</span></p>
        }
        @if (unmatched().length || teams().length) {
          <ul class="mv-rows">
            @for (u of unmatched(); track u.source) {
              <li>
                <span class="mv-src"><span class="mv-nm"><crm-face [name]="u.name || u.email" size="sm" /><b>{{ u.name || u.email }}</b></span>
                  <span class="meta">{{ u.email }}@if (u.records) {<button type="button" class="btn quiet small mv-theirs" [attr.aria-expanded]="open() === u.source" (click)="theirs(u)">{{ t('move.n_records', '{n, plural, one {# record} other {# records}}', { n: u.records }) }}<crm-i m="opens" [s]="14" /></button>}</span></span>
                <crm-i m="then" [s]="16" />
                <span class="mv-to"><span class="mv-slot">@if (u.to) {<crm-face [name]="api.people().get(u.to)" size="sm" />}</span>
                  @if (edit) {
                    <select [attr.aria-label]="t('move.people.who', 'Who has {name}’s records', { name: u.name || u.email })" (change)="hands(u.source, +$any($event.target).value)">
                      <option value="0" [selected]="!u.to">{{ t('move.people.keep', 'Kept as {name}, until they join', { name: u.name || u.email }) }}</option>
                      @for (pp of here(); track pp[0]) {<option [value]="pp[0]" [selected]="u.to === pp[0]">{{ t('move.people.hand_to', 'Hand to {name}', { name: pp[1] }) }}</option>}
                    </select>
                  } @else {<span class="mv-fixed"><b>{{ u.to ? api.people().get(u.to) : t('move.people.keep', 'Kept as {name}, until they join', { name: u.name || u.email }) }}</b></span>}
                </span>
                @if (open() === u.source) {
                  <ul class="mv-theirs-list" [attr.aria-label]="t('move.people.theirs', '{name}’s records', { name: u.name || u.email })">
                    @for (n of owned(); track n.object + n.source_id) {<li>@if (n.to && api.object(n.to)) {<crm-tile [object]="n.to" size="xs" />}<b>{{ n.name || n.source_id }}</b><span class="meta">{{ sourceLabel(n.object) }}</span></li>}
                    @if (owned().length < u.records) {<li class="meta">{{ t('move.people.first', 'The first {n} of them', { n: owned().length }) }}</li>}
                  </ul>
                }
              </li>
            }
            @for (g of teams(); track g.source) {
              <li [class.out]="!g.is_matched">
                <span class="mv-src"><span class="mv-nm"><crm-face [name]="g.name" [team]="true" size="sm" /><b>{{ g.name }}</b></span><span class="meta">{{ t('move.people.team_there', 'A team there') }}</span></span>
                <crm-i m="then" [s]="16" />
                <span class="mv-to"><span class="mv-slot">@if (g.is_matched) {<crm-face [name]="g.name" [team]="true" size="sm" />}</span>
                  <span class="mv-fixed"><b>{{ g.is_matched ? t('move.people.team_here', 'The team {name} here', { name: g.name }) : t('move.people.no_team', 'No team of that name here') }}</b></span></span>
                @if (!g.is_matched) {<span class="mv-notes"><span class="mv-quiet">{{ api.cat()?.alone ? t('move.people.team_alone', 'Its records come with no team: a CRM run by itself has none. It stays on To rebuild with its people.') : t('move.people.team_note', 'Its records come with no team. Teams are made at llocal: make one named {name} first to keep them together.', { name: g.name }) }}</span></span>}
              </li>
            }
          </ul>
        }
      </section>
    }
  `,
})
export class MoveMap {
  readonly mapping = input.required<Mapping>();
  readonly plan = input.required<ImportPlan>();
  readonly run = input.required<ImportRun>();
  readonly editable = input.required<boolean>();
  /** Whether the people there are shown here: once moved, the check says whose records are whose. */
  readonly withPeople = input(true);
  readonly changed = output<Mapping>();
  protected readonly api = inject(Api);
  protected readonly t = t;
  protected readonly num = num;
  protected readonly plainName = plainName;
  protected readonly sourceOf = sourceOf;
  protected readonly sourceIn = sourceIn;
  protected readonly specials = specials;
  protected readonly dups = ['update', 'skip', 'add'];
  protected readonly all = signal(false);
  protected readonly objects = computed(() => (this.api.cat()?.objects ?? []).filter(o => o.kind === 'record' || o.kind === 'detail').sort((a, b) => a.plural_label.localeCompare(b.plural_label)));
  protected readonly here = computed(() => [...this.api.people()]);
  protected readonly people = computed(() => this.mapping().users.filter(u => !u.is_team));
  protected readonly teams = computed(() => this.mapping().users.filter(u => u.is_team));
  protected readonly matched = computed(() => this.people().filter(u => u.is_matched));
  protected readonly unmatched = computed(() => this.people().filter(u => !u.is_matched));
  protected readonly matchedNames = computed(() => {
    const names = this.matched().map(u => (u.matched_by === 'name' ? t('move.people.by_name', '{name}, by name', { name: u.name || '' }) : u.name || u.email || ''));
    return names.length > 6 ? [...names.slice(0, 5), t('move.people.more', '{n} more', { n: names.length - 5 })] : names;
  });
  /** The objects that hold something to bring, and the names of those that hold nothing. */
  protected readonly held = computed(() => heldOf(this.mapping()));
  protected readonly empty = computed(() => this.mapping().objects.filter(om => !this.held().includes(om) && !om.not_read).map(om => om.plural || this.nameOf(om)));
  protected readonly notRead = computed(() => this.mapping().objects.filter(om => om.not_read));
  /** Whether a record moved has nothing that says its owner there: it is then the mover's. */
  protected readonly ownerless = computed(() => this.held().some(om => om.to && this.api.object(om.to)?.kind === 'record' && !om.fields.some(f => f.to === 'owner_id')) && !this.mapping().users.length);
  /** Every field line of what is moved, by object. */
  protected readonly allLines = computed<Line[]>(() => this.held().filter(om => om.to || om.make).flatMap(om => om.fields.map(fm => ({ om, fm }))));
  protected readonly leftOut = computed(() => this.allLines().filter(l => !l.fm.to && l.fm.no_match).length);
  /** The lines worth a look: red, to be made, adding choices, or left out. */
  protected readonly toLook = computed(() => this.allLines().filter(l => l.fm.problem || l.fm.make || l.fm.adds?.length || (!l.fm.to && l.fm.note !== 'id' && l.fm.note !== 'created' && l.fm.note !== 'second')
    || this.stagesOf(l)?.some(v => !this.stageOf(l.om.to, l.fm.values?.[v] || v) || (l.fm.values?.[v] ?? v).toLowerCase() !== v.toLowerCase())));
  /** Lines once shown to look at stay where they are while the person works down the list, set or not, until they leave it. */
  protected readonly pinned = signal(new Set<string>());
  protected readonly lines = computed(() => {
    if (this.all() || !this.toLook().length && !this.pinned().size) return this.allLines();
    const look = new Set(this.toLook().map(key));
    return this.allLines().filter(l => look.has(key(l)) || this.pinned().has(key(l)));
  });
  protected readonly open = signal('');
  protected readonly owned = signal<Noted[]>([]);
  private readonly setup = inject(SetupApi);

  constructor() {
    // What is to look at when the list is first shown, or shown again, is held there.
    effect(() => {
      const shown = !this.all() && this.editable();
      const look = this.toLook();
      untracked(() => this.pinned.set(shown ? new Set([...this.pinned(), ...look.map(key)]) : new Set()));
    });
  }

  /** The objects' card by what it is: a form while it can be changed, what is going where while it moves, then a record of what went. */
  protected readonly title = computed(() => (this.editable() ? t('move.map.objects', 'Objects') : ['loading', 'checking'].includes(this.run().state) ? t('move.rec.going', 'What goes where') : t('move.rec.title', 'What went where')));
  protected nameOf(x: { label?: string; source: string }) { return x.label || plainName(x.source); }
  /** A value another system keeps in small letters ("hold"), as a person reads one. */
  protected said(v: string) { return /^[a-z][a-z _-]*$/.test(v) ? plainName(v) : v; }
  /** What the other system itself calls a thing: a press away, for whoever knows it by that. */
  protected there(name: string) { return t('move.map.there_name', '{source} calls it {name}', { source: sourceOf(this.run()), name }); }
  protected listed(values: string[]) { return list(values.length > 4 ? [...values.slice(0, 3), t('move.people.more', '{n} more', { n: values.length - 3 })] : values); }
  /** What a field there becomes here, in words: behind its (i), with what the other system calls it. */
  protected becomesOf(l: Line) {
    const fm = l.fm, there = fm.label && fm.label !== fm.source ? this.there(fm.source) + ' ' : '';
    const what = fm.to === 'owner_id' ? t('move.map.becomes.owner_name', 'Each record’s owner there is matched to a person here by email, then by name, as People shows; someone not here keeps their records under their name until they join, or is handed to someone here.')
      : fm.note === 'second' ? t('move.map.becomes.second', 'Left out: {by} there fills the same field here.', { by: fm.by ?? '' })
      : fm.to === '_name' ? t('move.map.becomes.whole', 'A whole name: the last word becomes the last name, the rest the first name.')
      : fm.make ? t('move.map.becomes.new', 'A new field, made for it, holds each record’s value.')
      : fm.to ? t('move.map.becomes.fills', 'Each record’s value fills {field} here.', { field: this.fieldLabel(l) })
      : fm.note === 'id' ? t('move.map.becomes.id', 'Kept on each record, out of sight, so a second run finds it again.')
      : fm.note === 'created' ? t('move.map.becomes.created', 'Kept as the day each record was made.')
      : t('move.map.becomes.left', 'Left out: its values stay behind. Pick a field for it to bring them.');
    return there + what;
  }
  protected one(object: string) { return (this.api.object(object)?.label ?? object).toLowerCase(); }
  /** What a stage or every record needs that nothing fills, and what the person gave for it. */
  protected asked(om: ObjectMap): Needed[] {
    const given = Object.keys(om.defaults ?? {}).filter(f => om.defaults![f] && !om.needs?.some(n => n.field === f)).map(f => ({ field: f, label: this.api.field(om.to, f)?.label ?? f, rows: 0 }));
    return [...(om.needs ?? []), ...given];
  }
  protected choices(object: string, field: string) { const f = this.api.field(object, field); return f?.type === 'picklist' ? (f.values ?? []).filter(v => v.is_active) : undefined; }
  protected unmapped(om: ObjectMap) { return om.fields.filter(f => !f.to && f.note !== 'id'); }
  protected sourceLabel(source: string) { const o = this.mapping().objects.find(x => x.source === source); return o?.label || plainName(source); }
  protected special(k: string) { return k === 'activity' ? t('move.map.activities', 'Activities, on timelines') : t('move.map.files', 'Files, on records'); }
  protected target(to: string) { return this.api.object(to)?.plural_label ?? (specials.includes(to) ? this.special(to) : to); }
  protected dup(d: string | undefined, was = false) {
    if (was) return d === 'skip' ? t('move.map.dup.skipped', 'Was left as it is') : d === 'add' ? t('move.map.dup.added', 'Was added as another') : t('move.map.dup.updated', 'Updated it');
    return d === 'skip' ? t('move.map.dup.skip', 'Leave it as it is') : d === 'add' ? t('move.map.dup.add', 'Add another') : t('move.map.dup.update', 'Update it');
  }
  protected madeObject(to: string) { return !!to && !!this.plan().made?.some(x => x.object === to && !x.field); }
  protected madeField(l: Line) { return !!this.plan().made?.some(x => x.object === l.om.to && x.field === l.fm.to); }
  protected fieldLabel(l: Line) { return this.targets(l.om).find(f => f.name === l.fm.to)?.label ?? this.api.field(l.om.to, l.fm.to)?.label ?? l.fm.to; }
  protected stages(object: string) { return (this.api.cat()?.pipelines ?? []).filter(p => p.object === object).flatMap(p => p.stages.filter(s => s.is_active)); }
  protected stageOf(object: string, name: string) { return this.stages(object).find(s => s.name.toLowerCase() === name.toLowerCase()); }
  /** The values a stage field has there, each to be given one of ours. */
  protected stagesOf(l: Line) { return l.fm.to && this.api.field(l.om.to, l.fm.to)?.type === 'stage' && l.fm.seen?.length ? l.fm.seen : undefined; }
  /** The fields a source field may fill: those a person may set, and the owner. */
  protected targets(om: ObjectMap): Pick<Field, 'name' | 'label'>[] {
    if (om.to === 'activity') return [{ name: 'kind', label: t('move.act.kind', 'Type') }, { name: 'direction', label: t('move.act.direction', 'Direction') }, { name: 'occurred_at', label: t('move.act.date', 'Date') },
      { name: 'ends_at', label: t('move.act.end', 'End') }, { name: 'from', label: t('move.act.from', 'From') }, { name: 'to', label: t('move.act.to', 'To') }, { name: 'cc', label: t('move.act.cc', 'Cc') },
      { name: 'subject', label: t('move.act.subject', 'Subject') }, { name: 'body', label: t('move.act.body', 'Body') }, { name: 'duration_seconds', label: t('move.act.duration', 'Duration') },
      { name: 'outcome', label: t('move.act.outcome', 'Outcome') }, { name: 'is_public', label: t('move.act.public', 'Public') }, { name: 'on', label: t('move.act.on', 'On a record') }];
    if (om.to === 'file') return [{ name: 'name', label: t('move.file.name', 'File name') }, { name: 'on', label: t('move.act.on', 'On a record') }];
    const o = this.api.object(om.to);
    const whole = o?.fields.some(f => f.name === 'first_name') && o.fields.some(f => f.name === 'last_name') ? [{ name: '_name', label: t('move.map.whole_name', 'Full name, split into first and last') }] : [];
    return [...whole, ...(o?.fields ?? []).filter(f => f.name === 'owner_id' || (!f.is_read_only && f.type !== 'formula' && f.type !== 'auto_number' && !['created_at', 'updated_at', 'created_by', 'updated_by', 'id', 'last_activity_at', 'owner_team_id'].includes(f.name)) || (f.type === 'rollup' && o?.fields.some(x => x.name === 'has_manual_' + f.name)))];
  }

  private edit(change: (m: Mapping) => void) {
    const next = structuredClone(this.mapping());
    change(next);
    this.changed.emit(next);
  }
  protected becomes(source: string, to: string) {
    this.edit(m => {
      const om = m.objects.find(o => o.source === source)!;
      om.make = to === '+';
      om.to = to === '+' ? '' : to;
      om.problem = '';
      om.suggest = !om.make;
      for (const fm of om.fields) {
        fm.problem = '';
        if (om.make) Object.assign(fm, { to: fm.to || fm.source.toLowerCase(), make: true });
      }
    });
  }
  protected fill(source: string, how: string) { this.edit(m => (m.objects.find(o => o.source === source)!.fill = how as '' | 'replace')); }
  /** A need answered: a value for every record that lacks one ("=Price"), or the column it is in ("@Reason"). */
  protected give(om: ObjectMap, n: Needed, choice: string) {
    this.edit(m => {
      const o = m.objects.find(x => x.source === om.source)!;
      o.defaults = { ...(o.defaults ?? {}) };
      if (choice.startsWith('@')) {
        delete o.defaults[n.field];
        Object.assign(o.fields.find(f => f.source === choice.slice(1))!, { to: n.field, make: false, problem: '' });
      } else o.defaults[n.field] = choice.slice(1);
    });
  }
  /** One press lists whose records a person there had, by name; a second closes it. */
  protected async theirs(u: UserMap) {
    if (this.open() === u.source) return this.open.set('');
    this.owned.set([]);
    this.open.set(u.source);
    this.owned.set(await this.setup.owned(this.run().id, u.source));
  }
  protected duplicates(source: string, d: string) { this.edit(m => (m.objects.find(o => o.source === source)!.duplicates = d)); }
  protected fills(l: Line, to: string) {
    this.edit(m => {
      const fm = m.objects.find(o => o.source === l.om.source)!.fields.find(f => f.source === l.fm.source)!;
      Object.assign(fm, { to: to === '+' ? fm.source : to, make: to === '+', problem: '', adds: undefined, no_match: false });
    });
  }
  protected stage(l: Line, from: string, to: string) {
    this.edit(m => {
      const fm = m.objects.find(o => o.source === l.om.source)!.fields.find(f => f.source === l.fm.source)!;
      fm.values = { ...(fm.values ?? {}), [from]: to };
      fm.problem = '';
    });
  }
  protected hands(source: string, to: number) { this.edit(m => (m.users.find((u: UserMap) => u.source === source)!.to = to || undefined)); }
}
