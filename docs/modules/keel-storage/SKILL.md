---
name: keel-storage
description: 维护 Keel 的文件存储提供商与对象定位时使用，定位 server/internal/modules/basic/file/storage/manager.go 并检查跨模块影响。
---

# 文件存储提供商与对象定位

## 入口和契约

打开 `server/internal/modules/basic/file/storage/manager.go`。NewManager 初始化 local，按配置注册 qiniu 和 cos，默认提供商不存在时失败。对照 storage.go 的 Provider 与 Default、Get 和 Names。

## 修改步骤

新写入检查默认提供商，历史读取、扫描和删除按 sys_files.provider 及对象键定位。改 Put/Open/Delete/SignedURL 时考虑流关闭、失败补偿、对象路径边界与签名有效期；不允许对象 URL 替代下载授权。

## 最小验证

仓库根运行 `cd server && go test ./internal/modules/basic/file/storage ./internal/modules/basic/file`。用临时根目录验证本地读写、越界路径和不存在对象；云端测试需专用桶及显式授权。

按需阅读：[file](../keel-file/SKILL.md)、[scanner](../keel-scanner/SKILL.md)。
