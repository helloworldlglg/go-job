import { create } from 'zustand';

interface AuthState {
  token: string;
  csrfToken: string;
  user?: {
    username: string;
    role: number;
    permission: string;
  };
  setSession: (token: string, csrfToken: string) => void;
  setUser: (user: AuthState['user']) => void;
  clear: () => void;
}

const storage = () => (typeof window !== 'undefined' ? window.localStorage : undefined);

export const useAuthStore = create<AuthState>((set) => ({
  token: storage()?.getItem('go_job_token') ?? '',
  csrfToken: storage()?.getItem('go_job_csrf_token') ?? '',
  user: undefined,
  setSession: (token, csrfToken) => {
    storage()?.setItem('go_job_token', token);
    storage()?.setItem('go_job_csrf_token', csrfToken);
    set({ token, csrfToken });
  },
  setUser: (user) => set({ user }),
  clear: () => {
    storage()?.removeItem('go_job_token');
    storage()?.removeItem('go_job_csrf_token');
    set({ token: '', csrfToken: '', user: undefined });
  }
}));
