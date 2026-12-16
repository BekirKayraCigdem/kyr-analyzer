// ISO 3166-1 alpha-2 -> sayısal kod. world-atlas (110m) ülke kimlikleri sayısaldır; veri ise alpha-2 kullanır.
export const ALPHA2_TO_NUMERIC: Record<string, string> = {
  AF: "004", AL: "008", DZ: "012", AS: "016", AD: "020", AO: "024", AG: "028", AZ: "031", AR: "032", AU: "036",
  AT: "040", BS: "044", BH: "048", BD: "050", AM: "051", BB: "052", BE: "056", BM: "060", BT: "064", BO: "068",
  BA: "070", BW: "072", BR: "076", BZ: "084", SB: "090", BN: "096", BG: "100", MM: "104", BI: "108", BY: "112",
  KH: "116", CM: "120", CA: "124", CV: "132", KY: "136", CF: "140", LK: "144", TD: "148", CL: "152", CN: "156",
  TW: "158", CO: "170", KM: "174", CG: "178", CD: "180", CR: "188", HR: "191", CU: "192", CY: "196", CZ: "203",
  BJ: "204", DK: "208", DM: "212", DO: "214", EC: "218", SV: "222", GQ: "226", ET: "231", ER: "232", EE: "233",
  FO: "234", FK: "238", FJ: "242", FI: "246", FR: "250", GF: "254", PF: "258", DJ: "262", GA: "266", GE: "268",
  GM: "270", PS: "275", DE: "276", GH: "288", GI: "292", KI: "296", GR: "300", GL: "304", GD: "308", GP: "312",
  GU: "316", GT: "320", GN: "324", GY: "328", HT: "332", VA: "336", HN: "340", HK: "344", HU: "348", IS: "352",
  IN: "356", ID: "360", IR: "364", IQ: "368", IE: "372", IL: "376", IT: "380", CI: "384", JM: "388", JP: "392",
  KZ: "398", JO: "400", KE: "404", KP: "408", KR: "410", KW: "414", KG: "417", LA: "418", LB: "422", LS: "426",
  LV: "428", LR: "430", LY: "434", LI: "438", LT: "440", LU: "442", MO: "446", MG: "450", MW: "454", MY: "458",
  MV: "462", ML: "466", MT: "470", MQ: "474", MR: "478", MU: "480", MX: "484", MC: "492", MN: "496", MD: "498",
  ME: "499", MS: "500", MA: "504", MZ: "508", OM: "512", NA: "516", NR: "520", NP: "524", NL: "528", CW: "531",
  AW: "533", SX: "534", NC: "540", VU: "548", NZ: "554", NI: "558", NE: "562", NG: "566", NU: "570", NF: "574",
  NO: "578", MP: "580", FM: "583", MH: "584", PW: "585", PK: "586", PA: "591", PG: "598", PY: "600", PE: "604",
  PH: "608", PL: "616", PT: "620", GW: "624", TL: "626", PR: "630", QA: "634", RE: "638", RO: "642", RU: "643",
  RW: "646", SH: "654", KN: "659", AI: "660", LC: "662", PM: "666", VC: "670", SM: "674", ST: "678", SA: "682",
  SN: "686", RS: "688", SC: "690", SL: "694", SG: "702", SK: "703", VN: "704", SI: "705", SO: "706", ZA: "710",
  ZW: "716", ES: "724", SS: "728", SD: "729", EH: "732", SR: "740", SZ: "748", SE: "752", CH: "756", SY: "760",
  TJ: "762", TH: "764", TG: "768", TK: "772", TO: "776", TT: "780", AE: "784", TN: "788", TR: "792", TM: "795",
  TC: "796", TV: "798", UG: "800", UA: "804", MK: "807", EG: "818", GB: "826", GG: "831", JE: "832", IM: "833",
  TZ: "834", US: "840", VI: "850", BF: "854", UY: "858", UZ: "860", VE: "862", WF: "876", WS: "882", YE: "887",
  ZM: "894", XK: "-99",
};

// Çok parçalı ülkelerde (uzak toprak/ada) geoCentroid yanıltıcı olur; [boylam, enlem] ile sabitlenir.
export const CENTROID_OVERRIDES: Record<string, [number, number]> = {
  US: [-98, 39],
  FR: [2.5, 46.5],
  RU: [95, 61],
  NO: [9, 61],
  NL: [5.5, 52.2],
  CL: [-71, -33],
  CA: [-100, 58],
  DK: [10, 56],
  NZ: [172, -41],
  ID: [114, -2],
  MY: [109, 3.5],
  GB: [-2, 54],
  PT: [-8, 39.5],
  ES: [-3.5, 40],
  EC: [-78.5, -1.5],
  FJ: [178, -17.8],
  CN: [103, 35],
};

export function numericOf(cc: string): string | undefined {
  return ALPHA2_TO_NUMERIC[cc.toUpperCase()];
}
