export function linked(body: string) {
  const parts: { text: string; href?: string }[] = [];
  let at = 0;
  for (const m of body.matchAll(/^([^\n:.,!?]{1,40}): (https?:\/\/\S+)$|https?:\/\/[^\s<>"]+[^\s<>".,;:!?)]/gm)) {
    if (m.index > at) parts.push({ text: body.slice(at, m.index) });
    parts.push(m[1] ? { text: m[1], href: m[2] } : { text: m[0], href: m[0] });
    at = m.index + m[0].length;
  }
  if (at < body.length) parts.push({ text: body.slice(at) });
  return parts;
}
export const unlinked = (body: string) => linked(body).map(p => p.text).join('');
