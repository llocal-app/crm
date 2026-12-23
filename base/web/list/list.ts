import { Component, ElementRef, ViewEncapsulation, afterRenderEffect, computed, effect, inject, input, signal, untracked, viewChild } from '@angular/core';
import { NgComponentOutlet, NgTemplateOutlet } from '@angular/common';
import { Title } from '@angular/platform-browser';
import { Router, RouterLink } from '@angular/router';
import { Api, Field, Filter, Rec, Share, Standing, Totals, View, refusal } from '../api';
import { again } from '../again';
import { Board } from '../board/board';
import { ListApi } from './api';
import { FilterAdd, filterable, words } from './filters';
import { Dialog } from '../form/form';
import { num } from '../format';
import { t } from '../i18n';
import { app } from '../manifest';
import { InputOf } from '../form/input';
import { Shares } from '../share/shares';
import { ShareButton, Star } from '../share/share';
import { Bunch, Kids, groupable, linesOf, parentOf, roots } from './lines';
import { Count, Glyph, Tile } from '../marks/marks';
import { Pop } from '../marks/pop';
import { RunFlow } from '../record/run-flow';
import { SameMerge } from '../same/merge';
import { Shell } from '../shell/shell';
import { listKind } from './kind';
import { Table, summary } from './table';
import { Toasts } from '../../ui';
import { State } from '../marks/state';

const same = (a: unknown, b: unknown) => JSON.stringify(a) === JSON.stringify(b);

@Component({
  selector: 'app-list',
  styleUrl: './list.css',
  encapsulation: ViewEncapsulation.None,
  imports: [State, Board, NgComponentOutlet, NgTemplateOutlet, RouterLink, Count, Dialog, FilterAdd, Glyph, InputOf, Pop, RunFlow, SameMerge, ShareButton, Shares, Star, Table, Tile],
  template: `
    @if (o(); as o) {
      <div class="viewbar">
        <nav class="views" [attr.aria-label]="t('list.views', 'Views')">
          @for (v of shown(); track v.id) {
            <a [class.on]="v.id === current()?.id" [attr.aria-current]="v.id === current()?.id ? 'true' : null" href="" (click)="$event.preventDefault(); pick(v)">{{ v.name }}</a>
          }
          @if (folded().length) {
            <a class="vmore" href="" #vm aria-haspopup="menu" (click)="$event.preventDefault(); more.toggle(vm)">{{ t('list.more_views', '{n} more', { n: folded().length }) }}<app-i m="opens" [s]="14" [b]="true" /></a>
          }
        </nav>
        <app-pop #more role="menu">
          @for (v of folded(); track v.id) {
            <div class="vrow"><button type="button" role="menuitem" [class.on]="v.id === current()?.id" (click)="pick(v)">{{ v.name }}</button>@if (v.is_mine || api.me()?.is_admin) {<button type="button" class="btn quiet sm icon" [attr.aria-label]="t('list.delete_view', 'Delete the view {name}', { name: v.name })" (click)="dropView(v)"><app-i m="delete" [s]="16" /></button>}</div>
          }
        </app-pop>
        <div class="viewbar-a">
          @if (current(); as v) {
            <app-star class="hide-phone" kind="view" [id]="v.id" [name]="v.name" [starred]="stars().has(v.id)" (changed)="api.catalog.reload()" />
            @if (mayUpdate() && !api.cat()?.alone) {<app-share kind="view" [id]="v.id" [standing]="standing(v)" (changed)="api.catalog.reload()" />}
          }
          @if (groupBy()) {
            <div class="seg worded hide-phone" role="group" [attr.aria-label]="t('list.layout', 'Layout')">
              <button type="button" [class.on]="!board()" [attr.aria-label]="t('list.as_list', 'As a list')" [attr.aria-pressed]="!board()" (click)="go({ as: 'list' })"><app-i m="as-list" [s]="18" />{{ t('list.list_word', 'List') }}</button>
              <button type="button" [class.on]="board()" [attr.aria-label]="t('list.as_board', 'As a board')" [attr.aria-pressed]="board()" (click)="go({ as: 'board' })"><app-i m="as-board" [s]="18" />{{ t('list.board_word', 'Board') }}</button>
            </div>
          }
          @if (o.may.create && !(state() === 'ready' && !rows().length && !board() && !narrowed())) {
            <button type="button" class="btn newbtn" (click)="shell.new(o.name, {}, true)"><app-i m="new" [s]="18" />{{ t('shell.new', 'New') }}</button>
          }
        </div>
      </div>
      <div class="filterbar" [attr.aria-label]="t('list.filters', 'Filters')" [style.display]="bare() ? 'none' : null">
        <div class="fchips">
          @if (board() && pipes().length > 1) {
            <button type="button" class="chip pipe" #pb aria-haspopup="menu" [attr.aria-label]="t('list.pipeline', 'Pipeline: {name}', { name: pipe()!.name })" (click)="pipem.toggle(pb)">{{ t('list.pipeline_word', 'Pipeline') }}<b>{{ pipe()!.name }}</b><app-i m="opens" [s]="14" [b]="true" /></button>
            <app-pop #pipem role="menu"><p class="cmenu-h only-phone">{{ t('list.pipeline_word', 'Pipeline') }}</p>@for (p of pipes(); track p.id) {<button type="button" role="menuitem" [class.on]="p.id === pipe()!.id" [attr.aria-current]="p.id === pipe()!.id ? 'true' : null" (click)="choosePipe(p.id)">{{ p.name }}@if (p.id === pipe()!.id) {<app-i m="done" [s]="16" class="cur" />}</button>}</app-pop>
          }
          <button type="button" class="fglyph" #fg [attr.aria-label]="t('list.filter', 'Filter')" [title]="t('list.filter', 'Filter')" (click)="phone() ? fsheetPop()!.toggle(fg) : adder.toggle(fg)"><app-i m="filters" [s]="16" /></button>
          @if (whose(); as w) {
            <span class="chip fchip whose">
              <button type="button" class="fchip-b" #wb aria-haspopup="menu" [attr.aria-label]="t('list.whose_is', 'Whose records: {whose}. Change', { whose: whoseWord(w) })" (click)="whoseMenu.toggle(wb)"><app-i m="owner" [s]="14" />{{ whoseWord(w) }}<app-i m="opens" [s]="12" [b]="true" /></button>
              @if (w !== (current()?.scope ?? 'all')) {<button type="button" class="fchip-x" [attr.aria-label]="t('list.whose_back', 'Back to the view’s own: {whose}', { whose: whoseWord(current()?.scope ?? 'all') })" [title]="t('list.remove_word', 'Remove')" (click)="go({ scope: current()?.scope ?? 'all' })"><app-i m="remove" [s]="12" [b]="true" /></button>}
            </span>
            <app-pop #whoseMenu role="menu"><p class="cmenu-h">{{ t('list.whose', 'Whose records') }}</p>@for (s of scopes(); track s) {<button type="button" role="menuitem" [class.on]="s === w" (click)="go({ scope: s })">{{ whoseWord(s) }}@if (s === w) {<app-i m="done" [s]="16" class="cur" />}</button>}</app-pop>
          }
          @for (c of chips(); track $index) {
            <ng-container *ngTemplateOutlet="chipT; context: { $implicit: c, cls: 'hide-phone' }" />
          }
          @if (chips().length) {
            <button type="button" class="chip only-phone" #fc (click)="fsheetPop()?.toggle(fc)">{{ t('list.filters', 'Filters') }}<app-count [n]="chips().length" /></button>
          }
          @if (openable()) {
            <button type="button" class="chip opensw hide-phone" aria-pressed="false" (click)="onlyOpen()"><i class="minisw" aria-hidden="true"></i>{{ t('list.only_open', 'Open only') }}</button>
          }
          @if (phone()) {
          <app-pop #fsheet look="pop fsheet" [role]="'dialog'" [label]="t('list.filters', 'Filters')">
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
                <div class="seg wide" role="radiogroup" [attr.aria-label]="t('list.order', 'Order')" [style.opacity]="sortPicked() ? null : 0" [attr.inert]="sortPicked() ? null : ''">
                  <button type="button" role="radio" [class.on]="!sortDown()" [attr.aria-checked]="!sortDown()" (click)="sortTo(sortField(), false)">{{ ways(sortField())[0] }}</button>
                  <button type="button" role="radio" [class.on]="sortDown()" [attr.aria-checked]="sortDown()" (click)="sortTo(sortField(), true)">{{ ways(sortField())[1] }}</button>
                </div>
              </div>
            }
            @if (!board() && groupFields().length) {<div class="fsheet-sort"><label for="groupby" class="meta">{{ t('list.group_by', 'Group by') }}</label>
              <select id="groupby" #gs (change)="go({ g: gs.value })"><option value="" [selected]="!grouping()">{{ t('list.no_groups', 'No groups') }}</option>@for (f of groupFields(); track f.name) {<option [value]="f.name" [selected]="grouping() === f.name">{{ groupWord(f.name) }}</option>}</select></div>}
            @if (!board()) {<div class="fsheet-x"><ng-container *ngTemplateOutlet="exportT" /></div>}
            <div class="pop-f"><button type="button" class="btn quiet" (click)="fsheet.close(false); editing.set(undefined); adder.show(fg)"><app-i m="add" [s]="16" />{{ t('list.add_filter', 'Add filter') }}</button><span class="grow"></span><button type="button" class="btn" (click)="fsheet.close()">{{ t('common.done', 'Done') }}</button></div>
          </app-pop>
          }
          <button type="button" class="chipadd word" #fa [attr.aria-label]="t('list.add_a_filter', 'Add a filter')" (click)="editing.set(undefined); adder.toggle(fa)"><app-i m="add" [s]="14" [b]="true" /><span [class.hide-phone]="chips().length">{{ t('list.filter', 'Filter') }}</span></button>
          <app-pop #adder look="pop">
            @if (adder.open()) {
              @if (editing() != null) {
                <app-filter-add [object]="o" [columns]="columnNames()" [editing]="filters()[editing()!]" (add)="adder.close(); swap(editing()!, $event)" />
              } @else {
                <app-filter-add [object]="o" [columns]="columnNames()" (add)="adder.close(); go({ f: [...filters(), ...$event] })" />
              }
            }
          </app-pop>
          <ng-template #exportT>
            @if (state() === 'failed' || totals()?.count === 0 && !totals()?.uncounted) {
            } @else if (totals()?.uncounted || !totals()) {
              <button type="button" class="btn quiet sm" [attr.aria-label]="t('list.export', 'Export to CSV')" [title]="t('list.export', 'Export to CSV')" [disabled]="exporting()" (click)="export()"><app-i m="export" [s]="18" />{{ t('list.export_as_csv', 'Export as CSV') }}</button>
            } @else {
              <button type="button" class="btn quiet sm" [attr.aria-label]="t('list.export_n', '{n, plural, one {Export # {one, lower} to CSV} other {Export # {many, lower} to CSV}}', { n: totals()!.count, one: o.label, many: o.plural_label })" [title]="t('list.export', 'Export to CSV')" [disabled]="exporting()" (click)="export()"><app-i m="export" [s]="18" />{{ t('list.export_count_csv', 'Export {n, number} as CSV', { n: totals()!.count }) }}</button>
            }
          </ng-template>
          <ng-template #chipT let-c let-cls="cls">
            <span class="chip fchip" [class]="cls">
              @if (c.at != null) {<button type="button" class="fchip-b" #cb aria-haspopup="dialog" [attr.aria-label]="t('list.change_filter', 'Change the filter {label} {value}', { label: c.label, value: c.value })" (click)="edit(c.at, cb)">{{ c.label }}<b>{{ c.value }}</b></button>} @else {<span class="fchip-b">{{ c.label }}<b>{{ c.value }}</b></span>}
              <button type="button" class="fchip-x" [attr.aria-label]="t('list.remove_filter', 'Remove the filter {label} {value}', { label: c.label, value: c.value })" [title]="t('list.remove_word', 'Remove')" (click)="c.remove()"><app-i m="remove" [s]="12" [b]="true" /></button>
            </span>
          </ng-template>
        </div>
        @if (o.may.create && !(state() === 'ready' && !rows().length && !board() && !narrowed())) {<button type="button" class="btn sm newp only-phone" (click)="shell.new(o.name, {}, true)"><app-i m="new" [s]="16" />{{ t('shell.new', 'New') }}</button>}
        @if (groupBy()) {
          <div class="seg only-phone" role="group" [attr.aria-label]="t('list.layout', 'Layout')">
            <button type="button" [class.on]="!board()" [attr.aria-label]="t('list.as_list', 'As a list')" (click)="go({ as: 'list' })"><app-i m="as-list" [s]="18" /></button>
            <button type="button" [class.on]="board()" [attr.aria-label]="t('list.as_board', 'As a board')" (click)="go({ as: 'board' })"><app-i m="as-board" [s]="18" /></button>
          </div>
        }
        @if (changed()) {
          <span class="recm">
            @if (mayUpdate()) {<button type="button" class="btn sm saveview changed" [disabled]="savingNow()" (click)="saveNow()">{{ t('common.save', 'Save') }}</button>}
            <button type="button" class="btn sm saveas" [class.saveview]="!mayUpdate()" [class.changed]="!mayUpdate()" [class.quiet]="mayUpdate()" #sv aria-haspopup="dialog" (click)="startSave(); saver.toggle(sv)">{{ t('list.save_as_new', 'Save as new') }}<app-i m="opens" [s]="12" [b]="true" /></button>
            <app-pop #saver look="pop savepop">
              <h2 class="sheet-t">{{ t('list.save_view', 'Save this view') }}</h2>
              <form (submit)="$event.preventDefault(); save(saver)" [attr.aria-label]="t('list.save_view', 'Save this view')">
                <div class="field"><label for="vn">{{ t('list.view_name', 'Name') }}</label><input id="vn" #vn autofocus [value]="viewName()" (focus)="named(vn)" (input)="viewName.set(vn.value)" /></div>
                @if (!api.cat()?.alone) {<div class="field"><span class="field-label">{{ t('share.with', 'Shared with') }}</span><app-shares kind="view" [(shares)]="sharing" /></div>}
                @if (saveError()) {<p class="field-error" role="alert">{{ saveError() }}</p>}
                <div class="pop-f"><button type="button" class="btn quiet sm" (click)="saver.close()">{{ t('common.cancel', 'Cancel') }}</button><button class="btn primary sm" [disabled]="!viewName().trim()">{{ t('common.save', 'Save') }}</button></div>
              </form>
            </app-pop>
            @if (onlyColumns()) {<button type="button" class="btn quiet sm" [title]="t('list.for_me_why', 'You see these columns here, and everyone else the view’s own')" (click)="keepColumns(columnNames())">{{ t('list.for_me', 'Keep for me') }}</button>}
            <button type="button" class="btn quiet sm reset" (click)="pick(current()!)">{{ t('list.reset', 'Reset') }}</button>
          </span>
        }
        <span class="end">
          @if (board() && totals(); as tt) {
            <span class="boardsum"><span class="meta">{{ t('list.open', '{n, number} open', { n: tt.count }) }}</span>@if (sums()[0]; as s) {@if (tt.sums?.[s] != null) {<b>{{ api.money(tt.sums![s]!) }}</b>}}</span>
          } @else if (!board()) {
            @if (arranging() && ownColumns() && !changed()) {<button type="button" class="btn quiet sm" (click)="keepColumns([])"><app-i m="undo" [s]="16" />{{ t('list.view_columns', 'The view’s own columns') }}</button>}
            <button type="button" class="btn quiet sm hide-phone" #gb [class.on]="!!grouping()" aria-haspopup="menu" (click)="grouper.toggle(gb)"><app-i m="nested" [s]="18" />{{ grouping() ? t('list.by', 'By {field, lower}', { field: groupWord(grouping()) }) : t('list.group', 'Group') }}</button>
            <app-pop #grouper role="menu" align="right">
              <button type="button" role="menuitem" [class.on]="!grouping()" (click)="go({ g: '' })">{{ t('list.no_groups', 'No groups') }}@if (!grouping()) {<app-i m="done" [s]="16" class="cur" />}</button>
              @for (f of groupFields(); track f.name) {<button type="button" role="menuitem" [class.on]="grouping() === f.name" (click)="go({ g: f.name })">{{ groupWord(f.name) }}@if (grouping() === f.name) {<app-i m="done" [s]="16" class="cur" />}</button>}
            </app-pop>
            <button type="button" class="btn quiet sm" [class.on]="arranging()" [attr.aria-pressed]="arranging()" (click)="arranging.set(!arranging())"><app-i m="columns" [s]="18" />{{ t('list.columns', 'Columns') }}</button>
            <ng-container *ngTemplateOutlet="exportT" />
          }
        </span>
      </div>

      @if (board()) {
        <app-board [object]="o" [query]="boardQuery()" [pipeline]="pipe()" [group]="groupBy()!" [refresh]="tick()" (totals)="totals.set($event)" />
      } @else if (state() === 'failed') {
        @if (asked400()) {
          <app-state m="filters" [line]="problem()"><button type="button" class="btn primary" (click)="adder.show(fa)"><app-i m="add" [s]="18" />{{ t('list.add_a_filter', 'Add a filter') }}</button></app-state>
        } @else {
          <app-state m="failed" tone="bad" [line]="problem() || t('list.failed', 'The {plural, lower} didn’t load.', { plural: o.plural_label })"><button type="button" class="btn" (click)="load()"><app-i m="refresh" [s]="18" />{{ t('common.try_again', 'Try again') }}</button></app-state>
        }
      } @else if (state() === 'loading') {
        <div class="sheet skel-t" role="status" [attr.aria-label]="t('common.loading', 'Loading')">
          @for (r of bones; track r) {<div class="skel-r"><span class="skel sq"></span><span class="skel" [style.width.%]="18 + (r * 7) % 14"></span><span class="skel only-phone" [style.width.px]="56"></span><span class="skel" [style.width.%]="12 + (r * 5) % 9"></span><span class="skel only-phone" [style.width.px]="40"></span><span class="skel hide-phone" [style.width.%]="10"></span><span class="skel hide-phone" [style.width.%]="7 + (r * 3) % 5"></span><span class="skel hide-phone" [style.width.%]="6"></span></div>}
        </div>
      } @else if (!rows().length && !table()?.held()) {
        @if (narrowed()) {
          <app-state m="filters" [line]="chips().length === 1 && q() ? t('list.none_with', 'No {plural, lower} with “{q}”', { plural: o.plural_label, q: q() }) : t('list.none_match', 'No {plural, lower} match', { plural: o.plural_label })"><button type="button" class="btn" (click)="go({ f: [], scope: 'all', q: '' })">{{ t('list.clear_filters', 'Clear filters') }}</button></app-state>
        } @else {
          <app-state class="fresh" [line]="t('list.none_yet', 'No {plural, lower} yet', { plural: o.plural_label })">
            <svg tile class="mini pic" viewBox="0 0 220 84" width="220" height="84" role="img" [attr.aria-label]="t('list.flowing', 'Records flowing into {plural, lower}', { plural: o.plural_label })">
              <path class="stream thin" d="M58 44C84 26 104 60 136 42"/>
              @for (c of [[-10, 34, 30], [7, 44, 40], [-4, 30, 52]]; track $index) {<g class="pc old" [attr.transform]="'translate(' + c[1] + ' ' + c[2] + ') rotate(' + c[0] + ') scale(.5)'"><rect x="-38" y="-25" width="76" height="50" rx="10"/><path class="l" d="M-26 -10h40M-26 0h28M-26 10h48"/></g>}
              <circle class="glow" cx="176" cy="42" r="40"/>
            </svg>
            <app-tile tile [object]="o.name" size="lg" />
            @if (o.may.create) {
              <div class="state-a"><button type="button" class="btn primary" (click)="shell.new(o.name, {}, true)"><app-i m="new" [s]="18" />{{ t('list.new_one', 'New {object, lower}', { object: o.label }) }}</button>@for (p of kind().starts(); track p.link) {<a class="btn quiet" [routerLink]="p.link">{{ p.label() }}</a>}</div>
            }
          </app-state>
        }
      } @else {
        <app-table [class.reading]="reading()" [object]="o" [columns]="columns()" [arranging]="arranging()" [more]="unshown()" (column)="toggleColumn($event)" [rows]="rows()" [sort]="sort()" [totals]="totals()" [live]="lit()" [own]="kind().column()" [picks]="o.may.change || o.may.delete || !!acts().length" [(selected)]="selected" (sortBy)="sortBy($event)" (patched)="patch($event)"
          [lines]="lines()" [by]="bunches() ? field(grouping()) : undefined" [nested]="tops() ? parent() : undefined" [opened]="opened()" [makes]="o.may.create" [going]="!!next()" (fold)="fold($event)" (further)="further($event)" (unfold)="unfold($event)" (made)="showNew($event)" (order)="go({ cols: $event })" />
        <div #end class="pager" aria-hidden="true">@if (paging()) {<span class="dots"><i></i><i></i><i></i></span>}</div>
      }

      @if (selected().size; as n) {
        <div class="bulk" role="toolbar" [attr.aria-label]="t('list.selected', '{n, number} selected', { n })">
          <span class="n">{{ num(n) }}</span>@if (pickedSum() != null) {<span class="sum">{{ api.money(pickedSum()!) }}</span>}<span class="sep"></span>
          @if (o.may.change) {
            @if (!api.cat()?.alone && owner()) {
              <button type="button" #ob (click)="bulkField.set(owner()); held.set({}); bulkpop.toggle(ob)"><app-i m="owner" [s]="18" />{{ t('list.owner', 'Owner') }}</button>
            }
            <button type="button" #eb (click)="bulkField.set(undefined); held.set({}); bulkpop.toggle(eb)"><app-i m="edit" [s]="18" />{{ t('common.edit', 'Edit') }}</button>
            <app-pop #bulkpop look="pop bulkpop">
              @if (bulkField(); as f) {
                <div class="field"><label for="bulkf">{{ f.label }}</label><app-input [object]="o.name" [field]="f" [rec]="held()" for="bulkf" (changed)="held.set($event)" /></div>
                <div class="pop-f"><button type="button" class="btn quiet sm" (click)="bulkpop.close()">{{ t('common.cancel', 'Cancel') }}</button><button type="button" class="btn primary sm" [disabled]="held()[f.name] === undefined" (click)="bulkpop.close(); changeTo(f)">{{ t('list.change_n', 'Change {n, number}', { n }) }}</button></div>
              } @else {
                <div class="fadd-list tall" role="listbox">
                  @for (f of changeable(); track f.name) {<button type="button" class="fadd-opt" role="option" (click)="bulkField.set(f)">{{ f.label }}</button>}
                </div>
              }
            </app-pop>
          }
          @for (a of acts(); track a.word) {<button type="button" class="wide" #ab (click)="a.run(ab)"><app-i [m]="a.glyph" [s]="18" />{{ a.word }}</button>}
          @if (o.may.change) {<button type="button" class="wide" #rfb [disabled]="n > 250" [title]="n > 250 ? t('flow.run_most', 'A flow runs on 250 at once at most') : ''" (click)="runner.show(rfb)"><app-i m="by-hand" [s]="18" />{{ t('flow.run_a_flow', 'Run a flow') }}</button>}
          @if (n === 2 && merges()) {
            <button type="button" class="wide" (click)="merging.set(true)"><app-i m="merge" [s]="18" />{{ t('list.merge', 'Merge') }}</button>
          }
          @if (o.may.delete) {
            <button type="button" class="wide" (click)="deleting.set(true)"><app-i m="delete" [s]="18" />{{ t('common.delete', 'Delete') }}</button>
          }
          @if (o.may.delete || acts().length || o.may.change) {
            <button type="button" class="only-phone" #mb [attr.aria-label]="t('shell.more', 'More')" (click)="bmore.toggle(mb)"><app-i m="more" /></button>
            <app-pop #bmore role="menu">
              @if (o.may.change && n <= 250) {<button type="button" role="menuitem" (click)="runner.show(mb)"><app-i m="by-hand" [s]="18" />{{ t('flow.run_a_flow', 'Run a flow') }}</button>}
              @for (a of acts(); track a.word) {@if (!a.wide) {<button type="button" role="menuitem" (click)="a.run(mb)"><app-i [m]="a.glyph" [s]="18" />{{ a.word }}</button>}}
              @if (n === 2 && merges()) {<button type="button" role="menuitem" (click)="merging.set(true)"><app-i m="merge" [s]="18" />{{ t('list.merge', 'Merge') }}</button>}
              @if (o.may.delete) {<button type="button" role="menuitem" (click)="deleting.set(true)"><app-i m="delete" [s]="18" />{{ t('common.delete', 'Delete') }}</button>}
            </app-pop>
          }
          <span class="sep"></span>
          <button type="button" class="x" [attr.aria-label]="t('list.clear_selection', 'Clear the selection')" (click)="selected.set(none)"><app-i m="close" [s]="18" /></button>
        </div>
        <app-run-flow #runner [object]="o.name" [ids]="[...selected()]" />
        @if (merging() && selected().size === 2) {
          @defer {<app-same-merge [object]="o.name" [from]="picked()[0]" [other]="picked()[1]['id']" (merged)="merging.set(false); selected.set(none)" (closed)="merging.set(false)" />}
        }
        @if (kind().panel; as own) {<ng-container *ngComponentOutlet="own; inputs: { kind: kind() }" />}
        <app-dialog [open]="deleting()" (closed)="deleting.set(false)">
          <h2 head>{{ t('list.delete_title', '{n, plural, one {Delete # {one, lower}?} other {Delete # {many, lower}?}}', { n, one: o.label, many: o.plural_label }) }}</h2>
          <div class="dialog-body"><p>{{ t('list.delete_line', 'They go to the Recycle Bin, where they can be restored.') }}</p></div>
          <footer class="dialog-foot"><button type="button" class="btn quiet" (click)="deleting.set(false)">{{ t('common.cancel', 'Cancel') }}</button><button type="button" class="btn primary" (click)="remove()">{{ t('list.delete_n', 'Delete {n, number}', { n }) }}</button></footer>
        </app-dialog>
      }
    } @else if (api.catalog.error()) {
      <app-state m="failed" tone="bad" [line]="t('common.crm_failed', '{app, upper} didn’t load. Check your connection.')"><button type="button" class="btn" (click)="api.catalog.reload()"><app-i m="refresh" [s]="18" />{{ t('common.try_again', 'Try again') }}</button></app-state>
    } @else if (api.cat()) {
      <app-state m="bullets" [line]="t('list.no_such', 'There’s no such list, or it isn’t yours to see.')"><a class="btn" href="/">{{ t('common.go_home', 'Go home') }}</a></app-state>
    }
  `,
})
export class List {
  readonly object = input.required<string>();
  readonly view = input<string>();
  readonly as = input<string>();
  readonly f = input<string>();
  readonly scope = input<string>();
  readonly s = input<string>();
  readonly cols = input<string>();
  readonly q = input<string>();
  readonly g = input<string>();

  protected readonly api = inject(Api);
  private readonly lists = inject(ListApi);
  protected readonly shell = inject(Shell);
  private readonly router = inject(Router);
  private readonly toasts = inject(Toasts);
  private readonly title = inject(Title);
  protected readonly t = t;
  protected readonly num = num;
  protected readonly bones = [0, 1, 2, 3, 4, 5, 6, 7];
  protected readonly none = new Set<number>();
  private readonly end = viewChild<ElementRef<HTMLElement>>('end');
  protected readonly table = viewChild(Table);
  protected readonly fsheetPop = viewChild<Pop>('fsheet');
  protected readonly arranging = signal(false);
  protected readonly reading = signal(false);

  protected readonly o = computed(() => { const o = this.api.object(this.object()); return o?.views?.length ? o : undefined; });
  private readonly views = computed(() => (this.o()?.views ?? []).filter(v => v.layout !== 'board' && !(this.api.cat()?.alone && v.scope === 'mine' && v.is_standard)));
  protected readonly current = computed(() => this.views().find(v => String(v.id) === this.view()) ?? this.views().find(v => String(v.id) === this.remembered()) ?? this.views()[0]);
  protected readonly shown = computed(() => this.views().filter((v, i) => v.is_standard || v.id === this.current()?.id || this.stars().has(v.id) || i < 4));
  protected readonly stars = computed(() => new Set(this.api.me()?.starred_views ?? []));
  protected standing(v: View): Standing { return { is_mine: !!v.is_mine, may_change: !!v.may_change, shared: v.shared ?? [], owner_id: v.owner_id }; }
  protected readonly folded = computed(() => this.views().filter(v => !this.shown().includes(v)));

  protected readonly filters = computed<Filter[]>(() => (this.f() != null ? JSON.parse(this.f()!) : (this.current()?.filters ?? [])));
  protected readonly inScope = computed(() => this.scope() ?? this.current()?.scope ?? 'all');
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
    return !!v && ((this.f() != null && !same(this.filters(), v.filters)) || (this.scope() != null && this.scope() !== v.scope) || (this.g() != null && this.g() !== (v.group_field ?? '')) || (this.s() != null && !same(this.sort(), v.sort)) || (this.cols() != null && !same(this.cols()!.split(','), v.columns)));
  });
  protected readonly onlyColumns = computed(() => this.cols() != null && this.f() == null && this.scope() == null && this.s() == null && this.g() == null && !!this.api.me());
  protected readonly ownColumns = computed(() => this.api.me()?.view_columns?.[this.current()?.id ?? 0]);
  protected async keepColumns(names: string[]) {
    await this.lists.keepColumns(this.current()!.id, names);
    this.go({ cols: undefined, own: true });
  }

  protected readonly parent = computed(() => parentOf(this.o()));
  protected field(name: string) { return this.o()?.fields.find(f => f.name === name); }
  protected readonly groupFields = computed(() => (this.o()?.fields ?? []).filter(f => groupable(f, this.api.kind(f)) && f.type !== 'formula' && !['created_by', 'updated_by', 'is_closed'].includes(f.name) && !(this.api.cat()?.alone && f.name.startsWith('owner_'))));
  protected groupWord(name: string) { const f = this.field(name); return f && f === this.parent() ? t('list.under_parent', 'Its {field, lower}', { field: f.label }) : (f?.label ?? ''); }
  protected readonly grouping = computed(() => { const g = this.g() ?? this.current()?.group_field ?? ''; return this.field(g) ? g : ''; });
  protected readonly bunches = signal<Bunch[] | undefined>(undefined);
  protected readonly tops = signal<number[] | undefined>(undefined);
  private readonly kids = signal(new Map<number, Kids>());
  protected readonly opened = signal(new Set<number>());
  protected readonly lines = computed(() => linesOf(this.rows(), this.bunches(), this.kids(), this.opened(), this.tops()));

  protected readonly bare = computed(() => this.state() === 'ready' && !this.rows().length && !this.narrowed() && !this.board());
  protected readonly narrowed = computed(() => this.filters().length > 0 || this.inScope() !== 'all' || !!this.q());
  protected readonly groupBy = computed(() => this.o()?.views?.find(v => v.board_field)?.board_field ?? this.o()?.fields.find(f => f.type === 'stage')?.name);
  protected readonly board = computed(() => !!this.groupBy() && (this.as() ?? this.layout()) === 'board');
  protected readonly sums = computed(() => this.columns().filter(f => this.api.kind(f) === 'currency').map(f => f.name));
  protected readonly owner = computed(() => this.o()?.fields.find(f => f.name === 'owner_id'));
  protected readonly unshown = computed(() => filterable(this.api, this.o()!, this.columnNames()).filter(f => !this.columnNames().includes(f.name) && !f.name.startsWith(this.api.cat()?.alone ? 'owner_' : 'owner_team')));
  protected readonly changeable = computed(() => this.o()!.fields.filter(f => this.api.editable(this.o()!, f) && !f.is_name && !['long_text', 'rich_text'].includes(f.type) && !f.name.startsWith('has_manual_')));
  protected readonly phone = signal(this.api.browser && matchMedia('(max-width: 639.98px)').matches);
  protected readonly openable = computed(() => !!this.o()?.fields.some(f => f.name === 'is_closed') && !this.filters().some(f => f.field === 'is_closed' ||
    (this.o()!.fields.find(x => x.name === f.field)?.type === 'stage' && ['=', 'in'].includes(f.op) && [f.value].flat().every(id => !(this.api.stage(+id) ?? { is_over: true }).is_over))));
  protected onlyOpen() { this.go({ f: [...this.filters(), { field: 'is_closed', op: '=', value: false }] }); }
  protected readonly sortField = computed(() => this.sort()[0]?.replace(/^-/, '') ?? '');
  protected readonly sortDown = computed(() => !!this.sort()[0]?.startsWith('-'));
  protected readonly sortable = computed(() => this.columns().filter(f => !['long_text', 'rich_text', 'multi_picklist'].includes(f.type)));
  protected readonly sortPicked = computed(() => this.sortable().some(f => f.name === this.sortField()));
  protected sortTo(field: string, down: boolean) { this.go({ s: field ? [(down ? '-' : '') + field] : [] }); }
  protected ways(name: string): [string, string] {
    const field = this.o()!.fields.find(f => f.name === name), kind = field ? this.api.kind(field) : '';
    if (['currency', 'number', 'percent'].includes(kind)) return [t('list.small_first', 'Smallest first'), t('list.large_first', 'Largest first')];
    if (kind === 'date' || kind === 'datetime') return [t('list.early_first', 'Earliest first'), t('list.late_first', 'Latest first')];
    return [t('list.a_to_z', 'A to Z'), t('list.z_to_a', 'Z to A')];
  }

  protected readonly query = computed(() => ({ scope: this.inScope(), filters: this.filters().map(({ field, op, value }) => ({ field, op, value })), sort: this.sort(), q: this.q() || undefined }));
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
  protected readonly asked400 = signal(false);
  protected readonly paging = signal(false);
  protected readonly selected = signal(new Set<number>());
  protected readonly kind = listKind({ object: this.object, rows: this.rows, selected: this.selected });
  protected readonly acts = computed(() => this.kind().acts());
  protected readonly merging = signal(false);
  protected readonly merges = computed(() => !!app.parts['same'] && !!this.o()?.may.delete && !!this.o()?.fields.some(f => f.name === 'owner_id'));
  protected readonly picked = computed(() => this.rows().filter(r => this.selected().has(r['id'])));
  protected readonly lit = signal(new Set<number>());
  protected readonly tick = signal(0);
  protected readonly deleting = signal(false);
  protected readonly exporting = signal(false);
  protected readonly bulkField = signal<Field | undefined>(undefined);
  protected readonly held = signal<Rec>({});
  protected readonly sharing = signal<Share[]>([]);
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

  protected readonly editing = signal<number | undefined>(undefined);
  private readonly adderPop = viewChild<Pop>('adder');
  protected edit(at: number, from: HTMLElement) {
    this.editing.set(at);
    if (this.phone()) this.fsheetPop()?.close(false);
    this.adderPop()!.show(this.phone() ? this.fglyph()!.nativeElement : from);
  }
  private readonly fglyph = viewChild<ElementRef<HTMLElement>>('fg');
  protected swap(at: number, to: Filter[]) {
    const f = this.filters();
    this.go({ f: [...f.slice(0, at), ...to, ...f.slice(at + 1)] });
  }

  protected readonly chips = computed(() => {
    const o = this.o()!, chips: { label: string; value: string; remove: () => void; at?: number }[] = [];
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
    effect(() => {
      const object = this.object();
      untracked(() => {
        this.remembered.set(localStorage.getItem(`${app.id}.view.${object}`) ?? '');
        this.layout.set(localStorage.getItem(`${app.id}.as.${object}`) ?? '');
        this.pipeId.set(localStorage.getItem(`${app.id}.pipe.${object}`) ?? '');
        this.selected.set(this.none);
      });
    });
    afterRenderEffect(() => {
      if (this.current()) document.querySelector('.views a.on')?.scrollIntoView({ block: 'nearest', inline: 'nearest' });
    });
    effect(() => {
      const o = this.o();
      if (o) this.title.setTitle(`${o.plural_label} · ${app.name}`);
    });
    effect(() => {
      if (!this.o() || this.board()) return;
      this.query(); this.asked(); this.grouping();
      untracked(() => this.load());
    });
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
    effect(onCleanup => {
      const end = this.end()?.nativeElement;
      if (!end) return;
      const near = new IntersectionObserver(seen => seen.some(s => s.isIntersecting) && this.more(), { rootMargin: '900px' });
      near.observe(end);
      onCleanup(() => near.disconnect());
    });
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

  protected async load(quiet = false) {
    const o = this.o()!, mine = ++this.loads, key = o.name;
    if (key !== this.loaded) { this.rows.set([]); this.totals.set(undefined); this.state.set('loading'); }
    else if (!quiet) this.reading.set(true);
    const by = this.grouping(), nest = by && by === this.parent()?.name ? roots(by, this.query()) : undefined;
    const q = { ...this.query(), fields: this.asked(), ...(nest ? { filters: nest } : {}) };
    try {
      const closes = !!o.fields.some(f => f.name === 'is_closed') && !q.filters.some(f => f.field === 'is_closed');
      const counted = (t: Promise<Totals>): Promise<Totals> => t.catch(e => (refusal(e).status === 400 ? { count: 0, uncounted: true } : Promise.reject(e)));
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
      const grouped = by && !nest && by !== this.parent()?.name;
      const [page, totals, open] = await Promise.all([grouped ? this.bunched(by) : upTo(), counted(this.api.totals(o.name, { ...q, filters: this.query().filters }, closes ? [] : this.sums())),
        closes && this.sums().length ? counted(this.api.totals(o.name, { ...q, filters: [...this.query().filters, { field: 'is_closed', op: '=', value: false }] }, this.sums())) : undefined]);
      const under = nest ? await this.childrenOf(page.records.map(r => r['id'])) : undefined;
      if (mine !== this.loads) return;
      this.reading.set(false);
      this.bunches.set('bunches' in page ? (page.bunches as Bunch[]) : undefined);
      this.tops.set(nest ? page.records.map(r => r['id']) : undefined);
      this.kids.set(under ?? new Map());
      this.rows.set(page.records);
      this.next.set(page.next);
      this.totals.set(open && !totals.uncounted ? { ...totals, sums: open.sums, open: true } : totals);
      this.state.set('ready');
      this.loaded = key;
      if (nest) for (const id of this.opened()) if (under?.get(id)) this.reach(id);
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

  private async bunched(by: string) {
    const was = new Map((this.bunches() ?? []).map(b => [b.value, b])), each = 20;
    const all = await this.lists.groups(this.o()!.name, { ...this.query(), fields: this.asked() }, this.sums(), by, each);
    const bunches: Bunch[] = (all.groups ?? []).filter(g => g.count).map((g, i) => ({ ...g, ids: (g.records ?? []).map(r => r['id']), open: was.get(g.value)?.open ?? i < 25, next: g.next }));
    return { records: (all.groups ?? []).flatMap(g => g.records ?? []), next: undefined, bunches };
  }
  protected async further(b: Bunch) {
    const by = this.grouping(), at: Filter = b.value == null ? { field: by, op: 'blank' } : { field: by, op: '=', value: b.value };
    const page = await this.api.list(this.o()!.name, { ...this.query(), filters: [...this.query().filters, at], fields: this.asked(), after: b.next, limit: 50 });
    this.rows.update(rows => [...rows, ...page.records]);
    this.bunches.update(all => all?.map(x => (x.value === b.value ? { ...x, ids: [...x.ids, ...page.records.map(r => r['id'])], next: page.next } : x)));
  }
  protected fold(b: Bunch) {
    this.bunches.update(all => all?.map(x => (x.value === b.value ? { ...x, open: !x.open } : x)));
    if (!b.open && !b.ids.length) this.further(b);
  }
  private async childrenOf(ids: number[]): Promise<Map<number, Kids>> {
    const by = this.parent()!.name, q = this.query();
    if (!ids.length) return new Map();
    const all = await this.lists.groups(this.o()!.name, { scope: q.scope, filters: [...q.filters, { field: by, op: 'in', value: ids }] }, [], by, -1);
    return new Map((all.groups ?? []).map(g => [g.value as number, { count: g.count }]));
  }
  protected unfold(id: number) {
    const open = new Set(this.opened());
    if (!open.delete(id)) { open.add(id); this.reach(id); }
    this.opened.set(open);
  }
  private async reach(id: number) {
    const q = this.query(), page = await this.api.list(this.o()!.name, { ...q, filters: [...q.filters, { field: this.parent()!.name, op: '=', value: id }], fields: this.asked(), limit: 200 });
    const ids = page.records.map(r => r['id'] as number), under = await this.childrenOf(ids);
    this.rows.update(rows => [...rows.filter(r => !ids.includes(r['id'])), ...page.records]);
    this.kids.update(all => new Map([...all, ...under, [id, { count: ids.length, ids }]]));
  }
  protected async showNew(rec: Rec) {
    await this.load(true);
    this.lit.update(s => new Set(s).add(rec['id']));
  }

  private async more() {
    if (!this.next() || this.paging()) return;
    this.paging.set(true);
    const mine = this.loads;
    try {
      const nest = this.tops() ? roots(this.grouping(), this.query()) : undefined;
      const page = await this.api.list(this.o()!.name, { ...this.query(), ...(nest ? { filters: nest } : {}), fields: this.asked(), after: this.next(), limit: 50 });
      const ids = page.records.map(r => r['id'] as number), under = nest ? await this.childrenOf(ids) : undefined;
      if (mine !== this.loads) return;
      if (under) { this.tops.update(all => [...(all ?? []), ...ids]); this.kids.update(all => new Map([...all, ...under])); }
      this.rows.update(rows => [...rows, ...page.records]);
      this.next.set(page.next);
    } finally {
      this.paging.set(false);
    }
  }

  protected go(change: { view?: number; as?: string; f?: Filter[]; scope?: string; s?: string[]; cols?: string[]; q?: string; g?: string; own?: boolean }) {
    const v = this.current();
    if (change.as) { localStorage.setItem(`${app.id}.as.${this.object()}`, change.as); this.layout.set(change.as); }
    const queryParams: Rec = {};
    if (change.as) queryParams['as'] = change.as;
    if (change.f) queryParams['f'] = v && same(change.f, v.filters) ? null : JSON.stringify(change.f);
    if (change.scope) queryParams['scope'] = change.scope === v?.scope ? null : change.scope;
    if (change.s) queryParams['s'] = v && same(change.s, v.sort) ? null : change.s.join(',');
    if (change.cols) queryParams['cols'] = v && same(change.cols, this.shownOf(v)) ? null : change.cols.join(',');
    if (change.own) queryParams['cols'] = null;
    if (change.g != null) queryParams['g'] = change.g === (v?.group_field ?? '') ? null : change.g;
    if (change.q != null) queryParams['q'] = change.q || null;
    this.router.navigate([], { queryParams, queryParamsHandling: 'merge', replaceUrl: true });
  }

  protected choosePipe(id: number) {
    localStorage.setItem(`${app.id}.pipe.${this.object()}`, String(id));
    this.pipeId.set(String(id));
  }

  protected pick(v: View) {
    localStorage.setItem(`${app.id}.view.${this.object()}`, String(v.id));
    this.remembered.set(String(v.id));
    this.router.navigate([], { queryParams: { view: v.id, as: this.as() }, replaceUrl: true });
  }

  protected sortBy(field: string) {
    const now = this.sort()[0];
    this.go({ s: now === field ? ['-' + field] : now === '-' + field ? [] : [field] });
  }

  private shownOf(v?: View) {
    return ((v && this.api.me()?.view_columns?.[v.id]) || v?.columns || []).filter(n => !(n.startsWith('owner_') && (this.api.cat()?.alone || this.inScope() === 'mine')));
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
    return !!v && !v.is_standard && !!v.may_change;
  }

  private offered = false;
  protected named(box: HTMLInputElement) {
    if (this.offered) { box.value = this.viewName(); box.select(); }
    this.offered = false;
  }

  protected startSave() {
    this.offered = true;
    this.viewName.set(this.chips().map(c => `${c.label} ${c.value}`).join(', '));
    this.saveError.set('');
    this.sharing.set([]);
  }

  private shape(v: View) {
    return { scope: this.inScope(), filters: this.query().filters, columns: this.cols() != null ? this.cols()!.split(',') : v.columns, sort: this.sort(), layout: 'table', group_field: this.grouping() || undefined };
  }

  protected async save(pop: Pop) {
    const v = this.current()!, view = { name: this.viewName().trim(), is_mine: true, shared: this.sharing(), ...this.shape(v) };
    try {
      const id = await this.lists.saveView(this.object(), view);
      pop.close();
      this.toasts.show(t('list.saved_view', 'Saved the view “{name}”', { name: view.name }));
      this.pick({ ...v, id });
    } catch (e) {
      this.saveError.set(refusal(e).lines.map(l => l.text).join(' '));
    }
  }

  protected readonly savingNow = signal(false);
  protected async saveNow() {
    const v = this.current()!;
    this.savingNow.set(true);
    try {
      await this.lists.saveView(this.object(), { id: v.id, name: v.name, is_mine: v.is_mine, ...this.shape(v) });
      this.toasts.show(t('list.updated_view', 'Updated “{name}”', { name: v.name }));
      this.pick(v);
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    } finally {
      this.savingNow.set(false);
    }
  }

  protected async dropView(v: View) {
    await this.lists.deleteView(v.id);
    this.toasts.show(t('list.deleted_view', 'Deleted the view “{name}”', { name: v.name }));
    if (v.id === this.current()?.id) this.pick(this.views()[0]);
  }

  protected async change(values: Rec) {
    const ids = [...this.selected()], before = this.rows();
    this.rows.update(rows => rows.map(r => (this.selected().has(r['id']) ? { ...r, ...values, ...Object.fromEntries(Object.entries(this.held()).filter(([k]) => k.includes('.'))) } : r)));
    try {
      await this.lists.bulk(this.object(), ids, { values });
      this.selected.set(this.none);
      await this.load(true);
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
      await this.lists.bulk(this.object(), ids, { delete: true });
      this.toasts.show(t('list.deleted', '{n, plural, one {Deleted # {one, lower}} other {Deleted # {many, lower}}}', { n: ids.length, one: o.label, many: o.plural_label }), { undo: async () => { await Promise.all(ids.map(id => this.api.restore(id))); this.load(true); } });
      this.load(true);
    } catch (e) {
      this.rows.set(before);
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }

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
