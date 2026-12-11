-- 0013: GeoIP tabloları (DB-IP lite ülke/ASN). Tüm prefix'ler IPv6 biçimindedir:
-- IPv4 a.b.c.d/n -> ::ffff:a.b.c.d/(96+n). Sözlükler (geo_country_dict, geo_asn_dict)
-- şifre içerdiğinden migration'da değil, API açılışında yaratılır (EnsureGeoDicts).
-- Özel ve ayrılmış aralıklar tohum olarak eklenir: XL = özel/yerel, XR = ayrılmış.

CREATE TABLE IF NOT EXISTS geo_country (
    prefix String,
    cc LowCardinality(String)
) ENGINE = MergeTree ORDER BY prefix;

CREATE TABLE IF NOT EXISTS geo_asn (
    prefix String,
    asn UInt32,
    org String
) ENGINE = MergeTree ORDER BY prefix;

INSERT INTO geo_country (prefix, cc) VALUES
    ('::ffff:10.0.0.0/104', 'XL'),
    ('::ffff:172.16.0.0/108', 'XL'),
    ('::ffff:192.168.0.0/112', 'XL'),
    ('::ffff:100.64.0.0/106', 'XL'),
    ('::ffff:127.0.0.0/104', 'XL'),
    ('::ffff:169.254.0.0/112', 'XL'),
    ('fc00::/7', 'XL'),
    ('fe80::/10', 'XL'),
    ('::1/128', 'XL'),
    ('::ffff:0.0.0.0/104', 'XR'),
    ('::ffff:224.0.0.0/100', 'XR'),
    ('::ffff:240.0.0.0/100', 'XR'),
    ('::ffff:192.0.2.0/120', 'XR'),
    ('::ffff:198.51.100.0/120', 'XR'),
    ('::ffff:203.0.113.0/120', 'XR'),
    ('ff00::/8', 'XR'),
    ('2001:db8::/32', 'XR')
