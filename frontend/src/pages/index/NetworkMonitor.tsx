import { memo, useEffect, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import {
  DownOutlined,
  UpOutlined,
  ExportOutlined,
  RadarChartOutlined,
  ApartmentOutlined,
  LineChartOutlined,
  ArrowDownOutlined,
  ArrowUpOutlined,
} from '@ant-design/icons';
import { HttpUtil } from '@/utils';
import { keys } from '@/api/queryKeys';
import './NetworkMonitor.css';

type Sample = number | null;
type Route = {
  state: string;
  ms: Sample;
  rate: Sample;
  up: Sample;
  down: Sample;
  minutes: (number[] | null)[];
  samples: Sample[] | null;
};
type Network = { at: number; last: number; values?: Sample[]; events?: Sample[] };
type Report = {
  ts: number;
  method: string;
  rows: Record<string, Route> | null;
  nets: Record<string, Network>;
};
const routes = [
  ['151', 'de', 'tunnel', '1'],
  ['136', 'al', 'tunnel', '1'],
  ['125', 'fi', 'tunnel', '1'],
  ['121', 'de', 'tunnel', '2'],
  ['137', 'al', 'tunnel', '2'],
  ['126', 'fi', 'tunnel', '2'],
  ['134', 'de', 'out', ''],
  ['160', 'al', 'out', ''],
  ['171', 'fi', 'out', ''],
  ['direct-1', 'de', 'direct', '1'],
  ['direct-2', 'de', 'direct', '2'],
  ['direct-4', 'de', 'direct', '3'],
] as const;
const carriers = ['mci', 'irancell', 'tci', 'rightel'] as const;
const Trace = memo(function Trace({ values }: { values: Sample[] }) {
  const max = Math.max(50, ...values.map((x) => x ?? 0));
  return (
    <svg viewBox="0 0 180 38" preserveAspectRatio="none" aria-hidden="true">
      {values.map((v, i) => {
        const x = 2 + (i * 176) / 59,
          prev = values[i - 1];
        if (v === -1) return <path key={i} d={`M${x} 3v32`} stroke="var(--ant-color-error)" />;
        if (!v || v < 0) return null;
        const y = 35 - (32 * v) / max;
        return prev && prev > 0 ? (
          <line
            key={i}
            x1={x - 176 / 59}
            y1={35 - (32 * prev) / max}
            x2={x}
            y2={y}
            stroke="currentColor"
            strokeWidth="2"
            strokeLinecap="round"
          />
        ) : (
          <circle key={i} cx={x} cy={y} r={1.7} fill="currentColor" />
        );
      })}
    </svg>
  );
});
function uptime(row?: Route) {
  let ok = 0,
    total = 0;
  for (const pair of row?.minutes ?? []) {
    if (pair && pair.length === 2 && pair[0] >= 0 && pair[1] >= pair[0]) {
      ok += pair[0];
      total += pair[1];
    }
  }
  return total ? (100 * ok) / total : null;
}
export default function NetworkMonitor({ pinned = false }: { pinned?: boolean }) {
  const { t, i18n } = useTranslation();
  const [expanded, setOpen] = useState(false);
  const open = pinned || expanded;
  const [now, setNow] = useState(() => Date.now() / 1000);
  const { data, isError, isPending, isFetching, dataUpdatedAt, errorUpdatedAt } = useQuery({
    queryKey: keys.user.monitor(),
    enabled: open,
    refetchInterval: 60000,
    refetchIntervalInBackground: false,
    retry: false,
    gcTime: 0,
    queryFn: async () => {
      const result = await HttpUtil.get<Report>('/panel/api/user/monitor', undefined, {
        silent: true,
      });
      if (!result?.success || !result.obj) throw Error('Radar unavailable');
      return result.obj;
    },
  });
  const due = Math.max(dataUpdatedAt, errorUpdatedAt) / 1000 + 60;
  useEffect(() => {
    if (!open) return;
    const update = () => setNow(Date.now() / 1000);
    const timer = setInterval(update, 1000);
    return () => clearInterval(timer);
  }, [open]);
  const valid =
    !!data?.rows &&
    !isError &&
    ['xray-http-204', 'xray-https-204'].includes(data.method) &&
    now - data.ts <= 155 &&
    now - data.ts >= -45;
  const format = new Intl.NumberFormat(i18n.language, { maximumFractionDigits: 2 });
  const num = (v: Sample | undefined) => (v == null ? '—' : format.format(v));
  const items = routes.map(([id]) => data?.rows?.[id]);
  const active = items.filter((r) => r?.state !== 'disabled');
  const volume = (k: 'rate' | 'up' | 'down') =>
    valid && active.length && active.every((r) => Number.isFinite(r?.[k]))
      ? num((active.reduce((sum, r) => sum + (r?.[k] ?? 0), 0) * 10) / 1000) +
        ' ' +
        t('networkRadar.gb')
      : '—';
  const count = valid
    ? num(active.filter((r) => r?.state === 'ok').length) + ' / ' + num(active.length)
    : '—';
  const time = (ts: number, seconds = false) =>
    new Date(ts * 1000).toLocaleTimeString(i18n.language, {
      hour: '2-digit',
      minute: '2-digit',
      second: seconds ? '2-digit' : undefined,
      timeZone: 'Asia/Tehran',
      hourCycle: 'h23',
    });
  const healthy = valid && active.length > 0 && active.every((r) => r?.state === 'ok');
  const title = (
    <>
      <span className="ov-tile-icon">
        <RadarChartOutlined />
      </span>
      {t('networkRadar.title')}
    </>
  );
  return (
    <section className="radar-panel" dir={i18n.dir()} aria-label={t('networkRadar.title')}>
      <div className="radar-head ov-bar">
        {pinned ? (
          <h1 className="radar-title">{title}</h1>
        ) : (
          <button
            className="radar-title"
            aria-expanded={open}
            onClick={() => {
              setNow(Date.now() / 1000);
              setOpen(!open);
            }}
          >
            {title}
            {open ? <UpOutlined /> : <DownOutlined />}
          </button>
        )}
        {open && valid && (
          <span className={healthy ? 'radar-healthy' : 'radar-attention'}>
            {t(healthy ? 'networkRadar.healthy' : 'networkRadar.attention')}
          </span>
        )}
        <div>
          {open && <time>{time(now, true)}</time>}
          <a
            href="https://radar.salemiservice.tr/"
            target="_blank"
            rel="noopener noreferrer"
            aria-label={t('networkRadar.site')}
            title={t('networkRadar.site')}
          >
            <ExportOutlined />
          </a>
        </div>
      </div>
      {open && (
        <>
          {!valid && (
            <div className="radar-caption" role="status">
              {isPending ? t('loading') : t('networkRadar.stale')}
            </div>
          )}
          {data && (
            <>
              <div className="radar-summary">
                {(
                  [
                    ['active', count, ApartmentOutlined],
                    ['total', volume('rate'), LineChartOutlined],
                    ['down', volume('down'), ArrowDownOutlined],
                    ['up', volume('up'), ArrowUpOutlined],
                  ] as const
                ).map(([k, v, Icon]) => (
                  <div key={k}>
                    <small>
                      <span className="ov-tile-icon">
                        <Icon />
                      </span>
                      {t('networkRadar.' + k)}
                    </small>
                    <bdi>{v}</bdi>
                  </div>
                ))}
              </div>
              <div className="radar-label">
                <strong>{t('networkRadar.routes')}</strong>
                <small>{t('networkRadar.hour')}</small>
              </div>
              <div className="radar-routes">
                {routes.map(([id, country, type, index], i) => {
                  const row = items[i],
                    state =
                      valid && row && ['ok', 'fail', 'disabled'].includes(row.state)
                        ? row.state
                        : 'unknown';
                  const pct = valid ? uptime(row) : null;
                  return (
                    <div key={id} className={'radar-cell radar-' + state}>
                      <div>
                        <strong>
                          <i aria-hidden="true" className={'flag-' + country} />{' '}
                          {t('networkRadar.' + country)} · {t('networkRadar.' + type)}{' '}
                          {index ? num(+index) : ''}
                        </strong>
                        <small>{t('networkRadar.' + state)}</small>
                      </div>
                      <div>
                        <bdi>{state === 'ok' && row?.ms != null ? num(row.ms) + ' ms' : '—'}</bdi>
                        <Trace values={valid ? (row?.samples ?? []) : []} />
                        <bdi>{pct == null ? '—' : num(pct) + '%'}</bdi>
                      </div>
                    </div>
                  );
                })}
              </div>
              <div className="radar-label">
                <strong>{t('networkRadar.networks')}</strong>
                <small>{t('networkRadar.legend')}</small>
              </div>
              <div className="radar-nets">
                {carriers.map((k, i) => {
                  const d = data.nets?.[k],
                    dc = i < 2;
                  const fresh =
                    !isError &&
                    d &&
                    now - d.at >= -45 &&
                    now - d.at <= (dc ? 180 : 900) &&
                    (dc || (now - d.last <= 1500 && now >= d.last));
                  const bars = fresh ? (dc ? d.values : d.events) : undefined;
                  const known = bars?.filter((v) => v != null) ?? [];
                  const issues = known.filter((v) => v != null && v > 0).length;
                  return (
                    <div key={k}>
                      <div>
                        <strong>{t('networkRadar.' + k)}</strong>
                        <small>{t(dc ? 'networkRadar.dc' : 'networkRadar.net')}</small>
                      </div>
                      <div className="radar-strip">
                        {(bars ?? Array<null>(dc ? 60 : 12).fill(null)).map((v, j) => (
                          <i
                            key={j}
                            className={
                              v == null ? '' : v === 0 ? 'good' : dc && v < 1 ? 'warn' : 'bad'
                            }
                          />
                        ))}
                      </div>
                      <div>
                        <small>
                          {!known.length
                            ? t('networkRadar.unknown')
                            : issues
                              ? num(issues) + ' ' + t('networkRadar.issues')
                              : known.length === bars?.length
                                ? t('networkRadar.clean')
                                : t('networkRadar.partial')}
                        </small>
                        <small>{fresh ? time(dc ? d.at : d.last + 300) : '—'}</small>
                      </div>
                    </div>
                  );
                })}
              </div>
              <div className="radar-label">
                <small>
                  {t('networkRadar.last')} · {valid ? time(data.ts) : '—'}{' '}
                  {t('networkRadar.tehran')}
                </small>
                <small>
                  {isFetching
                    ? t('networkRadar.busy')
                    : t('networkRadar.next') +
                      ' ' +
                      num(Math.max(0, Math.ceil(due - now))) +
                      ' ' +
                      t('networkRadar.seconds')}
                </small>
              </div>
            </>
          )}
        </>
      )}
    </section>
  );
}
