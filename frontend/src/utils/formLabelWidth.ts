/**
 * 依据表单自身最长标签计算标签列宽度。
 *
 * 中文按 14px、英文按 8px 估算文本宽度，再加冒号与右侧间距，
 * 保证同一表单内所有标签等宽、右对齐，且长标签不会被压缩换行。
 */
const charWidth = (text: string) =>
  Array.from(text).reduce((sum, ch) => sum + (/[\u4e00-\u9fa5，。：；（）]/.test(ch) ? 14 : 8), 0);

export function formLabelWidth(labels: string[]): string {
  const longest = labels.reduce((max, label) => Math.max(max, charWidth(label)), 0);
  const width = Math.min(180, Math.max(84, Math.ceil(longest + 24)));
  return `0 0 ${width}px`;
}
