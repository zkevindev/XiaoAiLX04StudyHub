#!/usr/bin/env bash
set -euo pipefail

# 一键为 LX04 StudyHub 配置 Caddy 自动 HTTPS 反向代理（Ubuntu / Debian）
# 用法：
#   sudo bash scripts/setup_https.sh study.example.com
#   或零域名（利用 sslip.io 免费泛解析）：
#   sudo bash scripts/setup_https.sh 203.0.113.10.sslip.io

DOMAIN="${1:-}"
UPSTREAM="${2:-127.0.0.1:8765}"

if [[ -z "$DOMAIN" ]]; then
  echo "用法: sudo bash $0 <域名或 IP.sslip.io> [后端地址，默认 127.0.0.1:8765]"
  exit 1
fi

if ! command -v caddy >/dev/null 2>&1; then
  echo "[1/3] 正在安装 Caddy..."
  apt-get update -y
  apt-get install -y debian-keyring debian-archive-keyring apt-transport-https curl gnupg
  curl -1sLf 'https://dl.cloudsmith.io/public/caddy/stable/gpg.key' | gpg --dearmor -o /usr/share/keyrings/caddy-stable-archive-keyring.gpg
  curl -1sLf 'https://dl.cloudsmith.io/public/caddy/stable/debian.deb.txt' | tee /etc/apt/sources.list.d/caddy-stable.list >/dev/null
  apt-get update -y
  apt-get install -y caddy
else
  echo "[1/3] 已检测到 Caddy: $(caddy version)"
fi

echo "[2/3] 写入 /etc/caddy/Caddyfile (${DOMAIN} -> ${UPSTREAM})..."
cat >/etc/caddy/Caddyfile <<EOF
${DOMAIN} {
    encode gzip zstd
    reverse_proxy ${UPSTREAM} {
        header_up X-Real-IP {remote_host}
        header_up X-Forwarded-For {remote_host}
        header_up X-Forwarded-Proto {scheme}
    }
}
EOF

echo "[3/3] 校验并重启 Caddy 服务..."
caddy validate --config /etc/caddy/Caddyfile
systemctl enable --now caddy
systemctl reload caddy

echo "完成！请确保云主机安全组已放行 80 和 443 端口。"
echo "家长后台地址：https://${DOMAIN}/admin/"
echo "LX04 音箱端与 Octop 地址也可直接填入：https://${DOMAIN}"
