// 公开文本端点，不走 /api/v1 的加密 JSON 传输。
export async function getLLMsTxt(signal: AbortSignal) {
  const response = await fetch('/llms.txt', { credentials: 'omit', signal });
  if (!response.ok || !response.headers.get('Content-Type')?.startsWith('text/plain')) {
    throw new Error(`无法读取 llms.txt（HTTP ${response.status}）`);
  }
  return response.text();
}
