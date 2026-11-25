// The page to choose a console on: a controller for each, which leads to its
// page. They're links, so they work with a keyboard, and without the models.

import { type Choice, choices } from "./consoles.js";
import { ControllerView } from "./controller-view.js";
import { makeGrabbable } from "./grab.js";
import { Motion } from "./motion.js";

/** The consoles that were built, from build.mjs */
declare const BUILT: string[];

const built = choices.filter((choice) => BUILT.includes(choice.id));
const still = matchMedia("(prefers-reduced-motion: reduce)").matches;

/** Adds a console's link, with its controller on it. */
function add(choice: Choice): void {
  const link = document.createElement("a");
  link.href = `${choice.id}/`;
  link.search = location.search; // netplay's options
  const canvas = document.createElement("canvas");
  const name = document.createElement("span");
  name.textContent = choice.name;
  link.append(canvas, name);
  document.getElementById("consoles")!.append(link);

  const motion = new Motion(still);
  const update = () => {
    const pointed = link.matches(":hover");
    motion.chosen = pointed || link.matches(":focus-visible");
    if (!pointed) {
      motion.pointer = { x: 0, y: 0 };
    }
  };
  for (const event of ["pointerenter", "pointerleave", "focus", "blur"]) {
    link.addEventListener(event, update);
  }
  link.addEventListener("pointermove", (event) => {
    const box = link.getBoundingClientRect();
    motion.pointer = { x: ((event.clientX - box.left) / box.width) * 2 - 1, y: ((event.clientY - box.top) / box.height) * 2 - 1 };
  });

  makeGrabbable(link, motion);

  ControllerView.load(canvas, choice.model).then(
    (view) => {
      let last = performance.now();
      const frame = (now: number) => {
        // not all at once, after the page was hidden
        motion.update(Math.min(Math.max(now - last, 0) / 1000, 0.1));
        last = now;
        view.draw(motion.pose);
        requestAnimationFrame(frame);
      };
      requestAnimationFrame(frame);
    },
    (err) => {
      console.warn(`Couldn't show the ${choice.name}'s controller:`, err);
      link.classList.add("plain");
    },
  );
}

built.forEach((choice) => add(choice));
