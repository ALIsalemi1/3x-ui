import { useState } from 'react';
import { Alert, Button, Modal, Popconfirm, Space, Typography } from 'antd';
import { KeyOutlined } from '@ant-design/icons';
import { HttpUtil } from '@/utils';

type Access = { active: boolean; blocked?: boolean; token?: string };
const path = '/panel/api/user/sales';
const endpoints = [
  ['GET me', 'موجودی و مصرف نماینده'],
  ['GET services', 'شناسه و نام سرویس‌های مجاز'],
  ['GET clients', 'فهرست مشتری‌های شما'],
  ['GET clients/{email}', 'مشخصات و شناسه اشتراک subId'],
  ['GET clients/{email}/traffic', 'مصرف مشتری'],
  ['GET subscriptions/{subId}', 'لینک‌های اشتراک'],
  ['GET telegram/{id}', 'اشتراک‌های کاربر تلگرام'],
  ['GET online', 'مشتری‌های آنلاین'],
  ['POST clients', 'ساخت اشتراک'],
  ['PATCH clients/{email}', 'تغییر حجم، انقضا، وضعیت یا شناسه تلگرام'],
  ['DELETE clients/{email}', 'حذف اشتراک'],
];

export default function SalesAccess() {
  const [access, setAccess] = useState<Access>();
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState(false);
  const url =
    window.location.origin +
    (window.X_UI_BASE_PATH || '/').replace(/\/$/, '') +
    '/panel/api/sales/v1/';
  async function load(action?: string) {
    setBusy(true);
    setFailed(false);
    try {
      const result = action
        ? await HttpUtil.post<Access>(path + '/' + action)
        : await HttpUtil.get<Access>(path);
      if (!result.success || !result.obj) throw Error();
      setAccess(result.obj);
    } catch {
      setFailed(true);
    } finally {
      setBusy(false);
    }
  }
  return (
    <>
      <Button icon={<KeyOutlined />} loading={busy && !access} onClick={() => load()}>
        دسترسی API
      </Button>
      <Modal
        open={!!access || failed}
        title="اتصال سایت و ربات تلگرام"
        footer={null}
        width={650}
        onCancel={() => {
          if (!busy) {
            setAccess(undefined);
            setFailed(false);
          }
        }}
      >
        <div dir="rtl">
          {failed && (
            <Alert
              type="error"
              title="درخواست انجام نشد. پنجره را ببندید و دوباره وضعیت را بررسی کنید."
            />
          )}
          {access?.blocked ? (
            <Alert type="warning" title="مدیر دسترسی API را بسته است." />
          ) : (
            access && (
              <>
                <p>یک توکن مشترک برای سایت و ربات دارید. توکن را فقط روی سرور نگه دارید.</p>
                <Typography.Paragraph dir="ltr" code copyable>
                  {url}
                </Typography.Paragraph>
                <Space wrap>
                  {access.active ? (
                    <>
                      <Popconfirm
                        title="توکن قبلی بلافاصله باطل می‌شود. توکن جدید را در سایت و ربات جایگزین کنید."
                        onConfirm={() => load('rotate')}
                      >
                        <Button disabled={busy}>بازسازی توکن</Button>
                      </Popconfirm>
                      <Popconfirm
                        title="اتصال سایت و ربات قطع شود؟"
                        onConfirm={() => load('revoke')}
                      >
                        <Button danger disabled={busy}>
                          لغو توکن
                        </Button>
                      </Popconfirm>
                    </>
                  ) : (
                    <Button type="primary" loading={busy} onClick={() => load('issue')}>
                      ساخت توکن
                    </Button>
                  )}
                </Space>
                {access.token && (
                  <>
                    <p>توکن فقط همین بار نمایش داده می‌شود. قبل از بستن پنجره آن را کپی کنید.</p>
                    <Typography.Paragraph dir="ltr" copyable code>
                      {access.token}
                    </Typography.Paragraph>
                  </>
                )}
                <Typography.Title level={5}>راهنمای اتصال</Typography.Title>
                <pre
                  dir="ltr"
                  style={{ whiteSpace: 'pre-wrap', overflowWrap: 'anywhere' }}
                >{`curl -H "Authorization: Bearer TOKEN" "${url}me"`}</pre>
                {endpoints.map(([route, label]) => (
                  <div
                    key={route}
                    style={{
                      display: 'flex',
                      justifyContent: 'space-between',
                      flexWrap: 'wrap',
                      paddingBlock: 4,
                      gap: 6,
                    }}
                  >
                    {label}
                    <code dir="ltr">{route}</code>
                  </div>
                ))}
                <p>
                  بدنه درخواست را به صورت JSON بفرستید. برای هر سفارش یک email یکتا و ثابت انتخاب
                  کنید. شناسه سرویس را از services بگیرید.
                </p>
                <pre dir="ltr" style={{ whiteSpace: 'pre-wrap' }}>
                  {
                    'POST clients\n{"email":"order-123","services":[1],"bytes":10737418240,"telegram":123456}\n\nPATCH clients/order-123\n{"bytes":21474836480,"enabled":true}'
                  }
                </pre>
                <p>
                  bytes سقف کل به بایت و expires زمان پایان به میلی‌ثانیه یونیکس است. صفر یا حذف این
                  دو هنگام ساخت یعنی نامحدود. در ویرایش فقط مقادیر ارسالی تغییر می‌کنند. در صورت خطای
                  ۴۰۹، وضعیت مشتری را قبل از تکرار سفارش بررسی کنید.
                </p>
              </>
            )
          )}
        </div>
      </Modal>
    </>
  );
}
