import { create } from 'zustand';

interface AuthState {
  token: string;
  user?: {
    username: string;
    role: number;
  };
  setToken: (token: string) => void;
  setUser: (user: AuthState['user']) => void;
  clear: () => void;
}

const storage = () => (typeof window !== 'undefined' ? window.localStorage : undefined);

export const useAuthStore = create<AuthState>((set) => ({
  token: storage()?.getItem('go_job_token') ?? '',
  user: undefined,
  setToken: (token) => {
    storage()?.setItem('go_job_token', token);
    set({ token });
  },
  setUser: (user) => set({ user }),
  clear: () => {
    storage()?.removeItem('go_job_token');
    set({ token: '', user: undefined });
  }
}));
