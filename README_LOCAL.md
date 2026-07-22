# iCloud HME 本地部署说明

项目目录：`/Users/joe/Documents/Work/Github/icloud-hme`

## 启动 / 停止 / 重启

```bash
cd /Users/joe/Documents/Work/Github/icloud-hme
./icloud-hme.sh start
./icloud-hme.sh stop
./icloud-hme.sh restart
./icloud-hme.sh status
./icloud-hme.sh logs
./icloud-hme.sh reload
./icloud-hme.sh sync-cookies
```

默认监听：`127.0.0.1:5321`。

启动前会检查端口占用：如果 `5321` 被占用，会自动选择 `5322-5340` 的相近空闲端口，并写入：

- `runtime/icloud-hme.addr`

手动指定端口：

```bash
ADDR=127.0.0.1:5323 ./icloud-hme.sh start
```

## Web 管理界面

启动后打开：

```text
http://127.0.0.1:5321/
```

如果脚本自动选择了其它端口，以 `./icloud-hme.sh status` 输出为准。

Web 界面支持：

- 查看服务状态、数据目录、日志入口
- 同步 `chatgpt-auto-register` 的 iCloud cookies
- 查看账号
- 查看/刷新 Hide My Email 别名
- 创建别名
- 删除、停用、激活别名
- 读取最近邮件

## Cookie 同步

默认读取：

- `/Users/joe/Documents/Work/Github/chatgpt-auto-register/icloud_cookies.json`
- `/Users/joe/Documents/Work/Github/chatgpt-auto-register/config.json`

写入：

- `data/accounts.json`

账号 ID：`acc_chatgpt_auto_register`

命令行同步：

```bash
./icloud-hme.sh sync-cookies
```

Web 同步：打开管理页面后点击「同步 Cookie」。

## API 快速验证

```bash
ADDR=$(cat runtime/icloud-hme.addr 2>/dev/null || echo 127.0.0.1:5321)
curl "http://$ADDR/api/status"
curl "http://$ADDR/api/accounts"
curl "http://$ADDR/api/aliases?account_id=acc_chatgpt_auto_register"
```
