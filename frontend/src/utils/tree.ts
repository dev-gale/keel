/**
 * 通用树操作纯函数（F-69）：支持任意 `{ id, children }` 形状的节点。
 */

/** 树形下拉选项。 */
export interface TreeSelectOption {
  label: string;
  value: number;
  children?: TreeSelectOption[];
}

/** 树节点最小形状约束：children 与自身同类型 */
export type TreeLike<T> = {
  id: number | string;
  children?: T[];
};

/**
 * 查找满足条件的节点，返回从根到该节点的路径（含两端）；未命中返回 undefined。
 */
export function findTreePath<T extends TreeLike<T>>(
  tree: readonly T[],
  match: (node: T) => boolean,
): T[] | undefined {
  for (const node of tree) {
    if (match(node)) return [node];
    const sub = node.children ? findTreePath(node.children, match) : undefined;
    if (sub) return [node, ...sub];
  }
  return undefined;
}

/**
 * 收集树节点 id。
 * 不传 targetIds 时收集全部节点 id；
 * 传入 targetIds 时按树序返回目标 id 及其全部祖先 id（含父链），自动去重（F-06 菜单授权语义）。
 */
export function collectTreeIds<T extends TreeLike<T>>(
  tree: readonly T[],
  targetIds?: readonly T['id'][],
): T['id'][] {
  const result: T['id'][] = [];
  const seen = new Set<T['id']>();
  const push = (id: T['id']) => {
    if (!seen.has(id)) {
      seen.add(id);
      result.push(id);
    }
  };
  const targets = targetIds ? new Set<T['id']>(targetIds) : undefined;

  const walk = (nodes: readonly T[], ancestors: T['id'][]) => {
    for (const node of nodes) {
      if (!targets) {
        push(node.id);
      } else if (targets.has(node.id)) {
        ancestors.forEach(push);
        push(node.id);
      }
      if (node.children) walk(node.children, [...ancestors, node.id]);
    }
  };
  walk(tree, []);
  return result;
}

/**
 * 递归过滤树并保留命中节点的全部祖先（保父），返回新树，不修改原数据。
 * 节点自身命中或存在命中后代时保留；原 children 为空数组时保留为 []。
 */
export function filterTree<T extends TreeLike<T>>(
  tree: readonly T[],
  predicate: (node: T) => boolean,
): T[] {
  const result: T[] = [];
  for (const node of tree) {
    const filteredChildren = node.children ? filterTree(node.children, predicate) : undefined;
    const keepChildren = filteredChildren !== undefined && filteredChildren.length > 0;
    if (!predicate(node) && !keepChildren) continue;
    result.push(
      filteredChildren !== undefined
        ? ({ ...node, children: filteredChildren } as T)
        : { ...node },
    );
  }
  return result;
}
