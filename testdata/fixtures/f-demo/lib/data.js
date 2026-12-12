// In-memory store seeded deterministically at every start. Restarting the app resets the data.
const crypto = require('crypto');

// Demo users. The passwords are dummy values for a synthetic fixture, documented in README.md.
const SEED_USERS = [
  { id: 1, email: 'admin@f-demo.test', name: 'Ana Admin', role: 'admin', password: 'demo-admin' },
  { id: 2, email: 'staff@f-demo.test', name: 'Sergio Staff', role: 'staff', password: 'demo-staff' },
];

const FIRST = ['Lucía', 'Mateo', 'Valentina', 'Santiago', 'Camila', 'Sebastián', 'Isabella', 'Nicolás',
  'Mariana', 'Samuel'];
const LAST = ['García', 'Rodríguez', 'Martínez', 'López', 'Hernández', 'Gómez', 'Díaz', 'Torres',
  'Ramírez', 'Vargas'];
const CITIES = ['Bogotá', 'Medellín', 'Cali', 'Barranquilla', 'Cartagena'];

function hashPassword(password, salt) {
  return crypto.scryptSync(password, salt, 32).toString('hex');
}

function seedCustomers() {
  const customers = [];
  for (let i = 0; i < 20; i++) {
    const first = FIRST[i % FIRST.length];
    const last = LAST[(i * 3) % LAST.length];
    const slug = `${first}.${last}`.normalize('NFD').replace(/[̀-ͯ]/g, '').toLowerCase();
    customers.push({
      id: i + 1,
      name: `${first} ${last}`,
      email: `${slug}${i + 1}@clientes.test`,
      phone: `300 555 ${String(1000 + i * 37).slice(-4)}`,
      city: CITIES[i % CITIES.length],
    });
  }
  return customers;
}

function createStore() {
  const users = SEED_USERS.map((u) => {
    const salt = `f-demo-${u.id}`;
    return { id: u.id, email: u.email, name: u.name, role: u.role, salt, hash: hashPassword(u.password, salt) };
  });
  const customers = seedCustomers();
  let nextId = customers.length + 1;

  return {
    authenticate(email, password) {
      const user = users.find((u) => u.email === String(email || '').trim().toLowerCase());
      if (!user) return null;
      const given = Buffer.from(hashPassword(String(password || ''), user.salt), 'hex');
      return crypto.timingSafeEqual(given, Buffer.from(user.hash, 'hex')) ? user : null;
    },
    user(id) {
      return users.find((u) => u.id === id) || null;
    },
    users() {
      return users.map(({ id, email, name, role }) => ({ id, email, name, role }));
    },
    customers() {
      return customers.slice();
    },
    customer(id) {
      return customers.find((c) => c.id === id) || null;
    },
    emailTaken(email, exceptId) {
      return customers.some((c) => c.email === email && c.id !== exceptId);
    },
    create(values) {
      const c = { id: nextId++, ...values };
      customers.push(c);
      return c;
    },
    update(id, values) {
      const c = customers.find((x) => x.id === id);
      if (c) Object.assign(c, values);
      return c;
    },
    remove(id) {
      const i = customers.findIndex((c) => c.id === id);
      if (i >= 0) customers.splice(i, 1);
      return i >= 0;
    },
  };
}

// validateCustomer applies the server rules: name and email required, email format and unique
// email. It returns the cleaned values and the messages per field.
function validateCustomer(store, body, exceptId) {
  const values = {
    name: String(body.name || '').trim(),
    email: String(body.email || '').trim().toLowerCase(),
    phone: String(body.phone || '').trim(),
    city: String(body.city || '').trim(),
  };
  const errors = {};
  if (!values.name) errors.name = 'El nombre es obligatorio.';
  else if (values.name.length > 80) errors.name = 'El nombre admite como máximo 80 caracteres.';
  if (!values.email) errors.email = 'El correo es obligatorio.';
  else if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(values.email)) errors.email = 'El correo no es válido.';
  else if (store.emailTaken(values.email, exceptId)) errors.email = 'Ya existe un cliente con ese correo.';
  return { values, errors };
}

module.exports = { createStore, validateCustomer, CITIES };
