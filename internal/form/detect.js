(formSelector) => {
  const RULES = [
    // [kind, autocomplete tokens, pattern over name, id, label and placeholder]
    ['email', ['email'], /e-?mail|correo|courriel/i],
    ['phone', ['tel', 'tel-national'], /phone|mobile|\btel\b|telephone|cell/i],
    ['postcode', ['postal-code'], /post(al)?[\s_-]*code|\bzip\b|zip[\s_-]*code|\bpin[\s_-]*code/i],
    ['country', ['country', 'country-name'], /country|nation(?!al)/i],
    ['region', ['address-level1'], /\bstate\b|province|region|county|address[\s_-]*level[\s_-]*1/i],
    ['city', ['address-level2'], /\bcity\b|town|suburb|locality/i],
    ['birthday', ['bday'], /birth|\bdob\b|\bbday\b/i],
    ['address', ['street-address', 'address-line1'], /street|address([\s_-]*(line)?[\s_-]*1)?\b/i],
    ['given', ['given-name'], /(first|given|fore)[\s_-]*names?|\bfname\b|first_?name/i],
    ['family', ['family-name'], /(last|family|sur)[\s_-]*names?|\blname\b|surname/i],
    ['full', ['name'], /full[\s_-]*name|your[\s_-]*name|legal[\s_-]*name|^\W*name\W*$/i],
  ];
  const SKIP = /user[\s_-]*name|company|organi[sz]ation|card|middle|nick|address[\s_-]*(line)?[\s_-]*2|apartment|suite/i;

  const controls = (root) => [...root.querySelectorAll('input,select,textarea')].filter((el) => {
    if (['hidden', 'submit', 'button', 'reset', 'image', 'file', 'search'].includes(el.type)) return false;
    if (el.disabled || el.readOnly) return false;
    if (el.type === 'checkbox' || el.type === 'radio') return true;
    const r = el.getBoundingClientRect();
    return r.width > 1 && r.height > 1 && getComputedStyle(el).visibility !== 'hidden';
  });
  const labelOf = (el) => {
    // A label wrapped round a menu would otherwise include every choice in it.
    const wrap = el.labels && el.labels[0] ? el.labels[0].cloneNode(true) : null;
    if (wrap) for (const inner of wrap.querySelectorAll('select,input,textarea,button')) inner.remove();
    const l = wrap ? wrap.textContent : '';
    const by = (el.getAttribute('aria-labelledby') || '').split(/\s+/).map((id) => document.getElementById(id)?.innerText || '').join(' ');
    return (l || el.getAttribute('aria-label') || by || el.placeholder || el.name || el.id || '').replace(/\s+/g, ' ').replace(/\s*\*\s*$/, '').trim();
  };
  const kindOf = (el) => {
    const auto = (el.getAttribute('autocomplete') || '').toLowerCase().split(/\s+/);
    for (const [kind, tokens] of RULES) if (tokens.some((t) => auto.includes(t))) return kind;
    if (['checkbox', 'radio', 'password'].includes(el.type)) return '';
    // The label is what a person reads, so it outranks the field's own name.
    for (const text of [labelOf(el), el.name, el.id, el.placeholder]) {
      if (!text) continue;
      if (SKIP.test(text)) return '';
      for (const [kind, , re] of RULES) if (re.test(text)) return kind;
    }
    if (el.type === 'email') return 'email';
    if (el.type === 'tel') return 'phone';
    return '';
  };

  let root = null;
  if (formSelector) {
    root = document.querySelector(formSelector);
  } else {
    let best = 0;
    for (const f of [...document.forms, document.body]) {
      const n = new Set(controls(f).map(kindOf).filter(Boolean)).size;
      if (n > best) { best = n; root = f; }
    }
  }
  if (!root) return null;

  const els = controls(root);
  window.__form = root;
  window.__fields = els;
  const submit = root.querySelector('button[type=submit],input[type=submit],button:not([type])') ||
    [...root.querySelectorAll('button,[role=button]')].pop() || null;
  window.__submit = submit;
  window.__labelOf = labelOf;
  return {
    submit: submit ? (submit.innerText || submit.value || '').trim() : '',
    fields: els.map((el, i) => ({
      index: i,
      kind: kindOf(el),
      type: el.tagName === 'SELECT' ? 'select' : el.tagName === 'TEXTAREA' ? 'textarea' : el.type,
      label: labelOf(el),
      name: el.name || el.id || '',
      required: el.required || el.getAttribute('aria-required') === 'true',
    })),
  };
}
