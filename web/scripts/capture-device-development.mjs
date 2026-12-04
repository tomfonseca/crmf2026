import { chromium } from "@playwright/test";
import { mkdir, readFile } from "node:fs/promises";
const origin = process.env.DEVICE_PREVIEW_ORIGIN ?? "http://127.0.0.1:5193";
const output = process.env.DEVICE_CAPTURE_DIR ?? ".tools/design/f5c";
await mkdir(output, { recursive: true });
const fixture = process.env.DEVICE_CAPTURE_FIXTURE
  ? JSON.parse(await readFile(process.env.DEVICE_CAPTURE_FIXTURE, "utf8"))
  : null;
if (fixture && !process.env.DEVICE_AUTH_STATE)
  throw new Error("Live capture requires an authenticated synthetic session");
const browser = await chromium.launch({ headless: true });
try {
  for (const [size, width, height] of [
    ["desktop", 1440, 1080],
    ["mobile", 390, 844],
  ]) {
    const context = await browser.newContext({
      viewport: { width, height },
      storageState: fixture ? process.env.DEVICE_AUTH_STATE : undefined,
    });
    if (fixture)
      await context.addInitScript(
        (id) => localStorage.setItem("crmf.device.network", id),
        fixture.network,
      );
    const page = await context.newPage();
    const errors = [];
    page.on("pageerror", (error) => errors.push(error.message));
    for (const screen of ["list", "detail", "new"]) {
      const livePath =
        screen === "list"
          ? "/devices"
          : screen === "detail"
            ? `/devices/${fixture?.stores[2]}/${fixture?.active}`
            : `/devices/new?tenant_id=${fixture?.network}&store=${fixture?.stores[4]}`;
      await page.goto(
        fixture
          ? `${origin}${livePath}`
          : `${origin}/__devices-design?screen=${screen}`,
      );
      if (screen === "list") await page.getByRole("table").waitFor();
      if (screen === "detail")
        await page
          .getByRole("heading", { name: "Sincronização", exact: true })
          .waitFor();
      if (screen === "new" && !fixture) {
        await page.getByRole("combobox").focus();
        await page
          .getByRole("option", { name: /Loja 0006.*Sem dispositivo/ })
          .click();
        await page
          .getByRole("textbox", { name: "Nome do dispositivo" })
          .fill("Servidor da loja 0030");
      }
      if (screen === "new" && fixture)
        await page
          .getByRole("textbox", { name: "Nome do dispositivo" })
          .waitFor();
      await page.evaluate(() => document.fonts.ready);
      const sidebarBefore = await page.locator(".qg-sidebar").boundingBox();
      await page.locator(".qg-skip").focus();
      const sidebarAfter = await page.locator(".qg-sidebar").boundingBox();
      if (
        sidebarBefore &&
        sidebarAfter &&
        (sidebarBefore.x !== sidebarAfter.x ||
          sidebarBefore.y !== sidebarAfter.y)
      )
        throw new Error(`Skip link moved sidebar: ${screen} ${size}`);
      if (
        await page
          .locator(".qg-skip")
          .evaluate((e) => getComputedStyle(e).position !== "fixed")
      )
        throw new Error("Skip link must overlay the layout");
      await page.locator(".qg-skip").blur();
      await page.screenshot({
        path: `${output}/${screen}-${size}.png`,
        fullPage: true,
      });
      if (
        await page.evaluate(
          () => document.documentElement.scrollWidth > window.innerWidth,
        )
      )
        throw new Error(`Page overflow: ${screen} ${size}`);
    }
    if (errors.length) throw new Error(errors.join("\n"));
    await context.close();
  }
} finally {
  await browser.close();
}
console.log(`Six captures saved to ${output}`);
