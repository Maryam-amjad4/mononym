() => {
  const seen = (el) => {
    const r = el.getBoundingClientRect();
    const s = getComputedStyle(el);
    return r.width > 1 && r.height > 1 && s.visibility !== 'hidden' && s.display !== 'none';
  };
  const tidy = (t) => (t || '').replace(/\s+/g, ' ').trim();
  const messages = [];
  const add = (field, text) => {
    text = tidy(text).slice(0, 160);
    if (text && !messages.some((m) => m.text === text)) messages.push({ field, text });
  };
  const nameOf = (el) => (window.__labelOf ? window.__labelOf(el) : el.name);

  const form = window.__form && window.__form.isConnected ? window.__form : null;
  if (form) {
    for (const el of form.querySelectorAll('input,select,textarea')) {
      if (!el.validity.valid && seen(el)) add(nameOf(el), el.validationMessage);
      else if (el.getAttribute('aria-invalid') === 'true') {
        const by = el.getAttribute('aria-errormessage') || el.getAttribute('aria-describedby') || '';
        add(nameOf(el), by.split(/\s+/).map((id) => document.getElementById(id)?.innerText || '').join(' ') || 'marked as invalid');
      }
    }
  }
  const named = /(^|[-_\s])(error|errors|invalid|danger|field-?error|form-?error|error-?message|help-block-error|invalid-feedback)($|[-_\s])/i;
  for (const el of document.querySelectorAll('[role=alert],[class],[id]')) {
    if (el.matches('input,select,textarea,form,body,html') || !seen(el)) continue;
    const mark = `${el.getAttribute('class') || ''} ${el.id}`;
    if (el.getAttribute('role') === 'alert' || named.test(mark)) {
      if (el.querySelector('input,select,textarea')) continue;
      add('', el.innerText);
    }
  }
  return {
    url: location.href,
    path: location.pathname,
    form: !!document.querySelector('input:not([type=hidden]):not([type=search]):not([type=submit])') && !!(form && seen(form)),
    text: document.body ? document.body.innerText : '',
    messages,
    asks: [...document.querySelectorAll('input:not([type=hidden]),select,textarea')].filter(seen).map((el) => el.name || el.id || nameOf(el)),
  };
}
