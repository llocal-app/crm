import { t } from '../i18n';

/**
 * What is won against the pace of a quota: ahead (good), behind, or on pace when the gap is under
 * a hundredth of the pace, which no one should be told to chase. The pace is the server's, worked
 * out at one moment, so a dashboard's hero and Home say the same.
 */
export function againstPace(total: number, pace: number, say: (n: number) => string) {
  const gap = total - pace;
  if (Math.abs(gap) < Math.abs(pace) / 100 || !gap) return { tone: 'plain' as const, text: t('pace.on', 'On pace') };
  return gap > 0 ? { tone: 'good' as const, text: t('pace.ahead', '+{gap} ahead of pace', { gap: say(gap) }) } : { tone: 'bad' as const, text: t('pace.behind', '{gap} behind pace', { gap: say(-gap) }) };
}
