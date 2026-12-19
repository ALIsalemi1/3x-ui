import { screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router';
import { expect, test, vi } from 'vitest';
import { keys } from '@/api/queryKeys';
import { DashboardQuotaAlert, QuotaAlert } from '@/pages/reseller/QuotaAlert';
import { HttpUtil, Msg } from '@/utils';
import { makeTestQueryClient, renderWithProviders } from './test-utils';

const gb = 1024 ** 3;
const quota = (used: number) => ({
  role: 'reseller',
  usageLimit: 100 * gb,
  usageUp: 10 * gb,
  usageDown: (used - 10) * gb,
});

test.each([
  [80, 'running low'],
  [90, 'Very little'],
  [95, 'Top up your reseller'],
  [100, 'exhausted'],
  [101, 'exhausted'],
] as const)('shows the correct warning at %s percent', (used, title) => {
  renderWithProviders(<QuotaAlert quota={quota(used)} />);
  const text = screen.getByRole('alert').textContent;
  expect(text).toContain(title);
  expect(text?.replaceAll('\u00a0', ' ')).toContain(used >= 100 ? '0 B' : 100 - used + ' GB');
});

test.each([quota(79.99), { ...quota(95), usageLimit: 0 }, { ...quota(99), role: 'admin' }])(
  'skips accounts outside warning scope',
  (data) => {
    renderWithProviders(<QuotaAlert quota={data} />);
    expect(screen.queryByRole('alert')).toBeNull();
  },
);

test('dashboard reads the logged-in user and clears the alert after a top-up', async () => {
  const queryClient = makeTestQueryClient();
  vi.mocked(HttpUtil.get)
    .mockResolvedValueOnce(new Msg(true, '', quota(98)))
    .mockResolvedValueOnce(new Msg(true, '', { ...quota(98), usageLimit: 200 * gb }));
  renderWithProviders(
    <MemoryRouter>
      <DashboardQuotaAlert />
    </MemoryRouter>,
    { queryClient },
  );
  expect((await screen.findByRole('link')).getAttribute('href')).toBe('/reseller');
  expect(HttpUtil.get).toHaveBeenCalledWith('/panel/api/user/info', undefined, { silent: true });
  await queryClient.invalidateQueries({ queryKey: keys.user.quota() });
  await waitFor(() => expect(screen.queryByRole('alert')).toBeNull());
});
