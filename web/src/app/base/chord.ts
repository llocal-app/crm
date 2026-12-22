import { t } from './i18n';

const mac = /Mac|iP/.test(navigator.platform);
export const press = (key: string) => (mac ? `⌘${key}` : t('editor.ctrl', 'Ctrl+{key}', { key }));
