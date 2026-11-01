// F-DEMO: small CRM with its own login, two roles (admin, staff) and customers CRUD. Synthetic
// fixture of Camtidev (D-13): server-rendered HTML with Express, data in memory.
const crypto = require('crypto');
const path = require('path');
const express = require('express');
const session = require('express-session');
const { createStore, validateCustomer } = require('./lib/data');
const views = require('./lib/views');

const store = createStore();
const app = express();

app.disable('x-powered-by');
app.use(express.urlencoded({ extended: false }));
app.use('/static', express.static(path.join(__dirname, 'public')));
app.use(session({
  secret: process.env.SESSION_SECRET || crypto.randomBytes(32).toString('hex'),
  resave: false,
  saveUninitialized: false,
  cookie: { httpOnly: true, sameSite: 'lax' },
}));
app.use((req, res, next) => {
  req.user = req.session.userId ? store.user(req.session.userId) : null;
  next();
});

function auth(req, res, next) {
  if (!req.user) return res.redirect('/login');
  return next();
}

function adminOnly(req, res, next) {
  if (req.user.role !== 'admin') {
    return res.status(403).send(views.message(req.user, 'Acceso denegado', 'Esta página es solo para administradores.'));
  }
  return next();
}

function loadCustomer(req, res, next) {
  req.customer = store.customer(Number(req.params.id));
  if (!req.customer) return res.status(404).send(views.message(req.user, 'No encontrado', 'El cliente no existe.'));
  return next();
}

app.get('/', (req, res) => res.redirect(req.user ? '/panel' : '/login'));

app.get('/login', (req, res) => (req.user ? res.redirect('/panel') : res.send(views.login(null, ''))));

app.post('/login', (req, res) => {
  const user = store.authenticate(req.body.email, req.body.password);
  if (!user) return res.status(401).send(views.login('Correo o contraseña incorrectos.', req.body.email));
  return req.session.regenerate((err) => {
    if (err) return res.status(500).send(views.message(null, 'Error', 'No se pudo iniciar sesión.'));
    req.session.userId = user.id;
    return res.redirect('/panel');
  });
});

app.post('/logout', (req, res) => req.session.destroy(() => res.redirect('/login')));

app.get('/panel', auth, (req, res) => res.send(views.panel(req.user, store)));

app.get('/clientes', auth, (req, res) => res.send(views.customers(req.user, store.customers())));

const empty = { name: '', email: '', phone: '', city: '' };

app.get('/clientes/nuevo', auth, (req, res) => res.send(views.customerForm(req.user, {
  title: 'Nuevo cliente', action: '/clientes', values: empty, errors: {}, submit: 'Guardar',
})));

app.post('/clientes', auth, (req, res) => {
  const { values, errors } = validateCustomer(store, req.body);
  if (Object.keys(errors).length > 0) {
    return res.status(422).send(views.customerForm(req.user, {
      title: 'Nuevo cliente', action: '/clientes', values, errors, submit: 'Guardar',
    }));
  }
  const c = store.create(values);
  return res.redirect(`/clientes/${c.id}`);
});

app.get('/clientes/:id', auth, loadCustomer, (req, res) => res.send(views.customer(req.user, req.customer)));

app.get('/clientes/:id/editar', auth, loadCustomer, (req, res) => res.send(views.customerForm(req.user, {
  title: 'Editar cliente', action: `/clientes/${req.customer.id}`, values: req.customer, errors: {},
  submit: 'Guardar cambios',
})));

app.post('/clientes/:id', auth, loadCustomer, (req, res) => {
  const { values, errors } = validateCustomer(store, req.body, req.customer.id);
  if (Object.keys(errors).length > 0) {
    return res.status(422).send(views.customerForm(req.user, {
      title: 'Editar cliente', action: `/clientes/${req.customer.id}`, values, errors, submit: 'Guardar cambios',
    }));
  }
  store.update(req.customer.id, values);
  return res.redirect(`/clientes/${req.customer.id}`);
});

app.post('/clientes/:id/eliminar', auth, loadCustomer, (req, res) => {
  store.remove(req.customer.id);
  res.redirect('/clientes');
});

app.get('/admin/usuarios', auth, adminOnly, (req, res) => res.send(views.users(req.user, store.users())));

app.use((req, res) => res.status(404).send(views.message(req.user, 'No encontrado', 'La página no existe.')));

const port = Number(process.env.PORT || 3000);
app.listen(port, () => console.log(`F-DEMO listening on ${port}`));
