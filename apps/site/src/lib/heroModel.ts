import {
  DirectionalLight,
  Group,
  HemisphereLight,
  Mesh,
  MeshStandardMaterial,
  OrthographicCamera,
  PCFShadowMap,
  Scene,
  WebGLRenderer,
} from "three";
import { RoundedBoxGeometry } from "three/addons/geometries/RoundedBoxGeometry.js";

export function showHeroModel(
  host: HTMLElement,
  canvas: HTMLCanvasElement,
  context: WebGL2RenderingContext,
): void {
  const renderer = new WebGLRenderer({ canvas, context, alpha: true, antialias: true });
  renderer.shadowMap.enabled = true;
  renderer.shadowMap.type = PCFShadowMap;

  const scene = new Scene();
  const camera = new OrthographicCamera(-2.45, 2.45, 2.45, -2.45, 0.1, 30);
  camera.position.set(3.2, -3.8, 10);
  camera.lookAt(0, 0, 0);

  const model = new Group();
  scene.add(model);

  const tileGeometry = new RoundedBoxGeometry(1.06, 1.06, 0.42, 3, 0.13);
  const trayGeometry = new RoundedBoxGeometry(3.4, 3.4, 0.22, 3, 0.1);
  const tileMaterial = new MeshStandardMaterial({ roughness: 0.46, metalness: 0.08 });
  const trayMaterial = new MeshStandardMaterial({ roughness: 0.82 });

  const tray = new Mesh(trayGeometry, trayMaterial);
  tray.position.z = -0.32;
  tray.receiveShadow = true;
  model.add(tray);

  const tilePositions = [
    [-0.68, 0.68, 0.19],
    [0.68, 0.68, 0.08],
    [-0.68, -0.68, 0.08],
    [0.68, -0.68, 0.25],
  ] as const;
  for (const [x, y, z] of tilePositions) {
    const tile = new Mesh(tileGeometry, tileMaterial);
    tile.position.set(x, y, z);
    tile.castShadow = true;
    model.add(tile);
  }

  const key = new DirectionalLight(0xffffff, 2.3);
  key.position.set(-4, 4, 8);
  key.castShadow = true;
  key.shadow.mapSize.set(512, 512);
  key.shadow.camera.left = -2.7;
  key.shadow.camera.right = 2.7;
  key.shadow.camera.top = 2.7;
  key.shadow.camera.bottom = -2.7;
  key.shadow.normalBias = 0.015;
  scene.add(key, new HemisphereLight(0xffffff, 0x666666, 1.25));

  const color = window.matchMedia("(prefers-color-scheme: dark)");
  const motion = window.matchMedia("(prefers-reduced-motion: reduce)");
  const listeners = new AbortController();
  const options = { signal: listeners.signal };
  let frame = 0;

  function paint() {
    frame = 0;
    if (context.isContextLost()) return;
    renderer.render(scene, camera);
    host.dataset.heroModel = "ready";
  }

  function requestRender() {
    if (frame === 0) frame = window.requestAnimationFrame(paint);
  }

  function resize() {
    const { width, height } = host.getBoundingClientRect();
    if (!width || !height) return;
    const horizontal = 2.45 * (width / height);
    camera.left = -horizontal;
    camera.right = horizontal;
    camera.updateProjectionMatrix();
    renderer.setPixelRatio(Math.min(window.devicePixelRatio, 1.5));
    renderer.setSize(width, height, false);
    requestRender();
  }

  function theme() {
    tileMaterial.color.setHex(color.matches ? 0xeeeeee : 0x242424);
    trayMaterial.color.setHex(color.matches ? 0x292929 : 0xe5e5e5);
    requestRender();
  }

  function resetAngle() {
    model.rotation.set(0, 0, 0);
    requestRender();
  }

  host.addEventListener(
    "pointermove",
    (event) => {
      if (motion.matches || event.pointerType !== "mouse") return;
      const bounds = host.getBoundingClientRect();
      model.rotation.x = (0.5 - (event.clientY - bounds.top) / bounds.height) * 0.22;
      model.rotation.y = ((event.clientX - bounds.left) / bounds.width - 0.5) * 0.24;
      requestRender();
    },
    options,
  );
  host.addEventListener("pointerleave", resetAngle, options);
  color.addEventListener("change", theme, options);
  motion.addEventListener("change", resetAngle, options);

  canvas.addEventListener(
    "webglcontextlost",
    () => {
      host.dataset.heroModel = "fallback";
    },
    options,
  );
  canvas.addEventListener("webglcontextrestored", requestRender, options);

  const observer = new ResizeObserver(resize);
  observer.observe(host);
  theme();
  resize();

  window.addEventListener(
    "pagehide",
    (event) => {
      if (event.persisted) return;
      listeners.abort();
      observer.disconnect();
      window.cancelAnimationFrame(frame);
      tileGeometry.dispose();
      trayGeometry.dispose();
      tileMaterial.dispose();
      trayMaterial.dispose();
      key.shadow.dispose();
      renderer.dispose();
    },
    options,
  );
}
