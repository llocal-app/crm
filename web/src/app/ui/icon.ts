import { Component, computed, input } from '@angular/core';

// The template's icons, drawn on a 24px grid with a 1.75px rounded line. An icon is decoration
// beside words; alone in a button, the button has an aria-label.
const paths = {
  alert: 'M21 12a9 9 0 1 1-18 0a9 9 0 1 1 18 0zM12 7.5v5.25M12 16.25v.01',
  camera: 'M4 8.5A1.5 1.5 0 0 1 5.5 7h2.5l1.5-2.5h5L16 7h2.5A1.5 1.5 0 0 1 20 8.5V18a1.5 1.5 0 0 1-1.5 1.5h-13A1.5 1.5 0 0 1 4 18V8.5zM15.5 13a3.5 3.5 0 1 1-7 0a3.5 3.5 0 1 1 7 0z',
  calendar:'M6 5h12a2 2 0 0 1 2 2v11a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V7a2 2 0 0 1 2-2zM4 10h16M8.5 3v4M15.5 3v4',
  chart: 'M5 20V11M12 20V5M19 20v-6',
  check: 'M5.5 12.5l4 4L18.5 7.5',
  'chevron-down': 'M6.5 9.5l5.5 5.5 5.5-5.5',
  'chevron-left': 'M14.5 6.5L9 12l5.5 5.5',
  'chevron-right': 'M9.5 6.5L15 12l-5.5 5.5',
  clock: 'M21 12a9 9 0 1 1-18 0a9 9 0 1 1 18 0zM12 7.5V12l3 2',
  close: 'M6.5 6.5l11 11M17.5 6.5l-11 11',
  edit: 'M4.5 19.5h4l10-10a2.83 2.83 0 0 0-4-4l-10 10v4zM13 7l4 4',
  file: 'M7 3.5h6.5l4.5 4.5v11.5a1 1 0 0 1-1 1H7a1 1 0 0 1-1-1v-15a1 1 0 0 1 1-1zM13.5 3.5V8H18M9 13h6M9 16.5h4',
  filter: 'M4 6.5h16M7 12h10M10 17.5h4',
  grid: 'M5 4h4a1 1 0 0 1 1 1v4a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V5a1 1 0 0 1 1-1zM15 4h4a1 1 0 0 1 1 1v4a1 1 0 0 1-1 1h-4a1 1 0 0 1-1-1V5a1 1 0 0 1 1-1zM5 14h4a1 1 0 0 1 1 1v4a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1v-4a1 1 0 0 1 1-1zM15 14h4a1 1 0 0 1 1 1v4a1 1 0 0 1-1 1h-4a1 1 0 0 1-1-1v-4a1 1 0 0 1 1-1z',
  home: 'M4 10.5L12 4l8 6.5V19a1 1 0 0 1-1 1h-4.5v-5.5h-5V20H5a1 1 0 0 1-1-1v-8.5z',
  image: 'M5 4.5h14A1.5 1.5 0 0 1 20.5 6v12a1.5 1.5 0 0 1-1.5 1.5H5A1.5 1.5 0 0 1 3.5 18V6A1.5 1.5 0 0 1 5 4.5zM3.5 16.5l5-5 4.5 4.5 2.5-2.5 5 5M16.5 9a1.5 1.5 0 1 1-3 0a1.5 1.5 0 1 1 3 0z',
  inbox:'M3.5 13.5l2.6-7.2A2 2 0 0 1 8 5h8a2 2 0 0 1 1.9 1.3l2.6 7.2V18a2 2 0 0 1-2 2h-13a2 2 0 0 1-2-2v-4.5zM3.5 13.5H8l1.5 2.5h5l1.5-2.5h4.5',
  info: 'M21 12a9 9 0 1 1-18 0a9 9 0 1 1 18 0zM12 11v5.25M12 7.75v.01',
  list: 'M9 6.5h11M9 12h11M9 17.5h11M4.5 6.5h.01M4.5 12h.01M4.5 17.5h.01',
  mail: 'M5 5.5h14a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-9a2 2 0 0 1 2-2zM3.5 7.5l8.5 6 8.5-6',
  minus: 'M5.5 12h13',
  package: 'M12 3.5l7.5 4v9L12 20.5l-7.5-4v-9L12 3.5zM4.5 7.5L12 11.5l7.5-4M12 11.5v9M8.25 5.5l7.5 4',
  phone: 'M6.5 3.5h3l1.5 4.5-2 1.25a11 11 0 0 0 5.75 5.75L16 13l4.5 1.5v3a2 2 0 0 1-2 2A15.5 15.5 0 0 1 4.5 5.5a2 2 0 0 1 2-2z',
  pin: 'M12 21s-6.5-5.8-6.5-11a6.5 6.5 0 0 1 13 0c0 5.2-6.5 11-6.5 11zM14.5 10a2.5 2.5 0 1 1-5 0a2.5 2.5 0 1 1 5 0z',
  plus: 'M12 5.5v13M5.5 12h13',
  refresh: 'M19.5 12a7.5 7.5 0 1 1-2.2-5.3M19.5 4.5v4.5H15',
  search: 'M17.5 11a6.5 6.5 0 1 1-13 0a6.5 6.5 0 1 1 13 0zM15.8 15.8l4.2 4.2',
  settings: 'M4 7h9M17 7h3M4 17h3M11 17h9M15 5v4M9 15v4',
  'sign-out': 'M14 4.5h3.5a2 2 0 0 1 2 2v11a2 2 0 0 1-2 2H14M10 16l-4-4 4-4M6 12h9.5',
  tag: 'M3.5 12.1V4.5a1 1 0 0 1 1-1h7.6a1 1 0 0 1 .7.3l7.9 7.9a1 1 0 0 1 0 1.4l-7.6 7.6a1 1 0 0 1-1.4 0l-7.9-7.9a1 1 0 0 1-.3-.7zM9.5 8a1.5 1.5 0 1 1-3 0a1.5 1.5 0 1 1 3 0z',
  trash: 'M4.5 7h15M10 11v6M14 11v6M6.5 7l.8 11.2A2 2 0 0 0 9.3 20h5.4a2 2 0 0 0 2-1.8L17.5 7M9.5 7V5a1 1 0 0 1 1-1h3a1 1 0 0 1 1 1v2',
  undo: 'M9 14.5L4.5 10 9 5.5M4.5 10H15a4.75 4.75 0 0 1 0 9.5h-3.5',
  user: 'M16 8a4 4 0 1 1-8 0a4 4 0 1 1 8 0zM4.5 20a7.5 7.5 0 0 1 15 0',
  users: 'M13 8.5a3.5 3.5 0 1 1-7 0a3.5 3.5 0 1 1 7 0zM3 19.5a6.5 6.5 0 0 1 13 0M15.5 5.2a3.5 3.5 0 0 1 0 6.6M18 14.2a6.5 6.5 0 0 1 3 5.3',
} as const;

export type IconName = keyof typeof paths;

/** An icon: <ui-icon name="plus" />. Its size is the CSS's; its colour is the text's. */
@Component({
  selector: 'ui-icon',
  host: { 'aria-hidden': 'true' },
  template: `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path [attr.d]="path()" /></svg>`,
})
export class Icon {
  readonly name = input.required<IconName>();
  protected readonly path = computed(() => paths[this.name()]);
}
