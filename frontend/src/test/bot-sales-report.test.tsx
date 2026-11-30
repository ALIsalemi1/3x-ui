import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { expect, test, vi } from 'vitest';
import { HttpUtil } from '@/utils';
import BotSalesReport from '@/pages/telegrambot/BotSalesReport';

vi.mock('@/utils', () => ({ HttpUtil: { get: vi.fn() } }));

test('sales report displays owner and period totals, refreshes and reports failures', async () => {
  vi.mocked(HttpUtil.get)
    .mockResolvedValueOnce({
      success: true,
      msg: '',
      obj: [
        {
          ownerId: 7,
          username: 'shop-seven',
          timezone: 'Asia/Tehran',
          activeCustomers: 4,
          today: { revenueToman: 123456, purchases: 2, renewals: 1 },
          month: { revenueToman: 765432, purchases: 12, renewals: 8 },
        },
      ],
    })
    .mockRejectedValueOnce(new Error('offline'));
  const { container } = render(<BotSalesReport />);
  expect(await screen.findByText('shop-seven')).toBeTruthy();
  expect(screen.getByText('123,456')).toBeTruthy();
  expect(screen.getByText('765,432')).toBeTruthy();
  expect(HttpUtil.get).toHaveBeenCalledWith('/panel/api/bot/sales-report');
  await waitFor(() =>
    expect(container.querySelector('button')!.classList.contains('ant-btn-loading')).toBe(false),
  );
  fireEvent.click(container.querySelector('button')!);
  await waitFor(() => expect(screen.getByRole('alert')).toBeTruthy());
});
