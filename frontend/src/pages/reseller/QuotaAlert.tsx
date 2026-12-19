import { useQuery } from '@tanstack/react-query';
import { Alert } from 'antd';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';

import { keys } from '@/api/queryKeys';
import { HttpUtil } from '@/utils';
import { formatQuotaBytes } from './formatQuotaBytes';

export interface ResellerQuota {
  role: string;
  usageLimit: number;
  usageUp: number;
  usageDown: number;
}

export const quotaPolling = {
  refetchInterval: 60_000,
  refetchIntervalInBackground: false,
  gcTime: 0,
  retry: false,
};

export function DashboardQuotaAlert() {
  const { data } = useQuery({
    ...quotaPolling,
    queryKey: keys.user.quota(),
    queryFn: async () => {
      const result = await HttpUtil.get<ResellerQuota>('/panel/api/user/info', undefined, {
        silent: true,
      });
      if (!result?.success || !result.obj) throw new Error('Failed to load quota');
      return result.obj;
    },
  });
  return data ? <QuotaAlert quota={data} showLink /> : null;
}

export function QuotaAlert({
  quota,
  showLink = false,
}: {
  quota: ResellerQuota;
  showLink?: boolean;
}) {
  const { t, i18n } = useTranslation();
  const { role, usageLimit, usageUp, usageDown } = quota;
  if (role !== 'reseller' || !(usageLimit > 0)) return null;
  const used = usageUp + usageDown;
  const percent = Math.min(100, Math.floor((used * 100) / usageLimit));
  if (!Number.isFinite(percent) || percent < 80) return null;
  const exhausted = used >= usageLimit;
  const title = exhausted
    ? t('pages.reseller.quotaEmpty')
    : percent >= 95
      ? t('pages.reseller.quotaCritical')
      : percent >= 90
        ? t('pages.reseller.quotaLow')
        : t('pages.reseller.quotaWarning');
  const format = (bytes: number) =>
    '\u2066' + formatQuotaBytes(bytes, role).replace(' ', '\u00a0') + '\u2069';
  return (
    <Alert
      showIcon
      type={percent >= 95 ? 'error' : 'warning'}
      style={{ marginBottom: 16, direction: i18n.dir(), textAlign: 'start' }}
      title={title}
      description={
        <div style={{ display: 'flex', flexWrap: 'wrap', gap: '4px 16px', alignItems: 'center' }}>
          <span>
            {t('pages.reseller.quotaDetails', {
              percent,
              remaining: format(Math.max(0, usageLimit - used)),
              limit: format(usageLimit),
            })}
          </span>
          {percent >= 90 && <span>{t('pages.reseller.quotaContact')}</span>}
          {showLink && <Link to="/reseller">{t('pages.reseller.quotaLink')}</Link>}
        </div>
      }
    />
  );
}
