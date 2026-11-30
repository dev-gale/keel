/**
 * 弹窗宽度分档：字段越多给越宽，但不超过视口。
 * 实际使用时与 `maxWidth: 'calc(100vw - 32px)'` 配合，避免小屏溢出。
 */
export function modalWidthFor(fieldCount: number): number {
  if (fieldCount > 8) return 760;
  if (fieldCount > 4) return 620;
  return 520;
}

/** 弹窗统一的最大宽度，保证不超出视口。 */
export const MODAL_MAX_WIDTH = 'calc(100vw - 32px)';

/** 弹窗顶部偏移，避免贴近浏览器边缘。 */
export const MODAL_TOP = 72;
