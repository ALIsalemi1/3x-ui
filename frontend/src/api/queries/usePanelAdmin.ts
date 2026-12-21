import { useQuery } from '@tanstack/react-query';

import { keys } from '@/api/queryKeys';
import { HttpUtil } from '@/utils';

async function fetchPanelRole(): Promise<string> {
  const response = await HttpUtil.get<{ role: string }>('/panel/api/user/info', undefined, {
    silent: true,
  });
  if (!response?.success || typeof response.obj?.role !== 'string') {
    throw new Error('Failed to fetch the panel role');
  }
  return response.obj.role;
}

export function usePanelRoleQuery() {
  return useQuery({
    queryKey: keys.user.role(),
    queryFn: fetchPanelRole,
    staleTime: Infinity,
  });
}

export function usePanelRole(): string | undefined {
  const role = usePanelRoleQuery();
  return role.isSuccess ? role.data : undefined;
}

export function usePanelAdmin(): boolean {
  return usePanelRole() === 'admin';
}
