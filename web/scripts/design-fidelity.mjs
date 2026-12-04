// Usage: node web/scripts/design-fidelity.mjs <prototype-directory> [hq-url] [dash-url]
// Local PNGs are never copied into the public repository. Chromium composes the evidence.
import { chromium } from "@playwright/test";
import { readFile, mkdir, writeFile } from "node:fs/promises";
import { resolve, join } from "node:path";
import { fileURLToPath } from "node:url";
const root = resolve(fileURLToPath(new URL("../..", import.meta.url)));
const prototypes = process.argv[2];
if (!prototypes)
  throw new Error("Supply the authorized local docs/design/telas directory");
const hq = process.argv[3] ?? "http://127.0.0.1:5177";
const dash = process.argv[4] ?? "http://127.0.0.1:5175";
const output = join(root, ".tools/design/fidelidade/base");
await mkdir(output, { recursive: true });
const browser = await chromium.launch();
const manifest = [];
const dataUrl = (buffer) =>
  `data:image/png;base64,${buffer.toString("base64")}`;
// Reference crop coordinates refer to the unmodified 1440px-wide supplied PNGs.
const components = [
  ["botao", "Botão", 132, 274],
  ["selo", "Selo de status", 290, 417],
  ["faixa", "Faixa", 434, 784],
  ["campos", "Campos", 800, 1031],
  ["tabela", "Tabela", 1048, 1315],
  ["kpi", "Indicador (KPI)", 1332, 1541],
  ["filtros", "Filtro de período e seletor de lojas", 1557, 1700],
  ["vazio", "Estado vazio", 1717, 1968],
  ["dialogo", "Diálogo, aviso e carregamento", 1985, 2340],
];
async function reference(page, path, width, crop) {
  const bytes = await readFile(join(prototypes, path));
  if (!crop) return bytes;
  await page.setViewportSize({
    width: 1440,
    height: Math.max(1000, crop[1] - crop[0]),
  });
  await page.setContent(
    `<style>body{margin:0}img{position:absolute;left:0;top:-${crop[0]}px;width:1440px}</style><img src="${dataUrl(bytes)}">`,
  );
  await page.locator("img").evaluate((img) => img.decode());
  return page.screenshot({
    clip: { x: 0, y: 0, width: 1440, height: crop[1] - crop[0] },
  });
}
async function compare(page, name, width, source, implemented, note = "") {
  await page.setViewportSize({ width: width * 2, height: 1000 });
  await page.setContent(
    `<style>*{box-sizing:border-box}body{margin:0;background:#eee;color:#404040;font:14px Arial}main{display:grid;grid-template-columns:repeat(2,${width}px);align-items:start}section{min-width:0}h2,p{padding:8px;margin:0;font-size:14px}img{width:100%;display:block}section+section{border-left:1px solid #aaa}</style><main><section><h2>Protótipo aprovado · ${width}px</h2><p>${note || "PNG original; redimensionado proporcionalmente, sem redesenho."}</p><img src="${dataUrl(source)}"></section><section><h2>Implementado · viewport ${width}px</h2><p>Dados sintéticos · V0 · Chromium</p><img src="${dataUrl(implemented)}"></section></main>`,
  );
  await page
    .locator("img")
    .evaluateAll((imgs) => Promise.all(imgs.map((img) => img.decode())));
  const contentHeight = await page
    .locator("main")
    .evaluate((element) => Math.ceil(element.getBoundingClientRect().height));
  await page.setViewportSize({
    width: width * 2,
    height: Math.min(1000, contentHeight),
  });
  const file = `${name}-${width}.png`;
  await page.screenshot({ path: join(output, file), fullPage: true });
  manifest.push({
    file,
    viewport: width,
    reference:
      note ||
      "Original desktop PNG scaled proportionally; not a mobile prototype",
  });
}
try {
  for (const width of [1440, 390]) {
    const page = await browser.newPage({ viewport: { width, height: 1000 } });
    const compose = await browser.newPage();
    const errors = [],
      api = [];
    page.on("pageerror", (error) => errors.push(error.message));
    await page.route("**/v1/**", (route) => {
      api.push(route.request().url());
      return route.abort();
    });
    for (const [number, section, file] of [
      [338, "foundations", "Fundamentos"],
      [339, "components", "Componentes"],
      [340, "states", "Estados"],
    ]) {
      await page.goto(`${hq}/__design?section=${section}`);
      await page
        .getByRole("heading", {
          name:
            section === "states" ? "Catálogo de estados obrigatórios" : file,
          exact: true,
        })
        .waitFor();
      await page.evaluate(() => document.fonts.ready);
      const actual = await page.screenshot({
        path: join(output, `implementado-${number}-${width}.png`),
        fullPage: true,
      });
      const source = await reference(
        compose,
        `05-referencia/${number}-${file}.png`,
        width,
      );
      await compare(compose, `${number}-${section}`, width, source, actual);
      if (section === "components") {
        for (const [slug, title, top, bottom] of components) {
          const panel = page.locator(".panel").filter({
            has: page.getByRole("heading", { name: title, exact: true }),
          });
          const shot = await panel.screenshot();
          const cropped = await reference(
            compose,
            "05-referencia/339-Componentes.png",
            width,
            [top, bottom],
          );
          await compare(
            compose,
            `339-${slug}`,
            width,
            cropped,
            shot,
            "Recorte do 339 original (1440px); no celular, referência proporcional.",
          );
        }
        const chartPanel = await page
          .locator(".panel")
          .filter({
            has: page.getByRole("heading", {
              name: "Abas e gráfico de barras",
              exact: true,
            }),
          })
          .screenshot();
        await compare(
          compose,
          "345-abas-grafico",
          width,
          await reference(
            compose,
            "05-referencia/345-Handoff.png",
            width,
            [319, 607],
          ),
          chartPanel,
          "Regras do 345 para gráfico, abas e filtros; não existe prancheta de gráfico isolada no 339.",
        );
        await page
          .getByRole("button", { name: "Abrir confirmação destrutiva" })
          .click();
        await page.getByRole("dialog", { name: "Excluir plano" }).waitFor();
        const modal = await page.screenshot({ fullPage: false });
        await compare(
          compose,
          "345-dialogo-modal",
          width,
          await reference(
            compose,
            "05-referencia/339-Componentes.png",
            width,
            [1985, 2340],
          ),
          modal,
          "Diálogo do 339; comportamento modal responsivo conforme 345.",
        );
        await page.keyboard.press("Escape");
      }
      await page.getByRole("button", { name: "Usar tema escuro" }).click();
      await page.screenshot({
        path: join(output, `implementado-${number}-dark-${width}.png`),
        fullPage: true,
      });
    }
    for (const [name, url, path] of [
      ["qg", `${hq}/__qg-design`, "02-qg/142-QG-Painel.png"],
      ["dash", `${dash}/meu-desempenho`, "03-dash/227-Dash-Meu.png"],
    ]) {
      await page.goto(url);
      await page.locator(name === "qg" ? ".qg-topbar" : ".topbar").waitFor();
      if (name === "dash") await page.locator(".chart svg").first().waitFor();
      await page.evaluate(() => document.fonts.ready);
      const shot = await page.screenshot({
        path: join(output, `implementado-casca-${name}-${width}.png`),
        fullPage: true,
      });
      try {
        const before = await readFile(
          join(output, `antes-${name}-${width}.png`),
        );
        await compare(
          compose,
          `antes-casca-${name}`,
          width,
          await reference(compose, path, width),
          before,
          "Captura ANTES da V0; comparar somente casca. Original desktop proporcional.",
        );
      } catch (error) {
        if (error.code !== "ENOENT") throw error;
      }
      await compare(
        compose,
        `345-casca-${name}`,
        width,
        await reference(compose, path, width),
        shot,
        "Comparar SOMENTE a casca; conteúdo das telas pertence a V1/V2. Referência desktop proporcional.",
      );
    }
    if (errors.length || api.length)
      throw new Error(JSON.stringify({ errors, api }));
    await page.close();
    await compose.close();
  }
  await writeFile(
    join(output, "manifest.json"),
    JSON.stringify(manifest, null, 2),
  );
  console.log(`${manifest.length} side-by-side comparisons: ${output}`);
} finally {
  await browser.close();
}
