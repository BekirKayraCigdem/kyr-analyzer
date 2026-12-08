# FortiGate syslog yapılandırması

Collector, FortiGate'ten syslog'u üç porttan kabul eder (sunucu tarafı, `.env` ile değiştirilebilir):

| Mod | Port | Not |
|---|---|---|
| UDP | 514 | Basit; kayıp olabilir |
| TCP | 514 | Düz TCP |
| TCP reliable | 601 | **Önerilen**: bağlantı yönelimli, kayıp riski düşük |

Aşağıdaki örneklerde collector'ın çalıştığı sunucunun adresi `10.1.1.181` olarak verilmiştir; kendi adresinizle değiştirin.

## GUI ile

1. **Log & Report > Log Settings** sayfasını açın.
2. **Send Logs to Syslog** seçeneğini etkinleştirin.
3. **IP Address/FQDN** alanına collector sunucusunun adresini girin.
4. Ayrıntılı ayarlar (mod, port, format) GUI'de görünmez; aşağıdaki CLI komutlarıyla yapılır.
5. **Log Settings** altında kaydedilecek log tiplerini (aşağıya bakın) etkinleştirin.

## CLI ile (önerilen: TCP reliable)

```
config log syslogd setting
    set status enable
    set server "10.1.1.181"
    set mode reliable
    set port 601
    set format default
end
```

`format default` kullanın; collector bu biçimi (`key=value` çiftleri) ayrıştırır. CSV veya CEF biçimleri desteklenmez.

## UDP alternatifi

```
config log syslogd setting
    set status enable
    set server "10.1.1.181"
    set mode udp
    set port 514
    set format default
end
```

Not: UDP'de kayıp sayılır ama engellenemez. Collector çekirdek tamponu taşmasından kaynaklanan kayıpları `collector_stats.udp_kernel_drops` sütununda raporlar; yoğun trafikte kayıp bekleniyorsa TCP reliable kullanın.

## Hangi log tipleri açılmalı

```
config log syslogd filter
    set severity information
    set forward-traffic enable
    set local-traffic enable
    set multicast-traffic disable
    set sniffer-traffic disable
    set anomaly enable
    set voip disable
    set dns enable
end
```

Ayrıca güvenlik profillerinde (antivirus, web filter, IPS, application control) log kaydının açık olduğundan emin olun; UTM logları (`type=utm`) ancak profilde `log` etkinse üretilir. Olay logları (`type=event`: sistem, VPN, kullanıcı, yönlendirici) varsayılan olarak gönderilir.

## Doğrulama

```
make ch Q="SELECT * FROM devices FINAL"
make ch Q="SELECT count(), max(ts) FROM logs"
make ch Q="SELECT * FROM collector_stats ORDER BY ts DESC LIMIT 3"
```
