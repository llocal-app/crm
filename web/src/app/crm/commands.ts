import { inject } from '@angular/core';
import { Api } from '../base/api';
import { t } from '../base/i18n';
import { glyphFor } from '../base/marks/marks';
import { add } from '../base/parts';
import { Shell } from '../base/shell/shell';

add('commands', '*', () => {
  const api = inject(Api), shell = inject(Shell);
  return () => (api.cat()?.objects ?? []).filter(o => o.may.create && o.views?.length).map(o => ({ label: t('list.new_one', 'New {object, lower}', { object: o.label }), also: t('launcher.new_also', 'create add'), glyph: glyphFor(o.name), run: () => shell.new(o.name) }));
});
