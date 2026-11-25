// Draws a controller's 3D model on a canvas.

import * as THREE from "three";
import { RoomEnvironment } from "three/examples/jsm/environments/RoomEnvironment.js";
import { GLTFLoader } from "three/examples/jsm/loaders/GLTFLoader.js";
import type { Model } from "./consoles.js";
import type { Pose } from "./motion.js";

/** How wide every controller is, in the scene's units */
const WIDTH = 4;

export class ControllerView {
  private readonly scene = new THREE.Scene();
  private readonly camera = new THREE.PerspectiveCamera(37, 1, 0.1, 50);
  /** What moves */
  private readonly group = new THREE.Group();

  private constructor(
    private readonly canvas: HTMLCanvasElement,
    private readonly renderer: THREE.WebGLRenderer,
  ) {
    renderer.toneMapping = THREE.ACESFilmicToneMapping;
    const environment = new THREE.PMREMGenerator(renderer);
    this.scene.environment = environment.fromScene(new RoomEnvironment(), 0.04).texture;
    this.scene.environmentIntensity = 0.6;
    environment.dispose();
    const light = new THREE.DirectionalLight(0xfff0d0, 2);
    light.position.set(3, 4, 6);
    const rim = new THREE.DirectionalLight(0xff2a5a, 3);
    rim.position.set(-4, 2, -3);
    this.scene.add(light, rim, this.group);
    this.camera.position.z = 7.5;
  }

  /** Loads a model, failing if it can't, or the browser doesn't have WebGL. */
  static async load(canvas: HTMLCanvasElement, model: Model): Promise<ControllerView> {
    const view = new ControllerView(canvas, new THREE.WebGLRenderer({ canvas, alpha: true, antialias: true }));
    const { scene } = await new GLTFLoader().loadAsync(model.file);
    // every model's own size and place is different
    scene.rotation.x = model.tilt;
    scene.updateMatrixWorld(true);
    const box = new THREE.Box3().setFromObject(scene, true);
    const scale = WIDTH / box.getSize(new THREE.Vector3()).x;
    const centered = new THREE.Group();
    centered.add(scene);
    scene.position.sub(box.getCenter(new THREE.Vector3()));
    centered.scale.setScalar(scale);
    view.group.add(centered);
    return view;
  }

  draw(pose: Pose): void {
    this.fit();
    this.group.quaternion.copy(pose.rotation);
    this.group.scale.setScalar(pose.scale);
    this.renderer.render(this.scene, this.camera);
  }

  /** Matches the picture to the canvas's size on the page. */
  private fit(): void {
    const { clientWidth: width, clientHeight: height } = this.canvas;
    const ratio = Math.min(window.devicePixelRatio, 2);
    const { x, y } = this.renderer.getSize(new THREE.Vector2());
    if (x !== width || y !== height || this.renderer.getPixelRatio() !== ratio) {
      this.renderer.setPixelRatio(ratio);
      this.renderer.setSize(width, height, false);
      this.camera.aspect = width / height;
      this.camera.updateProjectionMatrix();
    }
  }
}
