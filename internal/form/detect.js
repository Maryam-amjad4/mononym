(formSelector) => {
  // Labels are matched in English, Spanish, French, Portuguese, German, Italian
  // and Dutch. Order matters: "adresse e-mail" is an email address.
  const RULES = [
    // [kind, autocomplete tokens, pattern over name, id, label and placeholder]
    ['email', ['email'], /e-?mail|correo|courriel|posta elettronica/i],
    ['phone', ['tel', 'tel-national'], /phone|mobile|\btel\b|cell|tel[eé]f|t[eé]l[eé]phone|m[oó]vil|handynummer/i],
    ['postcode', ['postal-code'], /post(al)?[\s_-]*code|\bzip\b|zip[\s_-]*code|\bpin[\s_-]*code|c[oó]digo postal|\bplz\b|postleitzahl|\bcep\b|\bcap\b/i],
    ['country', ['country', 'country-name'], /country|nation(?!al)|\bpa[ií]s\b|\bpays\b|\bland\b|\bpaese\b|nazione/i],
    ['region', ['address-level1'], /\bstate\b|provinc|region|r[eé]gion|county|address[\s_-]*level[\s_-]*1|\bestado\b|bundesland|d[eé]partement/i],
    ['city', ['address-level2'], /\bcity\b|town|suburb|locality|ciudad|\bville\b|cidade|\bstadt\b|\b(wohn)?ort\b|\bcitt[aà]|(woon)?plaats/i],
    ['birthday', ['bday'], /birth|\bdob\b|\bbday\b|nacimiento|naissance|nascimento|geburt|nascita|geboorte/i],
    ['address', ['street-address', 'address-line1'], /street|address([\s_-]*(line)?[\s_-]*1)?\b|direcci[oó]n|domicilio|adresse?\b|endere[cç]o|stra(ß|ss)e|indirizzo/i],
    ['given', ['given-name'], /(first|given|fore)[\s_-]*names?|\bfname\b|first_?name|pr[eé]nom|vorname|voornaam|primer nombre/i],
    ['family', ['family-name'], /(last|family|sur)[\s_-]*names?|\blname\b|surname|apellido|nom de famille|sobrenome|apelido|(nach|familien)name|cognome|achternaam/i],
    ['full', ['name'], /full[\s_-]*name|your[\s_-]*name|legal[\s_-]*name|^\W*(name|nombres?|nom|nome|naam)\W*$|(nombre|nom|nome) (completo|complet)|vollst[aä]ndiger name|volledige naam/i],
  ];
  const SKIP = /user[\s_-]*name|usuario|utilisateur|benutzer|utente|gebruiker|estado civil|company|organi[sz]ation|card|middle|nick|address[\s_-]*(line)?[\s_-]*2|apartment|suite/i;
  const PARTS = [
    ['day', ['bday-day'], /\bday\b|^dd$|\bd[ií]a\b|\bjour\b|\btag\b|\bgiorno\b|\bdag\b/i],
    ['month', ['bday-month'], /month|^mm$|\bmes\b|\bmois\b|\bmonat\b|\bm[eê]s\b|\bmese\b|\bmaand\b/i],
    ['year', ['bday-year'], /year|^yy(yy)?$|\ba[nñ]o\b|ann[eé]e|\bjahr\b|\bano\b|\banno\b|\bjaar\b/i],
  ];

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
  const textsOf = (el) => [labelOf(el), (el.name || '').split(/[-_.[\]]/).filter(Boolean).pop(), (el.id || '').split(/[-_.]/).pop(), el.placeholder];
  const kindsOf = (els) => {
    const kinds = els.map(kindOf);
    // A date of birth in two or three boxes. Card expiry dates come in two
    // boxes as well, so a year has to be there with no mention of a card.
    const part = els.map((el, i) => {
      const auto = (el.getAttribute('autocomplete') || '').toLowerCase().split(/\s+/);
      for (const [kind, tokens] of PARTS) if (tokens.some((t) => auto.includes(t))) return kind;
      if ((kinds[i] && kinds[i] !== 'birthday') || el.type === 'date' || auto.some((t) => t.startsWith('cc-'))) return '';
      const texts = textsOf(el).filter(Boolean);
      if (texts.some((t) => /card|expir|cvc|issue/i.test(t))) return '';
      for (const t of texts) for (const [kind, , re] of PARTS) if (re.test(t)) return kind;
      return '';
    });
    if (part.includes('year') && (part.includes('day') || part.includes('month'))) {
      part.forEach((kind, i) => { if (kind) kinds[i] = kind; });
    }
    // "Name" beside "Surname" is the given name. Beside "Vorname" or "Prénom"
    // it is the family name.
    const only = (kind) => kinds.filter((k) => k === kind).length === 1;
    if (only('full')) {
      const i = kinds.indexOf('full');
      if (kinds.includes('family') && !kinds.includes('given')) kinds[i] = 'given';
      else if (kinds.includes('given') && !kinds.includes('family')) kinds[i] = 'family';
    }
    return kinds;
  };
  const hintOf = (el) => [el.placeholder, labelOf(el), el.title, el.dataset.format, el.dataset.dateFormat,
    ...(el.getAttribute('aria-describedby') || '').split(/\s+/).map((id) => document.getElementById(id)?.innerText)].filter(Boolean).join(' ');

  let root = null;
  if (formSelector) {
    root = document.querySelector(formSelector);
  } else {
    let best = 0;
    for (const f of [...document.forms, document.body]) {
      const n = f ? new Set(kindsOf(controls(f)).filter(Boolean)).size : 0;
      if (n > best) { best = n; root = f; }
    }
  }
  if (!root) return null;

  const els = controls(root);
  window.__form = root;
  window.__fields = els;
  // A form with several steps often puts Back before Next.
  const wayBack = /^\W*(back|prev|previous|cancel|reset|clear|show|atr[aá]s|volver|retour|annuler|zur[uü]ck|abbrechen|voltar|indietro|terug)\b/i;
  const buttons = [...root.querySelectorAll('button,input[type=submit],[role=button]')].filter((el) => {
    const r = el.getBoundingClientRect();
    return r.width > 1 && r.height > 1 && !wayBack.test(el.innerText || el.value || el.getAttribute('aria-label') || '');
  });
  const submit = buttons.find((el) => el.getAttribute('type') === 'submit') ||
    buttons.find((el) => el.tagName === 'BUTTON' && !el.getAttribute('type')) || buttons.pop() || null;
  window.__submit = submit;
  window.__labelOf = labelOf;
  const kinds = kindsOf(els);
  return {
    submit: submit ? (submit.innerText || submit.value || '').trim() : '',
    fields: els.map((el, i) => ({
      index: i,
      kind: kinds[i],
      type: el.tagName === 'SELECT' ? 'select' : el.tagName === 'TEXTAREA' ? 'textarea' : el.type,
      label: labelOf(el),
      name: el.name || el.id || '',
      hint: kinds[i] === 'birthday' ? hintOf(el) : '',
      required: el.required || el.getAttribute('aria-required') === 'true',
    })),
  };
}
