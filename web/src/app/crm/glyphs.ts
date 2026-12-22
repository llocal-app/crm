export const glyphs = [
  ['lead', ['lead']],
  ['opp', ['opp']],
  ['case', ['case']],
  ['campaign', ['campaign']],
  ['package', ['product']],
  ['task', ['task']],
  ['asterisk', ['crm']],
  ['booking', ['booking']],
  ['forecast', ['forecast']],
  ['sequence', ['sequence']],
  ['saved', ['saved']],
] as const;

type Own = { [m in (typeof glyphs)[number][1][number]]: true };
declare module '../base/marks/marks-shell' {
  interface OwnMeanings extends Own {}
}
