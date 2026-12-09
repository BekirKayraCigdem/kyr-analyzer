import { describe, expect, it } from "vitest";
import { DEFAULT_COLUMNS, FILTER_FIELDS, LOG_COLUMNS, logQueryToApiParams, logQueryToSearch, parseLogQuery } from "./logQuery";

describe("logQuery", () => {
  it("gidiş-dönüş", () => {
    const qs = "f=srcip:10.0.0.1&f=action!:deny&q=foo&cols=srcip,dstip";
    const st = parseLogQuery(new URLSearchParams(qs));
    expect(st).toEqual({
      filters: [
        { field: "srcip", op: "eq", value: "10.0.0.1" },
        { field: "action", op: "ne", value: "deny" },
      ],
      q: "foo",
      cols: ["srcip", "dstip"],
    });
    expect(logQueryToSearch(st, new URLSearchParams()).toString()).toBe(
      "f=srcip%3A10.0.0.1&f=action%21%3Adeny&q=foo&cols=srcip%2Cdstip",
    );
  });
  it("bozuk f atlanır", () => {
    const st = parseLogQuery(new URLSearchParams("f=nocolon&f=:x&f=srcip:&f=bogus:1&f=srcip:ff::1"));
    expect(st.filters).toEqual([{ field: "srcip", op: "eq", value: "ff::1" }]);
  });
  it("bilinmeyen sütun atlanır", () => {
    expect(parseLogQuery(new URLSearchParams("cols=srcip,zzz")).cols).toEqual(["srcip"]);
  });
  it("global parametreleri korur, eski f/q/cols'u siler", () => {
    const base = new URLSearchParams("range=7d&devid=A&f=old:1&q=old&cols=ts");
    const p = logQueryToSearch({ filters: [], q: "", cols: [] }, base);
    expect(p.toString()).toBe("range=7d&devid=A");
  });
  it("API parametreleri", () => {
    const g = new URLSearchParams("from=1&to=2&devid=A");
    const p = logQueryToApiParams(
      { filters: [{ field: "action", op: "ne", value: "deny" }], q: "x", cols: [] },
      g,
    );
    expect(p.get("from")).toBe("1");
    expect(p.get("to")).toBe("2");
    expect(p.getAll("devid")).toEqual(["A"]);
    expect(p.getAll("f")).toEqual(["action!:deny"]);
    expect(p.get("q")).toBe("x");
    expect(p.has("columns")).toBe(false);
    expect(logQueryToApiParams({ filters: [], q: "", cols: ["srcip", "dstip"] }, g).get("columns")).toBe("srcip,dstip");
  });
  it("listeler tutarlı", () => {
    expect(FILTER_FIELDS).toHaveLength(33);
    expect(LOG_COLUMNS).toContain("ts");
    for (const c of DEFAULT_COLUMNS) expect(LOG_COLUMNS).toContain(c);
  });
});
