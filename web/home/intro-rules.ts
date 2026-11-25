/** How the page was come to */
export interface Visit {
  navigation: string;
  referrer: string;
  origin: string;
  reducedMotion: boolean;
}

/** Whether to play the intro: on arriving, or reloading, but not on coming back from a console's page. */
export function shouldPlay({ navigation, referrer, origin, reducedMotion }: Visit): boolean {
  if (reducedMotion || navigation === "back_forward") {
    return false;
  }
  return navigation === "reload" || !referrer.startsWith(`${origin}/`);
}
