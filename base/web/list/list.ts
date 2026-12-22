import { Component, ElementRef, ViewEncapsulation, afterRenderEffect, computed, effect, inject, input, signal, untracked, viewChild } from '@angular/core';
import { NgTemplateOutlet } from '@angular/common';
import { Title } from '@angular/platform-browser';
import { Router, RouterLink } from '@angular/router';
import { Api, Field, Filter, Obj, Rec, Totals, View, refusal } from '../api';
import { again } from '../again';
import { appName } from '../shell/app';
import { Board } from '../board/board';
import { FilterAdd, filterable, words } from './filters';
import { Dialog, RecordForm } from '../form/form';
import { num } from '../format';
import { t } from '../i18n';
import { InputOf } from '../form/input';
import { Count, Glyph, Tile } from '../marks/marks';
import { Pop } from '../marks/pop';
import { RunFlow } from '../record/run-flow';
import { SameMerge } from '../same/merge';
import { Shell } from '../shell/shell';
import { Table, summary } from './table';
import { Toasts } from '../../ui';
import { State } from '../marks/state';

const same = (a: unknown, b: unknown) => JSON.stringify(a) === JSON.stringify(b);

/**
 * A list of any object's records: its views (All, Mine, Recently viewed, the saved ones),
 * the filters in force as chips, the table or the board, and the dark bar that rises when
 * rows are ticked. What differs from the saved view is in the address, so a changed list can
 * be linked to, and "Save changes" keeps it as a view.
 */
@Component({
  selector: 'app-list',
  styleUrl: './list.css',
  encapsulation: ViewEncapsulation.None,
  imports: [State, Board, NgTemplateOutlet, RouterLink, Count, Dialog, FilterAdd, Glyph, InputOf, Pop, RecordForm, RunFlow, SameMerge, Table, Tile],
  template: `
    @if (o(); as o) {
      <div class="viewbar">
        <nav class="views" [attr.aria-label]="t('list.views', 'Views')">
          @for (v of shown(); track v.id) {
            <a [class.on]="v.id === current()?.id" [attr.aria-current]="v.id === current()?.id ? 'true' : null" href="" (click)="$event.preventDefault(); pick(v)">{{ v.name }}</a>
          }
          @if (folded().length) {
            <a class="vmore" href="" #vm aria-haspopup="menu" (click)="$event.preventDefault(); more.toggle(vm)">{{ t('list.more_views', '{n} more', { n: folded().length }) }}<crm-i m="opens" [s]="14" [b]="true" /></a>
          }
        </nav>
        <crm-pop #more role="menu">
          @for (v of folded(); track v.id) {
            <div class="vrow"><button type="button" role="menuitem" [class.on]="v.id === current()?.id" (click)="pick(v)">{{ v.name }}</button>@if (v.is_mine || api.me()?.is_admin) {<button type="button" class="btn quiet sm icon" [attr.aria-label]="t('list.delete_view', 'Delete the view {name}', { name: v.name })" (click)="dropView(v)"><crm-i m="delete" [s]="16" /></button>}</div>
          }
        </crm-pop>
        <div class="viewbar-a">
          @if (groupBy()) {
            <div class="seg worded hide-phone" role="group" [attr.aria-label]="t('list.layout', 'Layout')">
              <button type="button" [class.on]="!board()" [attr.aria-label]="t('list.as_list', 'As a list')" [attr.aria-pressed]="!board()" (click)="go({ as: 'list' })"><crm-i m="as-list" [s]="18" />{{ t('list.list_word', 'List') }}</button>
              <button type="button" [class.on]="board()" [attr.aria-label]="t('list.as_board', 'As a board')" [attr.aria-pressed]="board()" (click)="go({ as: 'board' })"><crm-i m="as-board" [s]="18" />{{ t('list.board_word', 'Board') }}</button>
            </div>
          }
          @if (o.may.create && !(state() === 'ready' && !rows().length && !board() && !narrowed())) {
            <button type="button" class="btn newbtn" (click)="shell.new(o.name, {}, true)"><crm-i m="new" [s]="18" />{{ t('shell.new', 'New') }}</button>
          }
        </div>
      </div>
      <div class="filterbar" [attr.aria-label]="t('list.filters', 'Filters')" [style.display]="bare() ? 'none' : null">
        <div class="fchips">
          @if (board() && pipes().length > 1) {
            <button type="button" class="chip pipe" #pb aria-haspopup="menu" [attr.aria-label]="t('list.pipeline', 'Pipeline: {name}', { name: pipe()!.name })" (click)="pipem.toggle(pb)">{{ t('list.pipeline_word', 'Pipeline') }}<b>{{ pipe()!.name }}</b><crm-i m="opens" [s]="14" [b]="true" /></button>
            <crm-pop #pipem role="menu"><p class="cmenu-h only-phone">{{ t('list.pipeline_word', 'Pipeline') }}</p>@for (p of pipes(); track p.id) {<button type="button" role="menuitem" [class.on]="p.id === pipe()!.id" [attr.aria-current]="p.id === pipe()!.id ? 'true' : null" (click)="choosePipe(p.id)">{{ p.name }}@if (p.id === pipe()!.id) {<crm-i m="done" [s]="16" class="cur" />}</button>}</crm-pop>
          }
          <button type="button" class="fglyph" #fg [attr.aria-label]="t('list.filter', 'Filter')" [title]="t('list.filter', 'Filter')" (click)="phone() ? fsheetPop()!.toggle(fg) : adder.toggle(fg)"><crm-i m="filters" [s]="16" /></button>
          @if (whose(); as w) {
            <span class="chip fchip whose">
              <button type="button" class="fchip-b" #wb aria-haspopup="menu" [attr.aria-label]="t('list.whose_is', 'Whose records: {whose}. Change', { whose: whoseWord(w) })" (click)="whoseMenu.toggle(wb)"><crm-i m="owner" [s]="14" />{{ whoseWord(w) }}<crm-i m="opens" [s]="12" [b]="true" /></button>
              @if (w !== (current()?.scope ?? 'all')) {<button type="button" class="fchip-x" [attr.aria-label]="t('list.whose_back', 'Back to the view’s own: {whose}', { whose: whoseWord(current()?.scope ?? 'all') })" [title]="t('list.remove_word', 'Remove')" (click)="go({ scope: current()?.scope ?? 'all' })"><crm-i m="remove" [s]="12" [b]="true" /></button>}
            </span>
            <crm-pop #whoseMenu role="menu"><p class="cmenu-h">{{ t('list.whose', 'Whose records') }}</p>@for (s of scopes(); track s) {<button type="button" role="menuitem" [class.on]="s === w" (click)="go({ scope: s })">{{ whoseWord(s) }}@if (s === w) {<crm-i m="done" [s]="16" class="cur" />}</button>}</crm-pop>
          }
          @for (c of chips(); track $index) {
            <ng-container *ngTemplateOutlet="chipT; context: { $implicit: c, cls: 'hide-phone' }" />
          }
          @if (chips().length) {
            <button type="button" class="chip only-phone" #fc (click)="fsheetPop()?.toggle(fc)">{{ t('list.filters', 'Filters') }}<crm-count [n]="chips().length" /></button>
          }
          @if (openable()) {
            <button type="button" class="chip opensw hide-phone" aria-pressed="false" (click)="onlyOpen()"><i class="minisw" aria-hidden="true"></i>{{ t('list.only_open', 'Open only') }}</button>
          }
          @if (phone()) {
          <crm-pop #fsheet look="pop fsheet" [role]="'dialog'" [label]="t('list.filters', 'Filters')">
            <h2 class="sheet-t">{{ t('list.filters', 'Filters') }}</h2>
            @if (openable()) {<div class="fsheet-chips"><button type="button" class="chip opensw" aria-pressed="false" (click)="onlyOpen()"><i class="minisw" aria-hidden="true"></i>{{ t('list.only_open', 'Open only') }}</button></div>}
            @if (chips().length) {
              <div class="fsheet-chips">
                @for (c of chips(); track $index) {
                  <ng-container *ngTemplateOutlet="chipT; context: { $implicit: c, cls: '' }" />
                }
              </div>
            }
            @if (!board()) {
              <div class="fsheet-sort" role="group" [attr.aria-label]="t('list.sort', 'Sort')">
                <label for="sortby" class="meta">{{ t('list.sort_by', 'Sort by') }}</label>
                <select id="sortby" #sb (change)="sortTo(sb.value, sortDown())">
                  <option value="" [selected]="!sortPicked()">{{ t('list.sort_view', 'The view’s own order') }}</option>
                  @for (f of sortable(); track f.name) {<option [value]="f.name" [selected]="f.name === sortField()">{{ f.label }}</option>}
                </select>
                <!-- Its room is kept while the view sorts its own way, so nothing in the sheet moves when a field is picked. -->
                <div class="seg wide" role="radiogroup" [attr.aria-label]="t('list.order', 'Order')" [style.opacity]="sortPicked() ? null : 0" [attr.inert]="sortPicked() ? null : ''">
                  <button type="button" role="radio" [class.on]="!sortDown()" [attr.aria-checked]="!sortDown()" (click)="sortTo(sortField(), false)">{{ ways(sortField())[0] }}</button>
                  <button type="button" role="radio" [class.on]="sortDown()" [attr.aria-checked]="sortDown()" (click)="sortTo(sortField(), true)">{{ ways(sortField())[1] }}</button>
                </div>
              </div>
            }
            <!-- On a phone the rows have no columns to arrange, and the export is here. -->
            @if (!board()) {<div class="fsheet-x"><ng-container *ngTemplateOutlet="exportT" /></div>}
            <div class="pop-f"><button type="button" class="btn quiet" (click)="fsheet.close(false); editing.set(undefined); adder.show(fg)"><crm-i m="add" [s]="16" />{{ t('list.add_filter', 'Add filter') }}</button><span class="grow"></span><button type="button" class="btn" (click)="fsheet.close()">{{ t('common.done', 'Done') }}</button></div>
          </crm-pop>
          }
          <button type="button" class="chipadd word" #fa [attr.aria-label]="t('list.add_a_filter', 'Add a filter')" (click)="editing.set(undefined); adder.toggle(fa)"><crm-i m="add" [s]="14" [b]="true" /><span [class.hide-phone]="chips().length">{{ t('list.filter', 'Filter') }}</span></button>
          <crm-pop #adder look="pop">
            @if (adder.open()) {
              @if (editing() != null) {
                <crm-filter-add [object]="o" [columns]="columnNames()" [editing]="filters()[editing()!]" (add)="adder.close(); swap(editing()!, $event)" />
              } @else {
                <crm-filter-add [object]="o" [columns]="columnNames()" (add)="adder.close(); go({ f: [...filters(), ...$event] })" />
              }
            }
          </crm-pop>
          <ng-template #exportT>
            @if (state() === 'failed' || totals()?.count === 0 && !totals()?.uncounted) {
              <!-- Nothing to write: no export is offered until there is. -->
            } @else if (totals()?.uncounted || !totals()) {
              <button type="button" class="btn quiet sm" [attr.aria-label]="t('list.export', 'Export to CSV')" [title]="t('list.export', 'Export to CSV')" [disabled]="exporting()" (click)="export()"><crm-i m="export" [s]="18" />{{ t('list.export_as_csv', 'Export as CSV') }}</button>
            } @else {
              <button type="button" class="btn quiet sm" [attr.aria-label]="t('list.export_n', '{n, plural, one {Export # {one, lower} to CSV} other {Export # {many, lower} to CSV}}', { n: totals()!.count, one: o.label, many: o.plural_label })" [title]="t('list.export', 'Export to CSV')" [disabled]="exporting()" (click)="export()"><crm-i m="export" [s]="18" />{{ t('list.export_count_csv', 'Export {n, number} as CSV', { n: totals()!.count }) }}</button>
            }
          </ng-template>
          <ng-template #chipT let-c let-cls="cls">
            <span class="chip fchip" [class]="cls">
              @if (c.at != null) {<button type="button" class="fchip-b" #cb aria-haspopup="dialog" [attr.aria-label]="t('list.change_filter', 'Change the filter {label} {value}', { label: c.label, value: c.value })" (click)="edit(c.at, cb)">{{ c.label }}<b>{{ c.value }}</b></button>} @else {<span class="fchip-b">{{ c.label }}<b>{{ c.value }}</b></span>}
              <button type="button" class="fchip-x" [attr.aria-label]="t('list.remove_filter', 'Remove the filter {label} {value}', { label: c.label, value: c.value })" [title]="t('list.remove_word', 'Remove')" (click)="c.remove()"><crm-i m="remove" [s]="12" [b]="true" /></button>
            </span>
          </ng-template>
        </div>
        @if (o.may.create && !(state() === 'ready' && !rows().length && !board() && !narrowed())) {<button type="button" class="btn sm newp only-phone" (click)="shell.new(o.name, {}, true)"><crm-i m="new" [s]="16" />{{ t('shell.new', 'New') }}</button>}
        @if (groupBy()) {
          <div class="seg only-phone" role="group" [attr.aria-label]="t('list.layout', 'Layout')">
            <button type="button" [class.on]="!board()" [attr.aria-label]="t('list.as_list', 'As a list')" (click)="go({ as: 'list' })"><crm-i m="as-list" [s]="18" /></button>
            <button type="button" [class.on]="board()" [attr.aria-label]="t('list.as_board', 'As a board')" (click)="go({ as: 'board' })"><crm-i m="as-board" [s]="18" /></button>
          </div>
        }
        @if (changed()) {
          <span class="recm">
            @if (mayUpdate()) {<button type="button" class="btn sm saveview changed" [disabled]="savingNow()" (click)="saveNow()">{{ t('common.save', 'Save') }}</button>}
            <button type="button" class="btn sm saveas" [class.saveview]="!mayUpdate()" [class.changed]="!mayUpdate()" [class.quiet]="mayUpdate()" #sv aria-haspopup="dialog" (click)="startSave(); saver.toggle(sv)">{{ t('list.save_as_new', 'Save as new') }}<crm-i m="opens" [s]="12" [b]="true" /></button>
            <crm-pop #saver look="pop savepop">
              <h2 class="sheet-t">{{ t('list.save_view', 'Save this view') }}</h2>
              <form (submit)="$event.preventDefault(); save(saver)" [attr.aria-label]="t('list.save_view', 'Save this view')">
                <div class="field"><label for="vn">{{ t('list.view_name', 'Name') }}</label><input id="vn" #vn autofocus [value]="viewName()" (focus)="named(vn)" (input)="viewName.set(vn.value)" /></div>
                @if (api.me()?.is_admin && !api.cat()?.alone) {
                  <div class="seg wide" role="radiogroup" [attr.aria-label]="t('list.who_sees', 'Who sees it')">
                    <button type="button" role="radio" [class.on]="onlyMe()" [attr.aria-checked]="onlyMe()" (click)="onlyMe.set(true)"><crm-i m="person" [s]="16" />{{ t('list.only_me', 'Only me') }}</button>
                    <button type="button" role="radio" [class.on]="!onlyMe()" [attr.aria-checked]="!onlyMe()" (click)="onlyMe.set(false)"><crm-i m="people" [s]="16" />{{ t('list.everyone', 'Everyone') }}</button>
                  </div>
                }
                @if (saveError()) {<p class="field-error" role="alert">{{ saveError() }}</p>}
                <div class="pop-f"><button type="button" class="btn quiet sm" (click)="saver.close()">{{ t('common.cancel', 'Cancel') }}</button><button class="btn primary sm" [disabled]="!viewName().trim()">{{ t('common.save', 'Save') }}</button></div>
              </form>
            </crm-pop>
            <button type="button" class="btn quiet sm reset" (click)="pick(current()!)">{{ t('list.reset', 'Reset') }}</button>
          </span>
        }
        <span class="end">
          @if (board() && totals(); as tt) {
            <span class="boardsum"><span class="meta">{{ t('list.open', '{n, number} open', { n: tt.count }) }}</span>@if (sums()[0]; as s) {@if (tt.sums?.[s] != null) {<b>{{ api.money(tt.sums![s]!) }}</b>}}</span>
          } @else if (!board()) {
            <button type="button" class="btn quiet sm" [class.on]="arranging()" [attr.aria-pressed]="arranging()" (click)="arranging.set(!arranging())"><crm-i m="columns" [s]="18" />{{ t('list.columns', 'Columns') }}</button>
            <ng-container *ngTemplateOutlet="exportT" />
          }
        </span>
      </div>

      @if (board()) {
        <crm-board [object]="o" [query]="boardQuery()" [pipeline]="pipe()" [group]="groupBy()!" [refresh]="tick()" (totals)="totals.set($event)" />
      } @else if (state() === 'failed') {
        @if (asked400()) {
          <crm-state m="filters" [line]="problem()"><button type="button" class="btn primary" (click)="adder.show(fa)"><crm-i m="add" [s]="18" />{{ t('list.add_a_filter', 'Add a filter') }}</button></crm-state>
        } @else {
          <crm-state m="failed" tone="bad" [line]="problem() || t('list.failed', 'The {plural, lower} didn’t load.', { plural: o.plural_label })"><button type="button" class="btn" (click)="load()"><crm-i m="refresh" [s]="18" />{{ t('common.try_again', 'Try again') }}</button></crm-state>
        }
      } @else if (state() === 'loading') {
        <div class="sheet skel-t" role="status" [attr.aria-label]="t('common.loading', 'Loading')">
          @for (r of bones; track r) {<div class="skel-r"><span class="skel sq"></span><span class="skel" [style.width.%]="18 + (r * 7) % 14"></span><span class="skel only-phone" [style.width.px]="56"></span><span class="skel" [style.width.%]="12 + (r * 5) % 9"></span><span class="skel only-phone" [style.width.px]="40"></span><span class="skel hide-phone" [style.width.%]="10"></span><span class="skel hide-phone" [style.width.%]="7 + (r * 3) % 5"></span><span class="skel hide-phone" [style.width.%]="6"></span></div>}
        </div>
      } @else if (!rows().length) {
        @if (narrowed()) {
          <crm-state m="filters" [line]="chips().length === 1 && q() ? t('list.none_with', 'No {plural, lower} with “{q}”', { plural: o.plural_label, q: q() }) : t('list.none_match', 'No {plural, lower} match', { plural: o.plural_label })"><button type="button" class="btn" (click)="go({ f: [], scope: 'all', q: '' })">{{ t('list.clear_filters', 'Clear filters') }}</button></crm-state>
        } @else {
          <crm-state class="fresh" [line]="t('list.none_yet', 'No {plural, lower} yet', { plural: o.plural_label })">
            <svg tile class="mini pic" viewBox="0 0 220 84" width="220" height="84" role="img" [attr.aria-label]="t('list.flowing', 'Records flowing into {plural, lower}', { plural: o.plural_label })">
              <path class="stream thin" d="M58 44C84 26 104 60 136 42"/>
              @for (c of [[-10, 34, 30], [7, 44, 40], [-4, 30, 52]]; track $index) {<g class="pc old" [attr.transform]="'translate(' + c[1] + ' ' + c[2] + ') rotate(' + c[0] + ') scale(.5)'"><rect x="-38" y="-25" width="76" height="50" rx="10"/><path class="l" d="M-26 -10h40M-26 0h28M-26 10h48"/></g>}
              <circle class="glow" cx="176" cy="42" r="40"/>
            </svg>
            <crm-tile tile [object]="o.name" size="lg" />
            @if (o.may.create) {
              <div class="state-a"><button type="button" class="btn primary" (click)="shell.new(o.name, {}, true)"><crm-i m="new" [s]="18" />{{ t('list.new_one', 'New {object, lower}', { object: o.label }) }}</button>@if (o.name === 'lead' && api.cat()?.me?.is_admin) {<a class="btn quiet" routerLink="/setup/import">{{ t('list.import', 'Import') }}</a><a class="btn quiet" routerLink="/setup/forms">{{ t('list.web_forms', 'Web forms') }}</a>}</div>
            }
          </crm-state>
        }
      } @else {
        <crm-table [class.reading]="reading()" [object]="o" [columns]="columns()" [arranging]="arranging()" [more]="unshown()" (column)="toggleColumn($event)" [rows]="rows()" [sort]="sort()" [totals]="totals()" [live]="lit()" [picks]="o.may.change || o.may.delete || campaignable()" [(selected)]="selected" (sortBy)="sortBy($event)" (patched)="patch($event)" />
        <div #end class="pager" aria-hidden="true">@if (paging()) {<span class="dots"><i></i><i></i><i></i></span>}</div>
      }

      @if (selected().size; as n) {
        <div class="bulk" role="toolbar" [attr.aria-label]="t('list.selected', '{n, number} selected', { n })">
          <span class="n">{{ num(n) }}</span>@if (pickedSum() != null) {<span class="sum">{{ api.money(pickedSum()!) }}</span>}<span class="sep"></span>
          @if (o.may.change) {
            @if (!api.cat()?.alone && owner()) {
              <button type="button" #ob (click)="bulkField.set(owner()); held.set({}); bulkpop.toggle(ob)"><crm-i m="owner" [s]="18" />{{ t('list.owner', 'Owner') }}</button>
            }
            <button type="button" #eb (click)="bulkField.set(undefined); held.set({}); bulkpop.toggle(eb)"><crm-i m="edit" [s]="18" />{{ t('common.edit', 'Edit') }}</button>
            <crm-pop #bulkpop look="pop bulkpop">
              @if (bulkField(); as f) {
                <div class="field"><label for="bulkf">{{ f.label }}</label><crm-input [object]="o.name" [field]="f" [rec]="held()" for="bulkf" (changed)="held.set($event)" /></div>
                <div class="pop-f"><button type="button" class="btn quiet sm" (click)="bulkpop.close()">{{ t('common.cancel', 'Cancel') }}</button><button type="button" class="btn primary sm" [disabled]="held()[f.name] === undefined" (click)="bulkpop.close(); changeTo(f)">{{ t('list.change_n', 'Change {n, number}', { n }) }}</button></div>
              } @else {
                <div class="fadd-list tall" role="listbox">
                  @for (f of changeable(); track f.name) {<button type="button" class="fadd-opt" role="option" (click)="bulkField.set(f)">{{ f.label }}</button>}
                </div>
              }
            </crm-pop>
          }
          @if (campaignable()) {
            <button type="button" class="wide" #cpb (click)="held.set({}); camp.toggle(cpb)"><crm-i m="campaign" [s]="18" />{{ t('list.campaign', 'Campaign') }}</button>
            <crm-pop #camp look="pop bulkpop">
              <div class="field"><label for="bulkc">{{ t('list.add_to_campaign', 'Add to campaign') }}</label><crm-input object="campaign_member" [field]="campaignField()!" [rec]="held()" for="bulkc" [makes]="true" (changed)="held.set($event)" (make)="camp.close(); newCampaign.set($event)" /></div>
              <div class="pop-f"><button type="button" class="btn quiet sm" (click)="camp.close()">{{ t('common.cancel', 'Cancel') }}</button><button type="button" class="btn primary sm" [disabled]="held()['campaign_id'] == null" (click)="camp.close(); addToCampaign()">{{ t('list.add_n', 'Add {n, number}', { n }) }}</button></div>
            </crm-pop>
          }
          @if (campaignable()) {<button type="button" class="wide" (click)="toSequence()"><crm-i m="send" [s]="18" />{{ t('list.sequence', 'Sequence') }}</button>}
          @if (o.may.change) {<button type="button" class="wide" #rfb [disabled]="n > 250" [title]="n > 250 ? t('flow.run_most', 'A flow runs on 250 at once at most') : ''" (click)="runner.show(rfb)"><crm-i m="by-hand" [s]="18" />{{ t('flow.run_a_flow', 'Run a flow') }}</button>}
          @if (n === 2 && o.may.delete && o.fields.some(f => f.name === 'owner_id')) {
            <button type="button" class="wide" (click)="merging.set(true)"><crm-i m="merge" [s]="18" />{{ t('list.merge', 'Merge') }}</button>
          }
          @if (o.may.delete) {
            <button type="button" class="wide" (click)="deleting.set(true)"><crm-i m="delete" [s]="18" />{{ t('common.delete', 'Delete') }}</button>
          }
          @if (o.may.delete || campaignable() || o.may.change) {
            <button type="button" class="only-phone" #mb [attr.aria-label]="t('shell.more', 'More')" (click)="bmore.toggle(mb)"><crm-i m="more" /></button>
            <crm-pop #bmore role="menu">
              @if (o.may.change && n <= 250) {<button type="button" role="menuitem" (click)="runner.show(mb)"><crm-i m="by-hand" [s]="18" />{{ t('flow.run_a_flow', 'Run a flow') }}</button>}
              @if (campaignable()) {<button type="button" role="menuitem" #cpm (click)="held.set({}); camp()?.show(mb)"><crm-i m="campaign" [s]="18" />{{ t('list.campaign', 'Campaign') }}</button>}
              @if (n === 2 && o.may.delete && o.fields.some(f => f.name === 'owner_id')) {<button type="button" role="menuitem" (click)="merging.set(true)"><crm-i m="merge" [s]="18" />{{ t('list.merge', 'Merge') }}</button>}
              @if (o.may.delete) {<button type="button" role="menuitem" (click)="deleting.set(true)"><crm-i m="delete" [s]="18" />{{ t('common.delete', 'Delete') }}</button>}
            </crm-pop>
          }
          <span class="sep"></span>
          <button type="button" class="x" [attr.aria-label]="t('list.clear_selection', 'Clear the selection')" (click)="selected.set(none)"><crm-i m="close" [s]="18" /></button>
        </div>
        <crm-run-flow #runner [object]="o.name" [ids]="[...selected()]" />
        @if (merging() && selected().size === 2) {
          @defer {<crm-same-merge [object]="o.name" [from]="picked()[0]" [other]="picked()[1]['id']" (merged)="merging.set(false); selected.set(none)" (closed)="merging.set(false)" />}
        }
        @if (newCampaign() != null) {
          <crm-record-form object="campaign" [preset]="{ name: newCampaign() }" [open]="true" (openChange)="newCampaign.set(undefined)" (saved)="held.set({ campaign_id: $event['id'], 'campaign_id.name': $event['name'] }); addToCampaign()" />
        }
        <crm-dialog [open]="deleting()" (closed)="deleting.set(false)">
          <h2 head>{{ t('list.delete_title', '{n, plural, one {Delete # {one, lower}?} other {Delete # {many, lower}?}}', { n, one: o.label, many: o.plural_label }) }}</h2>
          <div class="dialog-body"><p>{{ t('list.delete_line', 'They go to the Recycle Bin, where they can be restored.') }}</p></div>
          <footer class="dialog-foot"><button type="button" class="btn quiet" (click)="deleting.set(false)">{{ t('common.cancel', 'Cancel') }}</button><button type="button" class="btn primary" (click)="remove()">{{ t('list.delete_n', 'Delete {n, number}', { n }) }}</button></footer>
        </crm-dialog>
      }
    } @else if (api.catalog.error()) {
      <crm-state m="failed" tone="bad" [line]="t('common.crm_failed', 'The CRM didn’t load. Check your connection.')"><button type="button" class="btn" (click)="api.catalog.reload()"><crm-i m="refresh" [s]="18" />{{ t('common.try_again', 'Try again') }}</button></crm-state>
    } @else if (api.cat()) {
      <crm-state m="bullets" [line]="t('list.no_such', 'There’s no such list, or it isn’t yours to see.')"><a class="btn" href="/">{{ t('common.go_home', 'Go home') }}</a></crm-state>
    }
  `,
})
export class List {
  /** From the address: the object, and what differs from the saved view. */
  readonly object = input.required<string>();
  readonly view = input<string>();
  readonly as = input<string>();
  readonly f = input<string>();
  readonly scope = input<string>();
  readonly s = input<string>();
  readonly cols = input<string>();
  readonly q = input<string>();

  protected readonly api = inject(Api);
  protected readonly shell = inject(Shell);
  private readonly router = inject(Router);
  private readonly toasts = inject(Toasts);
  private readonly title = inject(Title);
  protected readonly t = t;
  protected readonly num = num;
  protected readonly bones = [0, 1, 2, 3, 4, 5, 6, 7];
  protected readonly none = new Set<number>();
  private readonly end = viewChild<ElementRef<HTMLElement>>('end');
  protected readonly camp = viewChild<Pop>('camp');
  protected readonly fsheetPop = viewChild<Pop>('fsheet');
  /** The table's head is being arranged: each column can be taken off where it stands, and another added at its end. */
  protected readonly arranging = signal(false);
  /** Another view's rows are being read: the ones on screen stay, faded, until they come. */
  protected readonly reading = signal(false);

  protected readonly o = computed(() => { const o = this.api.object(this.object()); return o?.views?.length ? o : undefined; });
  private readonly views = computed(() => (this.o()?.views ?? []).filter(v => v.layout !== 'board' && !(this.api.cat()?.alone && v.scope === 'mine' && v.is_standard)));
  protected readonly current = computed(() => this.views().find(v => String(v.id) === this.view()) ?? this.views().find(v => String(v.id) === this.remembered()) ?? this.views()[0]);
  /** The standard views, the one open, then the rest under "more". */
  protected readonly shown = computed(() => this.views().filter((v, i) => v.is_standard || v.id === this.current()?.id || i < 4));
  protected readonly folded = computed(() => this.views().filter(v => !this.shown().includes(v)));

  protected readonly filters = computed<Filter[]>(() => (this.f() != null ? JSON.parse(this.f()!) : (this.current()?.filters ?? [])));
  protected readonly inScope = computed(() => this.scope() ?? this.current()?.scope ?? 'all');
  /** Whose records a view holds, on its face, as Salesforce's own words for it: a saved view's always, a standard view's once it was changed. Pressed, it offers the others. */
  protected readonly whose = computed(() => {
    const s = this.inScope(), v = this.current();
    return this.api.cat()?.alone || !['all', 'mine', 'my_teams'].includes(s) || (v?.is_standard && s === v.scope) ? undefined : s;
  });
  protected readonly scopes = computed(() => ['mine', ...(this.api.me()?.teams?.length ? ['my_teams'] : []), 'all']);
  protected whoseWord(s: string) { return ({ mine: () => t('list.whose_mine', 'Mine'), my_teams: () => t('list.whose_team', 'My team’s'), all: () => t('list.whose_all', 'Everyone’s') } as Record<string, () => string>)[s]?.() ?? this.current()?.name ?? ''; }
  protected readonly sort = computed(() => (this.s() != null ? this.s()!.split(',').filter(Boolean) : (this.current()?.sort ?? [])));
  protected readonly columnNames = computed(() => {
    const alone = this.api.cat()?.alone;
    return this.cols() != null ? this.cols()!.split(',').filter(n => !(alone && n.startsWith('owner_'))) : this.shownOf(this.current());
  });
  protected readonly columns = computed(() => this.columnNames().flatMap(n => this.o()!.fields.filter(f => f.name === n)));
  protected readonly changed = computed(() => {
    const v = this.current();
    return !!v && ((this.f() != null && !same(this.filters(), v.filters)) || (this.scope() != null && this.scope() !== v.scope) || (this.s() != null && !same(this.sort(), v.sort)) || (this.cols() != null && !same(this.cols()!.split(','), v.columns)));
  });
  /** The filters in force, in words: what an empty list has nothing of. */
  /** A new object with nothing in it yet: nothing to filter, choose columns of or export. */
  protected readonly bare = computed(() => this.state() === 'ready' && !this.rows().length && !this.narrowed() && !this.board());
  protected readonly narrowed = computed(() => this.filters().length > 0 || this.inScope() !== 'all' || !!this.q());
  /** What a board's columns are: the object's stage, or its status. */
  protected readonly groupBy = computed(() => this.o()?.views?.find(v => v.board_field)?.board_field ?? this.o()?.fields.find(f => f.type === 'stage')?.name);
  protected readonly board = computed(() => !!this.groupBy() && (this.as() ?? this.layout()) === 'board');
  protected readonly sums = computed(() => this.columns().filter(f => this.api.kind(f) === 'currency').map(f => f.name));
  protected readonly owner = computed(() => this.o()?.fields.find(f => f.name === 'owner_id'));
  /** The fields that could be columns and are not. */
  protected readonly unshown = computed(() => filterable(this.api, this.o()!, this.columnNames()).filter(f => !this.columnNames().includes(f.name) && !f.name.startsWith(this.api.cat()?.alone ? 'owner_' : 'owner_team')));
  protected readonly changeable = computed(() => this.o()!.fields.filter(f => this.api.editable(this.o()!, f) && !f.is_name && !['long_text', 'rich_text'].includes(f.type) && !f.name.startsWith('has_manual_')));
  protected readonly campaignField = computed(() => this.api.field('campaign_member', 'campaign_id'));
  /** The ticked leads or contacts go to Sequences, to be enrolled in one. */
  protected toSequence() { this.router.navigate(['/sequences'], { queryParams: { people: [...this.selected()].join(',') } }); }
  protected readonly campaignable = computed(() => ['lead', 'contact'].includes(this.object()) && !!this.campaignField() && !!this.api.object('campaign_member')?.may.create);

  /** A phone's width: the filter glyph opens the sheet that holds the filters and the sort. */
  protected readonly phone = signal(this.api.browser && matchMedia('(max-width: 639.98px)').matches);
  /** Records that close (deals, cases) offer their open ones in one press, while no filter already says open or closed: neither open or closed itself, nor stages that are all open. One thing is said once. */
  protected readonly openable = computed(() => !!this.o()?.fields.some(f => f.name === 'is_closed') && !this.filters().some(f => f.field === 'is_closed' ||
    (this.o()!.fields.find(x => x.name === f.field)?.type === 'stage' && ['=', 'in'].includes(f.op) && [f.value].flat().every(id => !['won', 'lost', 'solved', 'closed'].includes(this.api.stage(+id)?.category ?? 'won')))));
  /** Open only is a switch, drawn off: pressed, the closed records go, and the stage's chip that says Open stands in its place. */
  protected onlyOpen() { this.go({ f: [...this.filters(), { field: 'is_closed', op: '=', value: false }] }); }
  /** On a phone, where there is no table head to press: the list's sort, picked from its columns. */
  protected readonly sortField = computed(() => this.sort()[0]?.replace(/^-/, '') ?? '');
  protected readonly sortDown = computed(() => !!this.sort()[0]?.startsWith('-'));
  protected readonly sortable = computed(() => this.columns().filter(f => !['long_text', 'rich_text', 'multi_picklist'].includes(f.type)));
  /** The order is one the sheet offers: a view's own order on a field it does not show is "the view's own", with no way to turn. */
  protected readonly sortPicked = computed(() => this.sortable().some(f => f.name === this.sortField()));
  protected sortTo(field: string, down: boolean) { this.go({ s: field ? [(down ? '-' : '') + field] : [] }); }
  /** The two ways a field sorts, in words that fit it. */
  protected ways(name: string): [string, string] {
    const field = this.o()!.fields.find(f => f.name === name), kind = field ? this.api.kind(field) : '';
    if (['currency', 'number', 'percent'].includes(kind)) return [t('list.small_first', 'Smallest first'), t('list.large_first', 'Largest first')];
    if (kind === 'date' || kind === 'datetime') return [t('list.early_first', 'Earliest first'), t('list.late_first', 'Latest first')];
    return [t('list.a_to_z', 'A to Z'), t('list.z_to_a', 'Z to A')];
  }

  protected readonly query = computed(() => ({ scope: this.inScope(), filters: this.filters().map(({ field, op, value }) => ({ field, op, value })), sort: this.sort(), q: this.q() || undefined }));
  /** An object with more than one pipeline: its board shows one, chosen before the filters and remembered on this device. */
  protected readonly pipes = computed(() => (this.api.cat()?.pipelines ?? []).filter(p => p.object === this.object() && p.is_active));
  private readonly pipeId = signal('');
  protected readonly pipe = computed(() => this.pipes().find(p => String(p.id) === this.pipeId()) ?? this.api.pipeline(this.object()));
  protected readonly boardQuery = computed(() => {
    const q = this.query(), p = this.pipe();
    return this.pipes().length > 1 && p && this.o()?.fields.find(f => f.name === this.groupBy())?.type === 'stage' ? { ...q, filters: [...q.filters, { field: this.groupBy()!, op: 'in', value: p.stages.map(st => st.id) }] } : q;
  });
  private readonly asked = computed(() => [...new Set([...this.columnNames(), ...summary(this.api, this.o()!).asked])]);

  protected readonly rows = signal<Rec[]>([]);
  protected readonly next = signal<string | undefined>(undefined);
  protected readonly totals = signal<Totals | undefined>(undefined);
  protected readonly state = signal<'loading' | 'ready' | 'failed'>('loading');
  protected readonly problem = signal('');
  /** The server could not answer the list as asked (too many matches to work out in time): narrowing it is what works. */
  protected readonly asked400 = signal(false);
  protected readonly paging = signal(false);
  protected readonly selected = signal(new Set<number>());
  protected readonly merging = signal(false);
  protected readonly picked = computed(() => this.rows().filter(r => this.selected().has(r['id'])));
  protected readonly lit = signal(new Set<number>());
  protected readonly tick = signal(0);
  protected readonly deleting = signal(false);
  protected readonly exporting = signal(false);
  protected readonly bulkField = signal<Field | undefined>(undefined);
  protected readonly held = signal<Rec>({});
  protected readonly newCampaign = signal<string | undefined>(undefined);
  protected readonly onlyMe = signal(true);
  protected readonly viewName = signal('');
  protected readonly saveError = signal('');
  private readonly names = signal<Record<number, string>>({});
  private readonly remembered = signal('');
  private readonly layout = signal('');
  private loads = 0;
  private loaded = '';

  protected readonly pickedSum = computed(() => {
    const f = this.sums()[0];
    return f ? this.rows().filter(r => this.selected().has(r['id'])).reduce((sum, r) => sum + (r[f] ?? 0), 0) : null;
  });

  /** The filter whose chip was pressed, open to be changed. */
  protected readonly editing = signal<number | undefined>(undefined);
  private readonly adderPop = viewChild<Pop>('adder');
  protected edit(at: number, from: HTMLElement) {
    this.editing.set(at);
    // On a phone the chip stands in the filters' sheet: the filter opens in place of it.
    if (this.phone()) this.fsheetPop()?.close(false);
    this.adderPop()!.show(this.phone() ? this.fglyph()!.nativeElement : from);
  }
  private readonly fglyph = viewChild<ElementRef<HTMLElement>>('fg');
  /** A filter changed: it takes the place of what it said. */
  protected swap(at: number, to: Filter[]) {
    const f = this.filters();
    this.go({ f: [...f.slice(0, at), ...to, ...f.slice(at + 1)] });
  }

  protected readonly chips = computed(() => {
    const o = this.o()!, chips: { label: string; value: string; remove: () => void; at?: number }[] = [];
    // Recently viewed, where it is not the lit view, is said as a chip; whose records the rest are is the Whose chip's.
    if (this.inScope() === 'recent' && this.current()?.scope !== 'recent') chips.push({ label: t('list.opened', 'Opened'), value: t('list.lately', 'lately'), remove: () => this.go({ scope: 'all' }) });
    this.filters().forEach((f, i) => {
      const [label, said] = words(this.api, o, f);
      const field = o.fields.find(x => x.name === f.field);
      const value = field?.type === 'lookup' && f.op === '=' && !(f as Rec)['name'] ? (this.names()[f.value] ?? '…') : said;
      chips.push({ label, value, at: i, remove: () => this.go({ f: this.filters().filter((_, at) => at !== i) }) });
    });
    if (this.q()) chips.push({ label: t('list.has', 'Has'), value: t('list.quoted', '“{q}”', { q: this.q() }), remove: () => this.go({ q: '' }) });
    return chips;
  });

  constructor() {
    // The object's own last view and layout are where it opens next time.
    effect(() => {
      const object = this.object();
      untracked(() => {
        this.remembered.set(localStorage.getItem(`crm.view.${object}`) ?? '');
        this.layout.set(localStorage.getItem(`crm.as.${object}`) ?? '');
        this.pipeId.set(localStorage.getItem(`crm.pipe.${object}`) ?? '');
        this.selected.set(this.none);
      });
    });
    // The view shown is in sight in its strip, which slides on a phone: one just saved is at its end.
    afterRenderEffect(() => {
      if (this.current()) document.querySelector('.views a.on')?.scrollIntoView({ block: 'nearest', inline: 'nearest' });
    });
    effect(() => {
      const o = this.o();
      if (o) this.title.setTitle(`${o.plural_label} · ${appName}`);
    });
    effect(() => {
      if (!this.o() || this.board()) return;
      this.query(); this.asked();
      untracked(() => this.load());
    });
    // A lookup in a saved filter is kept as its id: its name is read once, for the chip.
    effect(() => {
      const o = this.o();
      for (const f of o ? this.filters() : []) {
        const field = o!.fields.find(x => x.name === f.field);
        if (field?.type === 'lookup' && f.op === '=' && !(f as Rec)['name'] && untracked(this.names)[f.value] === undefined && this.api.object(field.lookup!)) {
          const target = this.api.object(field.lookup!)!;
          this.api.get(target.name, f.value, [target.name_field ?? 'name']).then(r => this.names.update(n => ({ ...n, [f.value]: r[target.name_field ?? 'name'] })));
        }
      }
    });
    // More rows arrive as the end of the list nears, before it is reached.
    effect(onCleanup => {
      const end = this.end()?.nativeElement;
      if (!end) return;
      const near = new IntersectionObserver(seen => seen.some(s => s.isIntersecting) && this.more(), { rootMargin: '900px' });
      near.observe(end);
      onCleanup(() => near.disconnect());
    });
    // What someone else changed shows without a reload: the rows are read again, and theirs tints.
    const live = again(() => this.load(true));
    const stop = this.api.onChange((object, id) => {
      if (object !== this.object() && object !== '*') return;
      if (id) {
        this.lit.update(s => new Set(s).add(id));
        setTimeout(() => this.lit.update(s => { const n = new Set(s); n.delete(id); return n; }), 1400);
      }
      if (this.board()) this.tick.update(n => n + 1);
      else live();
    });
    effect(onCleanup => onCleanup(stop));
  }

  /** Reads the first rows and the foot. The rows on screen stay until the new ones arrive, so nothing flashes. */
  protected async load(quiet = false) {
    const o = this.o()!, mine = ++this.loads, key = o.name;
    if (key !== this.loaded) { this.rows.set([]); this.totals.set(undefined); this.state.set('loading'); }
    else if (!quiet) this.reading.set(true);
    const q = { ...this.query(), fields: this.asked() };
    try {
      // Money in the foot is what is still open, where records close: won and lost are not added to it.
      const closes = !!o.fields.some(f => f.name === 'is_closed') && !q.filters.some(f => f.field === 'is_closed');
      // Counting every match may take longer than a read is given: the first rows are shown anyway, and no total is printed.
      const counted = (t: Promise<Totals>): Promise<Totals> => t.catch(e => (refusal(e).status === 400 ? { count: 0, uncounted: true } : Promise.reject(e)));
      // Read again quietly, as many rows as were scrolled into view are read again, a page at a time.
      const want = quiet ? Math.max(50, this.rows().length) : 50;
      // A read that runs out of time in the order asked for is asked again in the order rows are kept, which never has to read them all: the first found show.
      const read = (x: typeof q, limit: number) => this.api.list(o.name, { ...x, limit }).catch(e => (refusal(e).status === 400 && !quiet ? this.api.list(o.name, { ...x, sort: ['id'], limit: 50 }) : Promise.reject(e)));
      const upTo = async () => {
        const page = await read(q, Math.min(200, want));
        while (page.next && page.records.length < want) {
          const more = await this.api.list(o.name, { ...q, after: page.next, limit: Math.min(200, want - page.records.length) });
          page.records.push(...more.records);
          page.next = more.next;
        }
        return page;
      };
      const [page, totals, open] = await Promise.all([upTo(), counted(this.api.totals(o.name, q, closes ? [] : this.sums())),
        closes && this.sums().length ? counted(this.api.totals(o.name, { ...q, filters: [...q.filters, { field: 'is_closed', op: '=', value: false }] }, this.sums())) : undefined]);
      if (mine !== this.loads) return;
      this.reading.set(false);
      this.rows.set(page.records);
      this.next.set(page.next);
      this.totals.set(open && !totals.uncounted ? { ...totals, sums: open.sums, open: true } : totals);
      this.state.set('ready');
      this.loaded = key;
      const here = new Set(page.records.map(r => r['id']));
      if ([...this.selected()].some(id => !here.has(id))) this.selected.set(new Set([...this.selected()].filter(id => here.has(id))));
    } catch (e) {
      if (mine !== this.loads) return;
      this.reading.set(false);
      if (quiet && this.state() === 'ready') return;
      const said = refusal(e);
      this.problem.set(said.lines[0].text);
      this.asked400.set(said.status === 400);
      this.state.set('failed');
      this.loaded = '';
    }
  }

  private async more() {
    if (!this.next() || this.paging()) return;
    this.paging.set(true);
    const mine = this.loads;
    try {
      const page = await this.api.list(this.o()!.name, { ...this.query(), fields: this.asked(), after: this.next(), limit: 50 });
      if (mine !== this.loads) return;
      this.rows.update(rows => [...rows, ...page.records]);
      this.next.set(page.next);
    } finally {
      this.paging.set(false);
    }
  }

  /** Changes what the address says of this list; the list follows the address. */
  protected go(change: { view?: number; as?: string; f?: Filter[]; scope?: string; s?: string[]; cols?: string[]; q?: string }) {
    const v = this.current();
    if (change.as) { localStorage.setItem(`crm.as.${this.object()}`, change.as); this.layout.set(change.as); }
    const queryParams: Rec = {};
    if (change.as) queryParams['as'] = change.as;
    if (change.f) queryParams['f'] = v && same(change.f, v.filters) ? null : JSON.stringify(change.f);
    if (change.scope) queryParams['scope'] = change.scope === v?.scope ? null : change.scope;
    if (change.s) queryParams['s'] = v && same(change.s, v.sort) ? null : change.s.join(',');
    if (change.cols) queryParams['cols'] = v && same(change.cols, this.shownOf(v)) ? null : change.cols.join(',');
    if (change.q != null) queryParams['q'] = change.q || null;
    this.router.navigate([], { queryParams, queryParamsHandling: 'merge', replaceUrl: true });
  }

  protected choosePipe(id: number) {
    localStorage.setItem(`crm.pipe.${this.object()}`, String(id));
    this.pipeId.set(String(id));
  }

  protected pick(v: View) {
    localStorage.setItem(`crm.view.${this.object()}`, String(v.id));
    this.remembered.set(String(v.id));
    this.router.navigate([], { queryParams: { view: v.id, as: this.as() }, replaceUrl: true });
  }

  protected sortBy(field: string) {
    const now = this.sort()[0];
    this.go({ s: now === field ? ['-' + field] : now === '-' + field ? [] : [field] });
  }

  /** A view's columns as it shows them: one person owns everything, and everything in "Mine" is yours, so the owner is not said on every row unless it is asked for. */
  private shownOf(v?: View) {
    return (v?.columns ?? []).filter(n => !(n.startsWith('owner_') && (this.api.cat()?.alone || this.inScope() === 'mine')));
  }

  protected toggleColumn(f: Field) {
    const names = this.columnNames();
    this.go({ cols: names.includes(f.name) ? names.filter(n => n !== f.name) : [...names, f.name] });
  }

  protected patch(rec: Rec) {
    this.rows.update(rows => rows.map(r => (r['id'] === rec['id'] ? { ...r, ...rec } : r)));
  }

  protected mayUpdate() {
    const v = this.current();
    return !!v && !v.is_standard && (v.is_mine || !!this.api.me()?.is_admin);
  }

  /** The name it offers is chosen when the box is first reached, so what is typed replaces it. */
  private offered = false;
  protected named(box: HTMLInputElement) {
    if (this.offered) { box.value = this.viewName(); box.select(); }
    this.offered = false;
  }

  protected startSave() {
    this.offered = true;
    this.viewName.set(this.chips().map(c => `${c.label} ${c.value}`).join(', '));
    this.saveError.set('');
  }

  /** What the view is now, as it would be saved. */
  private shape(v: View) {
    return { scope: this.inScope(), filters: this.query().filters, columns: this.cols() != null ? this.cols()!.split(',') : v.columns, sort: this.sort(), layout: 'table' };
  }

  protected async save(pop: Pop) {
    const v = this.current()!, view = { name: this.viewName().trim(), is_mine: this.onlyMe() || !this.api.me()?.is_admin, ...this.shape(v) };
    try {
      const id = await this.api.saveView(this.object(), view);
      pop.close();
      this.toasts.show(t('list.saved_view', 'Saved the view “{name}”', { name: view.name }));
      this.pick({ ...v, id });
    } catch (e) {
      this.saveError.set(refusal(e).lines.map(l => l.text).join(' '));
    }
  }

  /** Save: the change is kept in the view it was made from. */
  protected readonly savingNow = signal(false);
  protected async saveNow() {
    const v = this.current()!;
    this.savingNow.set(true);
    try {
      await this.api.saveView(this.object(), { id: v.id, name: v.name, is_mine: v.is_mine, ...this.shape(v) });
      this.toasts.show(t('list.updated_view', 'Updated “{name}”', { name: v.name }));
      this.pick(v);
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    } finally {
      this.savingNow.set(false);
    }
  }

  protected async dropView(v: View) {
    await this.api.deleteView(v.id);
    this.toasts.show(t('list.deleted_view', 'Deleted the view “{name}”', { name: v.name }));
    if (v.id === this.current()?.id) this.pick(this.views()[0]);
  }

  /** Every ticked row changes at once on screen; if the server refuses, they go back and a toast says why. */
  protected async change(values: Rec) {
    const ids = [...this.selected()], before = this.rows();
    this.rows.update(rows => rows.map(r => (this.selected().has(r['id']) ? { ...r, ...values, ...Object.fromEntries(Object.entries(this.held()).filter(([k]) => k.includes('.'))) } : r)));
    try {
      await this.api.bulk(this.object(), ids, { values });
      this.selected.set(this.none);
      await this.load(true);
      // Handed to someone whose records this person cannot read, they leave the list: the toast says where they went.
      const o = this.o()!, gone = ids.filter(id => !this.rows().some(r => r['id'] === id)), to = this.held()['owner_id.name'];
      const was = new Map(before.filter(r => ids.includes(r['id'])).map(r => [r['id'] as number, Object.fromEntries(Object.keys(values).map(k => [k, r[k]]))]));
      const undo = async () => { await Promise.all([...was].map(([id, old]) => this.api.change(o.name, id, old, values))); this.load(true); };
      if (values['owner_id'] != null && gone.length) this.toasts.show(t('list.gave_away', '{n, plural, one {# {one, lower} went to {name}, who is on none of your teams, so it leaves your list.} other {# {many, lower} went to {name}, who is on none of your teams, so they leave your list.}}', { n: gone.length, one: o.label, many: o.plural_label, name: to ?? '' }));
      else this.toasts.show(t('list.changed', '{n, plural, one {Changed # {one, lower}} other {Changed # {many, lower}}}', { n: ids.length, one: o.label, many: o.plural_label }), { undo });
    } catch (e) {
      this.rows.set(before);
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }

  protected changeTo(f: Field) {
    return this.change({ [f.name]: this.held()[f.name] });
  }

  protected async remove() {
    const ids = [...this.selected()], before = this.rows(), o = this.o()!;
    this.deleting.set(false);
    this.rows.update(rows => rows.filter(r => !this.selected().has(r['id'])));
    this.selected.set(this.none);
    try {
      await this.api.bulk(this.object(), ids, { delete: true });
      this.toasts.show(t('list.deleted', '{n, plural, one {Deleted # {one, lower}} other {Deleted # {many, lower}}}', { n: ids.length, one: o.label, many: o.plural_label }), { undo: async () => { await Promise.all(ids.map(id => this.api.restore(id))); this.load(true); } });
      this.load(true);
    } catch (e) {
      this.rows.set(before);
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }

  protected async addToCampaign() {
    const ids = [...this.selected()], campaign = this.held()['campaign_id'];
    const done = await Promise.allSettled(ids.map(id => this.api.create('campaign_member', { campaign_id: campaign, person_id: id })));
    const failed = done.filter(d => d.status === 'rejected');
    this.toasts.show(failed.length ? refusal((failed[0] as PromiseRejectedResult).reason).lines[0].text : t('list.added', 'Added {n, number} to {campaign}', { n: ids.length, campaign: this.held()['campaign_id.name'] }));
    if (!failed.length) this.selected.set(this.none);
  }

  /** The whole view, not the page on screen, as a CSV file: the columns shown, written as a spreadsheet reads them. */
  protected async export() {
    const o = this.o()!, columns = this.columns();
    this.exporting.set(true);
    try {
      const lines = [columns.map(f => f.label)];
      for (let after: string | undefined, first = true; first || after; first = false) {
        const page = await this.api.list(o.name, { ...this.query(), fields: this.columnNames(), after, limit: 200 });
        for (const r of page.records) {
          lines.push(columns.map(f => {
            const v = r[f.name], kind = this.api.kind(f);
            if (v == null) return '';
            if (kind === 'lookup') return r[f.name + '.name'] ?? '';
            if (kind === 'stage') return this.api.stage(v)?.name ?? '';
            if (kind === 'currency') return String(this.api.fromMinor(v));
            if (kind === 'checkbox') return v ? t('common.yes', 'Yes') : t('common.no', 'No');
            return Array.isArray(v) ? v.join('; ') : String(v);
          }));
        }
        after = page.next;
      }
      // A cell that would start a formula in a spreadsheet is written as text.
      const csv = lines.map(l => l.map(c => `"${(/^[=+\-@]/.test(c) ? "'" + c : c).replace(/"/g, '""')}"`).join(',')).join('\r\n');
      const link = document.createElement('a');
      link.href = URL.createObjectURL(new Blob(['﻿' + csv], { type: 'text/csv' }));
      link.download = `${o.plural_label} - ${this.current()?.name ?? t('list.all', 'All')}.csv`;
      link.click();
      URL.revokeObjectURL(link.href);
      this.toasts.show(t('list.exported_to', '{n, plural, one {Exported # {one, lower} to {file}, a spreadsheet} other {Exported # {many, lower} to {file}, a spreadsheet}}', { n: lines.length - 1, one: o.label, many: o.plural_label, file: link.download }));
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    } finally {
      this.exporting.set(false);
    }
  }
}
