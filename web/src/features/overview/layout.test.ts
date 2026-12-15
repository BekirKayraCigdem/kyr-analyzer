import { describe, expect, it } from "vitest";
import {
  addWidget,
  canAdd,
  MAX_WIDGETS,
  CATALOG,
  DEFAULT_LAYOUT,
  moveWidget,
  moveWidgetTo,
  removeWidget,
  resizeWidget,
  sanitizeLayout,
  updateWidget,
} from "./layout";

const ids = (l: { widgets: { id: string }[] }) => l.widgets.map((w) => w.id);

describe("sanitizeLayout", () => {
  it("drops unknown and repairs opts", () => {
    const l = sanitizeLayout({
      v: 1,
      widgets: [
        { id: "a", type: "nope", w: 6 },
        { id: "b", type: "kpis", w: 5 },
        { id: "c", type: "top", w: 6, opts: { dim: "raw", metric: "bytes", limit: 20, extra: 1 } },
        { id: "bad id", type: "kpis", w: 12 },
        { id: "b", type: "events", w: 12 },
      ],
    });
    expect(ids(l)).toEqual(["b", "c"]);
    expect(l.widgets[0].w).toBe(CATALOG.kpis.defaultW);
    expect(l.widgets[1].opts).toEqual({ dim: "srcip", metric: "bytes", limit: 20 });
  });

  it("falls back to default", () => {
    for (const raw of [null, "x", { v: 2 }, { v: 1, widgets: [] }, { v: 1, widgets: [{ id: "a", type: "zz", w: 4 }] }]) {
      expect(sanitizeLayout(raw)).toEqual(DEFAULT_LAYOUT);
    }
  });

  it("keeps a valid layout intact", () => {
    expect(sanitizeLayout(JSON.parse(JSON.stringify(DEFAULT_LAYOUT)))).toEqual(DEFAULT_LAYOUT);
  });
});

describe("operations", () => {
  it("moveWidget swaps neighbours and clamps at the edges", () => {
    const l = moveWidget(DEFAULT_LAYOUT, "d2", -1);
    expect(ids(l).slice(0, 2)).toEqual(["d2", "d1"]);
    expect(ids(moveWidget(DEFAULT_LAYOUT, "d1", -1))).toEqual(ids(DEFAULT_LAYOUT));
    expect(ids(moveWidget(DEFAULT_LAYOUT, "d7", 1))).toEqual(ids(DEFAULT_LAYOUT));
    expect(ids(DEFAULT_LAYOUT)[0]).toBe("d1");
  });

  it("moveWidgetTo moves to an index", () => {
    expect(ids(moveWidgetTo(DEFAULT_LAYOUT, "d1", 3))).toEqual(["d2", "d3", "d4", "d1", "d5", "d6", "d7"]);
    expect(ids(moveWidgetTo(DEFAULT_LAYOUT, "d7", 0))[0]).toBe("d7");
    expect(ids(moveWidgetTo(DEFAULT_LAYOUT, "d1", 99)).at(-1)).toBe("d1");
  });

  it("resizeWidget, removeWidget, updateWidget", () => {
    expect(resizeWidget(DEFAULT_LAYOUT, "d3", 4).widgets[2].w).toBe(4);
    expect(DEFAULT_LAYOUT.widgets[2].w).toBe(6);
    expect(ids(removeWidget(DEFAULT_LAYOUT, "d3"))).not.toContain("d3");
    expect(DEFAULT_LAYOUT.widgets).toHaveLength(7);
    const u = updateWidget(DEFAULT_LAYOUT, "d3", { title: "X", opts: { dim: "app", metric: "logs", limit: 5 } });
    expect(u.widgets[2].title).toBe("X");
    expect(u.widgets[2].opts).toEqual({ dim: "app", metric: "logs", limit: 5 });
    expect(DEFAULT_LAYOUT.widgets[2].title).toBe("Kaynak IP (trafik)");
  });

  it("addWidget appends with defaults and does not mutate", () => {
    const l = addWidget(DEFAULT_LAYOUT, "recent");
    expect(l.widgets).toHaveLength(8);
    expect(DEFAULT_LAYOUT.widgets).toHaveLength(7);
    const w = l.widgets[7];
    expect(w.type).toBe("recent");
    expect(w.w).toBe(CATALOG.recent.defaultW);
    expect(w.opts).toEqual({ limit: 10 });
    expect(w.id).toMatch(/^[A-Za-z0-9_-]{1,32}$/);
  });

  it("addWidget generates unique id", () => {
    let l = DEFAULT_LAYOUT;
    l = addWidget(l, "system");
    l = addWidget(l, "system");
    l = removeWidget(l, l.widgets[7].id);
    l = addWidget(l, "devices");
    l = addWidget(l, "threats");
    expect(new Set(ids(l)).size).toBe(l.widgets.length);
  });
});

describe("DEFAULT_LAYOUT", () => {
  it("matches today's page", () => {
    expect(DEFAULT_LAYOUT.v).toBe(1);
    expect(DEFAULT_LAYOUT.widgets.map((w) => w.type)).toEqual(["kpis", "events", "top", "top", "top", "top", "actions"]);
    expect(ids(DEFAULT_LAYOUT)).toEqual(["d1", "d2", "d3", "d4", "d5", "d6", "d7"]);
    expect(DEFAULT_LAYOUT.widgets.map((w) => w.w)).toEqual([12, 12, 6, 6, 6, 6, 6]);
    expect(DEFAULT_LAYOUT.widgets.slice(2, 6).map((w) => [w.title, w.opts])).toEqual([
      ["Kaynak IP (trafik)", { dim: "srcip", metric: "bytes", limit: 10 }],
      ["Hedef IP (trafik)", { dim: "dstip", metric: "bytes", limit: 10 }],
      ["Uygulama", { dim: "app", metric: "logs", limit: 10 }],
      ["Hedef ülke", { dim: "dstcountry", metric: "logs", limit: 10 }],
    ]);
  });
});

describe("server-validity guards", () => {
  it("addWidget is a no-op at the cap and canAdd is false", () => {
    let l = DEFAULT_LAYOUT;
    while (l.widgets.length < MAX_WIDGETS) {
      expect(canAdd(l)).toBe(true);
      l = addWidget(l, "system");
    }
    expect(l.widgets).toHaveLength(30);
    expect(canAdd(l)).toBe(false);
    expect(addWidget(l, "system")).toBe(l);
  });

  it("updateWidget trims, truncates and clears titles", () => {
    const long = "ç".repeat(70);
    expect([...updateWidget(DEFAULT_LAYOUT, "d3", { title: long }).widgets[2].title!]).toHaveLength(60);
    expect(updateWidget(DEFAULT_LAYOUT, "d3", { title: "  ab  " }).widgets[2].title).toBe("ab");
    expect("title" in updateWidget(DEFAULT_LAYOUT, "d3", { title: "   " }).widgets[2]).toBe(false);
  });

  it("updateWidget keeps the old opt value when the new one is invalid", () => {
    const u = updateWidget(DEFAULT_LAYOUT, "d3", { opts: { dim: "raw", limit: 7, bogus: 1, metric: "logs" } });
    expect(u.widgets[2].opts).toEqual({ dim: "srcip", metric: "logs", limit: 10 });
  });

  it("updateWidget ignores opts on types without opts", () => {
    const u = updateWidget(DEFAULT_LAYOUT, "d1", { opts: { dim: "srcip" } });
    expect(u.widgets[0].opts).toBeUndefined();
  });

  it("sanitizeLayout keeps at most 30 widgets", () => {
    const widgets = Array.from({ length: 35 }, (_, i) => ({ id: `x${i}`, type: "kpis", w: 12 }));
    const l = sanitizeLayout({ v: 1, widgets });
    expect(l.widgets).toHaveLength(30);
    expect(l.widgets[29].id).toBe("x29");
  });
});
