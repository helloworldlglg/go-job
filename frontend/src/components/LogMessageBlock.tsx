import { Space, Typography } from 'antd';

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
  const triggerSummary = firstMeaningfulLine(triggerMsg, '无触发消息');
  const handleSummary = firstMeaningfulLine(handleMsg, '无执行消息');

  if (compact) {
    return (
      <Space direction="vertical" size={4}>
        <Typography.Text ellipsis={{ tooltip: triggerMsg || '无触发消息' }}>
          {triggerSummary}
        </Typography.Text>
        <Typography.Text type="secondary" ellipsis={{ tooltip: handleMsg || '无执行消息' }}>
          {handleSummary}
        </Typography.Text>
      </Space>
    );
  }

  return (
    <Space direction="vertical" size={8} style={{ width: '100%' }}>
      <Space direction="vertical" size={4} style={{ width: '100%' }}>
        <Typography.Text>触发消息</Typography.Text>
        <Typography.Paragraph style={{ marginBottom: 0, whiteSpace: 'pre-wrap' }}>
          {triggerMsg?.trim() || '无触发消息'}
        </Typography.Paragraph>
      </Space>
      <Space direction="vertical" size={4} style={{ width: '100%' }}>
        <Typography.Text type="secondary">执行消息</Typography.Text>
        <Typography.Paragraph type="secondary" style={{ marginBottom: 0, whiteSpace: 'pre-wrap' }}>
          {handleMsg?.trim() || '无执行消息'}
        </Typography.Paragraph>
      </Space>
    </Space>
  );
}
