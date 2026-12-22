/** A merge field as written: {{Lead.FirstName}}. */
export const mergeField = /\{\{[^{}]+\}\}/g;

/**
 * Words with merge fields, in a box that is typed in: plain text, each {{field}} a chip that
 * is taken or written over whole. `chip` says what a field's chip reads and whether it is one
 * that will be filled (in a template) or one the record had nothing for (in a message).
 */
export function putWords(el: HTMLElement, text: string, chip: (token: string) => { label: string; title: string; fill?: boolean }) {
  el.replaceChildren(...text.split(/(\{\{[^{}]+\}\})/).filter(Boolean).map(part => (part.startsWith('{{') ? chipOf(part, chip(part)) : document.createTextNode(part))));
}

function chipOf(token: string, says: { label: string; title: string; fill?: boolean }) {
  const chip = document.createElement('span');
  chip.className = says.fill ? 'mf fill' : 'mf';
  chip.contentEditable = 'false';
  chip.dataset['f'] = token;
  chip.textContent = says.label;
  chip.title = says.title;
  return chip;
}

/** The words as text again, each chip as its merge field. */
export function readWords(el: Node): string {
  let out = '';
  el.childNodes.forEach(n => {
    if (n.nodeType === Node.TEXT_NODE) out += n.textContent;
    else if (n instanceof HTMLElement) out += n.dataset['f'] ?? (n.tagName === 'BR' ? '\n' : (out && !out.endsWith('\n') ? '\n' : '') + readWords(n));
  });
  return out;
}

/** A merge field put in where the caret stands in the box, or at its end. */
export function insertField(el: HTMLElement, token: string, says: { label: string; title: string; fill?: boolean }) {
  const chip = chipOf(token, says), at = getSelection();
  if (at?.rangeCount && el.contains(at.anchorNode)) {
    const range = at.getRangeAt(0);
    range.deleteContents();
    range.insertNode(chip);
  } else {
    el.append(chip);
  }
  const after = document.createRange();
  after.setStartAfter(chip);
  after.collapse(true);
  el.focus();
  getSelection()!.removeAllRanges();
  getSelection()!.addRange(after);
}
