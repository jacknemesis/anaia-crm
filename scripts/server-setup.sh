#!/usr/bin/env bash
# Prepara la VM de producción (Ubuntu 24.04): Docker, secretos en /opt/anaia y Jenkins.
# Idempotente: se puede correr de nuevo sin perder datos ni contraseñas.
# Uso (en el servidor): sudo bash server-setup.sh
set -euo pipefail
export DEBIAN_FRONTEND=noninteractive

if ! command -v docker >/dev/null; then
  apt-get update -q
  apt-get install -y -q ca-certificates curl git
  install -m 0755 -d /etc/apt/keyrings
  curl -fsSL https://download.docker.com/linux/ubuntu/gpg -o /etc/apt/keyrings/docker.asc
  echo "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/docker.asc] https://download.docker.com/linux/ubuntu $(. /etc/os-release && echo "$VERSION_CODENAME") stable" > /etc/apt/sources.list.d/docker.list
  apt-get update -q
  apt-get install -y -q docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
fi

# 2 GB de swap: Jenkins + MySQL + build de Go en 4 GB de RAM.
if ! swapon --show | grep -q /swapfile; then
  fallocate -l 2G /swapfile && chmod 600 /swapfile && mkswap /swapfile >/dev/null && swapon /swapfile
  grep -q /swapfile /etc/fstab || echo '/swapfile none swap sw 0 0' >> /etc/fstab
fi

install -d -m 0750 /opt/anaia
gen() { openssl rand -base64 30 | tr -dc 'A-Za-z0-9' | head -c 28; }
# umask 077 solo en un subshell: si se queda activo, el checkout de abajo
# sale ilegible para el usuario jenkins de la imagen.
if [ ! -f /opt/anaia/.env ]; then
  (umask 077; cat > /opt/anaia/.env <<EOF
MYSQL_ROOT_PASSWORD=$(gen)
MYSQL_PASSWORD=$(gen)
ANAIA_PIN_INICIAL=$(shuf -i 100000-999999 -n 1)
ANAIA_COOKIE_SECURE=true
ANAIA_PORT=80
EOF
  )
fi
if [ ! -f /opt/anaia/jenkins.env ]; then
  (umask 077; echo "JENKINS_ADMIN_PASSWORD=$(gen)" > /opt/anaia/jenkins.env)
fi

# Jenkins usa el Docker del host; necesita el GID del socket para poder usarlo.
DOCKER_GID=$(stat -c %g /var/run/docker.sock)
chgrp "$DOCKER_GID" /opt/anaia /opt/anaia/.env && chmod 0640 /opt/anaia/.env

SRC=/opt/anaia/src
if [ -d "$SRC/.git" ]; then git -C "$SRC" pull -q; else git clone -q https://github.com/jacknemesis/anaia-crm.git "$SRC"; fi
chmod -R u=rwX,go=rX "$SRC"   # repara checkouts hechos con la umask vieja

docker build -q -t anaia-jenkins "$SRC/deploy/jenkins" >/dev/null
docker rm -f jenkins >/dev/null 2>&1 || true
docker run -d --name jenkins --restart unless-stopped --network host \
  --group-add "$DOCKER_GID" \
  --env-file /opt/anaia/jenkins.env \
  -v jenkins_home:/var/jenkins_home \
  -v /var/run/docker.sock:/var/run/docker.sock \
  -v /opt/anaia/.env:/opt/anaia/.env:ro \
  anaia-jenkins >/dev/null

echo "Jenkins arrancando en 127.0.0.1:8090 (usuario admin, clave en /opt/anaia/jenkins.env)"
