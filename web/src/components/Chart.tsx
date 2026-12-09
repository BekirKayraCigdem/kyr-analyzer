import { useEffect, useRef } from "react";
import * as echarts from "echarts/core";
import { LineChart } from "echarts/charts";
import { GridComponent, LegendComponent, TooltipComponent } from "echarts/components";
import { CanvasRenderer } from "echarts/renderers";
import type { EChartsCoreOption } from "echarts/core";

echarts.use([LineChart, GridComponent, LegendComponent, TooltipComponent, CanvasRenderer]);

export type ChartColors = { accent: string; danger: string; text: string; muted: string; border: string; neutral: string };

function readColors(): ChartColors {
  const cs = getComputedStyle(document.documentElement);
  const v = (n: string) => cs.getPropertyValue(n).trim();
  return { accent: v("--accent"), danger: v("--danger"), text: v("--text"), muted: v("--text-muted"), border: v("--border"), neutral: v("--text-muted") };
}

// echarts'ı init/setOption/dispose ve ResizeObserver ile saran ince bileşen.
// data-theme değişince yeniden init eder; renkler CSS değişkenlerinden okunur.
export function Chart({ option, height = 260 }: { option: (c: ChartColors) => EChartsCoreOption; height?: number }) {
  const el = useRef<HTMLDivElement>(null);
  const optRef = useRef(option);
  optRef.current = option;
  const inst = useRef<echarts.ECharts | null>(null);
  const applied = useRef(option);

  useEffect(() => {
    const node = el.current;
    if (!node) return;
    const init = () => {
      inst.current?.dispose();
      const c = echarts.init(node);
      applied.current = optRef.current;
      c.setOption(optRef.current(readColors()));
      inst.current = c;
    };
    init();
    const ro = new ResizeObserver(() => inst.current?.resize());
    ro.observe(node);
    const mo = new MutationObserver(init);
    mo.observe(document.documentElement, { attributes: true, attributeFilter: ["data-theme"] });
    return () => {
      ro.disconnect();
      mo.disconnect();
      inst.current?.dispose();
      inst.current = null;
    };
  }, []);

  // Veri değişince dispose/init yapılmaz; yalnız setOption (notMerge). İlk çağrı init'te yapıldı.
  useEffect(() => {
    if (applied.current === option) return;
    applied.current = option;
    inst.current?.setOption(option(readColors()), true);
  }, [option]);

  return <div ref={el} style={{ width: "100%", height }} />;
}
