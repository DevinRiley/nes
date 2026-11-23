// Lets the person using the page choose a ROM, with a file picker, or by
// dropping a file on the page.

export interface Rom {
  name: string;
  data: Uint8Array;
}

/**
 * Calls chosen with each ROM chosen: from input, a file input, or dropped
 * anywhere on dropZone, which gets a "dragging" class while a file is over
 * it.
 */
export function pickRoms(input: HTMLInputElement, dropZone: HTMLElement, chosen: (rom: Rom) => void): void {
  const read = async (file: File) => chosen({ name: file.name, data: new Uint8Array(await file.arrayBuffer()) });

  input.addEventListener("change", () => {
    const file = input.files?.[0];
    // cleared, so choosing the same file again still counts as a change
    input.value = "";
    if (file) {
      void read(file);
    }
  });

  dropZone.addEventListener("dragover", (event) => {
    event.preventDefault();
    dropZone.classList.add("dragging");
  });
  dropZone.addEventListener("dragleave", () => dropZone.classList.remove("dragging"));
  dropZone.addEventListener("drop", (event) => {
    event.preventDefault();
    dropZone.classList.remove("dragging");
    const file = event.dataTransfer?.files[0];
    if (file) {
      void read(file);
    }
  });
}
