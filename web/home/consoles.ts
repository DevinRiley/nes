// The consoles to choose from.

/** A controller's 3D model. home/credits.html credits their artists, as their license asks. */
export interface Model {
  readonly file: string;
  /** Turns the model to face the viewer, around x, in radians */
  readonly tilt: number;
}

export interface Choice {
  /** Also its page's directory */
  readonly id: string;
  readonly name: string;
  readonly model: Model;
}

export const choices: readonly Choice[] = [
  {
    id: "nes",
    name: "NES",
    model: {
      file: "models/nes-controller.glb",
      tilt: Math.PI / 2,
    },
  },
  {
    id: "snes",
    name: "Super Nintendo",
    model: {
      file: "models/snes-controller.glb",
      tilt: 0.926,
    },
  },
];
