// Gamepads, as controllers, through the browser's Gamepad API, however
// they're connected. Browsers only show a page a gamepad once a button's
// been pressed on it.

/** Buttons by where they are, as the Gamepad API's standard layout numbers them */
export const PadButton = {
  Bottom: 0,
  Right: 1,
  Left: 2,
  Top: 3,
  ShoulderLeft: 4,
  ShoulderRight: 5,
  Select: 8,
  Start: 9,
  Up: 12,
  Down: 13,
  PadLeft: 14,
  PadRight: 15,
} as const;

/** How far a stick has to be pushed to count as the D-pad */
const STICK = 0.5;

/** A console's button for each of a gamepad's, by number */
export type PadLayout = Record<number, number>;

/** What reading a gamepad takes, of the browser's Gamepad */
export interface PadState {
  readonly connected: boolean;
  readonly buttons: readonly { readonly pressed: boolean }[];
  readonly axes: readonly number[];
}

/** The console's buttons down on a gamepad, ORed together, with its left stick as the D-pad. */
export function padButtons(pad: PadState, layout: PadLayout): number {
  let down = 0;
  pad.buttons.forEach((button, i) => {
    if (button.pressed) {
      down |= layout[i] ?? 0;
    }
  });
  const [x = 0, y = 0] = pad.axes;
  if (x < -STICK) down |= layout[PadButton.PadLeft];
  if (x > STICK) down |= layout[PadButton.PadRight];
  if (y < -STICK) down |= layout[PadButton.Up];
  if (y > STICK) down |= layout[PadButton.Down];
  return down;
}

/** The buttons down on the first two gamepads connected. */
export function readPads(pads: readonly (PadState | null)[], layout: PadLayout): [number, number] {
  const [first, second] = pads.filter((pad) => pad?.connected);
  return [first ? padButtons(first, layout) : 0, second ? padButtons(second, layout) : 0];
}
