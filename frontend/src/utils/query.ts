/** ProTable 列表页请求参数（分页 + 关键词）。 */
export type TableRequestParams = Record<string, unknown> & {
  current?: number;
  pageSize?: number;
  keyword?: string;
};

export type QueryValue = string | number | boolean | null | undefined;

export type QueryTransform = (value: unknown) => QueryValue;

export type QueryTransforms = Record<string, QueryTransform>;

export function buildPageQuery(
  params: Record<string, unknown> | undefined | null,
  keys: string[],
  transforms?: QueryTransforms,
): URLSearchParams {
  const query = new URLSearchParams();
  if (!params) {
    return query;
  }
  for (const key of keys) {
    const transform = transforms?.[key];
    const value = transform ? transform(params[key]) : (params[key] as QueryValue);
    if (value === undefined || value === null || value === '') {
      continue;
    }
    query.set(key, String(value));
  }
  return query;
}
