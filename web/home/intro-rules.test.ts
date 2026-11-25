import assert from "node:assert/strict";
import { test } from "node:test";
import { shouldPlay } from "./intro-rules.js";

test("the intro plays on arriving, not on coming back", () => {
  const visit = { navigation: "navigate", referrer: "", origin: "https://a.com", reducedMotion: false };
  const inside = "https://a.com/nes/";
  assert.ok(shouldPlay(visit));
  assert.ok(shouldPlay({ ...visit, referrer: "https://a.com.elsewhere.com/" }));
  assert.ok(shouldPlay({ ...visit, navigation: "reload", referrer: inside }));
  assert.ok(!shouldPlay({ ...visit, referrer: inside }));
  assert.ok(!shouldPlay({ ...visit, navigation: "back_forward" }));
  assert.ok(!shouldPlay({ ...visit, reducedMotion: true }));
});
