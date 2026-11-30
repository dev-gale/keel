/**
 * 文件大小格式化（F-54）：1024 进制，单位 B/KB/MB/GB，超过 B 时保留 1 位小数。
 */
const UNITS = ['B', 'KB', 'MB', 'GB'] as const;

export function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes < 0) return '-';
  let value = bytes;
  let unitIndex = 0;
  while (value >= 1024 && unitIndex < UNITS.length - 1) {
    value /= 1024;
    unitIndex += 1;
  }
  return unitIndex === 0 ? `${bytes} B` : `${value.toFixed(1)} ${UNITS[unitIndex]}`;
}
