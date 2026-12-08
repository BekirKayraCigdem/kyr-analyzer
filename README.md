# kyr-analyzer

FortiGate syslog analizörü: Go collector syslog'u alır, ClickHouse'a yazar. Docker Compose ile `/opt/kyr-analyzer` altında kalıcı çalışır.

## Kurulum

```
cp .env.example .env        # CLICKHOUSE_PASSWORD'u değiştirin: openssl rand -hex 16
mkdir -p data/{clickhouse,spool,caddy,logs}
make up
make ch Q="SELECT version(), currentDatabase()"
```

## Make hedefleri

`up`, `down`, `logs`, `ps`, `test`, `test-integration`, `ch` (Q boşsa etkileşimli clickhouse-client).

## Dizinler

- `data/` kalıcı veri (git dışı): `clickhouse`, `spool`, `caddy`, `logs`
- `deploy/` servis yapılandırmaları
- `docs/` tasarım ve planlar

`.env` git'e girmez.
