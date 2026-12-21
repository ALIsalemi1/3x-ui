import IndexPage from '@/pages/index/IndexPage';
import { keys } from '@/api/queryKeys';
import { makeTestQueryClient } from './test-utils';
vi.mock('@/layouts/AppSidebar', () => ({ default: () => null }));
vi.mock('@/pages/reseller/QuotaAlert', () => ({
  DashboardQuotaAlert: () => <div data-testid="quota" />,
}));
import { fireEvent, screen, waitFor } from '@testing-library/react';
import { test, expect, vi } from 'vitest';
import NetworkMonitor from '@/pages/index/NetworkMonitor';
import { HttpUtil, Msg } from '@/utils';
import { renderWithProviders } from './test-utils';
function radar(age = 0) {
  return new Msg(true, '', {
    ts: Math.floor(Date.now() / 1000) - age,
    method: 'xray-http-204',
    rows: { 151: { state: 'ok', ms: 123, minutes: [[1, 1]], samples: [101, null, 123] } },
    nets: {},
  });
}
test('monitor opens inline and shows all routes and carriers', async () => {
  vi.mocked(HttpUtil.get).mockResolvedValueOnce(radar());
  const { container } = renderWithProviders(<NetworkMonitor />);
  expect(container.querySelector('.radar-routes')).toBeNull();
  fireEvent.click(container.querySelector('button')!);
  expect(await screen.findByText('123 ms')).toBeTruthy();
  expect(container.querySelectorAll('.radar-cell')).toHaveLength(12);
  expect(container.querySelectorAll('.radar-nets>div')).toHaveLength(4);
  expect(container.querySelectorAll('button')).toHaveLength(1);
  fireEvent.click(container.querySelector('button')!);
  expect(container.querySelector('.radar-routes')).toBeNull();
});
test('stale measurements do not show as live', async () => {
  vi.mocked(HttpUtil.get).mockResolvedValueOnce(radar(300));
  const { container } = renderWithProviders(<NetworkMonitor pinned />);
  await waitFor(() => expect(container.querySelectorAll('.radar-unknown')).toHaveLength(12));
  expect(container.querySelector('.radar-head button')).toBeNull();
  expect(screen.queryByText('123 ms')).toBeNull();
});

test('resellers get a pinned radar and quota alert without server polling', async () => {
  const client = makeTestQueryClient();
  client.setQueryData(keys.user.role(), 'reseller');
  vi.mocked(HttpUtil.get).mockResolvedValueOnce(radar());
  const { container } = renderWithProviders(<IndexPage />, { queryClient: client });
  expect(await screen.findByText('123 ms')).toBeTruthy();
  expect(screen.getByTestId('quota')).toBeTruthy();
  expect(container.querySelector('.ov-page, .radar-head button')).toBeNull();
  expect(client.getQueryState(keys.server.status())).toBeUndefined();
});
