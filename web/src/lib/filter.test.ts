import { describe, expect, it } from "vitest";
import { filterToApiParams, filterToSearch, parseFilter } from "./filter";

const now = 1_800_000_000_000;
const DAY = 86_400_000;
const q = (s: string) => new URLSearchParams(s);

describe("parseFilter", () => {
  it("range=7d", () => {
    const f = parseFilter(q("range=7d"), now);
    expect(f).toEqual({ range: "7d", from: now - 7 * DAY, to: now, devids: [] });
  });
  it("mutlak aralık", () => {
    const f = parseFilter(q("from=1000&to=2000"), now);
    expect(f).toEqual({ from: 1000, to: 2000, devids: [] });
  });
  it("731 günden uzun mutlak aralık 24h'e düşer", () => {
    const f = parseFilter(q(`from=0&to=${now}`), now);
    expect(f.range).toBe("24h");
  });
  it.each(["range=abc", "from=5&to=3", "from=x&to=9", "from=5", "from=5&to=5", ""])(
    "bozuk %j -> 24h",
    (s) => {
      const f = parseFilter(q(s), now);
      expect(f).toEqual({ range: "24h", from: now - DAY, to: now, devids: [] });
    },
  );
  it("devid tekrarlanır", () => {
    expect(parseFilter(q("devid=a&devid=b"), now).devids).toEqual(["a", "b"]);
  });
});

describe("dönüşümler", () => {
  it("göreli aralık URL'de range olur, API'de from/to", () => {
    const f = parseFilter(q("range=1h&devid=a&devid=b"), now);
    expect(filterToSearch(f).toString()).toBe("range=1h&devid=a&devid=b");
    const api = filterToApiParams(f);
    expect(api.get("from")).toBe(String(now - 3_600_000));
    expect(api.get("to")).toBe(String(now));
    expect(api.getAll("devid")).toEqual(["a", "b"]);
  });
  it("mutlak aralık URL'de from/to olur", () => {
    const f = parseFilter(q("from=1000&to=2000"), now);
    expect(filterToSearch(f).toString()).toBe("from=1000&to=2000");
  });
  it("gidiş dönüş", () => {
    const f = parseFilter(q("from=10&to=20&devid=x"), now);
    expect(parseFilter(filterToSearch(f), now)).toEqual(f);
  });
});
