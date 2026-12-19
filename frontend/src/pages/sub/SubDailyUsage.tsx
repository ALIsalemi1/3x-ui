import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { BarChartOutlined } from '@ant-design/icons';
import './SubDailyUsage.css';

type Days = NonNullable<SubPageData['dailyUsage']>;

function size(n: number) {
  const units = ['B', 'KB', 'MB', 'GB', 'TB', 'PB', 'EB'];
  let i = 0;
  while (n >= 1024 && i < units.length - 1) {
    n /= 1024;
    i++;
  }
  return Number(n.toFixed(2)) + ' ' + units[i];
}

export default function SubDailyUsage({
  days,
  lang,
  datepicker,
}: {
  days: Days;
  lang: string;
  datepicker: SubPageData['datepicker'];
}) {
  const { t } = useTranslation();
  const [range, setRange] = useState(7);
  const [selected, setSelected] = useState('');
  const data = days.slice(-range);
  const today = days[days.length - 1].day;
  const current = data.find((d) => d.day === selected) ?? data[data.length - 1];
  const total = data.reduce((sum, d) => sum + d.up + d.down, 0);
  const peak = Math.max(...data.map((d) => d.up + d.down));
  const chartMax = peak || 1;
  const format = new Intl.DateTimeFormat(lang, {
    calendar: datepicker === 'jalalian' ? 'persian' : 'gregory',
    timeZone: 'UTC',
    day: 'numeric',
    month: 'short',
  });
  const date = (day: string) =>
    day === today ? t('subscription.usageToday') : format.format(new Date(day + 'T00:00:00Z'));
  const noRecord = t('subscription.noDailyRecord');
  return (
    <section className="sub-usage" aria-label={t('subscription.dailyUsage')}>
      <header>
        <h3>
          <BarChartOutlined />
          {t('subscription.dailyUsage')}
        </h3>
        <div className="usage-range">
          {[7, 30].map((n) => (
            <button
              type="button"
              key={n}
              aria-pressed={range === n}
              onClick={() => {
                setRange(n);
                setSelected('');
              }}
            >
              {t(n === 7 ? 'subscription.weekRange' : 'subscription.monthRange')}
            </button>
          ))}
        </div>
      </header>
      {total === 0 ? (
        <p className="usage-empty">{t('subscription.noUsage')}</p>
      ) : (
        <div className="usage-content">
          <div className="usage-summary">
            <div className="usage-total">
              {t('subscription.periodTotal')}
              <bdi dir="ltr">{size(total)}</bdi>
            </div>
            <div className="usage-info" aria-live="polite">
              <strong>
                {date(current.day)}
                <bdi dir="ltr">
                  {current.up + current.down ? size(current.up + current.down) : noRecord}
                </bdi>
              </strong>
              {(['down', 'up'] as const).map((key) => (
                <span key={key}>
                  <i className={'usage-' + key} />
                  {t(key === 'down' ? 'subscription.downloaded' : 'subscription.uploaded')}
                  <bdi dir="ltr">{current.up + current.down ? size(current[key]) : '—'}</bdi>
                </span>
              ))}
            </div>
          </div>
          <div className="usage-plot" dir="ltr">
            <div className="usage-scale" aria-hidden="true">
              <span>{size(peak)}</span>
              <span>{size(peak / 2)}</span>
              <span>0</span>
            </div>
            <div className="usage-bars">
              {data.map((d, i) => {
                const amount = d.up + d.down;
                const showLabel =
                  range === 7 ||
                  i === 0 ||
                  i === data.length - 1 ||
                  ((i + 1) % 10 === 0 && i !== data.length - 1);
                return (
                  <button
                    key={d.day}
                    type="button"
                    aria-pressed={current.day === d.day}
                    aria-label={date(d.day) + ' · ' + (amount ? size(amount) : noRecord)}
                    onClick={() => setSelected(d.day)}
                    onFocus={() => setSelected(d.day)}
                    onMouseEnter={() => setSelected(d.day)}
                  >
                    <span
                      className="usage-stack"
                      style={{
                        height: amount ? 'max(4px, ' + (amount / chartMax) * 100 + '%)' : '2px',
                      }}
                    >
                      {amount > 0 && (
                        <>
                          <i className="usage-up" style={{ flex: d.up }} />
                          <i className="usage-down" style={{ flex: d.down }} />
                        </>
                      )}
                    </span>
                    {showLabel && <span className="usage-date">{date(d.day)}</span>}
                  </button>
                );
              })}
            </div>
          </div>
        </div>
      )}
    </section>
  );
}
