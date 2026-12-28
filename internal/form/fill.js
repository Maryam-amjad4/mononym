// Used for everything that is not typed: menus, dates and ticks.
(index, value) => {
  const el = window.__fields[index];
  const tell = () => {
    el.dispatchEvent(new Event('input', { bubbles: true }));
    el.dispatchEvent(new Event('change', { bubbles: true }));
  };
  if (el.tagName === 'SELECT') {
    const usable = [...el.options].filter((o) => !o.disabled);
    if (value === null) {
      // Not a field we understand: take the first real choice.
      const pick = usable.find((o) => o.value !== '') || usable[0];
      if (pick) { el.value = pick.value; tell(); }
      return true;
    }
    if (value === '') return true;
    const names = value.split('|').map((n) => n.toLowerCase());
    const pick = usable.find((o) => names.includes(o.value.toLowerCase()) || names.includes(o.text.trim().toLowerCase()));
    if (!pick) return false;
    el.value = pick.value;
    tell();
    return true;
  }
  if (el.type === 'checkbox' || el.type === 'radio') {
    if (!el.checked) el.click();
    return true;
  }
  const proto = el.tagName === 'TEXTAREA' ? HTMLTextAreaElement.prototype : HTMLInputElement.prototype;
  Object.getOwnPropertyDescriptor(proto, 'value').set.call(el, value ?? '');
  tell();
  return true;
}
