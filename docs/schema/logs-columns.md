# Canonical `logs` column list (Ruling R9) — model.Log field → column (type)
Ts→ts DateTime64(3,'UTC') | ReceivedAt→received_at DateTime64(3,'UTC')
DevID→devid LC | DevName→devname LC | VD→vd LC | LogID→logid LC | Type→type LC | Subtype→subtype LC | Level→level LC | Action→action LC
PolicyID→policyid UInt32 | PolicyName→policyname LC | PolUUID→poluuid String | Service→service LC
SrcIntf→srcintf LC | DstIntf→dstintf LC | SrcIntfRole→srcintfrole LC | DstIntfRole→dstintfrole LC
SrcCountry→srccountry LC | DstCountry→dstcountry LC | App→app LC | AppCat→appcat LC
User→user String | Hostname→hostname String | URL→url String | Attack→attack String | Severity→severity LC | Virus→virus String
CRScore→crscore UInt32 | CRAction→craction UInt32 (0006) | CRLevel→crlevel LC | Msg→msg String | TranDisp→trandisp LC (0006)
SrcIP→srcip IPv6 | DstIP→dstip IPv6 | TransIP→transip IPv6 | SourceIP→source_ip IPv6
SrcPort→srcport UInt16 | DstPort→dstport UInt16 | TransPort→trans_port UInt16 (FortiGate NAT port) | Proto→proto UInt8
SentByte→sentbyte UInt64 | RcvdByte→rcvdbyte UInt64 | SentPkt→sentpkt UInt64 | RcvdPkt→rcvdpkt UInt64 | SessionID→sessionid UInt64 | Duration→duration UInt32
SentDelta→sentdelta UInt64 (0006) | RcvdDelta→rcvddelta UInt64 (0006) — bytes attributable to this line: FortiGate sentdelta/rcvddelta if present, else sentbyte/rcvdbyte. Rollups sum these (as sent_bytes/rcvd_bytes).
Transport→transport LC (syslog transport "udp"/"tcp") | Extra→extra Map(String,String) | Raw→raw String
(LC = LowCardinality(String)). Codecs: ts/received_at CODEC(DoubleDelta, ZSTD(3)); all others CODEC(ZSTD(3)).

Migration 0006 adds the four columns with DEFAULT expressions derived from `extra` (pre-0006 rows read correctly without rewrite):
sentdelta DEFAULT ifNull(toUInt64OrNull(extra['sentdelta']), sentbyte) | rcvddelta likewise | trandisp DEFAULT extra['trandisp'] | craction DEFAULT toUInt32OrZero(extra['craction']).
Writer insert order (insertLogsSQL): ... sessionid, duration, sentdelta, rcvddelta, trandisp, craction, transport, extra, raw.
