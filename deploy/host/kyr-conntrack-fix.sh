#!/usr/bin/env bash
# kyr-analyzer: Docker'ın yayınladığı syslog portları için bayat conntrack kayıtlarını temizler.
#
# Neden: FortiGate syslog'u UDP'de sabit bir kaynak porttan kesintisiz gönderir. Collector
# konteyneri yeniden oluşturulurken (veya sunucu açılırken) Docker'ın DNAT kuralı birkaç saniye
# yoktur; bu arada gelen paketler için NAT'sız bir conntrack kaydı oluşur. Trafik hiç durmadığı
# için kayıt asla zaman aşımına uğramaz ve paketler konteynere bir daha ulaşmaz.
# Bu betik, cevap tarafı (reply src) host'un kendi IP'si olan — yani DNAT'lanmamış — kayıtları siler.
set -euo pipefail

PORTS="${KYR_SYSLOG_PORTS:-514 601}"

for ip in $(hostname -I); do
  for port in $PORTS; do
    for proto in udp tcp; do
      conntrack -D -p "$proto" --orig-port-dst "$port" --reply-src "$ip" >/dev/null 2>&1 || true
    done
  done
done
