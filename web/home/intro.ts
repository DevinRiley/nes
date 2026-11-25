// Starts the logo's intro (intro.css), once all its pictures have loaded.
// It's separate from the page's main script, so it doesn't wait for it.

import { shouldPlay } from "./intro-rules.js";

const logo = document.getElementById("logo")!;
const pictures = Array.from(logo.querySelectorAll("img"));

const [navigation] = performance.getEntriesByType("navigation") as PerformanceNavigationTiming[];
const playing = shouldPlay({
  navigation: navigation?.type ?? "navigate",
  referrer: document.referrer,
  origin: location.origin,
  reducedMotion: matchMedia("(prefers-reduced-motion: reduce)").matches,
});

// a picture that fails doesn't stop the others being shown
await Promise.allSettled(pictures.map((picture) => picture.decode()));
logo.classList.remove("loading");
if (playing) {
  logo.classList.add("playing");
  await Promise.allSettled(logo.getAnimations({ subtree: true }).map((animation) => animation.finished));
  logo.classList.remove("playing");
}
