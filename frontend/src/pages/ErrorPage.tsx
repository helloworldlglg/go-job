import { Button, Result, Space, Typography } from 'antd';
import { useNavigate } from 'react-router-dom';
import { useLocaleText } from '../locales';

type ErrorPageProps = {
  code: 403 | 404;
};

export function ErrorPage({ code }: ErrorPageProps) {
  const navigate = useNavigate();
  const t = useLocaleText();
  const title = code === 403 ? t.error403Title : t.error404Title;
  const subtitle = code === 403 ? t.error403Subtitle : t.error404Subtitle;

  return (
    <div className="error-page">
      <Result
        status={code === 403 ? '403' : '404'}
        title={String(code)}
        subTitle={subtitle}
        extra={(
          <Space>
            <Button type="primary" onClick={() => navigate('/')}>
              {t.backToDashboard}
            </Button>
            <Button onClick={() => navigate(-1)}>
              {t.goBack}
            </Button>
          </Space>
        )}
      >
        <Typography.Title level={4}>{title}</Typography.Title>
      </Result>
    </div>
  );
}
