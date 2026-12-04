import { chromium } from "@playwright/test";
import { mkdir } from "node:fs/promises";
const origin = process.env.DEVICE_PREVIEW_ORIGIN ?? "http://127.0.0.1:5193";
const output = process.env.DEVICE_CAPTURE_DIR ?? ".tools/design/f5c";
await mkdir(output, { recursive: true });
const browser = await chromium.launch({ headless: true });
try {
  for (const [size, width, height] of [
    ["desktop", 1440, 1080],
    ["mobile", 390, 844],
  ]) {
    const page = await browser.newPage({ viewport: { width, height } });
    const errors = [];
    page.on("pageerror", (error) => errors.push(error.message));
    for (const screen of ["list", "detail", "new"]) {
      await page.goto(`${origin}/__devices-design?screen=${screen}`);
      if (screen === "list") await page.getByRole("table").waitFor();
      if (screen === "detail")
        await page
          .getByRole("heading", { name: "Sincronização", exact: true })
          .waitFor();
      if (screen === "new") {
        await page
          .getByRole("button", { name: /Loja 0006.*Sem dispositivo/ })
          .click();
        await page
          .getByRole("textbox", { name: "Nome do dispositivo" })
          .fill("Servidor da loja 0030");
      }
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
    await page.close();
  }
} finally {
  await browser.close();
}
console.log(`Six captures saved to ${output}`);
