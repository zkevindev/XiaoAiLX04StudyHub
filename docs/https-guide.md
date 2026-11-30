# LX04 StudyHub 自动 HTTPS 部署指南

为了保护家长登录密码、设备令牌和孩子学习记录，并让手机浏览器支持原生剪贴板与「添加到主屏幕」，公网或跨设备访问时应通过 Caddy 提供 HTTPS。不要在公网直接开放 Go 的 8765 端口。

## 使用前检查

- 后端已运行，并能通过 `http://127.0.0.1:8765/healthz` 访问。
- 已设置独立的 `DEVICE_TOKEN`，音箱使用相同令牌。
- 云主机安全组和防火墙只开放必要的 TCP 80、443 端口。
- 自动脚本适用于使用 apt 和 systemd 的 Ubuntu / Debian。

> **已有 Caddy 站点时请勿直接运行自动脚本。** `scripts/setup_https.sh` 会安装 Caddy（如缺失），并覆盖 `/etc/caddy/Caddyfile`。请先备份现有配置，再手动合并 `deploy/Caddyfile.example`，然后执行 `caddy validate` 和 `systemctl reload caddy`。

## 方案 A：使用自己的域名（推荐）

1. 在域名 DNS 后台添加 A 记录，将 `study.example.com` 替换为你的域名并指向服务器公网 IP。
2. 确认 DNS 已生效，且公网 TCP 80、443 可到达 Caddy。
3. 在服务器上运行：

   ```bash
   sudo bash scripts/setup_https.sh study.example.com
   ```

4. Caddy 自动申请并续期 Let's Encrypt 证书，同时支持 WebSocket 和 APK/PDF 上传。完成后访问：

   ```text
   https://study.example.com/admin/
   ```

## 方案 B：暂时没有自己的域名

可使用 sslip.io 的泛解析。以下 `203.0.113.10` 是文档保留地址，必须替换为你的实际公网 IP：

```bash
sudo bash scripts/setup_https.sh 203.0.113.10.sslip.io
```

该方式依赖第三方 DNS 服务。公网 IP 变化后域名指向也会变化，长期或家庭生产使用仍推荐自己的域名。

## 已有 Caddy 时手动合并

把 `deploy/Caddyfile.example` 中的站点块合并到现有 Caddyfile，并替换域名：

```caddyfile
study.example.com {
    encode gzip zstd

    reverse_proxy 127.0.0.1:8765 {
        header_up X-Real-IP {remote_host}
        header_up X-Forwarded-For {remote_host}
        header_up X-Forwarded-Proto {scheme}
    }
}
```

校验并重载：

```bash
sudo caddy validate --config /etc/caddy/Caddyfile
sudo systemctl reload caddy
curl -I https://study.example.com/admin/
```

## 更新音箱与 Octop 地址

- **LX04 音箱**：进入「家长 → 服务器地址」，填写 `https://study.example.com`，无需带 `:8765`。
- **Octop 微信机器人**：打开 HTTPS 家长后台 →「家长设置 → 微信与日报」，重新生成或复制接入指令发给自己的 Octop 实例。接入指令含机器人令牌，不要发到群聊或公开位置。
- **后端监听**：继续保持 `127.0.0.1:8765`，由同机 Caddy 对外终结 HTTPS；不要为了反代额外把 Go 暴露到公网。
