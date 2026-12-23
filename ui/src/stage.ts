// Three.js backdrop for the scene pages: a low-poly geometric field that sits
// behind the document and follows the pointer and scroll. It never draws text
// or controls; every readable element stays in the DOM overlay.
import {
  AmbientLight,
  BoxGeometry,
  BufferGeometry,
  Color,
  DirectionalLight,
  Group,
  IcosahedronGeometry,
  InstancedMesh,
  Material,
  Matrix4,
  Mesh,
  MeshBasicMaterial,
  MeshStandardMaterial,
  PerspectiveCamera,
  Scene,
  TorusGeometry,
  WebGLRenderer,
} from 'three';

export interface StageFrame {
  /** Pointer position eased to [-1, 1]. */
  x: number;
  y: number;
  scroll: number;
}

interface Solid {
  mesh: Mesh<BufferGeometry, Material>;
  baseY: number;
  spin: number;
  phase: number;
}

const FIELD_COLUMNS = 14;
const FIELD_ROWS = 9;
const CAMERA_Z = 12;

function pseudoRandom(seed: number): number {
  const value = Math.sin(seed * 127.1) * 43758.5453;
  return value - Math.floor(value);
}

function pick(name: string, fallback: string): string {
  return getComputedStyle(document.documentElement).getPropertyValue(name).trim() || fallback;
}

export class Stage {
  private readonly renderer: WebGLRenderer;
  private readonly scene = new Scene();
  private readonly camera: PerspectiveCamera;
  private readonly world = new Group();
  private readonly field: InstancedMesh<BoxGeometry, MeshBasicMaterial>;
  private readonly fieldMaterial: MeshBasicMaterial;
  private readonly accentMaterial: MeshStandardMaterial;
  private readonly inkMaterial: MeshStandardMaterial;
  private readonly solids: Solid[] = [];
  private readonly themeObserver: MutationObserver;
  private readonly reduced = matchMedia('(prefers-reduced-motion: reduce)').matches;
  private readonly started = performance.now();
  private pointerX = 0;
  private pointerY = 0;
  private currentX = 0;
  private currentY = 0;
  private scroll = 0;
  private handle = 0;
  private running = false;

  constructor(
    private readonly canvas: HTMLCanvasElement,
    private readonly onFrame: (frame: StageFrame) => void,
  ) {
    this.renderer = new WebGLRenderer({ canvas, antialias: true, alpha: true, powerPreference: 'low-power' });
    this.renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 2));
    this.camera = new PerspectiveCamera(36, 1, 0.1, 100);
    this.camera.position.set(0, 3.4, CAMERA_Z);
    this.camera.lookAt(0, 0.2, 0);

    this.scene.add(new AmbientLight(0xffffff, 1.2));
    const sun = new DirectionalLight(0xffffff, 1.7);
    sun.position.set(4, 9, 6);
    this.scene.add(sun);

    this.fieldMaterial = new MeshBasicMaterial({ transparent: true, opacity: 0.1 });
    this.field = new InstancedMesh(new BoxGeometry(1, 1, 1), this.fieldMaterial, FIELD_COLUMNS * FIELD_ROWS);
    const matrix = new Matrix4();
    let index = 0;
    for (let row = 0; row < FIELD_ROWS; row++) {
      for (let column = 0; column < FIELD_COLUMNS; column++) {
        const height = 0.3 + pseudoRandom(row * 31 + column) * 2.4;
        const x = (column - (FIELD_COLUMNS - 1) / 2) * 1.35;
        const z = (row - (FIELD_ROWS - 1) / 2) * 1.35 - 2;
        matrix.makeScale(0.62, height, 0.62);
        matrix.setPosition(x, height / 2 - 1.7, z);
        this.field.setMatrixAt(index++, matrix);
      }
    }
    this.field.instanceMatrix.needsUpdate = true;
    this.world.add(this.field);

    this.accentMaterial = new MeshStandardMaterial({ flatShading: true, roughness: 0.55, metalness: 0.05 });
    this.inkMaterial = new MeshStandardMaterial({ flatShading: true, roughness: 0.7, metalness: 0.05 });
    const shapes = [
      { geometry: new IcosahedronGeometry(1.25, 0), material: this.accentMaterial, at: [-4.8, 1.2, -1.4], spin: 0.22 },
      { geometry: new TorusGeometry(1.5, 0.16, 10, 40), material: this.inkMaterial, at: [4.6, 1.7, -2.4], spin: -0.16 },
      { geometry: new BoxGeometry(1.5, 1.5, 1.5), material: this.accentMaterial, at: [0.7, 2.7, -4.6], spin: 0.12 },
    ];
    shapes.forEach((shape, i) => {
      const mesh = new Mesh<BufferGeometry, Material>(shape.geometry, shape.material);
      mesh.position.set(shape.at[0] ?? 0, shape.at[1] ?? 0, shape.at[2] ?? 0);
      this.solids.push({ mesh, baseY: shape.at[1] ?? 0, spin: shape.spin, phase: i * 1.7 });
      this.world.add(mesh);
    });
    this.scene.add(this.world);

    this.applyTheme();
    this.themeObserver = new MutationObserver(() => this.applyTheme());
    this.themeObserver.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] });

    window.addEventListener('pointermove', this.onPointer, { passive: true });
    window.addEventListener('scroll', this.onScroll, { passive: true });
    window.addEventListener('resize', this.resize);
    this.resize();
  }

  start(): void {
    if (this.running) return;
    this.running = true;
    this.handle = requestAnimationFrame(this.tick);
  }

  stop(): void {
    this.running = false;
    cancelAnimationFrame(this.handle);
  }

  dispose(): void {
    this.stop();
    this.themeObserver.disconnect();
    window.removeEventListener('pointermove', this.onPointer);
    window.removeEventListener('scroll', this.onScroll);
    window.removeEventListener('resize', this.resize);
    this.field.geometry.dispose();
    this.fieldMaterial.dispose();
    this.accentMaterial.dispose();
    this.inkMaterial.dispose();
    for (const solid of this.solids) solid.mesh.geometry.dispose();
    this.renderer.dispose();
  }

  private applyTheme(): void {
    const ink = new Color(pick('--ink', '#0d0d10'));
    const accent = new Color(pick('--accent', '#d92b14'));
    this.fieldMaterial.color.copy(ink);
    this.inkMaterial.color.copy(ink);
    this.accentMaterial.color.copy(accent);
  }

  private readonly onPointer = (event: PointerEvent): void => {
    this.pointerX = (event.clientX / window.innerWidth) * 2 - 1;
    this.pointerY = (event.clientY / window.innerHeight) * 2 - 1;
  };

  private readonly onScroll = (): void => {
    this.scroll = window.scrollY;
  };

  private readonly resize = (): void => {
    const width = this.canvas.clientWidth || window.innerWidth;
    const height = this.canvas.clientHeight || window.innerHeight;
    if (!width || !height) return;
    this.renderer.setSize(width, height, false);
    this.camera.aspect = width / height;
    this.camera.updateProjectionMatrix();
  };

  private readonly tick = (now: number): void => {
    if (!this.running) return;
    const elapsed = (now - this.started) / 1000;
    this.currentX += (this.pointerX - this.currentX) * 0.06;
    this.currentY += (this.pointerY - this.currentY) * 0.06;
    this.world.rotation.y = this.currentX * 0.35 + (this.reduced ? 0 : elapsed * 0.05);
    this.world.rotation.x = -0.12 + this.currentY * 0.1;
    for (const solid of this.solids) {
      solid.mesh.rotation.y = elapsed * solid.spin;
      solid.mesh.rotation.x = elapsed * solid.spin * 0.6;
      solid.mesh.position.y = solid.baseY + (this.reduced ? 0 : Math.sin(elapsed * 0.8 + solid.phase) * 0.18);
    }
    this.camera.position.z = CAMERA_Z - Math.min(this.scroll / 900, 1) * 1.6;
    this.renderer.render(this.scene, this.camera);
    this.onFrame({ x: this.currentX, y: this.currentY, scroll: this.scroll });
    this.handle = requestAnimationFrame(this.tick);
  };
}
