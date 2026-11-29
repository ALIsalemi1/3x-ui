import { useState } from 'react';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { expect, test, vi } from 'vitest';
import { ThemeProvider } from '@/hooks/useTheme';
import BotAppearanceEditor, { emptyPresentation } from '@/pages/telegrambot/BotAppearanceEditor';

function Editor() {
  const [value, setValue] = useState(emptyPresentation);
  const [welcome, setWelcome] = useState('سلام');
  const [saved, setSaved] = useState('');
  return (
    <ThemeProvider>
      <BotAppearanceEditor
        plans={[
          {
            id: 12,
            name: 'Monthly plan',
            isTrial: false,
            enabled: true,
            trafficGB: 10,
            durationDays: 30,
            priceToman: 50000,
          },
        ]}
        value={value}
        onChange={setValue}
        welcome={welcome}
        onWelcomeChange={setWelcome}
        username="salemi_bot"
        saving={false}
        onSave={() => setSaved(JSON.stringify(value))}
      />
      <output data-testid="saved">{saved}</output>
    </ThemeProvider>
  );
}

test('custom banners update previews and save independently, and can return to defaults', async () => {
  vi.stubGlobal(
    'createImageBitmap',
    vi.fn().mockResolvedValue({ width: 1280, height: 720, close: vi.fn() }),
  );
  try {
    const { container } = render(<Editor />);
    const original = container.querySelector('.bot-chat img')!.getAttribute('src');
    fireEvent.change(container.querySelector('#bot-welcomeImage')!, {
      target: { files: [new File(['welcome'], 'welcome.png', { type: 'image/png' })] },
    });
    await waitFor(() =>
      expect(container.querySelector('.bot-chat img')!.getAttribute('src')).toMatch(
        /^data:image\/png;base64,/,
      ),
    );
    fireEvent.change(container.querySelector('#bot-plansImage')!, {
      target: { files: [new File(['plans'], 'plans.jpg', { type: 'image/jpeg' })] },
    });
    await waitFor(() =>
      expect(container.querySelector('.bot-plan-preview img')!.getAttribute('src')).toMatch(
        /^data:image\/jpeg;base64,/,
      ),
    );
    await waitFor(() =>
      expect(
        container.querySelector('.bot-save-bar button')!.classList.contains('ant-btn-loading'),
      ).toBe(false),
    );
    fireEvent.click(container.querySelector('.bot-save-bar button')!);
    const saved = JSON.parse(screen.getByTestId('saved').textContent!);
    expect(saved.welcomeImage).toMatch(/^data:image\/png;base64,/);
    expect(saved.plansImage).toMatch(/^data:image\/jpeg;base64,/);
    fireEvent.click(screen.getAllByRole('button', { name: 'Restore default image' })[0]);
    expect(container.querySelector('.bot-chat img')!.getAttribute('src')).toBe(original);
    expect(container.querySelector('.bot-plan-preview img')!.getAttribute('src')).toBe(
      saved.plansImage,
    );
  } finally {
    vi.unstubAllGlobals();
  }
});

test('oversized or unsupported banners leave the existing preview unchanged', () => {
  const { container } = render(<Editor />);
  const original = container.querySelector('.bot-chat img')!.getAttribute('src');
  for (const file of [
    new File(['svg'], 'bad.svg', { type: 'image/svg+xml' }),
    new File([new Uint8Array(1024 * 1024 + 1)], 'large.png', { type: 'image/png' }),
  ]) {
    fireEvent.change(container.querySelector('#bot-welcomeImage')!, { target: { files: [file] } });
    expect(screen.getByRole('alert')).toBeTruthy();
    expect(container.querySelector('.bot-chat img')!.getAttribute('src')).toBe(original);
  }
});

test('shop identity and translated menu edits appear in preview and save payload', () => {
  const { container } = render(<Editor />);
  fireEvent.change(container.querySelector('#bot-brandName')!, {
    target: { value: 'Salemi shop' },
  });
  fireEvent.change(container.querySelector('#bot-label-buy')!, { target: { value: 'خرید سریع' } });
  expect(container.querySelector('.bot-phone-header strong')?.textContent).toBe('Salemi shop');
  expect(container.querySelector('.bot-chat img')?.getAttribute('alt')).toBe('Welcome image');
  expect(container.querySelector('.bot-plan-preview img')?.getAttribute('alt')).toBe(
    'Plans banner',
  );
  expect(container.querySelector('.bot-phone-menu')?.textContent).toContain('خرید سریع');
  fireEvent.click(container.querySelector('.bot-save-bar button')!);
  const saved = JSON.parse(screen.getByTestId('saved').textContent!);
  expect(saved.brandName).toBe('Salemi shop');
  expect(saved.labels['fa:buy']).toBe('خرید سریع');
});

test('individual button colors appear in preview and save payload', () => {
  const { container } = render(<Editor />);
  for (const [key, value] of [
    ['buy', 'danger'],
    ['subs', 'default'],
    ['lang:fa', 'success'],
    ['plan:12', 'primary'],
  ]) {
    const picker = container.querySelector(`[id="bot-color-${key}"]`)!;
    fireEvent.change(picker, { target: { value } });
  }
  expect(container.querySelector('.bot-phone-menu-row span')?.getAttribute('style')).toContain(
    '201, 54, 54',
  );
  fireEvent.click(container.querySelector('.bot-save-bar button')!);
  const saved = JSON.parse(screen.getByTestId('saved').textContent!);
  expect(saved.buttonStyles).toEqual({
    buy: 'danger',
    subs: 'default',
    'lang:fa': 'success',
    'plan:12': 'primary',
  });
  const cells = container.querySelectorAll('.bot-plan-row span');
  expect([...cells].map((cell) => cell.textContent)).toEqual(['10GB', '30 روز', '50,000 تومان']);
  expect(cells).toHaveLength(3);
  for (const cell of cells) expect(cell.getAttribute('style')).toContain('36, 129, 204');
});
