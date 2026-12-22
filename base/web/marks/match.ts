import { Component, computed, input } from '@angular/core';

export function marked(text: string, typed: string): [string, string, string] {
  const q = typed.trim().toLowerCase();
  const at = q ? text.toLowerCase().search(new RegExp('(^|[\\s\\-&@./])' + q.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'))) : -1;
  if (at < 0) return [text, '', ''];
  const from = text.toLowerCase().indexOf(q, at);
  return [text.slice(0, from), text.slice(from, from + q.length), text.slice(from + q.length)];
}

@Component({ selector: 'app-match', template: `{{ cut()[0] }}@if (cut()[1]) {<mark>{{ cut()[1] }}</mark>}{{ cut()[2] }}` })
export class Match {
  readonly text = input.required<string>();
  readonly q = input.required<string>();
  protected readonly cut = computed(() => marked(this.text(), this.q()));
}
