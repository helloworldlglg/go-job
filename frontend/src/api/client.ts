import axios from 'axios';
import { message } from 'antd';

export const api = axios.create({
  baseURL: import.meta.env.VITE_API_BASE_URL ?? '',
  withCredentials: true
});

api.interceptors.request.use((config) => {
  const token = window.localStorage.getItem('go_job_token');
  if (token) {
    config.headers.Authorization = `Bearer ${token}`;
  }
  const method = config.method?.toUpperCase();
  const csrfToken = window.localStorage.getItem('go_job_csrf_token');
  if (csrfToken && method && ['POST', 'PUT', 'PATCH', 'DELETE'].includes(method)) {
    config.headers['X-CSRF-Token'] = csrfToken;
  }
  return config;
});

let authRedirecting = false;

api.interceptors.response.use(
  (response) => response,
  async (error) => {
    const status = error?.response?.status;
    const messageText = typeof error?.response?.data?.msg === 'string' ? error.response.data.msg.trim() : '';
    if ((status === 401 || status === 403) && typeof window !== 'undefined') {
      const isLoginRequest = typeof error?.config?.url === 'string' && error.config.url.includes('/api/auth/login');
      if (!isLoginRequest) {
        const fallback = status === 403 ? '当前登录态已失效，请重新登录' : '登录状态已过期，请重新登录';
        window.localStorage.removeItem('go_job_token');
        window.localStorage.removeItem('go_job_csrf_token');
        if (!authRedirecting) {
          authRedirecting = true;
          message.warning(messageText || fallback);
          window.setTimeout(() => {
            authRedirecting = false;
            if (window.location.pathname !== '/login') {
              window.location.replace('/login');
            }
          }, 0);
        }
      }
    }
    return Promise.reject(error);
  }
);
