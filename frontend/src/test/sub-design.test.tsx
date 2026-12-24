import { fireEvent, screen } from '@testing-library/react';
import { test, expect, vi } from 'vitest';
import { renderWithProviders } from './test-utils';
import SubDesignPicker from '@/pages/settings/SubDesignPicker';
import { getDesign } from '@/pages/sub/SubDesign';

test('subscription picker selects a preset and warns about custom templates', () => {
  const change = vi.fn();
  renderWithProviders(<SubDesignPicker value="sunset" custom onChange={change} />);
  const inputs = screen.getAllByRole('radio') as HTMLInputElement[];
  expect(inputs.map((i) => i.value)).toEqual([
    'silver',
    'aurora',
    'sunset',
    'circuit',
    'orchid',
    'christmas',
    'minimal',
  ]);
  expect(inputs[2].checked).toBe(true);
  fireEvent.click(inputs[5]);
  expect(change).toHaveBeenCalledWith('christmas');
  expect(screen.getByRole('status')).toBeTruthy();
});
test('unknown themes render the original design', () => {
  for (const id of [undefined, '', '__proto__', 'bad']) expect(getDesign(id)).toBe('silver');
});
