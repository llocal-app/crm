import { t } from '../i18n';

export function againstPace(total: number, pace: number, say: (n: number) => string) {
  const gap = total - pace;
  if (Math.abs(gap) < Math.abs(pace) / 100 || !gap) return { tone: 'plain' as const, text: t('pace.on', 'On pace') };
  return gap > 0 ? { tone: 'good' as const, text: t('pace.ahead', '+{gap} ahead of pace', { gap: say(gap) }) } : { tone: 'bad' as const, text: t('pace.behind', '{gap} behind pace', { gap: say(-gap) }) };
}
