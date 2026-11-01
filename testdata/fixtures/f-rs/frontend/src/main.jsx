import { useEffect, useState } from 'react';
import { createRoot } from 'react-dom/client';
import { api } from './api.js';

function Login({ onLogin }) {
  const [error, setError] = useState('');
  const submit = async (e) => {
    e.preventDefault();
    const form = new FormData(e.target);
    try {
      const res = await api('/api/auth/login', {
        method: 'POST',
        body: JSON.stringify({ email: form.get('email'), password: form.get('password') }),
      });
      onLogin(res);
    } catch (err) {
      setError(err.message);
    }
  };
  return (
    <form onSubmit={submit}>
      <h1>Iniciar sesión</h1>
      <label htmlFor="email">Correo</label>
      <input id="email" name="email" type="email" required />
      <label htmlFor="password">Contraseña</label>
      <input id="password" name="password" type="password" required />
      {error && <p role="alert">{error}</p>}
      <button type="submit">Iniciar sesión</button>
    </form>
  );
}

function Customers({ session }) {
  const [customers, setCustomers] = useState([]);
  const [errors, setErrors] = useState({});
  const load = () => api('/api/customers', { token: session.token }).then(setCustomers);
  useEffect(() => { load(); }, []);
  const submit = async (e) => {
    e.preventDefault();
    const form = new FormData(e.target);
    try {
      await api('/api/customers', {
        method: 'POST', token: session.token,
        body: JSON.stringify({ name: form.get('name'), email: form.get('email') }),
      });
      setErrors({});
      e.target.reset();
      load();
    } catch (err) {
      setErrors(err.body?.errors || {});
    }
  };
  return (
    <main>
      <h1>Clientes</h1>
      <ul>{customers.map((c) => <li key={c.id}>{c.name} · {c.email}</li>)}</ul>
      <form onSubmit={submit}>
        <label htmlFor="name">Nombre</label>
        <input id="name" name="name" />
        {errors.name && <p role="alert">{errors.name}</p>}
        <label htmlFor="cemail">Correo electrónico</label>
        <input id="cemail" name="email" type="email" />
        {errors.email && <p role="alert">{errors.email}</p>}
        <button type="submit">Guardar</button>
      </form>
      {session.role === 'ADMIN' && <p><a href="#users">Usuarios</a></p>}
    </main>
  );
}

function App() {
  const [session, setSession] = useState(null);
  return session ? <Customers session={session} /> : <Login onLogin={setSession} />;
}

createRoot(document.getElementById('root')).render(<App />);
