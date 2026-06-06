import { Spin } from 'antd';
import { useQuery } from '@tanstack/react-query';
import { useEffect } from 'react';
import { Navigate, Outlet } from 'react-router-dom';
import { currentUser } from '../api/admin';
import { useAuthStore } from '../stores/auth';

export function RequireAuth() {
  const token = useAuthStore((state) => state.token);
  const setUser = useAuthStore((state) => state.setUser);
  const clear = useAuthStore((state) => state.clear);
  const query = useQuery({
    queryKey: ['me'],
    queryFn: currentUser,
    enabled: token !== ''
  });

  useEffect(() => {
    if (query.data) {
      setUser(query.data);
    }
  }, [query.data, setUser]);

  useEffect(() => {
    if (query.isError) {
      clear();
    }
  }, [query.isError, clear]);

  if (token === '') {
    return <Navigate to="/login" replace />;
  }
  if (query.isLoading) {
    return <div className="route-loading"><Spin /></div>;
  }
  return <Outlet />;
}

export function RequireAdmin() {
  const role = useAuthStore((state) => state.user?.role);
  if (role !== 1) {
    return <Navigate to="/" replace />;
  }
  return <Outlet />;
}
