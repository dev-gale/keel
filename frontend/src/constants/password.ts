export const PASSWORD_RULES = [
  { required: true, message: '请输入密码' },
  { min: 12, message: '密码至少 12 位' },
  {
    pattern: /^(?=.*[a-z])(?=.*[A-Z])(?=.*\d)(?=.*[\W_]).*$/,
    message: '需同时包含大写字母、小写字母、数字和特殊字符',
  },
];
