import axios from 'axios';

export const api = axios.create({
  baseURL: import.meta.env.VITE_API_BASE_URL ?? '',
  withCredentials: true
});

api.interceptors.request.use((config) => {
  const token = window.localStorage.getItem('go_job_token');
  if (token) {
    config.headers.Authorization = `Bearer ${token}`;
  }
  return config;
});
