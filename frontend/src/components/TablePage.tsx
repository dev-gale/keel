import { PageContainer, ProTable } from '@ant-design/pro-components';
import type { ProTableProps } from '@ant-design/pro-components';
import { App } from 'antd';
import type React from 'react';
import { useRef } from 'react';
import { useTableScroll } from '@/hooks/useTableScroll';
import { errorMessage } from '@/utils/error';
import { AUTH_EXPIRED } from '@/services/request';

interface TablePageProps<T extends object> {
  /** 保留以维持调用方接口，不再渲染为页面标题行。 */
  title?: string;
  subTitle?: string;
  table: ProTableProps<T, Record<string, unknown>>;
  children?: React.ReactNode;
}

/**
 * 业务列表页统一骨架。
 *
 * 页面只保留面包屑，不渲染 Title/Subtitle 行（`title`/`subTitle` 不再上屏）。
 * 表格按视口自适应高度并在自身内部纵向滚动（`scroll.y`），
 * 同时支持横向滚动（`scroll.x`），避免列多时撑破卡片或让浏览器整页滚动。
 * 默认注入 `onRequestError` 统一弹错；401 由 request 层刷新流程处理，此处不重复提示。
 */
export function TablePage<T extends object>({ table, children }: TablePageProps<T>) {
  const { message } = App.useApp();
  const containerRef = useRef<HTMLDivElement>(null);
  const containerHeight = useTableScroll(containerRef);
  const { onRequestError, ...tableProps } = table;

  return (
    <PageContainer className="pro-table-page" title={false}>
      <div ref={containerRef} className="pro-table-page-body" style={{ height: containerHeight }}>
        <ProTable<T>
          rowKey="id"
          search={{ labelWidth: 'auto' }}
          {...tableProps}
          onRequestError={
            onRequestError ??
            ((error: unknown) => {
              if (error instanceof Error && error.message === AUTH_EXPIRED) {
                return;
              }
              message.error(errorMessage(error));
            })
          }
          scroll={{ x: 'max-content', ...(table.scroll ?? {}), y: containerHeight }}
        />
      </div>
      {children}
    </PageContainer>
  );
}
