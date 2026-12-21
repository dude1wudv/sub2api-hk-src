# HK 独立分站

只在 HK 上按已合并的完整提交执行。从产品库根目录运行离线检查。

```sh
python3 -B -m unittest discover -s deploy/branch_site
(cd backend && go test ./cmd/branch-issuer)
```

分站关闭公益池。管理菜单、公益站页面、公开与管理 API、公益 GitHub 回调、网关准入和公益计费均停用。普通团队 Key、站内兑换和原站历史继续使用。保留共享源码中的数据库迁移，升级时不删除已有记录。

## 首次部署

在空库中用同一条语句创建两位管理员。安装工具检查两人可登录、权限相同且合规确认仍待本人完成。首次进入管理控制台时，两位管理员各自阅读并确认部署与运营承诺。安装工具不会接受承诺或修改确认记录。

- 首次使用前在服务器交互执行 `python3 deploy/branch_site/inputs.py`。实际凭据只保存在 HK 的私有目录。先校验用户、公开组、协议、余额和资源，再启用分站。预约邮箱只存在分站预留表。
- 使用独立检出目录，下面的 `SHA` 是已核验 CI 并合入 main 的完整产品提交。命令从部署主机的私有检出父目录执行。GitHub SSH 走 HK 的仓库别名。
```sh
set -eu
umask 077
base="/opt/sub2api-branch-deploy/$SHA"
mkdir -p "$base"
cd "$base"
git clone --single-branch -b main ssh://git@gh-sub2api-hk-src/dude1wudv/sub2api-hk-src.git source
cd source
test "$(git rev-parse HEAD)" = "$SHA"
git checkout --detach "$SHA"
git submodule update --init -- chat-demo
flock -n /var/lib/cloud-maintenance/worker.lock python3 -B deploy/branch_site/release.py "$SHA"
```

- 分站 Compose、配置、上传、日志、PostgreSQL、Redis 在 `/opt/sub2api-branch`，端口仅监听本地 18080。两个分站开关必须一致。主站保持缺省配置。分站上游主机白名单初始只允许 HTTPS 主站地址，新增供应商时按需扩展。
- 先检查 396 份迁移的源码与落库校验和，再以原协议创建供货绑定。首次仅处理有调度账号且站长可绑定的普通公开组。预检发现其他类型或受限组时停下逐一核查。数据库中只有分站销售配置和新上游，主站密钥服务保留个人权限和限额。上游成本倍率以公开价初始化，个人折扣由主站实际结算。每次调用与各分组共用站长余额。
- 本地 API 验证两位管理员、公开注册配置与四类历史空页。分站应用、Caddy 和公网分别校验静态资源和健康。验收文件、分站数据库备份、旧 Caddy 配置存于同级 audit 目录，禁止外传。站长交接密码仅存于 `/etc/sub2api-branch/operator-password`，仅限站点负责人读取并私下交接。首登应立即改密。
- 供货明文中间状态只暂存于 root 私有文件，初始化成功后清除。初始化中断时保留现场，检查 supply.pending、两端映射和禁用状态，已禁用的供货 Key 不自动恢复。交付后凭据依赖独立的分站静态加密密钥，受控备份必须包含该密钥及 JWT 和 TOTP 配置。
- 首次发布失败时仅撤回本次新增路由并暂停未交付的新 Key。保留原数据，核对主站和分站状态。升级核对全部历史校验和，仅允许追加已固定校验和的 253 号 8K 可空价格列。仅切换分站 app，出错恢复旧镜像与 Compose，已添加的列保留。数据库和卷恢复需要另行明确授权。升级不再执行定价、发 Key 和建用户。
- 客户迁移需单独授权，见 [历史预检与导入](HISTORY.md)。本发布入口不执行客户迁移或删除。
