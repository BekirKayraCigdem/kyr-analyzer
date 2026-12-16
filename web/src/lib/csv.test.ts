import { toCsv } from "./csv";

describe("toCsv", () => {
  it("başlık satırı + satırlar; virgül, tırnak ve satır sonu kaçışlanır", () => {
    const out = toCsv(["ts", "msg", "n"], [
      { ts: 1_765_289_109_000, msg: 'a,"b"', n: 3 },
      { ts: 0, msg: "x\ny", n: null },
    ]);
    const lines = out.replace(/^﻿/, "").split("\r\n");
    expect(lines[0]).toBe("ts,msg,n");
    expect(lines[1]).toBe('1765289109000,"a,""b""",3');
    expect(lines[2]).toBe('0,"x\ny",');
  });

  it("formül enjeksiyonuna karşı = + - @ ile başlayan metinler ön eklenir", () => {
    const out = toCsv(["m"], [{ m: "=1+1" }, { m: "@x" }, { m: "-5" }]).replace(/^﻿/, "");
    expect(out.split("\r\n").slice(1)).toEqual(["'=1+1", "'@x", "-5"]);
  });
});
