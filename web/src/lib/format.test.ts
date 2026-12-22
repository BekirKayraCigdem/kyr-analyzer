import { describe, expect, it } from "vitest";
import { formatBytes, formatCount, formatDateTime, formatTick, formatGB, formatRate, formatTime } from "./format";

describe("formatBytes", () => {
  it("biçimlendirir", () => {
    expect(formatBytes(0)).toBe("0 B");
    expect(formatBytes(1536)).toBe("1,5 KB");
    expect(formatBytes(9_400_000)).toBe("9,0 MB");
    expect(formatBytes(5e12)).toBe("4,5 TB");
  });
  it("birimden önce düz boşluk kullanır", () => {
    expect(formatBytes(1536)).not.toMatch(/[  ]/);
  });
});

describe("formatGB", () => {
  it("ondalık GB (1e9) kullanır: disk sınırıyla aynı birim", () => {
    expect(formatGB(100e9)).toBe("100,0 GB");
    expect(formatGB(1e12)).toBe("1.000,0 GB");
    expect(formatGB(1_550_000_000)).toBe("1,6 GB");
    expect(formatGB(0)).toBe("0,0 GB");
    expect(formatGB(100e9)).not.toMatch(/[\u00a0\u202f]/);
  });
});

describe("formatTick", () => {
  it("gereksiz ondalığı atar ve bölünmez", () => {
    expect(formatTick(160_000)).toBe("160\u00a0bin");
    expect(formatTick(1500)).toBe("1,5\u00a0bin");
    expect(formatTick(0)).toBe("0");
  });
});

describe("formatCount", () => {
  it("kısaltır", () => {
    expect(formatCount(999)).toBe("999");
    expect(formatCount(1234)).toBe("1,2 bin");
    expect(formatCount(16633)).toBe("16,6 bin");
    expect(formatCount(3_400_000)).toBe("3,4 Mn");
    expect(formatCount(2_100_000_000)).toBe("2,1 Mr");
  });
});

describe("birim sınırında yuvarlama", () => {
  it("formatCount bir üst birime geçer", () => {
    expect(formatCount(999_999)).toBe("1,0 Mn");
    expect(formatCount(999_999_999)).toBe("1,0 Mr");
    expect(formatCount(999.6)).toBe("1,0 bin");
  });
  it("formatBytes bir üst birime geçer", () => {
    expect(formatBytes(1_048_575)).toBe("1,0 MB");
    expect(formatBytes(1_073_741_823)).toBe("1,0 GB");
  });
});

describe("formatRate", () => {
  it("2 ondalık", () => {
    expect(formatRate(1.5)).toBe("1,50");
    expect(formatRate(0)).toBe("0,00");
  });
});

describe("formatTime", () => {
  const t = new Date(2026, 11, 9, 14, 5).getTime();
  it("saat:dakika", () => {
    expect(formatTime(t)).toBe("14:05");
    expect(formatTime(t, 3_600_000)).toBe("14:05");
  });
  it("aralık 1 günden uzunsa saatlik adımda da tarih içerir", () => {
    const week = 7 * 86_400_000;
    expect(formatTime(t, 3_600_000, week)).toBe("09.12 14:05");
    expect(formatTime(t, 21_600_000, 30 * 86_400_000)).toBe("09.12 14:05");
    expect(formatTime(t, 60_000, 86_400_000)).toBe("14:05");
  });
  it("gün adımında tarih", () => {
    expect(formatTime(t, 86_400_000)).toBe("09.12.2026");
  });
});

describe("formatDateTime", () => {
  it("tarih ve saniyeyi gösterir", () => {
    expect(formatDateTime(new Date(2026, 11, 9, 14, 5, 9).getTime())).toBe("09.12.2026 14:05:09");
  });
});
