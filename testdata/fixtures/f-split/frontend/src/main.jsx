import React, { useEffect, useState } from 'react';
import { createRoot } from 'react-dom/client';
import { health } from './api.js';

function App() {
  const [status, setStatus] = useState('cargando');
  useEffect(() => { health().then((b) => setStatus(b.service)).catch(() => setStatus('sin conexión')); }, []);
  return <h1>F-SPLIT: {status}</h1>;
}

createRoot(document.getElementById('root')).render(<App />);
