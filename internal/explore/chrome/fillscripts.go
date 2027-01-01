package chrome

// chooseFunction chooses the option of a select with a value or a text or, when it has none like that, keeps the one
// that is chosen or takes the first that says something, as a person who only wants to go on.
const chooseFunction = `(el, value) => {
  const usable = [...el.options].filter(o => !o.disabled && o.value !== '');
  const option = usable.find(o => value !== '' && (o.value === value || o.text.trim() === value)) ||
    usable.find(o => o.selected) || usable[0];
  if (!option) return;
  Object.getOwnPropertyDescriptor(HTMLSelectElement.prototype, 'value').set.call(el, option.value);
  el.dispatchEvent(new Event('input', { bubbles: true }));
  el.dispatchEvent(new Event('change', { bubbles: true }));
}`

// chooseScript chooses the option of a select, or a radio button. It returns whether the field is one of them. %s is
// the JSON selector and %s the JSON value.
const chooseScript = `((sel, value) => {
  const el = document.querySelector(sel);
  if (el instanceof HTMLInputElement && el.type === 'radio') { el.click(); return true; }
  if (!(el instanceof HTMLSelectElement)) return false;
  (` + chooseFunction + `)(el, value);
  return true;
})(%s, %s)`

// probeScript writes a value into its field, bypassing maxlength and the keyboard, through the native setter of its
// prototype, so that a framework that controls the field takes it, or makes the choice of a control that takes no
// text: the first radio button of a group without one, a box that is not ticked, a file for an input without any.
// %s is the JSON of {selector, value, choose}.
const probeScript = `((f) => {
  const el = document.querySelector(f.selector);
  if (!el) return false;
  const tell = () => ['input', 'change'].forEach((e) => el.dispatchEvent(new Event(e, { bubbles: true })));
  if (f.choose && el instanceof HTMLSelectElement) {
    (` + chooseFunction + `)(el, f.value);
  } else if (f.choose && (el.type === 'radio' || el.type === 'checkbox')) {
    const group = el.type === 'radio' && el.name ? [...document.querySelectorAll('input[type=radio]')]
      .filter((n) => n.name === el.name && n.form === el.form) : [el];
    if (!group.some((n) => n.checked)) (group.find((n) => !n.disabled && n.value !== '') || el).click();
  } else if (f.choose && el.type === 'file') {
    if (el.files.length) return true;
    const pdf = /pdf/i.test(el.accept) && !/image|png/i.test(el.accept);
    const bytes = pdf ? '%%PDF-1.4\n%%%%EOF\n' : atob('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk' +
      '+A8AAQUBAScY42YAAAAASUVORK5CYII=');
    const data = new DataTransfer();
    if (f.value === 'wrong') data.items.add(new File(['Bunji'], 'prueba.bunji', { type: 'application/x-bunji' }));
    else data.items.add(new File([Uint8Array.from(bytes, (c) => c.charCodeAt(0))], pdf ? 'prueba.pdf' : 'prueba.png',
      { type: pdf ? 'application/pdf' : 'image/png' }));
    el.files = data.files;
    tell();
  } else {
    const proto = Object.getPrototypeOf(el), own = Object.getOwnPropertyDescriptor(proto, 'value');
    if (own && own.set) own.set.call(el, f.value); else el.value = f.value;
    tell();
  }
  return true;
})(%s)`

// noValidateScript turns off the browser validation of the form of the submit element, so that the validation of the
// server is what is probed (HU-EXP-03). It returns whether the element exists. %s is the JSON selector.
const noValidateScript = `((submit) => {
  const btn = document.querySelector(submit);
  const form = btn && (btn.form || btn.closest('form'));
  if (form) form.noValidate = true;
  return !!btn;
})(%s)`
