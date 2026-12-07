// Leave unset for local development; Vite proxies API requests to the Go server.
export const API_BASE_URL = (import.meta.env.VITE_API_URL || '').replace(/\/+$/, '');
