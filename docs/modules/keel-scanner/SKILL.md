---
name: keel-scanner
description: 维护 Keel 的文件扫描引擎与队列时使用，定位 server/internal/modules/basic/file/scan.go 并检查跨模块影响。
---

# 文件扫描引擎与队列

## 入口和契约

打开 `server/internal/modules/basic/file/scan.go`。ScanFile 依次 ClaimForScan、MarkScanning、按 provider 取流、限时 Scan、UpdateScanResult；ProcessPending 负责批量。引擎接口见 scanner/scanner.go，ClamAV 在 scanner/clamav.go。

## 修改步骤

核对 sys_files 扫描状态约束、attempts、超时及失败回写。不要把引擎离线当作检测通过；保留下载状态校验。检查后台重试与内联扫描共用状态，保持流关闭及指标记录。

## 最小验证

仓库根运行 `cd server && go test ./internal/modules/basic/file/...`。验证正常文件、引擎不可用、超时、并发领取和重复回写；集成用例见 scan_integration_test.go。

按需阅读：[storage](../keel-storage/SKILL.md)、[file](../keel-file/SKILL.md)、[job](../keel-job/SKILL.md)。
