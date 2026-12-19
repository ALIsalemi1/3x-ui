import { screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router';
import { expect, test, vi } from 'vitest';
import { keys } from '@/api/queryKeys';
import { DashboardQuotaAlert, QuotaAlert } from '@/pages/reseller/QuotaAlert';
import { formatQuotaBytes } from '@/pages/reseller/formatQuotaBytes';
import { HttpUtil, Msg } from '@/utils';
import { makeTestQueryClient, renderWithProviders } from './test-utils';

const gb = 1024 ** 3;
test('only reseller quota labels switch to TB at 1000 binary GB', () => {
  expect(formatQuotaBytes(1024 ** 2, 'reseller')).toBe('1 MB');
  expect(formatQuotaBytes(999 * gb, 'reseller')).toBe('999 GB');
  expect(formatQuotaBytes(1000 * gb, 'reseller')).toBe('1 TB');
  expect(formatQuotaBytes(1024 * gb, 'reseller')).toBe('1.024 TB');
  expect(formatQuotaBytes(19000 * gb, 'admin')).toBe('18.55 TB');
});

test('shows a 19000 GB limit as 19 TB without changing the warning percentage', () => {
  renderWithProviders(
    <QuotaAlert
      quota={{ role: 'reseller', usageLimit: 19000 * gb, usageUp: 720 * gb, usageDown: 16000 * gb }}
    />,
  );
  const text = screen
    .getByRole('alert')
    .textContent?.replace(/[\u2066\u2069]/g, '')
    .replaceAll('\u00a0', ' ');
  expect(text).toContain('88% used · 2.28 TB of 19 TB remaining');
});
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
