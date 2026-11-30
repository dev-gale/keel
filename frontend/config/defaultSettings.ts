import type { ProLayoutProps } from '@ant-design/pro-components';

/**
 * 布局设置：与用户指定的配置逐项一致。
 *
 * 注意：`footerRender` / `menuHeaderRender` 在 ProLayout 中是渲染函数，
 * 传布尔 false 会破坏布局渲染，因此这两个字段保持为函数形式的空实现，
 * 效果等同于「不渲染页脚 / 不渲染菜单头部」。
 */
const Settings: ProLayoutProps & {
  logo?: string;
  title?: string;
} = {
  navTheme: 'light',
  colorPrimary: '#1677ff',
  layout: 'top',
  contentWidth: 'Fluid',
  fixedHeader: false,
  fixSiderbar: true,
  logo: '/logo.svg',
  token: {},
  splitMenus: false,
  footerRender: () => false,
  menuHeaderRender: () => false,
  // 用户配置未指定 title，保留品牌名，避免顶栏标题为空。
  title: 'Keel',
};

export default Settings;
