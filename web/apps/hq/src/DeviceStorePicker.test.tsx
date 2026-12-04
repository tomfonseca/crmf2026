import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { DeviceStorePicker, DeviceWizardSteps } from "./DeviceStorePicker";
import type { DeviceOverviewRow } from "./device-sync-client";

const rows: DeviceOverviewRow[] = [
  {
    store: { id: "occupied", name: "Loja ocupada", code: "1" },
    device: { status: "active" },
    sync_state: "ok",
    revoked_count: 0,
    inspection_count: 0,
  },
  {
    store: { id: "available", name: "Loja livre", code: "2" },
    device: { status: "none" },
    sync_state: "none",
    revoked_count: 0,
    inspection_count: 0,
  },
];
function mount(locked = false) {
  const onSelect = vi.fn(),
    onQuery = vi.fn();
  render(
    <DeviceStorePicker
      rows={rows}
      value=""
      query=""
      onQuery={onQuery}
      onSelect={onSelect}
      loading={false}
      failed={false}
      locked={locked}
    />,
  );
  return { onSelect, onQuery, input: screen.getByRole("combobox") };
}
describe("device store combobox", () => {
  it("keeps occupied options visible but non-selectable", () => {
    const { input, onSelect } = mount();
    fireEvent.focus(input);
    const occupied = screen.getByRole("option", { name: /Loja ocupada/ });
    expect(occupied).toHaveAttribute("aria-disabled", "true");
    fireEvent.click(occupied);
    expect(onSelect).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole("option", { name: /Loja livre/ }));
    expect(onSelect).toHaveBeenCalledWith("available");
    expect(input).toHaveAttribute("aria-expanded", "false");
  });
  it("skips occupied options with arrows and selects with Enter", () => {
    const { input, onSelect } = mount();
    fireEvent.focus(input);
    fireEvent.keyDown(input, { key: "ArrowDown" });
    expect(input).toHaveAttribute(
      "aria-activedescendant",
      screen.getByRole("option", { name: /Loja livre/ }).id,
    );
    fireEvent.keyDown(input, { key: "Enter" });
    expect(onSelect).toHaveBeenCalledWith("available");
  });
  it("forwards server-side searches and closes with Escape", () => {
    const { input, onQuery, onSelect } = mount();
    fireEvent.focus(input);
    fireEvent.change(input, { target: { value: "livre" } });
    expect(onQuery).toHaveBeenCalledWith("livre");
    fireEvent.keyDown(input, { key: "Escape" });
    expect(input).toHaveAttribute("aria-expanded", "false");
    expect(onSelect).not.toHaveBeenCalled();
  });
  it("locks selection for replacements", () => {
    expect(mount(true).input).toBeDisabled();
  });
});
it("marks completed steps without changing the current step", () => {
  render(<DeviceWizardSteps step={1} />);
  const items = screen.getAllByRole("listitem");
  expect(items[0]).toHaveClass("is-complete");
  expect(items[0]).toHaveTextContent("✓");
  expect(items[1]).toHaveAttribute("aria-current", "step");
  expect(items[2]).not.toHaveAttribute("aria-current");
});
