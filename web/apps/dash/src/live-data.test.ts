import { describe, expect, it } from "vitest";
import {
  compareDecimal,
  goalsCSV,
  moneyText,
  numberText,
  reportNotice,
  validRange,
} from "./live-data";
import { dashReport } from "../../../test/dash-fixtures";
describe("live Dash presentation", () => {
  it("formats exact decimals without adopting demo cents or binary rounding", () => {
    expect(moneyText("0.0050")).toBe("R$\u00a00,01");
    expect(moneyText("-1.2345")).toBe("-R$\u00a01,23");
    expect(moneyText("9999999999.9999")).toBe("R$\u00a010.000.000.000,00");
    expect(numberText("9007199254740993.0000")).toBe("9.007.199.254.740.993");
    expect(moneyText(null)).toBe("Indisponível");
    expect(moneyText("0.0000")).toBe("R$\u00a00,00");
    expect(() => moneyText("NaN")).toThrow();
    expect(
      compareDecimal("9007199254740993.0001", "9007199254740993.0000", false),
    ).toBe(1);
    expect(compareDecimal(null, "0", true)).toBe(1);
  });
  it("distinguishes missing, unvalidated and known-zero data", () => {
    const r = dashReport("2026-01-01", "2026-01-31");
    expect(reportNotice(r)).toContain("não recebemos");
    r.stores[0].status = "unvalidated";
    expect(reportNotice(r)).toContain("não homologados");
    r.stores.forEach((s) => (s.status = "seller_link_missing"));
    expect(reportNotice(r)).toContain("vínculo de vendedor");
  });
  it("checks real calendar dates and the inclusive 366-day bound", () => {
    expect(validRange("2024-01-01", "2024-12-31")).toBe(true);
    expect(validRange("2026-01-01", "2027-01-01")).toBe(true);
    for (const [f, t] of [
      ["2026-02-30", "2026-03-01"],
      ["2026-02-02", "2026-02-01"],
      ["2026-01-01", "2027-01-02"],
    ])
      expect(validRange(f, t)).toBe(false);
  });
  it("exports all authorized filtered rows with BOM, semicolon and formula-safe text", () => {
    const rows = dashReport("2026-01-01", "2026-01-31", undefined, true).goals;
    rows[1].label = "  @SUM(1;2)";
    rows[2].label = 'Quoted "group"';
    rows[0].net = "-1.2345";
    const csv = goalsCSV(rows);
    expect(csv.startsWith("\ufeff")).toBe(true);
    expect(csv.split("\r\n")).toHaveLength(9);
    expect(csv).toContain('"\'=1+1"');
    expect(csv).toContain('"\'  @SUM(1;2)"');
    expect(csv).toContain('"Quoted ""group"""');
    expect(csv).toContain(";-1,2345;");
    expect(csv).toContain("Calendário não homologado");
    expect(csv).not.toContain("Pericles");
    rows[0].net = "=1+1";
    expect(() => goalsCSV(rows)).toThrow();
  });
});
