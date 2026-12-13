import { useCallback, useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router';
import {
  Button,
  Card,
  Col,
  ConfigProvider,
  Layout,
  Progress,
  Result,
  Row,
  Space,
  Spin,
  Statistic,
  Typography,
} from 'antd';
import {
  CloudDownloadOutlined,
  CloudUploadOutlined,
  CloudSyncOutlined,
  TeamOutlined,
  CheckCircleOutlined,
  DatabaseOutlined,
  PlusOutlined,
  ReloadOutlined,
} from '@ant-design/icons';

import { useTheme } from '@/hooks/useTheme';
import { useMediaQuery } from '@/hooks/useMediaQuery';
import AppSidebar from '@/layouts/AppSidebar';
import { HttpUtil } from '@/utils';

interface ResellerOverview {
  id: number;
  username: string;
  role: string;
  usageLimit: number;
  usageUp: number;
  usageDown: number;
  remaining: number;
  clientCount: number;
  enabledCount: number;
}

function formatBytes(bytes: number): string {
  if (bytes === 0) return '0 B';
  const k = 1024;
  const sizes = ['B', 'KB', 'MB', 'GB', 'TB'];
  const i = Math.floor(Math.log(bytes) / Math.log(k));
  return parseFloat((bytes / Math.pow(k, i)).toFixed(2)) + ' ' + sizes[i];
}

export default function ResellerOverviewPage() {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const { isDark, isUltra, antdThemeConfig } = useTheme();
  const { isMobile } = useMediaQuery();
  const [overview, setOverview] = useState<ResellerOverview | null>(null);
  const [fetched, setFetched] = useState(false);
  const [fetchError, setFetchError] = useState('');
  const [refreshing, setRefreshing] = useState(false);

  const pageClass = useMemo(() => {
    const classes = ['reseller-page'];
    if (isDark) classes.push('is-dark');
    if (isUltra) classes.push('is-ultra');
    return classes.join(' ');
  }, [isDark, isUltra]);

  const fetchOverview = useCallback(
    () =>
      HttpUtil.get<ResellerOverview>('/panel/api/user/overview')
        .then((resp) => {
          if (resp.success && resp.obj) {
            setOverview(resp.obj);
            setFetchError('');
          } else {
            setFetchError(t('somethingWentWrong'));
          }
        })
        .catch(() => {
          setFetchError(t('somethingWentWrong'));
        })
        .finally(() => {
          setFetched(true);
          setRefreshing(false);
        }),
    [t],
  );

  const refreshData = () => {
    setRefreshing(true);
    void fetchOverview();
  };

  useEffect(() => {
    fetchOverview();
  }, [fetchOverview]);

  const totalUsage = overview ? overview.usageUp + overview.usageDown : 0;
  const usagePercent =
    overview && overview.usageLimit > 0
      ? Math.min(100, (totalUsage / overview.usageLimit) * 100)
      : 0;

  return (
    <ConfigProvider theme={antdThemeConfig}>
      <Layout className={pageClass}>
        <AppSidebar />

        <Layout className="content-shell">
          <Layout.Content id="content-layout" className="content-area">
            <Card size="small" style={{ marginBottom: 16 }}>
              <Row gutter={[16, 12]} justify="space-between" align="middle">
                <Col>
                  <Typography.Title level={3} style={{ margin: 0 }}>
                    {t('pages.reseller.title')}
                  </Typography.Title>
                </Col>
                <Col>
                  <Space wrap>
                    <Button
                      type="primary"
                      icon={<PlusOutlined />}
                      onClick={() => navigate('/clients?new=1')}
                    >
                      {t('pages.clients.addClient')}
                    </Button>
                    <Button onClick={() => navigate('/clients')}>{t('clients')}</Button>
                    <Button icon={<ReloadOutlined />} onClick={refreshData} loading={refreshing}>
                      {t('refresh')}
                    </Button>
                  </Space>
                </Col>
              </Row>
            </Card>
            <Spin spinning={!fetched} delay={200} description={t('loading')} size="large">
              {!fetched ? (
                <div className="loading-spacer" />
              ) : fetchError ? (
                <Result
                  status="error"
                  title={t('somethingWentWrong')}
                  subTitle={fetchError}
                  extra={
                    <Button type="primary" onClick={refreshData}>
                      {t('refresh')}
                    </Button>
                  }
                />
              ) : (
                overview && (
                  <Row gutter={[isMobile ? 8 : 16, isMobile ? 8 : 12]}>
                    <Col span={24}>
                      <Card size="small" hoverable className="summary-card">
                        <Row gutter={[16, isMobile ? 16 : 12]}>
                          <Col xs={12} sm={12} md={6}>
                            <Statistic
                              title={t('pages.reseller.sent', 'Sent')}
                              value={formatBytes(overview.usageUp)}
                              prefix={
                                <CloudUploadOutlined style={{ color: 'var(--ant-color-info)' }} />
                              }
                            />
                          </Col>
                          <Col xs={12} sm={12} md={6}>
                            <Statistic
                              title={t('pages.reseller.received', 'Received')}
                              value={formatBytes(overview.usageDown)}
                              prefix={
                                <CloudDownloadOutlined
                                  style={{ color: 'var(--ant-color-success)' }}
                                />
                              }
                            />
                          </Col>
                          <Col xs={12} sm={12} md={6}>
                            <Statistic
                              title={t('pages.reseller.remaining', 'Remaining')}
                              value={
                                overview.usageLimit > 0
                                  ? formatBytes(overview.remaining)
                                  : t('pages.reseller.unlimited', 'Unlimited')
                              }
                              prefix={
                                <CloudSyncOutlined
                                  style={{
                                    color:
                                      overview.usageLimit > 0 &&
                                      overview.remaining < overview.usageLimit * 0.1
                                        ? 'var(--ant-color-error)'
                                        : 'var(--ant-color-warning)',
                                  }}
                                />
                              }
                            />
                          </Col>
                          <Col xs={12} sm={12} md={6}>
                            <Statistic
                              title={t('pages.reseller.totalUsage', 'Total Usage')}
                              value={formatBytes(totalUsage)}
                              suffix={
                                overview.usageLimit > 0
                                  ? `/ ${formatBytes(overview.usageLimit)}`
                                  : ''
                              }
                              prefix={<DatabaseOutlined />}
                            />
                          </Col>
                        </Row>
                      </Card>
                    </Col>

                    <Col span={24}>
                      <Card size="small" hoverable>
                        <Row gutter={[16, isMobile ? 16 : 12]}>
                          <Col xs={12} sm={12} md={8}>
                            <Statistic
                              title={t('pages.reseller.totalClients', 'Total Clients')}
                              value={overview.clientCount}
                              prefix={<TeamOutlined />}
                            />
                          </Col>
                          <Col xs={12} sm={12} md={8}>
                            <Statistic
                              title={t('pages.reseller.activeClients', 'Active Clients')}
                              value={overview.enabledCount}
                              prefix={
                                <CheckCircleOutlined
                                  style={{ color: 'var(--ant-color-success)' }}
                                />
                              }
                            />
                          </Col>
                          <Col xs={12} sm={12} md={8}>
                            <Statistic
                              title={t('pages.reseller.quotaUsed')}
                              value={
                                overview.usageLimit > 0
                                  ? `${usagePercent.toFixed(1)}%`
                                  : t('pages.reseller.unlimited')
                              }
                            />
                            {overview.usageLimit > 0 && (
                              <Progress
                                percent={usagePercent}
                                showInfo={false}
                                status={usagePercent >= 100 ? 'exception' : 'normal'}
                              />
                            )}
                          </Col>
                        </Row>
                      </Card>
                    </Col>
                  </Row>
                )
              )}
            </Spin>
          </Layout.Content>
        </Layout>
      </Layout>
    </ConfigProvider>
  );
}
