import { expect, test } from "vitest";
import { deviceRedirect } from "./DeviceWorkspace";
test.each([
  ["/stores/store-id/devices", "/devices"],
  ["/stores/store-id/pairing", "/devices"],
  ["/stores/store-id/devices/device-id", "/devices/store-id/device-id"],
])("redirects legacy %s to %s", (from, to) =>
  expect(deviceRedirect(from)).toBe(to),
);
test("does not redirect an unrelated store route", () =>
  expect(deviceRedirect("/stores/store-id/edit")).toBeUndefined());
