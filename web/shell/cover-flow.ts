// Shows games' boxes side by side, in 3D, the chosen one in the middle,
// facing the viewer, and the others turned away on either side of it, like
// iTunes' Cover Flow. The pictures come from libretro's thumbnails, falling
// back to a plain box with the game's name.

/** A box to show */
export interface Cover {
  /** What it says under it */
  readonly caption: string;
  /** Pictures to try, in order */
  readonly pictures: string[];
}

/** How far apart the boxes beside the chosen one are, as a share of a box's width */
const SPACING = { first: 0.62, rest: 0.24 };
/** How many boxes either side are shown */
const SHOWN = 6;

export class CoverFlow {
  private covers: HTMLElement[] = [];
  private chosen = 0;
  private readonly stage = document.createElement("div");
  private readonly caption = document.createElement("p");

  /** changed is called whenever another box is chosen, with which. */
  constructor(
    readonly element: HTMLElement,
    private readonly changed: (index: number) => void,
    private readonly activate: () => void,
  ) {
    this.stage.className = "stage";
    this.caption.className = "caption";
    this.caption.setAttribute("aria-live", "polite");
    element.append(this.stage, this.caption);

    element.addEventListener("wheel", (event) => this.wheel(event), { passive: false });
    this.swipes();
  }

  get index(): number {
    return this.chosen;
  }

  /** Shows these boxes, with one chosen. */
  show(covers: Cover[], chosen: number): void {
    this.stage.replaceChildren();
    this.covers = covers.map((cover, i) => this.makeCover(cover, i));
    this.element.hidden = covers.length === 0;
    this.chosen = -1;
    this.choose(chosen);
  }

  /** Chooses a box, by its place, which is kept on the row. */
  choose(index: number): void {
    index = Math.max(0, Math.min(this.covers.length - 1, index));
    if (index === this.chosen || this.covers.length === 0) {
      return;
    }
    this.chosen = index;
    this.covers.forEach((cover, i) => this.place(cover, i - index));
    this.caption.textContent = this.covers[index].dataset.caption ?? "";
    this.changed(index);
  }

  move(by: number): void {
    this.choose(this.chosen + by);
  }

  private makeCover(cover: Cover, index: number): HTMLElement {
    const box = document.createElement("button");
    box.type = "button";
    box.className = "cover";
    box.dataset.caption = cover.caption;
    box.setAttribute("aria-label", cover.caption);
    box.tabIndex = -1;
    const plain = () => {
      box.classList.add("plain");
      box.replaceChildren(Object.assign(document.createElement("span"), { textContent: cover.caption }));
    };
    const tryPicture = (pictures: string[]) => {
      if (pictures.length === 0) {
        plain();
        return;
      }
      const picture = new Image();
      picture.alt = "";
      picture.decoding = "async";
      picture.onerror = () => tryPicture(pictures.slice(1));
      picture.onload = () => box.replaceChildren(picture);
      picture.src = pictures[0];
    };
    plain();
    tryPicture(cover.pictures);
    // a box beside the chosen one is chosen, and the chosen one played
    box.addEventListener("click", () => (index === this.chosen ? this.activate() : this.choose(index)));
    this.stage.append(box);
    return box;
  }

  /** Puts a box in its place, this far from the chosen one. */
  private place(cover: HTMLElement, from: number): void {
    const side = Math.sign(from);
    const away = Math.abs(from);
    const x = side * (away === 0 ? 0 : SPACING.first + (away - 1) * SPACING.rest);
    cover.style.transform = `translateX(${x * 100}%) translateZ(${away === 0 ? 0 : -120}px) rotateY(${-side * 62}deg)`;
    cover.style.zIndex = String(SHOWN + 1 - away);
    cover.classList.toggle("chosen", away === 0);
    cover.hidden = away > SHOWN;
  }

  /** A notch of the wheel, or a trackpad's swipe, moves a box at a time. */
  private wheelTravel = 0;
  private wheel(event: WheelEvent): void {
    const delta = Math.abs(event.deltaX) > Math.abs(event.deltaY) ? event.deltaX : event.deltaY;
    if (this.covers.length < 2 || delta === 0) {
      return;
    }
    event.preventDefault();
    this.wheelTravel += event.deltaMode === WheelEvent.DOM_DELTA_LINE ? delta * 40 : delta;
    while (Math.abs(this.wheelTravel) >= 60) {
      const step = Math.sign(this.wheelTravel);
      this.wheelTravel -= step * 60;
      this.move(step);
    }
  }

  /** Dragging sideways, with a finger or the mouse, moves through the boxes. */
  private swipes(): void {
    let start: { id: number; x: number; index: number } | undefined;
    let dragged = false;
    this.stage.addEventListener("pointerdown", (event) => {
      if (event.button === 0) {
        start = { id: event.pointerId, x: event.clientX, index: this.chosen };
        dragged = false;
      }
    });
    this.stage.addEventListener("pointermove", (event) => {
      if (event.pointerId !== start?.id) {
        return;
      }
      const width = this.covers[0]?.offsetWidth || 200;
      const moved = event.clientX - start.x;
      if (!dragged && Math.abs(moved) > 8) {
        dragged = true;
        this.stage.setPointerCapture(event.pointerId);
      }
      if (dragged) {
        this.choose(start.index - Math.round(moved / (width * SPACING.rest * 1.6)));
      }
    });
    const end = (event: PointerEvent) => {
      if (event.pointerId === start?.id) {
        start = undefined;
      }
    };
    this.stage.addEventListener("pointerup", end);
    this.stage.addEventListener("pointercancel", end);
    // a drag isn't a click on the box it ends on
    this.stage.addEventListener(
      "click",
      (event) => {
        if (dragged) {
          dragged = false;
          event.stopPropagation();
        }
      },
      true,
    );
  }
}
