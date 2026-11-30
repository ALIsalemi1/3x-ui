import { useEffect, useState } from 'react';
import { Alert, Button, Card, Space, Table, Typography } from 'antd';
import { useTranslation } from 'react-i18next';
import { HttpUtil } from '@/utils';

interface SalesPeriod {
  revenueToman: number;
  purchases: number;
  renewals: number;
}
interface SalesReport {
  ownerId: number;
  username: string;
  today: SalesPeriod;
  month: SalesPeriod;
  activeCustomers: number;
  timezone: string;
}

export default function BotSalesReport() {
  const { t, i18n } = useTranslation();
  const [reports, setReports] = useState<SalesReport[]>([]);
  const [settledRevision, setSettledRevision] = useState(-1);
  const [failed, setFailed] = useState(false);
  const [revision, setRevision] = useState(0);
  const loading = settledRevision !== revision;
  useEffect(() => {
    let active = true;
    HttpUtil.get<SalesReport[]>('/panel/api/bot/sales-report')
      .then((response) => {
        if (!active) return;
        if (response.success && response.obj) setReports(response.obj);
        else setFailed(true);
      })
      .catch(() => {
        if (active) setFailed(true);
      })
      .finally(() => {
        if (active) setSettledRevision(revision);
      });
    return () => {
      active = false;
    };
  }, [revision]);
  const periodColumns = (key: 'today' | 'month') => ({
    title: t(`pages.telegramBot.sales.${key}`),
    children: [
      {
        title: t('pages.telegramBot.sales.revenue'),
        key: `${key}-revenue`,
        render: (_: unknown, r: SalesReport) => r[key].revenueToman.toLocaleString(i18n.language),
      },
      {
        title: t('pages.telegramBot.sales.purchases'),
        key: `${key}-purchases`,
        render: (_: unknown, r: SalesReport) => r[key].purchases,
      },
      {
        title: t('pages.telegramBot.sales.renewals'),
        key: `${key}-renewals`,
        render: (_: unknown, r: SalesReport) => r[key].renewals,
      },
    ],
  });
  return (
    <Card
      title={t('pages.telegramBot.sales.title')}
      extra={
        <Button
          loading={loading}
          onClick={() => {
            setFailed(false);
            setRevision((r) => r + 1);
          }}
        >
          {t('refresh')}
        </Button>
      }
    >
      <Space orientation="vertical" style={{ width: '100%' }}>
        {failed && <Alert type="error" showIcon title={t('somethingWentWrong')} />}
        <Typography.Paragraph type="secondary">
          {t('pages.telegramBot.sales.help')} {reports[0]?.timezone}
        </Typography.Paragraph>
        <Table<SalesReport>
          rowKey="ownerId"
          loading={loading}
          dataSource={reports}
          scroll={{ x: 900 }}
          pagination={{ pageSize: 20 }}
          columns={[
            { title: t('pages.telegramBot.sales.owner'), dataIndex: 'username' },
            periodColumns('today'),
            periodColumns('month'),
            { title: t('pages.telegramBot.sales.activeCustomers'), dataIndex: 'activeCustomers' },
          ]}
        />
      </Space>
    </Card>
  );
}
