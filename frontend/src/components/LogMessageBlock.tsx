import { Space, Typography } from 'antd';
import { useLocaleText } from '../locales';

type LogMessageBlockProps = {
  triggerMsg?: string;
  handleMsg?: string;
  compact?: boolean;
};

function firstMeaningfulLine(value?: string, fallback?: string) {
  const normalized = value?.trim();
  if (!normalized) {
    return fallback ?? '';
  }
  const [firstLine] = normalized.split(/\r?\n/);
  return firstLine || fallback || '';
}

export function LogMessageBlock({ triggerMsg, handleMsg, compact = false }: LogMessageBlockProps) {
  const t = useLocaleText();
  const triggerSummary = firstMeaningfulLine(triggerMsg, t.noTriggerMessage);
  const handleSummary = firstMeaningfulLine(handleMsg, t.noHandleMessage);

  if (compact) {
    return (
      <Space direction="vertical" size={4}>
        <Typography.Text ellipsis={{ tooltip: triggerMsg || t.noTriggerMessage }}>
          {triggerSummary}
        </Typography.Text>
        <Typography.Text type="secondary" ellipsis={{ tooltip: handleMsg || t.noHandleMessage }}>
          {handleSummary}
        </Typography.Text>
      </Space>
    );
  }

  return (
    <Space direction="vertical" size={8} style={{ width: '100%' }}>
      <Space direction="vertical" size={4} style={{ width: '100%' }}>
        <Typography.Text>{t.triggerMessageLabel}</Typography.Text>
        <Typography.Paragraph style={{ marginBottom: 0, whiteSpace: 'pre-wrap' }}>
          {triggerMsg?.trim() || t.noTriggerMessage}
        </Typography.Paragraph>
      </Space>
      <Space direction="vertical" size={4} style={{ width: '100%' }}>
        <Typography.Text type="secondary">{t.handleMessageLabel}</Typography.Text>
        <Typography.Paragraph type="secondary" style={{ marginBottom: 0, whiteSpace: 'pre-wrap' }}>
          {handleMsg?.trim() || t.noHandleMessage}
        </Typography.Paragraph>
      </Space>
    </Space>
  );
}
