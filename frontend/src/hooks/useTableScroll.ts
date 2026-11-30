import { type RefObject, useLayoutEffect, useState } from 'react';

const MIN_CONTAINER_HEIGHT = 200;
/** 与 global.less 中 children-container 的 padding-block-end 保持一致 */
const BOTTOM_RESERVE = 10;

/**
 * 唯一的 JS 测量：列表容器可用高度 = 视口高度 − 容器顶部 − 底部留白。
 * 容器内搜索区/工具栏/分页/表体的高度分配全部交给 CSS flex（.pro-table-page 规则），
 * 返回值同时作为 ProTable scroll.y 的兜底上限（只作为内部滚动开关，不参与实际布局）。
 */
export function useTableScroll(ref: RefObject<HTMLElement | null>): number {
  const [containerHeight, setContainerHeight] = useState<number>(MIN_CONTAINER_HEIGHT);

  useLayoutEffect(() => {
    const root = ref.current;
    if (!root) return;
    let frame = 0;

    const measure = () => {
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(() => {
        const top = root.getBoundingClientRect().top;
        const next = Math.max(MIN_CONTAINER_HEIGHT, Math.floor(window.innerHeight - top - BOTTOM_RESERVE));
        setContainerHeight((current) => (Math.abs(current - next) > 1 ? next : current));
      });
    };

    // 监听根元素尺寸变化：整页一旦出现溢出（如字体加载后头部高度变化）即自愈重测
    const observer = new ResizeObserver(measure);
    observer.observe(document.documentElement);
    window.addEventListener('resize', measure);
    measure();

    return () => {
      cancelAnimationFrame(frame);
      observer.disconnect();
      window.removeEventListener('resize', measure);
    };
  }, [ref]);

  return containerHeight;
}
