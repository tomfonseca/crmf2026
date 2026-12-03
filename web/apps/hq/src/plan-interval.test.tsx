import { expect, test } from "vitest";
import { fireEvent, render, screen, cleanup } from "@testing-library/react";
import { intervalFields, intervalSeconds, syncLabel } from "./plan-interval";
import { PlanFields } from "./PlanPresentation";

test.each([
  ["10", "seconds", 10],
  ["30", "seconds", 30],
  ["5", "minutes", 300],
  ["1", "hours", 3600],
  ["0.5", "minutes", 30],
  ["24", "hours", 86400],
])("converts %s %s to seconds", (value, unit, expected) => {
  expect(intervalSeconds(value, unit)).toBe(expected);
});
test.each([10, 30, 31, 300, 3600, 86400, 86401])(
  "preserves unchanged %s exactly",
  (seconds) => {
    const { value, unit } = intervalFields(seconds);
    expect(intervalSeconds(value, unit, seconds)).toBe(seconds);
  },
);
test("a unit-only change is not treated as unchanged", () => {
  expect(intervalSeconds("30", "minutes", 30)).toBe(1800);
});
test.each([
  ["", "seconds"],
  ["NaN", "seconds"],
  ["0.1", "seconds"],
  ["1", "days"],
  ["0", "seconds"],
])("rejects invalid conversion %s %s", (value, unit) => {
  expect(() => intervalSeconds(value, unit)).toThrow();
});
test.each([
  [10, "10 s"],
  [30, "30 s"],
  [300, "5 min"],
  [3600, "1 h"],
])("labels %s", (seconds, label) => {
  expect(syncLabel(Number(seconds))).toBe(label);
});
test("shows a non-blocking realtime hint and history max", () => {
  render(
    <PlanFields
      unlimitedStores
      unlimitedUsers
      setUnlimitedStores={() => {}}
      setUnlimitedUsers={() => {}}
    />,
  );
  fireEvent.change(screen.getByLabelText("Unidade do intervalo"), {
    target: { value: "seconds" },
  });
  fireEvent.change(screen.getByLabelText("Intervalo de sincronização"), {
    target: { value: "30" },
  });
  expect(screen.getByRole("status").textContent).toContain("realtime");
  expect(screen.getByLabelText("Histórico (meses)").getAttribute("max")).toBe(
    "12",
  );
  fireEvent.click(screen.getByLabelText("realtime"));
  expect(screen.queryByRole("status")).toBeNull();
  cleanup();
});
