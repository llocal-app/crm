import { Component, computed, input, output } from '@angular/core';
import { Icon, IconName } from './icon';

/**
 * What a list or page shows when there is nothing in it: what goes here and the one thing to
 * do, inside it.
 *
 *   <ui-empty icon="inbox" heading="No items yet"><p>..</p><button class="btn primary">..</button></ui-empty>
 */
@Component({
  selector: 'ui-empty',
  imports: [Icon],
  host: { class: 'empty' },
  template: `<span class="state-icon"><ui-icon [name]="icon()" /></span><h2>{{ heading() }}</h2><ng-content />`,
})
export class Empty {
  readonly icon = input<IconName>('inbox');
  readonly heading = input.required<string>();
}

/** What a list shows while it loads: grey rows in its shape. <ui-skeleton /> */
@Component({
  selector: 'ui-skeleton',
  host: { class: 'list', role: 'status' },
  template: `
    <span class="sr-only">Loading</span>
    @for (width of widths(); track $index) {
      <div class="row">
        <span class="skeleton dot"></span>
        <span class="row-main"><span class="skeleton line" [style.width.%]="width"></span><span class="skeleton line short" [style.width.%]="width / 2"></span></span>
      </div>
    }
  `,
})
export class Skeleton {
  readonly rows = input(4);
  protected readonly widths = computed(() => Array.from({ length: this.rows() }, (_, i) => [62, 44, 70, 52][i % 4]));
}

/**
 * What shows in place of something that didn't load, with a way to try again.
 *
 *   <ui-problem heading="The items didn't load" (retry)="api.items.reload()" />
 */
@Component({
  selector: 'ui-problem',
  imports: [Icon],
  host: { class: 'problem', role: 'alert' },
  template: `
    <span class="state-icon"><ui-icon name="alert" /></span>
    <h2>{{ heading() }}</h2>
    <p>{{ text() }}</p>
    <button type="button" class="btn" (click)="retry.emit()"><ui-icon name="refresh" />Try again</button>
  `,
})
export class Problem {
  readonly heading = input.required<string>();
  readonly text = input('Check your connection, then try again.');
  readonly retry = output();
}
