import { PageContainer } from '@ant-design/pro-components';
import { Typography } from 'antd';
import type { ReactNode } from 'react';
import './styles.less';

interface AIPageProps {
  title: string;
  description: ReactNode;
  extra?: ReactNode;
  children: ReactNode;
}

export function AIPage({ title, description, extra, children }: AIPageProps) {
  return (
    <PageContainer title={false}>
      <div className="ai-integration-page">
        <header className="ai-integration-heading">
          <div>
            <Typography.Title level={1}>{title}</Typography.Title>
            <Typography.Text type="secondary">{description}</Typography.Text>
          </div>
          {extra}
        </header>
        {children}
      </div>
    </PageContainer>
  );
}
