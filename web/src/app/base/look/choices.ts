import { t } from '../i18n';
import type { Choice } from './look';

export const choices: { as: Choice; label: () => string }[] = [
  { as: 'light', label: () => t('look.light', 'Light') },
  { as: 'dark', label: () => t('look.dark', 'Dark') },
  { as: null, label: () => t('look.device', 'Device') },
];
