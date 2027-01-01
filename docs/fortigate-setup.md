# FortiGate syslog yapılandırması

Collector, FortiGate'ten syslog'u üç porttan kabul eder (sunucu tarafı, `.env` ile değiştirilebilir):

| Mod | Port | Not |
|---|---|---|
| UDP | 514 | Basit; kayıp olabilir |
| TCP | 514 | Düz TCP |
| TCP reliable | 601 | **Önerilen**: bağlantı yönelimli, kayıp riski düşük |

Aşağıdaki örneklerde collector'ın çalıştığı sunucunun adresi `192.0.2.10` olarak verilmiştir; kendi adresinizle değiştirin.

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
    set server "192.0.2.10"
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
    set server "192.0.2.10"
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

## Web kullanımı için

Web kullanımı sayfası web filtresi loglarını ister. İzin verilen ziyaretlerin de yazılması için:

```
config webfilter profile
    edit "default"
        set log-all-url enable
        set extended-log enable
    next
end
config firewall policy
    edit <POLICY_ID>
        set utm-status enable
        set ssl-ssh-profile "certificate-inspection"
        set webfilter-profile "default"
        set logtraffic all
    next
end
```

`<POLICY_ID>` kullanıcıların internete çıktığı kuraldır. Bu ayar log sayısını belirgin biçimde artırır. Kullanıcı adları için FortiGate'te FSSO ya da başka bir kimlik doğrulama kurulu olmalıdır.

## Engel listeleri (External Connector)

1. Panelde **Engelleme → FortiGate bağlantısı** bölümünden liste parolası üretin. Parola bir kez gösterilir, hazır komutlara eklenir.
2. Komutları FortiGate CLI'ye yapıştırın: `KYR-Public`, `KYR-Local` ve `KYR-Domains` bağlayıcıları oluşur. FortiGate listeleri dakikada bir okur.
3. Engel kurallarını ekleyin (`KYR-Block-In`, `KYR-Block-Out`, `KYR-Block-Local`) ve kural listesinin **en üstüne** taşıyın. Altta kalan kural, üstteki izin kuralı yüzünden çalışmaz.
4. FortiGate'in kendisine gelen istekleri (yönetim, VPN) de engellemek için local-in kuralını ekleyin (FortiOS 7.2.4 / 7.4.0 ve üstü).
5. Panelde listenin son okunma zamanının güncellendiğini denetleyin.

Sunucuya ulaşılamazsa FortiGate elindeki son listeyi kullanmayı sürdürür. Kaynaklar: [Threat feeds](https://docs.fortinet.com/document/fortigate/7.6.4/administration-guide/9463/threat-feeds), [local-in policy](https://community.fortinet.com/fortigate-3/technical-tip-use-an-external-connector-ip-address-threat-feed-in-local-in-policy-129651).

## Doğrulama

```
make ch Q="SELECT * FROM devices FINAL"
make ch Q="SELECT count(), max(ts) FROM logs"
make ch Q="SELECT * FROM collector_stats ORDER BY ts DESC LIMIT 3"
```
