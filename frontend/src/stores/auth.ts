import { create } from 'zustand';

interface AuthState {
  token: string;
  setToken: (token: string) => void;
  clear: () => void;
}

const storage = () => (typeof window !== 'undefined' ? window.localStorage : undefined);

export const useAuthStore = create<AuthState>((set) => ({
  token: storage()?.getItem('go_job_token') ?? '',
  setToken: (token) => {
    storage()?.setItem('go_job_token', token);
    set({ token });
  },
  clear: () => {
    storage()?.removeItem('go_job_token');
    set({ token: '' });
  }
}));
