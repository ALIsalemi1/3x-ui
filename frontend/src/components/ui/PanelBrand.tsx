import { useTranslation } from 'react-i18next';

export default function PanelBrand({ compact = false }: { compact?: boolean }) {
  const { t } = useTranslation();
  return (
    <div className={`panel-brand${compact ? ' is-compact' : ''}`}>
      <span className="panel-brand-mark" aria-hidden="true">
        3X
      </span>
      {!compact && (
        <span className="panel-brand-copy">
          <span className="brand-text">3X-UI</span>
          <span className="panel-brand-caption">{t('atelier.console')}</span>
        </span>
      )}
      {compact && <span className="panel-sr-only">3X-UI</span>}
    </div>
  );
}
