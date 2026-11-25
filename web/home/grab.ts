// Lets a link's controller be grabbed and turned by dragging, while a click
// still follows the link.

import type { Motion } from "./motion.js";

/** How far the pointer has to move, in pixels, for a press to be a drag, not a click */
const THRESHOLD = 6;
/** The time before letting go, in milliseconds, that sets how fast it spins */
const FLICK = 80;

interface Move {
  time: number;
  yaw: number;
  pitch: number;
}

export function makeGrabbable(link: HTMLAnchorElement, motion: Motion): void {
  let pressed: { id: number; x: number; y: number } | undefined;
  let dragging = false;
  let moves: Move[] = [];
  /** A drag ends with a click, which shouldn't follow the link */
  let ignoreClick = false;

  const end = (event: PointerEvent, flick: boolean) => {
    if (event.pointerId !== pressed?.id) {
      return;
    }
    pressed = undefined;
    if (!dragging) {
      return;
    }
    dragging = false;
    ignoreClick = event.type === "pointerup";
    link.classList.remove("grabbed");
    const recent = flick ? moves.filter((move) => event.timeStamp - move.time < FLICK) : [];
    const speed = (axis: "yaw" | "pitch") => recent.reduce((sum, move) => sum + move[axis], 0) / (FLICK / 1000);
    motion.release(speed("yaw"), speed("pitch"));
  };

  link.draggable = false; // links can be dragged away, otherwise
  link.addEventListener("pointerdown", (event) => {
    ignoreClick = false;
    if (event.button === 0 && event.isPrimary) {
      pressed = { id: event.pointerId, x: event.clientX, y: event.clientY };
    }
  });
  link.addEventListener("pointermove", (event) => {
    if (event.pointerId !== pressed?.id) {
      return;
    }
    const x = event.clientX - pressed.x;
    const y = event.clientY - pressed.y;
    if (!dragging) {
      if (Math.hypot(x, y) < THRESHOLD) {
        return;
      }
      dragging = true;
      moves = [];
      link.setPointerCapture(event.pointerId);
      link.classList.add("grabbed");
      motion.grab();
    }
    pressed.x = event.clientX;
    pressed.y = event.clientY;
    // across the link is all the way around; a finger moving up or down scrolls the page instead
    const scale = (2 * Math.PI) / link.clientWidth;
    const move = { time: event.timeStamp, yaw: x * scale, pitch: event.pointerType === "touch" ? 0 : y * scale };
    moves.push(move);
    motion.turn(move.yaw, move.pitch);
  });
  link.addEventListener("pointerup", (event) => end(event, true));
  link.addEventListener("pointercancel", (event) => end(event, false));
  link.addEventListener("lostpointercapture", (event) => end(event, false));
  link.addEventListener("pointerleave", (event) => {
    // pressed, but let go elsewhere before it was a drag
    if (!dragging && event.pointerId === pressed?.id) {
      pressed = undefined;
    }
  });
  link.addEventListener("click", (event) => {
    if (ignoreClick) {
      ignoreClick = false;
      event.preventDefault();
    }
  });
}
