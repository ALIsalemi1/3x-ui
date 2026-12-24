import { useTranslation } from 'react-i18next';
import { DesignArt, designs, getDesign, type Design } from '../sub/SubDesign';
import './SubDesignPicker.css';

export default function SubDesignPicker({
  value,
  custom,
  onChange,
}: {
  value?: string;
  custom: boolean;
  onChange: (design: Design) => void;
}) {
  const { t } = useTranslation();
  const active = getDesign(value);
  return (
    <fieldset className="design-picker">
      <legend>{t('pages.settings.subDesign.title')}</legend>
      <p>{t('pages.settings.subDesign.hint')}</p>
      {custom && <p role="status">{t('pages.settings.subDesign.custom')}</p>}
      <div className="design-choices">
        {(Object.keys(designs) as Design[]).map((design) => (
          <label key={design} data-design={design}>
            <span className="design-preview" aria-hidden="true">
              <DesignArt design={design} />
              <span className="design-dial">
                <span>68%</span>
              </span>
            </span>
            <span className="design-name">
              <input
                type="radio"
                name="subPageTheme"
                value={design}
                checked={active === design}
                onChange={() => onChange(design)}
              />
              {t('pages.settings.subDesign.' + design)}
            </span>
          </label>
        ))}
      </div>
    </fieldset>
  );
}
