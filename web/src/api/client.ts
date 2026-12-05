import axios from 'axios'

// All requests go to the Go API: proxied by Vite in development, same origin in production.
export const api = axios.create({ baseURL: '/api' })

// Turn failed responses into errors carrying the server's {"error": "..."}
// message. Cancellations (React Query aborting a stale request) pass through
// untouched so they aren't reported as failures.
api.interceptors.response.use(undefined, (err: unknown) => {
  if (axios.isCancel(err) || !axios.isAxiosError(err)) return Promise.reject(err)
  const serverMsg = (err.response?.data as { error?: unknown } | undefined)?.error
  const msg = typeof serverMsg === 'string' ? serverMsg : err.message
  return Promise.reject(new Error(msg, { cause: err }))
})
