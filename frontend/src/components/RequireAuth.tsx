import { Spin, message } from 'antd';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useEffect } from 'react';
import { Navigate, Outlet } from 'react-router-dom';
import { currentUser } from '../api/admin';
import { useAuthStore } from '../stores/auth';
import { useLocaleText } from '../locales';
import { ErrorPage } from '../pages/ErrorPage';

export function RequireAuth() {
  const token = useAuthStore((state) => state.token);
  const setSession = useAuthStore((state) => state.setSession);
  const setUser = useAuthStore((state) => state.setUser);
  const clear = useAuthStore((state) => state.clear);
  const queryClient = useQueryClient();
  const query = useQuery({
    queryKey: ['me'],
    queryFn: currentUser,
    enabled: token !== '',
    retry: false
  });

  useEffect(() => {
    if (query.data) {
      setSession(token, query.data.csrfToken);
      setUser(query.data);
    }
  }, [query.data, setSession, setUser, token]);

  useEffect(() => {
    if (query.isError) {
      clear();
      queryClient.clear();
    }
  }, [query.isError, clear, queryClient]);

  if (token === '') {
    return <Navigate to="/login" replace />;
  }
  if (query.isLoading) {
    return <div className="route-loading"><Spin /></div>;
  }
  return <Outlet />;
}

export function RequireAdmin() {
  const t = useLocaleText();
  const role = useAuthStore((state) => state.user?.role);
  useEffect(() => {
    if (role !== undefined && role !== 1) {
      message.warning(t.adminPageRestrictedInline);
    }
  }, [role, t]);
  if (role !== 1) {
    return <ErrorPage code={403} />;
  }
  return <Outlet />;
}
