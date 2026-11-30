export function errorMessage(error: unknown): string {
  if (typeof error === 'string') {
    const text = error.trim();
    if (text) return text;
  } else if (error && typeof error === 'object') {
    const raw = error instanceof Error ? error.message : (error as { message?: unknown }).message;
    if (typeof raw === 'string') {
      const text = raw.trim();
      if (text) return text;
    }
  }
  return '请求失败';
}
