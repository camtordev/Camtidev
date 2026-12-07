// 'UNSET' only shows up in the bundle when the build did not receive the variable (HU-EJE-08).
export const API = import.meta.env.VITE_API_URL ?? 'UNSET';

export async function health() {
  const res = await fetch(`${API}/api/health`);
  return res.json();
}
