/**
 * 表格操作列宽度计算。
 *
 * 每个操作项按中文 14px / 英文 8px 估算文本宽度，加上按钮左右内边距与项间距，
 * 得到足以完整显示所有按钮的最小列宽，避免出现按钮被裁切或换行。
 */
const charWidth = (text: string) =>
  Array.from(text).reduce((sum, ch) => sum + (/[\u4e00-\u9fa5，。：；（）]/.test(ch) ? 14 : 8), 0);

export function actionColumnWidth(labels: string[]): number {
  if (labels.length === 0) return 120;
  const text = labels.reduce((sum, label) => sum + charWidth(label) + 16, 0);
  const gaps = (labels.length - 1) * 8;
  // 尾部 40px = 单元格左右 padding 32px + 防换行余量；不足会导致最后一个按钮被裁切
  return Math.min(460, Math.max(120, Math.ceil(text + gaps + 40)));
}
