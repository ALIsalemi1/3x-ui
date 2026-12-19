import { SizeFormatter } from '@/utils';

// Only the reseller-facing GB → TB label changes. A GB is still 1024³ bytes.
export function formatQuotaBytes(bytes: number, role: string): string {
  const displayTB = 1000 * SizeFormatter.ONE_GB;
  if (role === 'reseller' && bytes >= displayTB) {
    return Number((bytes / displayTB).toFixed(3)) + ' TB';
  }
  const [amount, unit] = SizeFormatter.sizeFormat(bytes).split(' ');
  return Number(amount) + ' ' + unit;
}
