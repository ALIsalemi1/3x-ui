import { fireEvent, screen } from '@testing-library/react';
import { MemoryRouter, Route, Routes, useLocation } from 'react-router';
import { expect, test, vi } from 'vitest';

import ResellerOverviewPage from '@/pages/reseller/ResellerOverviewPage';
import { HttpUtil, Msg } from '@/utils';
import { renderWithProviders } from './test-utils';

vi.mock('@/layouts/AppSidebar', () => ({ default: () => null }));

function Destination() {
  const { pathname, search } = useLocation();
  return <p>{pathname + search}</p>;
}

test('shows the scoped quota and opens the client creation route', async () => {
  const gb = 1024 ** 3;
  vi.mocked(HttpUtil.get).mockResolvedValueOnce(
    new Msg(true, '', {
      role: 'reseller',
      usageLimit: 20 * gb,
      usageUp: 2 * gb,
      usageDown: 3 * gb,
      remaining: 15 * gb,
      clientCount: 6,
      enabledCount: 4,
    }),
  );
  renderWithProviders(
    <MemoryRouter initialEntries={['/reseller']}>
      <Routes>
        <Route path="/reseller" element={<ResellerOverviewPage />} />
        <Route path="/clients" element={<Destination />} />
      </Routes>
    </MemoryRouter>,
  );

  expect(await screen.findByText('15 GB')).toBeTruthy();
  expect(screen.getByText('دسترسی API')).toBeTruthy();
  expect(screen.getByText('25.0%')).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: /Add Client/i }));
  expect(await screen.findByText('/clients?new=1')).toBeTruthy();
});
