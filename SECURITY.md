# 安全 / Security

## 中文

请通过[私密报告](https://github.com/VOD-Studio/MofuBot/security/advisories/new)告诉我们，不要在公开议题里描述漏洞。写明影响、复现步骤和版本号；不要附上真实的密钥或用户对话。

只为最新版本提供修复。特别希望收到这几类问题：

- 伪造用户身份，或绕过本人确认执行操作
- 不同网站、用户或聊天室之间的数据泄露
- 未登录访问后台，或读出已保存的密钥

插件与 MofuBot 使用同一个系统用户运行，不是沙箱。管理员安装恶意插件造成的后果不算漏洞。

## English

Report vulnerabilities [privately](https://github.com/VOD-Studio/MofuBot/security/advisories/new) rather than in a public issue. Include the impact, steps to reproduce and the version. Leave out real keys and user conversations.

Only the latest version receives fixes. We are especially interested in:

- forging a user's identity, or running an action without that user's confirmation
- data leaking between sites, users or rooms
- reaching the admin without signing in, or reading back stored keys

Plugins run as the same system user as MofuBot and are not sandboxed, so harm caused by a malicious plugin that an admin installed is not a vulnerability.
