// Draws the emulator's pictures on a canvas. The canvas's resolution
// follows the picture's, 256 or 512 pixels wide, and the page's CSS scales
// it up, with sharp pixels.

import type { Picture } from "./emulator.js";

export class Video {
  private readonly context: CanvasRenderingContext2D;
  private image: ImageData | undefined;

  constructor(private readonly canvas: HTMLCanvasElement) {
    const context = canvas.getContext("2d");
    if (!context) {
      throw new Error("This browser can't draw on a canvas");
    }
    this.context = context;
  }

  draw(picture: Picture): void {
    const { width, height, pixels } = picture;
    if (this.image?.width !== width || this.image.height !== height) {
      this.canvas.width = width;
      this.canvas.height = height;
      this.image = this.context.createImageData(width, height);
    }
    this.image.data.set(pixels);
    this.context.putImageData(this.image, 0, 0);
  }
}
