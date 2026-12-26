import { readFile } from 'node:fs/promises';
import { extname, join } from 'node:path';
import { expect, Locator, Page, test } from '@playwright/test';
import { frozen, phone, shot } from './kit';

// The box where a message is written a line at a time, on a page of its own (e2e/box, `ng build box`).
frozen();

const kinds: Record<string, string> = { '.html': 'text/html', '.js': 'text/javascript', '.css': 'text/css', '.woff2': 'font/woff2' };
const words = (page: Page) => page.getByRole('textbox', { name: /^Message #/ });
const mod = 'ControlOrMeta';

async function open(page: Page, query = '') {
  await page.route('**/box/**', async r => {
    const name = new URL(r.request().url()).pathname.slice(5) || 'index.html';
    await r.fulfill({ body: await readFile(join('dist/box', name)), contentType: kinds[extname(name)] });
  });
  await page.goto(`/box/${query}`);
}
const stands = (page: Page) => expect(page.locator('.ln.early')).toHaveCount(0);

/** A document in a line: <p>a<br>b</p>. */
const drawn = (page: Page) => page.evaluate(() => {
  const tags: Record<string, string> = { paragraph: 'p', heading: 'h', bulletList: 'ul', orderedList: 'ol', listItem: 'li', taskList: 'tasks', taskItem: 'task', blockquote: 'q', codeBlock: 'pre', rule: 'hr', table: 'table', tableRow: 'tr', tableHeader: 'th', tableCell: 'td', strong: 'b', em: 'i', underline: 'u', strike: 's', code: 'code', link: 'a' };
  const one = (n: any): string => {
    if (n.type === 'hardBreak') return '<br>';
    if (n.type === 'mention') return `@${n.attrs.person ? 'person' : n.attrs.team ? 'team' : n.attrs.name}`;
    if (n.type === 'text') return [...(n.marks ?? [])].reverse().reduce((t: string, m: any) => `<${tags[m.type]}${m.attrs?.href && m.attrs.href !== n.text ? ` ${m.attrs.href}` : ''}>${t}</${tags[m.type]}>`, n.text);
    const tag = tags[n.type] + (n.attrs?.level ?? ''), start = n.attrs?.start > 1 ? ` ${n.attrs.start}` : '';
    return `<${tag}${start}>${(n.content ?? []).map(one).join('')}</${tag}>`;
  };
  const last = (window as any).box.said().at(-1);
  return last ? last.doc.content.map(one).join('') : '';
});
const count = (page: Page) => page.evaluate(() => (window as any).box.said().length as number);

async function press(page: Page, keys: string) {
  for (const part of keys.split(/(\{[^}]+\})/)) {
    if (/^\{.+\}$/.test(part)) await page.keyboard.press(part.slice(1, -1).replace('Mod', mod));
    else if (part) await page.keyboard.type(part);
  }
}

const typed: [what: string, keys: string, doc: string][] = [
  ['bold', 'so *very* good', '<p>so <b>very</b> good</p>'],
  ['bold, two signs', 'so **very** good', '<p>so <b>very</b> good</p>'],
  ['italic', '_really_ good', '<p><i>really</i> good</p>'],
  ['struck', 'at ~5~ 6', '<p>at <s>5</s> 6</p>'],
  ['two tildes stay', 'at ~~5~~ 6', '<p>at ~~5~~ 6</p>'],
  ['code', 'run `make *all*` now', '<p>run <code>make *all*</code> now</p>'],
  ['signs in a word and in a sum', 'snake_case_name 2 * 3 * 4', '<p>snake_case_name 2 * 3 * 4</p>'],
  ['undone formatting', 'so *very*{Mod+z}', '<p>so *very*</p>'],
  ['Backspace after a sign takes a letter', 'so *very*{Backspace}', '<p>so <b>ver</b></p>'],
  ['a line', 'one{Shift+Enter}two', '<p>one<br>two</p>'],
  ['an empty line', 'one{Shift+Enter}{Shift+Enter}two', '<p>one</p><p>two</p>'],
  ['bold goes on over a line', '{Mod+b}one{Shift+Enter}two', '<p><b>one</b><br><b>two</b></p>'],
  ['empty lines round it go', '{Shift+Enter}one{Shift+Enter}{Shift+Enter}', '<p>one</p>'],
  ['a list', '- one{Shift+Enter}two', '<ul><li><p>one</p></li><li><p>two</p></li></ul>'],
  ['a list on a second line', 'Buy:{Shift+Enter}* eggs', '<p>Buy:</p><ul><li><p>eggs</p></li></ul>'],
  ['out of a list by an empty one', '- one{Shift+Enter}{Shift+Enter}after', '<ul><li><p>one</p></li></ul><p>after</p>'],
  ['out of a list by Backspace', '- one{Shift+Enter}{Backspace}after', '<ul><li><p>one</p></li></ul><p>after</p>'],
  ['a list in a list', '- one{Shift+Enter}{Tab}two{Shift+Enter}{Shift+Tab}three', '<ul><li><p>one</p><ul><li><p>two</p></li></ul></li><li><p>three</p></li></ul>'],
  ['numbers', '1. one{Shift+Enter}two', '<ol><li><p>one</p></li><li><p>two</p></li></ol>'],
  ['a year is no list', '2026. That was it', '<p>2026. That was it</p>'],
  ['a quote', '> one{Shift+Enter}two', '<q><p>one<br>two</p></q>'],
  ['an empty line in a quote', '> one{Shift+Enter}{Shift+Enter}two', '<q><p>one</p><p>two</p></q>'],
  ['out of a quote by a third', '> one{Shift+Enter}{Shift+Enter}{Shift+Enter}after', '<q><p>one</p></q><p>after</p>'],
  ['out of a quote by Backspace', '> one{Shift+Enter}{Backspace}after', '<q><p>one</p></q><p>after</p>'],
  ['a block of code', '```let a{Enter}  b *c*', '<pre>let a\n  b *c*</pre>'],
  ['out of code by a third Enter', '```a{Enter}{Enter}{Enter}after', '<pre>a</pre><p>after</p>'],
  ['out of code by an arrow', '```a{ArrowDown}after', '<pre>a</pre><p>after</p>'],
  ['a heading', '# One{Shift+Enter}two', '<h1>One</h1><p>two</p>'],
  ['a rule typed stays', '---{Shift+Enter}two', '<p>---<br>two</p>'],
  ['keys for marks', '{Mod+b}b{Mod+b}{Mod+i}i{Mod+i}{Mod+u}u{Mod+u}{Mod+Shift+x}s{Mod+Shift+x}{Mod+Shift+c}c{Mod+Shift+c}.', '<p><b>b</b><i>i</i><u>u</u><s>s</s><code>c</code>.</p>'],
  ['keys for blocks', '{Mod+Shift+8}a{Shift+Enter}{Shift+Enter}{Mod+Shift+7}b{Shift+Enter}{Shift+Enter}{Mod+Shift+9}c', '<ul><li><p>a</p></li></ul><ol><li><p>b</p></li></ol><q><p>c</p></q>'],
  ['lines chosen are one block of code', 'a{Shift+Enter}b{Mod+a}{Mod+Alt+Shift+c}', '<pre>a\nb</pre>'],
  ['a link in words', 'see https://a.example/b, then', '<p>see <a>https://a.example/b</a>, then</p>'],
  ['a link at the end', 'see www.a.example', '<p>see <a https://www.a.example>www.a.example</a></p>'],
  ['a link named', 'the [plan](https://a.example) is', '<p>the <a https://a.example>plan</a> is</p>'],
  ['a smiley', 'ok :) then :D', '<p>ok 🙂 then 😄</p>'],
  ['no smiley in a word', 'at 10:30 (x) http:/', '<p>at 10:30 (x) http:/</p>'],
  ['an emoji by its name', 'done :tada: all', '<p>done 🎉 all</p>'],
  ['an emoji chosen', 'done :tad{Enter}all', '<p>done 🎉 all</p>'],
  ['someone chosen', 'ask @tom{Enter}now', '<p>ask @person now</p>'],
  ['someone by both names, with Tab', 'ask @tom lin{Tab}now', '<p>ask @person now</p>'],
  ['nobody of that name', 'ask @zed', '<p>ask @zed</p>'],
  ['a picker shut', 'ask @tom{Escape}', '<p>ask @tom</p>'],
  ['a channel', 'in #sa{ArrowDown}{Enter}', '<p>in #sales </p>'],
  ['a command', '/shr{Enter}ok', '<p>/shrug ok</p>'],
  ['no command later on', 'a /shr', '<p>a /shr</p>'],
];

const table = '<google-sheets-html-origin><table><tbody><tr><td>Part</td><td>Days</td></tr><tr><td><b>Hood</b></td><td>5</td></tr></tbody></table>';
interface Clip { text?: string; html?: string; code?: string; shift?: boolean }
const pasted: [what: string, clip: Clip, doc: string, before?: string][] = [
  ['lines of plain words', { text: 'Dear all,\n\nthe hood\n  is late.\r\nAna' }, '<p>Dear all,</p><p>the hood<br>  is late.<br>Ana</p>'],
  ['an address', { text: 'https://a.example/x?y=1' }, '<p><a>https://a.example/x?y=1</a></p>'],
  ['an address over chosen words', { text: 'https://a.example' }, '<p>the <a https://a.example>plan</a></p>', 'the plan{Shift+Control+ArrowLeft}'],
  ['a part of a web page', { text: 'x', html: '<meta charset="utf-8"><h2 style="color:red">Plan</h2><p>The <strong>hood</strong> is <a href="https://a.example/h">late</a>.</p><p>So wait.</p><ul><li>one<ul><li>two</li></ul></li></ul><script>window.bad = 1</script>' },
    '<h2>Plan</h2><p>The <b>hood</b> is <a https://a.example/h>late</a>.</p><p>So wait.</p><ul><li><p>one</p><ul><li><p>two</p></li></ul></li></ul>'],
  ['a document written elsewhere', { text: 'x', html: '<b style="font-weight:normal;" id="docs-internal-guid-1"><p dir="ltr" style="line-height:1.38;margin-top:0pt;margin-bottom:0pt;"><span style="font-weight:700">Kick-off</span></p><p dir="ltr" style="margin-top:0pt;margin-bottom:0pt;"><span>Monday</span></p><br /><p dir="ltr" style="margin-top:0pt;margin-bottom:0pt;"><span style="font-style:italic">Ana</span></p></b>' },
    '<p><b>Kick-off</b><br>Monday</p><p><i>Ana</i></p>'],
  ['cells of a spreadsheet', { text: 'Part\tDays\nHood\t5', html: table }, '<table><tr><td><p>Part</p></td><td><p>Days</p></td></tr><tr><td><p><b>Hood</b></p></td><td><p>5</p></td></tr></table>'],
  ['code from an editor', { text: 'if a {\n\tb()\n}', html: '<div style="font-family:Menlo"><div><span>if a {</span></div></div>', code: '{"mode":"go"}' }, '<pre>if a {\n\tb()\n}</pre>'],
  ['Markdown', { text: '## Plan\n\nThe **hood**:\n- one\n- two\n\n```\nmake\n```' }, '<h2>Plan</h2><p>The <b>hood</b>:</p><ul><li><p>one</p></li><li><p>two</p></li></ul><pre>make</pre>'],
  ['Markdown as it stands, with Shift', { text: 'The **hood**\n- one', shift: true }, '<p>The **hood**<br>- one</p>'],
  ['a message of another chat', { text: 'x', html: '<span>Done </span><img data-stringify-type="emoji" data-stringify-emoji=":tada:" alt=":tada:" src="https://e.example/t.png"><b data-stringify-type="bold">all</b><ul data-indent="0"><li>one</li></ul><ul data-indent="1"><li>two</li></ul><ul data-indent="0"><li>three</li></ul>' },
    '<p>Done 🎉<b>all</b></p><ul><li><p>one</p><ul><li><p>two</p></li></ul></li></ul><ul><li><p>three</p></li></ul>'],
  ['into code, as it is', { text: '**a**\n  b', html: '<b>a</b>' }, '<pre>x **a**\n  b</pre>', '```x '],
];

async function paste(page: Page, box: Locator, { text, html, code, shift }: Clip) {
  if (shift) await page.keyboard.down('Shift');
  await box.evaluate((el, { text, html, code }) => {
    const clipboardData = new DataTransfer();
    if (text) clipboardData.setData('text/plain', text);
    if (html) clipboardData.setData('text/html', html);
    if (code) clipboardData.setData('vscode-editor-data', code);
    el.dispatchEvent(new ClipboardEvent('paste', { clipboardData, bubbles: true, cancelable: true }));
  }, { text, html, code });
  if (shift) await page.keyboard.up('Shift');
}

test('each key and each paste leaves the document it should', async ({ page }) => {
  await open(page);
  await stands(page);
  await words(page).press('Shift');
  await expect(page.getByRole('button', { name: 'Add' })).toBeVisible();
  const wrong: string[] = [];
  const is = async (what: string, doc: string) => {
    const before = await count(page);
    await page.keyboard.press(mod + '+Enter');
    await expect.poll(() => count(page), what).toBe(before + 1);
    const got = await drawn(page);
    if (got !== doc) wrong.push(`${what}\n   is ${got}\n  not ${doc}`);
  };
  for (const [what, keys, doc] of typed) {
    await press(page, keys);
    await is(what, doc);
  }
  for (const [what, clip, doc, before = ''] of pasted) {
    await press(page, before);
    await paste(page, words(page), clip);
    await is(what, doc);
  }
  expect(wrong.join('\n')).toBe('');
  expect(await page.evaluate(() => 'bad' in window)).toBe(false);
});
