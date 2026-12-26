# Release verification · 签名验证

[Maintainer handbook](maintainer.md) · [中文维护者手册](maintainer.zh-CN.md)

Obtain a trusted verifier and the latest root public key and policy through an independent channel. Check the ZIP and its matching `.zip.sig.json` before extraction. The following example uses a trusted checkout with its approved public policy. Substitute the product and platform you downloaded.

先从独立可信渠道核对验证程序、根公钥和最新授权策略。把 ZIP 与同名 `.zip.sig.json` 放在一起，从已核验并包含正式授权的源码目录执行。请按实际产品和平台替换文件名。

```sh
go run ./tools/verify -version v0.1.3 -platform windows -product starafter -file StarAfter-v0.1.3-windows.zip
```

Product options are `starafter`, `key-manager` and `release-assistant`. Platforms are `windows`, `linux` and `darwin`. Check SHA256SUMS for the corresponding target. The verifier checks Ed25519 authority, evidence, inner and outer signatures and each member digest, including both architectures. The bootstrap scripts check SHA-256. Authenticate the verifier and public root independently before relying on the first download.

三个程序分别使用 `starafter`、`key-manager` 和 `release-assistant`，平台名是 `windows`、`linux` 和 `darwin`。核对对应目标的 SHA256SUMS。验证工具检查 Ed25519 授权、证明、内外两层签名、两个架构程序及包内各文件摘要。首次安装脚本会检查 SHA-256，首次下载前应独立确认验证程序和根公钥。

UNCONFIGURED development builds cannot issue or accept production updates. Normal expiry permits independently proven historical files. Revocation takes priority. If proof is missing, contradictory or invalid, stop and obtain verified files and the latest policy. Existing installations continue running.

带 UNCONFIGURED 的开发版不能签发或接受正式升级。授权正常到期后，有独立证明的历史文件仍可验证。吊销优先。证明缺失、冲突或无效时请停止操作，重新取得已核实的文件和最新授权策略。现有安装仍能运行。
