import { render, screen, fireEvent } from "@testing-library/react";
import { expect, test } from "vitest";
import { DeviceHardware } from "./DeviceHardware";
import type { DeviceRegistration } from "./device-setup-client";
test("shows authenticated inventory as operational information, including measured zero free space", () => {
  const device: DeviceRegistration = {
    id: "00000000-0000-7000-8000-000000000001",
    store_id: "00000000-0000-7000-8000-000000000002",
    name: "Servidor sintético",
    status: "active",
    created_at: "2026-11-29T12:00:00Z",
    agent_version: "0.1.0",
    last_contact_at: "2026-11-29T12:01:00Z",
    inventory: {
      schema_version: 1,
      os: {
        name: "Windows sintético",
        version: "10.0.12345",
        architecture: "amd64",
      },
      processor: {
        model: "CPU sintética",
        physical_cores: 4,
        logical_processors: 8,
      },
      memory_bytes: 8 * 1024 ** 3,
      volumes: [
        {
          unit: "C:",
          total_bytes: 100 * 1024 ** 3,
          used_bytes: 100 * 1024 ** 3,
          free_bytes: 0,
        },
      ],
    },
  };
  const { unmount } = render(
    <DeviceHardware device={device} timezone="America/Sao_Paulo" />,
  );
  fireEvent.click(screen.getByText("Inventário do servidor"));
  expect(screen.getByText("8 GiB")).toBeInTheDocument();
  expect(screen.getByText("CPU sintética")).toBeInTheDocument();
  expect(screen.getByText("C:")).toBeInTheDocument();
  expect(screen.getByText("0 B")).toBeInTheDocument();
  expect(screen.getByText(/não confirmam coleta/)).toBeVisible();
  unmount();
  render(
    <DeviceHardware device={device} timezone="America/Sao_Paulo" compact />,
  );
  expect(
    screen.getByText("Windows sintético · 10.0.12345 · amd64"),
  ).toBeVisible();
  expect(screen.getAllByText("8 GiB")[0]).toBeVisible();
  expect(
    screen.getByText("Ver inventário completo do servidor").closest("details"),
  ).not.toHaveAttribute("open");
  expect(screen.getByText(/não confirmam coleta/)).toBeVisible();
});
